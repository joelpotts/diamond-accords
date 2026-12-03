package items

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Pitch Polish (M5 plan §8.3, E19.4): the pitcher's best pitch with room
// gets +6 grade (or what room is left). A pitch can be polished by +15 in
// total over every offseason, never above 100.
func init() {
	offseason.Register(pitchPolish{offseason.Base{M: offseason.Meta{
		ID: "pitch_polish", Name: "Pitch Polish",
		Description: "The pitcher's best pitch: grade +6.",
		Kind:        offseason.KindRole, Tags: []string{"pitching", "control"},
		Faction: "OmniDyne", Origin: "OmniDyne buffs the pitch to factory spec. It comes back very shiny.",
		Version: 1,
	}}})
}

// Pitch Polish's sizes.
const (
	PitchPolishAmount = 6
	PitchPolishCap    = 15 // total, per pitcher and pitch kind, over every offseason
)

type pitchPolish struct{ offseason.Base }

// polishPick is the pitch to polish and by how much: by grade, highest
// first (then usage, then slot), the first with room for the full +6,
// else the first with any room.
func polishPick(c *offseason.Context, team domain.TeamID) (domain.PlayerID, domain.PitchKind, int, bool) {
	p := pitcherOf(c, team)
	if p == "" {
		return "", 0, 0, false
	}
	pitches := slices.Clone(c.League.Player(p).Pitches)
	type cand struct {
		pt         domain.PitchType
		room, slot int
	}
	var cands []cand
	for i, pt := range pitches {
		done := c.Polished[p][pt.Kind]
		cands = append(cands, cand{pt, min(100-pt.Grade, PitchPolishCap-done), i})
	}
	slices.SortFunc(cands, func(a, b cand) int {
		return cmp.Or(-cmp.Compare(a.pt.Grade, b.pt.Grade), -cmp.Compare(a.pt.Usage, b.pt.Usage), cmp.Compare(a.slot, b.slot))
	})
	for _, x := range cands {
		if x.room >= PitchPolishAmount {
			return p, x.pt.Kind, PitchPolishAmount, true
		}
	}
	for _, x := range cands {
		if x.room >= 1 {
			return p, x.pt.Kind, x.room, true
		}
	}
	return p, 0, 0, false
}

func (pitchPolish) Eligible(c *offseason.Context, team domain.TeamID) bool {
	_, _, _, ok := polishPick(c, team)
	return ok
}

func (pitchPolish) ChooseTargets(c *offseason.Context, team domain.TeamID, _ *rand.Rand) (offseason.Targets, error) {
	p, kind, add, ok := polishPick(c, team)
	if !ok {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Players: []domain.PlayerID{p}, Pitch: kind.String(), Params: map[string]any{"add": add}}, nil
}

func (pitchPolish) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	p, kind, add, ok := polishPick(c, team)
	if !ok || len(t.Players) != 1 || t.Players[0] != p || t.Pitch != kind.String() {
		return nil, offseason.ErrNoTarget
	}
	grade := 0
	for _, pt := range c.League.Player(p).Pitches {
		if pt.Kind == kind {
			grade = pt.Grade
		}
	}
	ch, err := c.SetPitchGrade(p, kind, grade+add)
	if err != nil {
		return nil, err
	}
	return []offseason.Change{ch}, nil
}
