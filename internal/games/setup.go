// Package games starts and records games: it builds a game's engine setup
// from the stored teams, wires the runner's ports to the real store and
// hub, and offers the exhibition/run/replay operations the admin API calls
// (E3.5). It sits above runner, store and realtime, which know nothing of
// each other.
package games

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/models"
	"baseball-sim/internal/eventscfg"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/store"
	"baseball-sim/internal/teamabilities"
)

// Setup errors.
var (
	ErrTeamNotFound  = errors.New("games: team not found")
	ErrInvalidRoster = errors.New("games: invalid roster")
)

// RosterSeason is the season exhibitions read rosters from: the seed
// command's default.
const RosterSeason = "exhibition"

// Builder builds engine setups from stored teams.
type Builder struct {
	Store     *store.Store
	Constants engine.Constants
	// Planner decides a new game's hooks; nil means none. E10.5 (global
	// events from season config) and E9 (roster abilities) provide it.
	Planner HookPlanner
	// Gear loads the players' gear (E20.1); nil means no gear, as in
	// tests and harnesses. A new game folds each piece's bonuses and
	// usable Prototype abilities into the snapshot's players; a stored
	// snapshot is never equipped again.
	Gear GearSource
	// Abilities decides whether a gear ability is usable by its holder
	// (it must be drawable by their group); nil leaves every gear ability
	// dormant.
	Abilities *abilities.Registry
}

// GearSource loads the pieces players hold (*store.Store implements it).
type GearSource interface {
	PlayerGear(ctx context.Context, ids []domain.PlayerID) (map[domain.PlayerID][]gear.Piece, error)
}

var _ GearSource = (*store.Store)(nil)

// HookPlanner decides which hooks a new game gets (§8.6): the global
// hooks, the roster's abilities, any debug hooks. It returns their specs
// and the definitions they name (stored with the game). Planning happens
// once, when a game is first prepared; after that the stored specs are
// the truth.
type HookPlanner interface {
	PlanHooks(snap Snapshot) ([]hooks.Spec, map[string]json.RawMessage, error)
}

// Prepared is a game ready to start: the engine setup and what is stored
// with it.
type Prepared struct {
	Setup    engine.Setup
	Snapshot Snapshot       // with the hooks' definitions and the hook-set hash
	Manifest hooks.Manifest // games.hooks
}

// Rows returns the stored forms: games.setup_snapshot and games.hooks.
func (p Prepared) Rows() (snapshot, hooksJSON string, err error) {
	if snapshot, err = p.Snapshot.Marshal(); err != nil {
		return "", "", err
	}
	hooksJSON, err = p.Manifest.JSON()
	return snapshot, hooksJSON, err
}

// Prepare builds a game's setup from its snapshot. With stored == nil the
// hooks are planned now (a new game, or a replay from the start); with a
// stored manifest they're rebuilt from it and its stored definitions, and
// any difference is an error wrapping hooks.ErrHookSetMismatch. Either
// way the hooks are built from specs, so a new game and its recovery take
// the same path.
func (b *Builder) Prepare(gameID string, seed uint64, snap Snapshot, stored *hooks.Manifest) (Prepared, error) {
	var m hooks.Manifest
	if stored != nil {
		m = *stored
	} else {
		var specs []hooks.Spec
		var defs map[string]json.RawMessage
		if b.Planner != nil {
			var err error
			if specs, defs, err = b.Planner.PlanHooks(snap); err != nil {
				return Prepared{}, fmt.Errorf("games: plan hooks: %w", err)
			}
		}
		for i, s := range specs {
			if s.Definition == "" {
				continue
			}
			raw, ok := defs[s.Definition]
			if !ok {
				return Prepared{}, fmt.Errorf("games: plan hooks: %s names definition %q, not provided", s.ID, s.Definition)
			}
			h, err := hooks.DefinitionHash(raw)
			if err != nil {
				return Prepared{}, err
			}
			specs[i].DefinitionHash = h
		}
		var err error
		if m, err = hooks.NewManifest(specs); err != nil {
			return Prepared{}, err
		}
		snap.Definitions = defs
	}
	built, err := hooks.BuildAll(m, hooks.BuildEnv{Definitions: snap.Definitions, Attrs: abilities.RosterAttrs(snap.Away, snap.Home)})
	if err != nil {
		return Prepared{}, err
	}
	snap.HookSetHash = ""
	if len(m.Hooks) > 0 {
		snap.HookSetHash = m.Hash()
	}
	setup := b.FromSnapshot(gameID, seed, snap)
	setup.Hooks = built
	return Prepared{Setup: setup, Snapshot: snap, Manifest: m}, nil
}

