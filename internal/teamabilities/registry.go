// Package teamabilities is team abilities (E21.3): an ability attached to
// a team for one season that applies to its nine players. A grant is
// stored in the season config (league.SeasonConfig.TeamAbilities, via the
// team_ability_grants table until the season exists), copied into each
// game's setup snapshot, and planned into the game's hooks as a spec of
// kind team, so replays stay exact. The abilities themselves register
// here from init: the Grudge (E21.4), the Underdog pool (E21.5), the
// Injunction (E21.2).
//
// The package is pure like hooks: a team ability reads only its game's own
// state and its grant's params (built from last season's results), never
// live standings or other games.
package teamabilities

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/hooks"
)

// Grant attaches a team ability to a team for one season.
type Grant struct {
	AbilityID string         `json:"abilityId"` // "grudge", "nothing_to_lose", "injunction"
	TeamID    domain.TeamID  `json:"teamId"`
	Params    map[string]any `json:"params,omitempty"` // JSON values, e.g. {"against": "omnidyne-ironclads"}
	Source    string         `json:"source"`           // "runner_up", "last_place", "settlement"
}

// SortGrants orders grants by team ID, then ability ID: the config's order.
func SortGrants(gs []Grant) {
	slices.SortStableFunc(gs, func(a, b Grant) int {
		return cmp.Or(cmp.Compare(a.TeamID, b.TeamID), cmp.Compare(a.AbilityID, b.AbilityID))
	})
}

// TeamHook is what a team ability implements: when it runs and what it
// does. The registry supplies the rest of hooks.Hook (its ID,
// team:<id>:<team>; its source, team:<id>; its version and priority).
// Add EventTypes() []string (hooks.EventFilter) to use PhaseOnEvent.
type TeamHook interface {
	Phases() []hooks.Phase
	Handle(hc *hooks.Context) error
}

// Factory builds one team's ability for one game. side is the team's side
// (0 away, 1 home); params are the grant's. Deterministic, with per-game
// state in the hook it returns and never in package variables.
type Factory func(team domain.TeamID, side int, params map[string]any) (TeamHook, error)

// Announce modes.
const (
	AnnouncePregame      = "pregame"       // before first pitch (the top of the 1st's InningStart)
	AnnounceFirstTrigger = "first_trigger" // the first time it applies in a game
)

// Meta describes a team ability.
type Meta struct {
	Name, Description string // public; Description may contain {opponent}, filled with the opponent's full name
	Family            string // the badge: "Grudge", "Underdog", "Injunction"
	Faction, Origin   string // internal only
	Version           string // bump on any change to what it does
	Announce          string // AnnouncePregame or AnnounceFirstTrigger
	NarrationKey      string // team_ability.<id>.active
	Importance        int    // its announcement's; 0 means 1
	Priority          int    // 0 means 90 (before player abilities at 100)
	// AppliesTo says whether a game against opponent gets the hook; nil
	// means every game.
	AppliesTo func(params map[string]any, opponent domain.TeamID) bool
}

type ability struct {
	id   string
	meta Meta
	new  Factory
}

var registry = struct {
	sync.RWMutex
	m map[string]ability
}{m: map[string]ability{}}

// FactoryName is a team ability's hooks factory: teamabilities.<id>.
func FactoryName(id string) string { return "teamabilities." + id }

// HookID is a team ability's hook ID in a game: team:<id>:<team>.
func HookID(id string, team domain.TeamID) string { return "team:" + id + ":" + string(team) }

// Source is a team ability's modifier and event source: team:<id>. The
// engine tags events its modifiers changed team_active:<id>.
func Source(id string) string { return "team:" + id }

// Register adds a team ability, from init. A duplicate ID or an invalid
// Meta panics: it's a programming error.
func Register(id string, f Factory, m Meta) {
	if err := m.normalize(id); err != nil || f == nil {
		panic(fmt.Sprintf("teamabilities: %s: %v (factory set: %v)", id, err, f != nil))
	}
	registry.Lock()
	if _, dup := registry.m[id]; dup {
		registry.Unlock()
		panic("teamabilities: " + id + " registered twice")
	}
	a := ability{id: id, meta: m, new: f}
	registry.m[id] = a
	registry.Unlock()
	hooks.Register(FactoryName(id), m.Version, a.build)
}

func (m *Meta) normalize(id string) error {
	var errs []error
	if id == "" || strings.ContainsAny(id, ": ") {
		errs = append(errs, fmt.Errorf("id %q", id))
	}
	if strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.Description) == "" || strings.TrimSpace(m.Family) == "" {
		errs = append(errs, errors.New("name, description and family are required"))
	}
	if strings.TrimSpace(m.Faction) == "" || strings.TrimSpace(m.Origin) == "" {
		errs = append(errs, errors.New("faction and origin are required (internal only)"))
	}
	if m.Version == "" {
		errs = append(errs, errors.New("version is required"))
	}
	if m.Announce != AnnouncePregame && m.Announce != AnnounceFirstTrigger {
		errs = append(errs, fmt.Errorf("announce %q: want pregame or first_trigger", m.Announce))
	}
	if m.NarrationKey == "" {
		m.NarrationKey = "team_ability." + id + ".active"
	}
	if m.Importance == 0 {
		m.Importance = 1
	}
	if m.Priority == 0 {
		m.Priority = 90
	}
	return errors.Join(errs...)
}

