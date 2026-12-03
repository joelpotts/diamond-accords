package offseason

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
)

// Kind is what an item does (M5 plan §8.1-§8.7). Public, used for grouping.
type Kind string

// Kinds.
const (
	KindUpgrade    Kind = "upgrade"    // §8.1 player upgrades
	KindAbility    Kind = "ability"    // §8.2
	KindRole       Kind = "role"       // §8.3 roles, lineup, pitches
	KindTeam       Kind = "team"       // §8.4 team-wide
	KindCrossTeam  Kind = "cross_team" // §8.5 ⚖
	KindSettlement Kind = "settlement" // §8.6 (E21.2)
	KindGear       Kind = "gear"       // §8.7 (E20.2)
)

// Kinds lists the item kinds.
var Kinds = []Kind{KindUpgrade, KindAbility, KindRole, KindTeam, KindCrossTeam, KindSettlement, KindGear}

// Pools: which draw may offer an item.
const (
	PoolCandidate  = "candidate"  // Saturday's candidates (E18.4); the default
	PoolSettlement = "settlement" // Grievance Settlements (E21.2)
)

// ItemFactions are the factions an item may come from: the abilities'
// (lore.md) plus the ten minor signatories (M5 plan §4), since several item
// presenters are minor sponsors. Internal design data: never stored or
// served.
var ItemFactions = append(slices.Clone(abilities.Factions),
	"Glamwave", "PingPoint", "Safe-T Mutual", "Arcadia", "Dreamdeck", "Litigrate", "Maglev Transit",
	"Deepcore", "Sanitron", "Petronix")

// Meta describes an item, data or code.
type Meta struct {
	ID          string   // ^[a-z][a-z0-9_]*$; stored, stable forever
	Name        string   // public
	Description string   // public: one sentence, the effect
	Kind        Kind     // public, for grouping
	Pool        string   // PoolCandidate (the default; PoolSettlement for kind settlement)
	Tags        []string // 1-3 of Tags
	Faction     string   // internal only: one of ItemFactions
	Origin      string   // internal only: one in-world sentence
	Version     int      // bump on any change to what it does
}

// normalize fills the defaults: the pool from the kind.
func (m *Meta) normalize() {
	if m.Pool == "" {
		m.Pool = PoolCandidate
		if m.Kind == KindSettlement {
			m.Pool = PoolSettlement
		}
	}
}

// validate reports every problem with a normalized Meta.
func (m Meta) validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if !idPattern.MatchString(m.ID) {
		add("id %q: want ^[a-z][a-z0-9_]*$", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.Description) == "" {
		add("name and description are required")
	}
	if !slices.Contains(Kinds, m.Kind) {
		add("kind %q: unknown", m.Kind)
	}
	switch {
	case m.Pool != PoolCandidate && m.Pool != PoolSettlement:
		add("pool %q: want candidate or settlement", m.Pool)
	case m.Kind == KindSettlement && m.Pool != PoolSettlement:
		add("kind settlement: pool must be settlement (never a candidate)")
	}
	if n := len(m.Tags); n < 1 || n > 3 {
		add("tags: %d, want 1 to 3", n)
	}
	for i, t := range m.Tags {
		if !IsTag(t) {
			add("tag %q: unknown", t)
		}
		if slices.Contains(m.Tags[:i], t) {
			add("tag %q: repeated", t)
		}
	}
	if !slices.Contains(ItemFactions, m.Faction) {
		add("faction %q isn't one of the lore's", m.Faction)
	}
	if strings.TrimSpace(m.Origin) == "" {
		add("origin is required (one in-world sentence; internal only)")
	}
	if m.Version < 1 {
		add("version %d: want 1 or more", m.Version)
	}
	return errors.Join(errs...)
}

// Item is one offseason item. Implementations must be deterministic and
// keep no state between calls: the Reveal and the Audit's preview call
// them with fresh streams.
type Item interface {
	Meta() Meta
	// Eligible reports whether the item can be offered to team now: it has
	// at least one possible target. No randomness, no changes.
	Eligible(c *Context, team domain.TeamID) bool
	// ChooseTargets picks what the item will change, drawing only from r.
	// It never changes c.League. ErrNoTarget when nothing can be changed.
	ChooseTargets(c *Context, team domain.TeamID, r *rand.Rand) (Targets, error)
	// Apply makes the change through the Context helpers (which enforce the
	// caps and record each change) and returns the changes in order.
	// ErrNoTarget when the targets no longer work (the Reveal falls back).
	Apply(c *Context, team domain.TeamID, t Targets) ([]Change, error)
}

// Targets is what an item chose. Stored as JSON in offseason_candidates
// (E18.4) and offseason_changes.targets.
type Targets struct {
	Players []domain.PlayerID `json:"players,omitempty"` // on the receiving team
	Team    domain.TeamID     `json:"team,omitempty"`    // another team (⚖, copies, the defendant)
	Others  []domain.PlayerID `json:"others,omitempty"`  // players on Team
	Attrs   []string          `json:"attrs,omitempty"`   // attribute keys the item picked
	Group   string            `json:"group,omitempty"`   // an attribute group the item picked
	Ability string            `json:"ability,omitempty"` // an ability ID the item picked
	Pitch   string            `json:"pitch,omitempty"`   // a PitchKind the item picked
	Gear    []string          `json:"gear,omitempty"`    // gear serials (E20.2)
	Params  map[string]any    `json:"params,omitempty"`  // anything else: JSON scalars only
	// Changes are a multi-change data item's targets, one list per change
	// in order (E19.2); Players lists every one of them once.
	Changes [][]domain.PlayerID `json:"changes,omitempty"`
}

// Errors items and helpers return.
var (
	ErrNoTarget    = errors.New("offseason: no target")
	ErrAbilityHeld = errors.New("offseason: the player already has that ability")
	ErrPitchCap    = errors.New("offseason: the repertoire is full")
	ErrNotABoon    = errors.New("offseason: that would lower the receiving team")
)

// Base gives a code item its Meta: embed it.
type Base struct{ M Meta }

// Meta returns the item's metadata.
func (b Base) Meta() Meta { return b.M }
