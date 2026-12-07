package teamabilities

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// The Injunction (E21.2): a Settlement for an upheld Grievance. For the
// next season, in the plaintiff's games against the defendant
// (params.against), its pitcher gets Composure +6, announced before first
// pitch. Granted by the Reveal (source "settlement"), never awarded, so it
// has no awarder.
const InjunctionID = "injunction"

// InjunctionComposure is the Injunction's Composure bonus.
const InjunctionComposure = 6

var injunctionMeta = Meta{
	Name:        "Injunction",
	Family:      "Injunction",
	Description: "Composure +6 for the pitcher in games against the {opponent}.",
	Faction:     "Litigrate",
	Origin:      "A court order, laminated, tucked into the pitcher's cap. The other dugout has been served.",
	Version:     "1",
	Announce:    AnnouncePregame,
	Importance:  1,
	AppliesTo:   againstParam,
}

func init() {
	Register(InjunctionID, newInjunction, injunctionMeta)
}

type injunction struct{ Base }

func newInjunction(team domain.TeamID, side int, _ map[string]any) (TeamHook, error) {
	return &injunction{Base: Base{ID: InjunctionID, Meta: injunctionMeta, Team: team, Side: side, Modifiers: []mods.Modifier{
		TeamModifier(InjunctionID+".composure", Source(InjunctionID), side, "Composure", InjunctionComposure, "actor.IsPitcher"),
	}}}, nil
}

func (*injunction) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseInningStart} }

// Handle starts it at the top of the 1st; the announcement is about the
// team's own pitcher (fielding or not).
func (i *injunction) Handle(hc *hooks.Context) error {
	i.Player = hc.State.Pitcher[i.Side].ID
	i.Start(hc)
	return nil
}
