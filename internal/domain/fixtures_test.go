package domain

import (
	"fmt"
	"math/rand/v2"
)

// samplePlayer is a fixed, valid pitcher used by golden and validation tests.
func samplePlayer() Player {
	attrs := DefaultAttributes()
	attrs.Set(Velocity, 88)
	attrs.Set(Control, 72)
	attrs.Set(VsRHP, -4)
	return Player{
		ID: "p_2210", FirstName: "Ade", LastName: "Okafor", Nickname: "Oak",
		Bats: HandR, Throws: HandR,
		Positions: []PositionRating{{PosP, 90}},
		Attrs:     attrs,
		Pitches: []PitchType{
			{Kind: PitchFourSeam, Grade: 70, Usage: 0.55, VeloOff: 0},
			{Kind: PitchSlider, Grade: 64, Usage: 0.30, VeloOff: -9},
			{Kind: PitchChangeup, Grade: 51, Usage: 0.15, VeloOff: -8},
		},
		Abilities: []AbilityRef{{ID: "workhorse", Params: map[string]any{"factor": 0.8}}},
		Traits:    Traits{PullPct: 0.4, GroundBallPct: 0.45, Aggressiveness: 0.5},
	}
}

// sampleTeam is a fixed, valid team: p01 pitches, p01..p09 all bat.
func sampleTeam() Team {
	t := Team{
		ID: "BCN", City: "Barcelona", Name: "Gulls", Abbrev: "BCN",
		Colors: [2]string{"#004d98", "#a50044"}, LeagueID: "L1", DivisionID: "L1-East",
		Park: Park{
			Name: "Harbor Field", HRFactor: 1.02, HitFactor: 0.99,
			Dimensions: FenceProfile{Points: []FencePoint{{-45, 330, 10}, {0, 400, 8}, {45, 325, 12}}},
			Wind:       WindExposure{MeanMph: 7, SDMph: 4},
		},
	}
	for i := 1; i <= RosterSize; i++ {
		t.Roster = append(t.Roster, PlayerID(fmt.Sprintf("p%02d", i)))
	}
	for i, pos := range lineupPositions {
		t.Lineup[i] = LineupSlot{t.Roster[i], pos}
	}
	return t
}

// randomPlayer builds an arbitrary player for round-trip property tests.
// It does not need to pass Validate.
func randomPlayer(r *rand.Rand) Player {
	var attrs Attributes
	for _, d := range AllAttrs() {
		attrs[d.ID] = int16(d.Min + r.IntN(d.Max-d.Min+1))
	}
	p := Player{
		ID:        PlayerID(fmt.Sprintf("p_%d", r.IntN(10000))),
		FirstName: randString(r), LastName: randString(r),
		Bats: Hand(r.IntN(len(handNames))), Throws: Hand(r.IntN(len(handNames))),
		Attrs:  attrs,
		Traits: Traits{r.Float64(), r.Float64(), r.Float64()},
	}
	if r.IntN(2) == 0 {
		p.Nickname = randString(r)
	}
	// Leave slices nil sometimes and empty-but-non-nil other times:
	// both must survive the round trip.
	if n := r.IntN(4); n > 0 {
		p.Positions = make([]PositionRating, n-1)
		for i := range p.Positions {
			p.Positions[i] = PositionRating{Position(r.IntN(len(positionNames))), r.IntN(100) + 1}
		}
	}
	for range r.IntN(4) {
		p.Pitches = append(p.Pitches, PitchType{PitchKind(r.IntN(len(pitchKindNames))), r.IntN(100) + 1, r.Float64(), -r.Float64() * 12})
	}
	for range r.IntN(3) {
		a := AbilityRef{ID: randString(r)}
		if r.IntN(2) == 0 {
			a.Params = map[string]any{"amount": r.Float64() * 20, "label": randString(r), "on": r.IntN(2) == 0}
		}
		p.Abilities = append(p.Abilities, a)
	}
	return p
}

// randomTeam builds an arbitrary team for round-trip property tests.
func randomTeam(r *rand.Rand) Team {
	t := sampleTeam()
	t.Name = randString(r)
	t.Park.HRFactor = 0.8 + r.Float64()*0.4
	r.Shuffle(len(t.Roster), func(i, j int) { t.Roster[i], t.Roster[j] = t.Roster[j], t.Roster[i] })
	r.Shuffle(len(t.Lineup), func(i, j int) { t.Lineup[i], t.Lineup[j] = t.Lineup[j], t.Lineup[i] })
	if r.IntN(3) == 0 {
		t.Park.Dimensions.Points = nil
	}
	return t
}

func randString(r *rand.Rand) string {
	const letters = "abcdefghijklmnopqrstuvwxyzÁéñ "
	runes := []rune(letters)
	b := make([]rune, 1+r.IntN(10))
	for i := range b {
		b[i] = runes[r.IntN(len(runes))]
	}
	return string(b)
}
