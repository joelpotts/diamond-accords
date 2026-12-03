package items

import (
	"errors"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/offseason"
)

// New Pitch Patent (M5 plan §8.3, E19.4): the pitcher learns a secondary
// pitch they don't throw, grade 45-60. Never a second fastball.
func init() {
	offseason.Register(newPitchPatent{offseason.Base{M: offseason.Meta{
		ID: "new_pitch_patent", Name: "New Pitch Patent",
		Description: "The pitcher learns a new pitch.",
		Kind:        offseason.KindRole, Tags: []string{"pitching"},
		Faction: "Litigrate", Origin: "Litigrate files the patent first and lets the pitcher figure out the grip.",
		Version: 1,
	}}})
}

type newPitchPatent struct{ offseason.Base }

// missingKinds are the secondary kinds the pitcher doesn't throw, in
// gen.SecondaryKinds order; none at the cap.
func missingKinds(c *offseason.Context, team domain.TeamID) (domain.PlayerID, []domain.PitchKind) {
	p := pitcherOf(c, team)
	if p == "" {
		return "", nil
	}
	pl := c.League.Player(p)
	if len(pl.Pitches) >= c.Caps.Pitches {
		return p, nil
	}
	var out []domain.PitchKind
	for _, k := range gen.SecondaryKinds() {
		if !slices.ContainsFunc(pl.Pitches, func(x domain.PitchType) bool { return x.Kind == k }) {
			out = append(out, k)
		}
	}
	return p, out
}

func (newPitchPatent) Eligible(c *offseason.Context, team domain.TeamID) bool {
	_, kinds := missingKinds(c, team)
	return len(kinds) > 0
}

// ChooseTargets draws, in this order: the kind, the grade (45..60), the
// speed off the fastball.
func (newPitchPatent) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	p, kinds := missingKinds(c, team)
	if len(kinds) == 0 {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	k := kinds[r.IntN(len(kinds))]
	grade := 45 + r.IntN(16)
	velo := gen.VeloOff(r, k)
	return offseason.Targets{Players: []domain.PlayerID{p}, Pitch: k.String(),
		Params: map[string]any{"grade": grade, "veloOff": velo}}, nil
}

func (newPitchPatent) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	var kind domain.PitchKind
	grade, okGrade := number(t.Params["grade"])
	velo, okVelo := t.Params["veloOff"].(float64)
	if len(t.Players) != 1 || t.Players[0] != pitcherOf(c, team) || kind.UnmarshalText([]byte(t.Pitch)) != nil || !okGrade || !okVelo ||
		gen.IsFastball(kind) {
		return nil, offseason.ErrNoTarget
	}
	ch, err := c.AddPitch(t.Players[0], domain.PitchType{Kind: kind, Grade: grade, VeloOff: velo})
	if errors.Is(err, offseason.ErrPitchCap) {
		return nil, offseason.ErrNoTarget
	}
	if err != nil {
		return nil, err
	}
	return []offseason.Change{ch}, nil
}
