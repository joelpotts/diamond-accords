package offseason

import (
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
)

// ChangeKind is what one ledger row changed.
type ChangeKind string

// Change kinds. Later stories add kinds in Go (no DB constraint to
// migrate): gear moves (E20.2), team_ability (E21.3), hopper_out and
// hopper_in (E22.1).
const (
	ChangeAttributes  ChangeKind = "attributes" // one player's attributes (one or more)
	ChangeAbility     ChangeKind = "ability"    // gained one (and maybe forgot one)
	ChangePitch       ChangeKind = "pitch"      // learned or regraded a pitch
	ChangeBats        ChangeKind = "bats"
	ChangePositions   ChangeKind = "positions"
	ChangeLineup      ChangeKind = "lineup"       // a team's batting order
	ChangeNone        ChangeKind = "none"         // the drawn item couldn't change anything (E19.6)
	ChangeGear        ChangeKind = "gear"         // one gear event: made, moved, upgraded, crafted, melted, lost (E20.2)
	ChangeHopperReset ChangeKind = "hopper_reset" // a team went into the Hopper (E22.1)
	ChangeHopperOut   ChangeKind = "hopper_out"   // one of its players entered the pool
	ChangeHopperIn    ChangeKind = "hopper_in"    // one arrival in its lineup
	// ChangeTeamAbility grants a team ability for next season (E21.2's
	// Injunction): Targets.Ability is its ID, Targets.Params its grant
	// params; the Revealer writes the grant.
	ChangeTeamAbility ChangeKind = "team_ability"
	// ChangeSettlementSkipped: an upheld plaintiff about to be Hoppered
	// gets no Settlement (E21.2); Targets.Params["reason"] is "hopper".
	ChangeSettlementSkipped ChangeKind = "settlement_skipped"
)

// ChangeKinds are the known kinds; later stories append.
var ChangeKinds = []ChangeKind{ChangeAttributes, ChangeAbility, ChangePitch, ChangeBats, ChangePositions, ChangeLineup, ChangeNone, ChangeGear,
	ChangeHopperReset, ChangeHopperOut, ChangeHopperIn, ChangeTeamAbility, ChangeSettlementSkipped}

// Valid reports whether k is a known kind.
func (k ChangeKind) Valid() bool { return slices.Contains(ChangeKinds, k) }

// Source is what made a change.
type Source string

// Sources.
const (
	SourceItem        Source = "item"
	SourceSettlement  Source = "settlement"   // E21.2
	SourceTeamAbility Source = "team_ability" // E21.3
	SourceHopper      Source = "hopper"       // E22.1
)

// Sources are the known sources; later stories append.
var Sources = []Source{SourceItem, SourceSettlement, SourceTeamAbility, SourceHopper}

// Valid reports whether s is a known source.
func (s Source) Valid() bool { return slices.Contains(Sources, s) }

// Change is one applied change: one ledger row (offseason_changes).
type Change struct {
	Seq         int           // set by the Reveal: 1.. over the whole Reveal
	RevealOrder int           // set by the Reveal: the team's block
	Source      Source        // set by the Reveal
	ItemID      string        // set by the Reveal
	TeamID      domain.TeamID // the receiving team (set by the Reveal)
	Kind        ChangeKind
	PlayerID    domain.PlayerID // "" for team-level changes
	OtherTeamID domain.TeamID   // the team taken or copied from
	Targets     Targets
	Before      Snapshot
	After       Snapshot
}

// Snapshot is the part of a player or team a change touched. Hidden values:
// stored in offseason_changes only, never served as they are (public
// views show deltas and visible ratings). encoding/json sorts map keys, so
// a snapshot always encodes the same bytes.
type Snapshot struct {
	Attrs     map[string]int          `json:"attrs,omitempty"` // attribute key -> value
	Visible   *ratings.Visible        `json:"visible,omitempty"`
	Abilities []string                `json:"abilities,omitempty"`
	Pitches   []domain.PitchType      `json:"pitches,omitempty"`
	Bats      string                  `json:"bats,omitempty"`
	Positions []domain.PositionRating `json:"positions,omitempty"`
	Lineup    []domain.LineupSlot     `json:"lineup,omitempty"`
	Extra     map[string]any          `json:"extra,omitempty"` // later kinds (gear serials, team ability IDs)
}
