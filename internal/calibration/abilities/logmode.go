package abilities

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/parquet-go/parquet-go"
	_ "modernc.org/sqlite" // the database/sql driver

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/export"
)

// Row is one stored event: the columns of game_events that log mode reads.
type Row struct {
	Seq     int64
	Type    string
	Source  string
	Payload string // JSON
	State   string // JSON
	Tags    []string
}

// EventSource streams a season's stored games, a game at a time, so a
// season of a million events never sits in memory.
type EventSource interface {
	// Games calls fn once per game of the season, with its rows in seq
	// order, games in ID order. The rows are only valid during the call.
	Games(ctx context.Context, season string, fn func(gameID string, rows []Row) error) error
}

// ---------------------------------------------------------------- SQLite

// SQLiteSource reads game_events from the database.
type SQLiteSource struct{ DB *sql.DB }

// OpenReadOnly opens a database file that can't be written, so a report
// never touches the league's data (a running server may keep writing: WAL
// lets this read alongside it).
func OpenReadOnly(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("abilities: database %s: %w", path, err)
	}
	q := url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(5000)", "query_only(ON)"}}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Opaque: path, RawQuery: q.Encode()}).String())
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("abilities: open %s for reading: %w", path, err)
	}
	return db, nil
}

var _ EventSource = SQLiteSource{}