// Lookup returns a registered team ability's Meta.
func Lookup(id string) (Meta, bool) {
	registry.RLock()
	defer registry.RUnlock()
	a, ok := registry.m[id]
	return a.meta, ok
}

// IDs lists the registered team abilities, sorted.
func IDs() []string {
	registry.RLock()
	defer registry.RUnlock()
	ids := make([]string, 0, len(registry.m))
	for id := range registry.m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// build is a team ability's hooks factory: the team, side and params come
// from the spec.
func (a ability) build(s hooks.Spec, _ hooks.BuildEnv) (hooks.Hook, error) {
	team, _ := s.Params["team"].(string)
	side, ok := s.Params["side"].(float64)
	if team == "" || !ok || (side != 0 && side != 1) {
		return nil, fmt.Errorf("spec %s: team and side (0 or 1) are required", s.ID)
	}
	params, _ := s.Params["params"].(map[string]any)
	inner, err := a.new(domain.TeamID(team), int(side), params)
	if err != nil {
		return nil, err
	}
	h := &teamHook{inner: inner, id: HookID(a.id, domain.TeamID(team)), ability: a}
	if f, ok := inner.(hooks.EventFilter); ok {
		return &filteredTeamHook{teamHook: h, f: f}, nil
	}
	return h, nil
}

// teamHook gives a TeamHook its identity.
type teamHook struct {
	inner   TeamHook
	id      string
	ability ability
}

var _ hooks.SourceHook = (*teamHook)(nil)

func (h *teamHook) ID() string                     { return h.id }
func (h *teamHook) Phases() []hooks.Phase          { return h.inner.Phases() }
func (h *teamHook) Priority() int                  { return h.ability.meta.Priority }
func (h *teamHook) Version() string                { return h.ability.meta.Version }
func (h *teamHook) Source() string                 { return Source(h.ability.id) }
func (h *teamHook) Handle(hc *hooks.Context) error { return h.inner.Handle(hc) }

type filteredTeamHook struct {
	*teamHook
	f hooks.EventFilter
}

func (h *filteredTeamHook) EventTypes() []string { return h.f.EventTypes() }

// Spec is a grant's hook spec in a game where its team plays on side.
func Spec(g Grant, side int) (hooks.Spec, error) {
	m, ok := Lookup(g.AbilityID)
	if !ok {
		return hooks.Spec{}, fmt.Errorf("teamabilities: unknown team ability %q", g.AbilityID)
	}
	params := map[string]any{"team": string(g.TeamID), "side": side}
	if len(g.Params) > 0 {
		params["params"] = g.Params
	}
	return hooks.Spec{ID: HookID(g.AbilityID, g.TeamID), Kind: hooks.KindTeam, Factory: FactoryName(g.AbilityID),
		Version: m.Version, Priority: m.Priority, Params: params}, nil
}

// Plan is the specs of the grants that apply to a game between away and
// home: the grant's team plays in it and its AppliesTo passes for the
// opponent. In grant order (team, then ability).
func Plan(grants []Grant, away, home domain.TeamID) ([]hooks.Spec, error) {
	gs := slices.Clone(grants)
	SortGrants(gs)
	var specs []hooks.Spec
	var errs []error
	for _, g := range gs {
		side, opp := -1, domain.TeamID("")
		switch g.TeamID {
		case away:
			side, opp = 0, home
		case home:
			side, opp = 1, away
		}
		if side < 0 {
			continue
		}
		m, ok := Lookup(g.AbilityID)
		if !ok {
			errs = append(errs, fmt.Errorf("teamabilities: unknown team ability %q", g.AbilityID))
			continue
		}
		if m.AppliesTo != nil && !m.AppliesTo(g.Params, opp) {
			continue
		}
		s, err := Spec(g, side)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		specs = append(specs, s)
	}
	return specs, errors.Join(errs...)
}

// BuildHooks builds a game's team hooks through their specs, for tools
// that play without a store (simcli), like abilities.Registry.BuildRoster.
func BuildHooks(grants []Grant, away, home domain.TeamID) ([]hooks.Hook, error) {
	specs, err := Plan(grants, away, home)
	if err != nil {
		return nil, err
	}
	m, err := hooks.NewManifest(specs)
	if err != nil {
		return nil, err
	}
	return hooks.BuildAll(m, hooks.BuildEnv{})
}

// Validate checks grants: known abilities, no duplicate (ability, team),
// teams among known (when known isn't nil). Every problem is reported.
func Validate(grants []Grant, known []domain.TeamID) error {
	var errs []error
	seen := map[string]bool{}
	for i, g := range grants {
		if _, ok := Lookup(g.AbilityID); !ok {
			errs = append(errs, fmt.Errorf("teamAbilities[%d]: unknown team ability %q", i, g.AbilityID))
		}
		key := g.AbilityID + "/" + string(g.TeamID)
		if seen[key] {
			errs = append(errs, fmt.Errorf("teamAbilities[%d]: %s granted to %s twice", i, g.AbilityID, g.TeamID))
		}
		seen[key] = true
		if g.TeamID == "" || (known != nil && !slices.Contains(known, g.TeamID)) {
			errs = append(errs, fmt.Errorf("teamAbilities[%d]: team %q isn't in the league", i, g.TeamID))
		}
		if strings.TrimSpace(g.Source) == "" {
			errs = append(errs, fmt.Errorf("teamAbilities[%d]: source is required", i))
		}
	}
	return errors.Join(errs...)
}
