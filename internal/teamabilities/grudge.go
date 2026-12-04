package teamabilities

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// The Grudge (E21.4): last season's runner-up, in its games against last
// season's champion, gets Contact and Clutch +6 for every batter and
// Composure +6 for the pitcher, for the whole game, announced before
// first pitch. A fixed boost, whatever the champion's crowns; it follows
// the team ID, so a Hoppered champion still counts ("it's about the
// jersey").
const GrudgeID = "grudge"

// Grudge amounts (tuned with simcli team-abilities, E21.4).
const (
	GrudgeContact   = 6
	GrudgeClutch    = 6
	GrudgeComposure = 6
)

var grudgeMeta = Meta{
	Name:        "The Grudge",
	Family:      "Grudge",
	Description: "Contact and Clutch +6 for every batter and Composure +6 for the pitcher in games against the {opponent}.",
	Faction:     "Accord League",
	Origin:      "Second place gets a banner nobody hangs. The runner-up keeps the receipt instead.",
	Version:     "1",
	Announce:    AnnouncePregame,
	Importance:  2, // reaches the Live Board ticker
	AppliesTo:   againstParam,
}

func init() {
	Register(GrudgeID, newGrudge, grudgeMeta)
	RegisterAwarder(GrudgeID, awardGrudge)
}

// againstParam: the game's opponent is params.against.
func againstParam(params map[string]any, opponent domain.TeamID) bool {
	against, _ := params["against"].(string)
	return against != "" && domain.TeamID(against) == opponent
}

type grudge struct{ Base }

func newGrudge(team domain.TeamID, side int, _ map[string]any) (TeamHook, error) {
	src := Source(GrudgeID)
	return &grudge{Base: Base{ID: GrudgeID, Meta: grudgeMeta, Team: team, Side: side, Modifiers: []mods.Modifier{
		TeamModifier(GrudgeID+".contact", src, side, "Contact", GrudgeContact, "actor.IsBatter"),
		TeamModifier(GrudgeID+".clutch", src, side, "Clutch", GrudgeClutch, "actor.IsBatter"),
		TeamModifier(GrudgeID+".composure", src, side, "Composure", GrudgeComposure, "actor.IsPitcher"),
	}}}, nil
}

func (*grudge) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseInningStart} }

func (g *grudge) Handle(hc *hooks.Context) error {
	g.Start(hc)
	return nil
}

// awardGrudge grants the Grudge to the runner-up against the champion,
// when both are known and differ. It draws nothing.
func awardGrudge(in AwardInput) []Grant {
	if in.RunnerUp == "" || in.Champion == "" || in.RunnerUp == in.Champion {
		return nil
	}
	return []Grant{{AbilityID: GrudgeID, TeamID: in.RunnerUp, Source: "runner_up",
		Params: map[string]any{"against": string(in.Champion)}}}
}