// Games implements EventSource. Each game is its own short query (a long
// read would stop SQLite checkpointing the WAL).
func (s SQLiteSource) Games(ctx context.Context, season string, fn func(string, []Row) error) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM games WHERE season_id = ? ORDER BY id`, season)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	var buf []Row
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		buf = buf[:0]
		r, err := s.DB.QueryContext(ctx, `SELECT seq, type, source, payload, state, tags FROM game_events WHERE game_id = ? ORDER BY seq`, id)
		if err != nil {
			return err
		}
		for r.Next() {
			var row Row
			var tags string
			if err := r.Scan(&row.Seq, &row.Type, &row.Source, &row.Payload, &row.State, &tags); err != nil {
				r.Close()
				return err
			}
			if err := json.Unmarshal([]byte(tags), &row.Tags); err != nil {
				r.Close()
				return fmt.Errorf("abilities: %s seq %d: tags: %w", id, row.Seq, err)
			}
			buf = append(buf, row)
		}
		if err := errors.Join(r.Err(), r.Close()); err != nil {
			return err
		}
		if len(buf) == 0 {
			continue
		}
		if err := fn(id, buf); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- Parquet

// ParquetSource reads a cmd/export file.
type ParquetSource struct{ Path string }

var _ EventSource = ParquetSource{}

// file finds game_events.parquet: Path itself, or in it, or in its
// season=<id> directory.
func (s ParquetSource) file(season string) (string, error) {
	info, err := os.Stat(s.Path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return s.Path, nil
	}
	for _, p := range []string{
		filepath.Join(s.Path, "game_events.parquet"),
		filepath.Join(s.Path, "season="+season, "game_events.parquet"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("abilities: no game_events.parquet in %s (looked in it and in season=%s)", s.Path, season)
}

// Games implements EventSource. The file is sorted by (game_id, seq), as
// cmd/export writes it. Rows of other seasons (a file may hold several)
// are skipped.
func (s ParquetSource) Games(ctx context.Context, season string, fn func(string, []Row) error) error {
	path, err := s.file(season)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := parquet.NewGenericReader[export.Event](f)
	defer r.Close()

	var buf []Row
	var cur string
	flush := func() error {
		if len(buf) == 0 {
			return nil
		}
		err := fn(cur, buf)
		buf = buf[:0]
		return err
	}
	batch := make([]export.Event, 4096)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := r.Read(batch)
		for _, e := range batch[:n] {
			if e.SeasonID == nil || *e.SeasonID != season {
				continue
			}
			if e.GameID != cur {
				if err := flush(); err != nil {
					return err
				}
				cur = e.GameID
			}
			buf = append(buf, Row{Seq: e.Seq, Type: e.Type, Source: e.Source, Payload: e.Payload, State: e.State, Tags: e.Tags})
		}
		if errors.Is(err, io.EOF) {
			return flush()
		}
		if err != nil {
			return err
		}
	}
}

// ---------------------------------------------------------------- the analysis

// Lookup describes an ability by ID. An ID it doesn't know (or a nil
// Lookup) is still reported, as a batter's ability named by its ID.
type Lookup func(id string) (Ability, bool)

// FromLogs reports the abilities that triggered in a stored season.
//
// Two passes over the games. The first finds who held what: every player
// who announced an ability, and the count of announcements (in every game
// of the season, finished or not: the number to check against SQL). The
// second reads each finished game once for the holders in it: the holder's
// plate appearances where the ability was active (an event in it carries
// the ability_active tag, or the ability announced itself in it) against
// their others, and the win probability gained in the active ones.
//
// It is observational: see ObservationalNote. Rates are reported for
// batting and pitching abilities; fielders and runners only get their proc
// rates and WPA.
func FromLogs(ctx context.Context, src EventSource, season string, lookup Lookup, cfg Config, we *WinExpectancy) ([]AbilityResult, int, error) {
	triggers := map[string]int{}
	holders := map[string]map[domain.PlayerID]bool{}
	err := src.Games(ctx, season, func(_ string, rows []Row) error {
		for i := range rows {
			if rows[i].Type != string(events.TypeCustom) || !strings.Contains(rows[i].Payload, `"ability_triggered"`) {
				continue
			}
			var p struct {
				Subtype   string          `json:"subtype"`
				AbilityID string          `json:"abilityId"`
				PlayerID  domain.PlayerID `json:"playerId"`
			}
			if err := json.Unmarshal([]byte(rows[i].Payload), &p); err != nil {
				return fmt.Errorf("abilities: seq %d: %w", rows[i].Seq, err)
			}
			if p.Subtype != "ability_triggered" || p.AbilityID == "" {
				continue
			}
			triggers[p.AbilityID]++
			if holders[p.AbilityID] == nil {
				holders[p.AbilityID] = map[domain.PlayerID]bool{}
			}
			holders[p.AbilityID][p.PlayerID] = true
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}

	type agg struct {
		recs          []Rec // one per holder-game
		active, inact []*Rec
		procs         int
		wpa           float64
	}
	byAbility := map[string]*agg{}
	games := 0
	err = src.Games(ctx, season, func(_ string, rows []Row) error {
		evs, err := decodeGame(rows)
		if err != nil {
			return err
		}
		sides := lineupSides(evs)
		if sides == nil {
			return nil // not a game with lineups: nothing to attribute
		}
		complete := false
		for i := range evs {
			if _, ok := evs[i].Payload.(events.GameEnd); ok {
				complete = true
			}
		}
		if !complete {
			return nil
		}
		games++
		for _, id := range slices.Sorted(mapsKeys(holders)) {
			for _, h := range slices.Sorted(mapsKeys(holders[id])) {
				home, in := sides[h]
				if !in {
					continue
				}
				r := Extract(evs, Holder{ID: h, Home: home}, id, we)
				a := byAbility[id]
				if a == nil {
					a = &agg{}
					byAbility[id] = a
				}
				a.recs = append(a.recs, r)
				a.procs += r.Procs
				a.wpa += r.WPA
				active := &Rec{Bat: r.BatActive, Opp: r.OppActive, CurseBefore: r.CurseBefore, CurseAfter: r.CurseAfter}
				inactive := &Rec{Bat: r.BatInactive, Opp: r.OppInactive}
				a.active, a.inact = append(a.active, active), append(a.inact, inactive)
			}
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}

	z := cfg.z()
	var out []AbilityResult
	for _, id := range slices.Sorted(mapsKeys(triggers)) {
		var ab Ability
		ok := false
		if lookup != nil {
			ab, ok = lookup(id)
		}
		if !ok {
			ab = Ability{ID: id, Name: id, Role: RoleBatter, Polarity: "positive"}
		}
		res := baseResult(ab, ModeLog, 0)
		if a := byAbility[id]; a != nil {
			res.Games = len(a.recs)
			finishCounts(&res, a.procs, a.wpa, a.recs)
			var ms []Metric
			if ab.Role == RoleBatter || ab.Role == RolePitcher {
				ms = MetricsFor(id, ab.Role)
			}
			res.RateDeltas = rateDeltas(ms, a.active, a.inact, z)
			res.KeyMetric = keyMetric(ms, res.RateDeltas)
		} else {
			res.RateDeltas = map[string]Estimate{}
		}
		res.Procs = triggers[id] // every game, finished or not
		res.Flag, res.FlagReason = flagFor(res, cfg)
		out = append(out, res)
	}
	return out, games, nil
}

func mapsKeys[K comparable, V any](m map[K]V) func(yield func(K) bool) {
	return func(yield func(K) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// lineupSides maps each player in the lineups to whether they're on the
// home team; nil if the game has no lineups_announced.
func lineupSides(evs []events.Event) map[domain.PlayerID]bool {
	for i := range evs {
		if l, ok := evs[i].Payload.(events.LineupsAnnounced); ok {
			m := map[domain.PlayerID]bool{}
			for _, e := range l.Away.Entries {
				m[e.PlayerID] = false
			}
			for _, e := range l.Home.Entries {
				m[e.PlayerID] = true
			}
			return m
		}
	}
	return nil
}

// needsPayload are the event types Extract and log mode read; the rest
// aren't decoded.
var needsPayload = map[string]bool{}

func init() {
	for _, t := range []events.Type{
		events.TypeLineupsAnnounced, events.TypePlateAppearanceStart, events.TypeGameEnd, events.TypeCustom,
		events.TypeBallInPlay, events.TypeStrikeout, events.TypeWalk, events.TypeHitByPitch, events.TypeHit,
		events.TypeHomeRun, events.TypeOut, events.TypeSacrifice, events.TypeError, events.TypeThrow,
		events.TypeStolenBase, events.TypeCaughtStealing, events.TypePickoffAttempt, events.TypeRunScored,
	} {
		needsPayload[string(t)] = true
	}
}

// decodeGame turns stored rows into events: payloads for the types that
// are read, the state only where a settled state is needed.
func decodeGame(rows []Row) ([]events.Event, error) {
	evs := make([]events.Event, len(rows))
	for i, r := range rows {
		ev := events.Event{Seq: r.Seq, Type: events.Type(r.Type), Source: r.Source, Tags: r.Tags}
		if needsPayload[r.Type] {
			p, err := events.DecodePayload(ev.Type, []byte(r.Payload))
			if err != nil {
				return nil, fmt.Errorf("abilities: seq %d: %w", r.Seq, err)
			}
			ev.Payload = p
		}
		if ev.Type == events.TypePlateAppearanceStart {
			if err := json.Unmarshal([]byte(r.State), &ev.State); err != nil {
				return nil, fmt.Errorf("abilities: seq %d: state: %w", r.Seq, err)
			}
		}
		evs[i] = ev
	}
	return evs, nil
}
