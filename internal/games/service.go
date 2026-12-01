package games

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/eventscfg"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// Service errors (the admin API maps them to status codes).
var (
	ErrSameTeam    = errors.New("games: a team can't play itself")
	ErrBadMode     = errors.New("games: mode must be live or fast")
	ErrBadPace     = errors.New("games: pace must be a number >= 0")
	ErrBadEvents   = errors.New("games: invalid events config")
	ErrGameFinal   = errors.New("games: game already final")
	ErrGameFailed  = errors.New("games: game failed; replay it")
	ErrGameAborted = errors.New("games: game was aborted")
	// ErrSeasonClosed: a failed game of a closed season can't be replayed
	// (E16.4): its standings are final.
	ErrSeasonClosed = store.ErrSeasonClosed
	// ErrNotRunning is an in_progress game the manager isn't running (left
	// by a crash) when there's no Recoverer to resume it.
	ErrNotRunning = errors.New("games: game is in progress but not running, and recovery isn't available")
)

// Service starts exhibitions and runs or replays stored games.
type Service struct {
	Store   *store.Store
	Manager *runner.Manager
	Builder *Builder
	// Recoverer, when set, resumes an in_progress game Run is asked to run
	// that the manager isn't running (left by a crash, E3.4).
	Recoverer *Recoverer
	Logger    *slog.Logger
	Now       func() time.Time // default time.Now
}

// ExhibitionRequest is an ad-hoc game between two teams.
type ExhibitionRequest struct {
	AwayTeamID, HomeTeamID string
	Seed                   *uint64 // nil: a random seed
	Mode                   runner.Mode
	Pace                   *float64 // nil: 1.0
	// Events overrides the global events config for this game (E10.5), or
	// is nil for the defaults. "off" or a partial block, as JSON.
	Events json.RawMessage
}

