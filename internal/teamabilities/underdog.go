package teamabilities

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
)

// The Underdog (E21.5): last season's last-place team draws one of four
// abilities for the next season. Each applies only while the team trails
// (its modifiers are conditional, so a game the team never trails plays
// exactly as without it) and announces the first time it applies in a
// game.
const (
	NothingToLoseID     = "nothing_to_lose"
	RallyCapsID         = "rally_caps"
	ScrappyID           = "scrappy"
	ChipOnTheShoulderID = "chip_on_the_shoulder"
)

const (
	underdogAwarder = "underdog"
	underdogFamily  = "Underdog"
	underdogFaction = "Accord League"
	underdogOrigin  = "Last place in the Accord League gets no trophy, no parade and no sympathy. It gets angry."
)

// UnderdogIDs are the pool, sorted: the awarder draws from it by index.
var UnderdogIDs = []string{ChipOnTheShoulderID, NothingToLoseID, RallyCapsID, ScrappyID}

// underdogEffect is one modifier of an Underdog ability.
type underdogEffect struct {
	attr   string
	amount float64
}

// underdog is one Underdog ability: its effects (tuned with simcli
// team-abilities to a +1 to +6 point win% edge, E21.5), the condition they apply under (from the
// actor's point of view), and when the hook announces (from the team's).
type underdog struct {
	id, name, description string
	effects               []underdogEffect
	condition             string
	holds                 func(s *state.GameState, side int) bool
	pitcher               bool // the announcement is about the team's pitcher
}

// diff is the team's score minus the other's (negative when behind).
func diff(s *state.GameState, side int) int { return s.Score[side] - s.Score[1-side] }

// batting reports whether the team is at bat.
func batting(s *state.GameState, side int) bool { return s.Batting() == side }

var underdogs = []underdog{
	{
		id: NothingToLoseID, name: "Nothing to Lose",
		description: "When the team trails by 3 or more, its batters get Eye +12 and Contact +8.",
		effects:     []underdogEffect{{"Eye", 12}, {"Contact", 8}},
		condition:   "actor.IsBatter && state.ScoreDiff <= -3",
		holds:       func(s *state.GameState, side int) bool { return batting(s, side) && diff(s, side) <= -3 },
	},
	{
		id: RallyCapsID, name: "Rally Caps",
		description: "From the 7th inning on, while trailing, its batters get Contact +6 and Clutch +10.",
		effects:     []underdogEffect{{"Contact", 6}, {"Clutch", 10}},
		condition:   "actor.IsBatter && state.Inning >= 7 && state.ScoreDiff < 0",
		holds: func(s *state.GameState, side int) bool {
			return batting(s, side) && s.Inning >= 7 && diff(s, side) < 0
		},
	},
	{
		id: ScrappyID, name: "Scrappy",
		description: "While trailing, the whole team gets Speed +12 and Stealing +12.",
		effects:     []underdogEffect{{"Speed", 12}, {"Stealing", 12}},
		condition:   "state.ScoreDiff < 0",
		holds: func(s *state.GameState, side int) bool {
			on := !s.Bases[0].Empty() || !s.Bases[1].Empty() || !s.Bases[2].Empty()
			return batting(s, side) && diff(s, side) < 0 && on
		},
	},
	{
		id: ChipOnTheShoulderID, name: "Chip on the Shoulder",
		description: "While trailing, its pitcher gets Control +10 and Movement +10.",
		effects:     []underdogEffect{{"Control", 10}, {"Movement", 10}},
		condition:   "actor.IsPitcher && state.ScoreDiff < 0",
		holds:       func(s *state.GameState, side int) bool { return !batting(s, side) && diff(s, side) < 0 },
		pitcher:     true,
	},
}

func init() {
	for _, u := range underdogs {
		Register(u.id, u.factory, Meta{
			Name: u.name, Description: u.description, Family: underdogFamily,
			Faction: underdogFaction, Origin: underdogOrigin, Version: "1",
			Announce: AnnounceFirstTrigger, Importance: 1,
		})
	}
	RegisterAwarder(underdogAwarder, awardUnderdog)
}

func (u underdog) factory(team domain.TeamID, side int, _ map[string]any) (TeamHook, error) {
	src := Source(u.id)
	ms := make([]mods.Modifier, 0, len(u.effects))
	for _, e := range u.effects {
		ms = append(ms, TeamModifier(u.id+"."+e.attr, src, side, e.attr, e.amount, u.condition))
	}
	return &underdogHook{Base: Base{ID: u.id, Team: team, Side: side, Modifiers: ms}, u: u}, nil
}

// underdogHook adds the modifiers at the top of the 1st and announces at
// the first BeforePitch where its ability holds.
type underdogHook struct {
	Base
	u underdog
}

func (*underdogHook) Phases() []hooks.Phase {
	return []hooks.Phase{hooks.PhaseInningStart, hooks.PhaseBeforePitch}
}

func (h *underdogHook) Handle(hc *hooks.Context) error {
	if h.Start(hc) || hc.Phase != hooks.PhaseBeforePitch {
		return nil
	}
	holds := h.u.holds(&hc.State, h.Side)
	if holds && h.u.pitcher {
		h.Player = hc.State.PitcherID() // the team is fielding: its pitcher
	}
	h.FirstTrigger(hc, holds)
	return nil
}

// awardUnderdog grants last place one Underdog ability, drawn uniformly
// from its own stream (independent of earlier seasons' draws).
func awardUnderdog(in AwardInput) []Grant {
	if in.Last == "" {
		return nil
	}
	return []Grant{{AbilityID: UnderdogIDs[in.RNG.IntN(len(UnderdogIDs))], TeamID: in.Last, Source: "last_place"}}
}