// Version is the engine version games are played with.
func (b *Builder) Version() string { return engine.Version(b.Constants) }

// BuildOpt adjusts how Build plans a game.
type BuildOpt func(*Snapshot)

// WithEvents plans the game's global hooks from cfg instead of the
// planner's config (an exhibition's events override, E10.5).
func WithEvents(cfg eventscfg.Config) BuildOpt { return func(s *Snapshot) { s.Events = &cfg } }

// WithTeamAbilities gives the game its season's team ability grants
// (E21.3); games.TeamAbilities plans the ones that apply to it.
func WithTeamAbilities(grants []teamabilities.Grant) BuildOpt {
	return func(s *Snapshot) {
		if len(grants) > 0 {
			s.TeamAbilities = append([]teamabilities.Grant(nil), grants...)
		}
	}
}

// WithLegacy freezes each team's history into the setup for narration
// (E23.4): away's and home's legacy (nil: none). The engine never reads it,
// so play is unchanged; it is stored in the setup snapshot, so a replay
// narrates as the live game did.
func WithLegacy(away, home *domain.TeamLegacy) BuildOpt {
	return func(s *Snapshot) {
		if !away.IsZero() {
			s.Away.Team.Legacy = away
		}
		if !home.IsZero() {
			s.Home.Team.Legacy = home
		}
	}
}

// WithRules plays the game by rs instead of the default rules (a season's
// ruleset, E11.1).
func WithRules(rs engine.RuleSet) BuildOpt { return func(s *Snapshot) { s.Rules = rs } }

// ValidateEvents checks an events config (E10.5) with the planner, so a bad
// exhibition override is refused before a game is created.
func (b *Builder) ValidateEvents(cfg eventscfg.Config) error {
	if v, ok := b.Planner.(interface{ ValidateEvents(eventscfg.Config) error }); ok {
		return v.ValidateEvents(cfg)
	}
	return cfg.Validate(nil)
}

// Build loads both teams (rosters of rosterSeason) and prepares a new game
// between them, with the home park, default rules and planned hooks.
func (b *Builder) Build(ctx context.Context, gameID, awayID, homeID string, seed uint64, rosterSeason string, opts ...BuildOpt) (Prepared, error) {
	usable := b.usable()
	away, awayGear, err := b.team(ctx, awayID, rosterSeason, usable)
	if err != nil {
		return Prepared{}, err
	}
	home, homeGear, err := b.team(ctx, homeID, rosterSeason, usable)
	if err != nil {
		return Prepared{}, err
	}
	snap := Snapshot{Away: away, Home: home, Park: home.Team.Park, Rules: engine.DefaultRules()}
	for _, g := range []map[domain.PlayerID][]gear.InPlay{awayGear, homeGear} {
		for id, list := range g {
			if snap.Gear == nil {
				snap.Gear = map[domain.PlayerID][]gear.InPlay{}
			}
			snap.Gear[id] = list
		}
	}
	for _, o := range opts {
		o(&snap)
	}
	return b.Prepare(gameID, seed, snap, nil)
}

// usable is the gear-ability check for one Build: the holder's draw group
// (the lineup's pitcher draws DrawPitcher, everyone else DrawPosition)
// may draw the ability.
func (b *Builder) usable() gear.Usable {
	if b.Abilities == nil {
		return nil
	}
	pos, pitch := b.Abilities.Drawable(abilities.DrawPosition), b.Abilities.Drawable(abilities.DrawPitcher)
	return func(id string, pitcher bool) bool {
		if pitcher {
			return slices.Contains(pitch, id)
		}
		return slices.Contains(pos, id)
	}
}