// Started reports a game that was started.
type Started struct {
	GameID string
	Status string
	Mode   runner.Mode
	Seed   uint64
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// checkMode validates an admin mode (live or fast; headless is for tools)
// and pace, applying the defaults (live, 1.0).
func checkMode(mode runner.Mode, pace *float64) (runner.Mode, float64, error) {
	if mode == "" {
		mode = runner.ModeLive
	}
	if mode != runner.ModeLive && mode != runner.ModeFast {
		return "", 0, fmt.Errorf("%w (got %q)", ErrBadMode, mode)
	}
	p := 1.0
	if pace != nil {
		p = *pace
	}
	if !(p >= 0) || p > 1e6 {
		return "", 0, fmt.Errorf("%w (got %v)", ErrBadPace, p)
	}
	return mode, p, nil
}

// CreateExhibition creates an exhibition game and starts it. If the
// manager can't take it (at capacity, shutting down), the game row is
// deleted again: no orphan is left scheduled.
func (s *Service) CreateExhibition(ctx context.Context, req ExhibitionRequest) (Started, error) {
	mode, pace, err := checkMode(req.Mode, req.Pace)
	if err != nil {
		return Started{}, err
	}
	if req.AwayTeamID == req.HomeTeamID {
		return Started{}, ErrSameTeam
	}
	seed := randomSeed()
	if req.Seed != nil {
		seed = *req.Seed
	}
	now := s.now()
	id := newExhibitionID(now)
	var opts []BuildOpt
	if len(req.Events) > 0 {
		cfg, err := eventscfg.Defaults().Merge(req.Events)
		if err == nil {
			err = s.Builder.ValidateEvents(cfg)
		}
		if err != nil {
			return Started{}, fmt.Errorf("%w: %v", ErrBadEvents, err)
		}
		opts = append(opts, WithEvents(cfg))
	}
	prep, err := s.Builder.Build(ctx, id, req.AwayTeamID, req.HomeTeamID, seed, RosterSeason, opts...)
	if err != nil {
		return Started{}, err
	}
	snap, hooksJSON, err := prep.Rows()
	if err != nil {
		return Started{}, err
	}
	if err := s.Store.W.CreateGame(ctx, db.CreateGameParams{
		ID: id, Kind: "exhibition", AwayTeamID: req.AwayTeamID, HomeTeamID: req.HomeTeamID,
		ScheduledAt: ptr(now.UTC().Format(time.RFC3339)), Seed: int64(seed), EngineVersion: prep.Setup.Version,
		SchemaVersion: events.SchemaVersion, Hooks: hooksJSON, SetupSnapshot: snap,
	}); err != nil {
		return Started{}, fmt.Errorf("games: create %s: %w", id, err)
	}
	s.logHooks(id, prep)
	if err := s.Manager.Start(ctx, prep.Setup, mode, pace); err != nil {
		if dErr := s.Store.W.DeleteScheduledGame(context.WithoutCancel(ctx), id); dErr != nil {
			s.log().Error("delete unstarted game", logging.Game(id), "err", dErr)
		}
		return Started{}, err
	}
	return Started{GameID: id, Status: store.StatusInProgress, Mode: mode, Seed: seed}, nil
}

// Run starts a stored game. A scheduled game runs from its stored setup
// (or one built now from its teams); any other status is refused with an
// error saying why.
func (s *Service) Run(ctx context.Context, id string, mode runner.Mode, pace *float64) (Started, error) {
	m, p, err := checkMode(mode, pace)
	if err != nil {
		return Started{}, err
	}
	g, err := s.Store.R.GetGame(ctx, id)
	if err != nil {
		return Started{}, notFound(id, err)
	}
	switch g.Status {
	case store.StatusScheduled:
	case store.StatusInProgress:
		if _, running := s.Manager.Get(id); running {
			return Started{}, fmt.Errorf("%w: %s", runner.ErrAlreadyRunning, id)
		}
		if s.Recoverer == nil {
			return Started{}, ErrNotRunning
		}
		rep, err := s.Recoverer.Recover(ctx, id, m, p)
		if err != nil {
			return Started{}, err
		}
		if rep.Outcome == OutcomeFailed {
			return Started{}, fmt.Errorf("%w: %s", ErrGameFailed, rep.Reason)
		}
		return Started{GameID: id, Status: store.StatusInProgress, Mode: rep.Mode, Seed: uint64(g.Seed)}, nil
	case store.StatusFinal:
		return Started{}, ErrGameFinal
	case store.StatusFailed:
		return Started{}, ErrGameFailed
	case store.StatusAborted:
		return Started{}, ErrGameAborted
	}
	seed := uint64(g.Seed)
	snap, ok, err := ParseSnapshot(g.SetupSnapshot)
	if err != nil {
		return Started{}, err
	}
	manifest, err := hooks.ParseManifest(g.Hooks)
	if err != nil {
		return Started{}, err
	}
	var prep Prepared
	switch {
	case !ok: // no stored setup: build it from the teams now
		season := RosterSeason
		if g.SeasonID != nil {
			season = *g.SeasonID
		}
		prep, err = s.Builder.Build(ctx, id, g.AwayTeamID, g.HomeTeamID, seed, season)
	case len(manifest.Hooks) > 0: // hooks decided already: build exactly those
		prep, err = s.Builder.Prepare(id, seed, snap, &manifest)
	default:
		prep, err = s.Builder.Prepare(id, seed, snap, nil)
	}
	if err != nil {
		return Started{}, err
	}
	raw, hooksJSON, err := prep.Rows()
	if err != nil {
		return Started{}, err
	}
	if _, err := s.Store.W.SetGameSetup(ctx, db.SetGameSetupParams{
		SetupSnapshot: raw, EngineVersion: prep.Setup.Version, Hooks: hooksJSON, ID: id,
	}); err != nil {
		return Started{}, err
	}
	s.logHooks(id, prep)
	if err := s.Manager.Start(ctx, prep.Setup, m, p); err != nil {
		return Started{}, err
	}
	return Started{GameID: id, Status: store.StatusInProgress, Mode: m, Seed: seed}, nil
}

// Replay runs a failed game again from the start: its events are deleted
// and it runs from its stored setup (same teams and seed) with the current
// engine. Anything but a failed game returns store.ErrNotFailed.
func (s *Service) Replay(ctx context.Context, id string, mode runner.Mode, pace *float64) (Started, error) {
	if _, _, err := checkMode(mode, pace); err != nil {
		return Started{}, err
	}
	if err := s.Store.ResetFailedGame(ctx, id, s.Builder.Version()); err != nil {
		return Started{}, err
	}
	return s.Run(ctx, id, mode, pace)
}

// logHooks logs a game's hook set when it has one: its hooks and the
// hook-set hash, part of the game's determinism fingerprint (E8.5).
func (s *Service) logHooks(id string, p Prepared) {
	logHookSet(s.log(), id, p)
}

func logHookSet(log *slog.Logger, id string, p Prepared) {
	if len(p.Manifest.Hooks) == 0 {
		return
	}
	ids := make([]string, len(p.Manifest.Hooks))
	for i, h := range p.Manifest.Hooks {
		ids[i] = h.ID
	}
	log.Info("game hooks", logging.Game(id), "hooks", ids, "hook_set_hash", p.Snapshot.HookSetHash)
}

// Runners lists the games running now.
func (s *Service) Runners() []runner.Status { return s.Manager.List() }

func notFound(id string, err error) error {
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("game %s: %w", id, store.ErrNotFound)
	}
	return err
}

func ptr[T any](v T) *T { return &v }

func randomSeed() uint64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return binary.BigEndian.Uint64(b[:])
}

// newExhibitionID is "EX-" plus a ULID: 48 bits of milliseconds and 80
// random bits in Crockford base32, so IDs sort by creation time.
func newExhibitionID(t time.Time) string {
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	var b [16]byte
	ms := uint64(t.UnixMilli())
	for i := range 6 {
		b[i] = byte(ms >> (40 - 8*i))
	}
	_, _ = rand.Read(b[6:])
	// 128 bits -> 26 base32 characters (the first carries 3 bits).
	out := make([]byte, 26)
	hi, lo := binary.BigEndian.Uint64(b[:8]), binary.BigEndian.Uint64(b[8:])
	for i := 25; i >= 0; i-- {
		out[i] = alphabet[lo&31]
		lo = lo>>5 | hi<<59
		hi >>= 5
	}
	return "EX-" + string(out)
}