// team loads a team and, with a gear source, equips its players (E20.1):
// the snapshot's players carry their effective attributes and attached
// gear abilities, and the map lists the pieces in play by holder.
func (b *Builder) team(ctx context.Context, id, season string, usable gear.Usable) (engine.TeamSnapshot, map[domain.PlayerID][]gear.InPlay, error) {
	team, players, err := b.Store.LoadTeam(ctx, domain.TeamID(id), season)
	if errors.Is(err, store.ErrNotFound) {
		return engine.TeamSnapshot{}, nil, fmt.Errorf("%w: %s", ErrTeamNotFound, id)
	}
	if err != nil {
		return engine.TeamSnapshot{}, nil, err
	}
	var inPlay map[domain.PlayerID][]gear.InPlay
	if b.Gear != nil {
		ids := make([]domain.PlayerID, len(players))
		for i, p := range players {
			ids[i] = p.ID
		}
		held, err := b.Gear.PlayerGear(ctx, ids)
		if err != nil {
			return engine.TeamSnapshot{}, nil, fmt.Errorf("games: gear of %s: %w", id, err)
		}
		pitcher := team.Pitcher()
		for i, p := range players {
			if len(held[p.ID]) == 0 {
				continue
			}
			var list []gear.InPlay
			players[i], list = gear.Equip(p, p.ID == pitcher, held[p.ID], usable)
			if inPlay == nil {
				inPlay = map[domain.PlayerID][]gear.InPlay{}
			}
			inPlay[p.ID] = list
		}
	}
	ts, err := engine.NewTeamSnapshot(team, players)
	if err != nil {
		return engine.TeamSnapshot{}, nil, fmt.Errorf("%w: %s: %v", ErrInvalidRoster, id, err)
	}
	return ts, inPlay, nil
}

// Snapshot is games.setup_snapshot: everything the engine reads that isn't
// the seed or the constants (D10). It holds hidden attributes, so it is
// admin data and never served publicly.
type Snapshot struct {
	Away  engine.TeamSnapshot `json:"away"`
	Home  engine.TeamSnapshot `json:"home"`
	Park  domain.Park         `json:"park"`
	Rules engine.RuleSet      `json:"rules"`
	// Gear lists every piece in play by holder, in slot order (E20.1);
	// nil (and left out) when nobody carries any. The players above
	// already carry its bonuses and attached abilities, so a replay never
	// applies it again.
	Gear map[domain.PlayerID][]gear.InPlay `json:"gear,omitempty"`
	// TeamAbilities are the season's team ability grants (E21.3), stored so
	// a replay that plans again plans the same team hooks; nil (and left
	// out) for a game without any, such as an exhibition.
	TeamAbilities []teamabilities.Grant `json:"teamAbilities,omitempty"`
	// Definitions are the data definitions the game's hooks were built
	// from (E8.5), by the name their spec gives: "ability:<id>" (E9.1),
	// "flavor" (E10.4). Stored so an edited content file can't change a
	// replay.
	Definitions map[string]json.RawMessage `json:"definitions,omitempty"`
	// HookSetHash fingerprints games.hooks (hooks.Manifest.Hash); empty
	// without hooks.
	HookSetHash string `json:"hookSetHash,omitempty"`
	// Events is the events config for planning a new game's global hooks
	// (E10.5), when it differs from the planner's. It isn't stored: the
	// resolved params are in games.hooks.
	Events *eventscfg.Config `json:"-"`
}

// SnapshotOf extracts a setup's snapshot, without hook data.
func SnapshotOf(s engine.Setup) Snapshot {
	park := s.Park
	if park.Name == "" {
		park = s.Home.Team.Park
	}
	return Snapshot{Away: s.Away, Home: s.Home, Park: park, Rules: s.Rules}
}

// Marshal encodes a snapshot for the games row.
func (s Snapshot) Marshal() (string, error) {
	b, err := json.Marshal(s)
	return string(b), err
}

// ParseSnapshot decodes a stored snapshot. ok is false for an empty one
// ("{}": a game created without a setup, e.g. by the scheduler).
func ParseSnapshot(raw string) (snap Snapshot, ok bool, err error) {
	if raw == "" || raw == "{}" {
		return Snapshot{}, false, nil
	}
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return Snapshot{}, false, fmt.Errorf("games: setup snapshot: %w", err)
	}
	return snap, true, nil
}

// FromSnapshot is the setup for a stored snapshot, played with the current
// engine and constants, without hooks (Prepare adds them).
func (b *Builder) FromSnapshot(gameID string, seed uint64, snap Snapshot) engine.Setup {
	s := engine.Setup{
		GameID: gameID, Seed: seed, Away: snap.Away, Home: snap.Home, Park: snap.Park, Rules: snap.Rules,
		Version: b.Version(), Constants: b.Constants,
	}
	models.Apply(&s)
	return s
}
