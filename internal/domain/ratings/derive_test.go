package ratings

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
)

// makePlayer returns a player with default (50) attributes, the given
// overrides, and the given positions (the first is primary).
func makePlayer(attrs map[domain.AttrID]int, positions ...domain.PositionRating) domain.Player {
	a := domain.DefaultAttributes()
	for id, v := range attrs {
		a.Set(id, v)
	}
	return domain.Player{ID: "p_test", Attrs: a, Positions: positions}
}

func pos(p domain.Position, proficiency int) domain.PositionRating {
	return domain.PositionRating{Position: p, Proficiency: proficiency}
}

func TestDeriveHandComputed(t *testing.T) {
	w := loadConfig(t)

	hitter := makePlayer(map[domain.AttrID]int{
		domain.Contact: 80, domain.Power: 60, domain.Eye: 70, domain.Gap: 50, domain.AvoidK: 40,
		domain.Speed: 90, domain.BaseRunning: 70, domain.Stealing: 40,
	}, pos(domain.PosSS, 100))

	catcher := makePlayer(map[domain.AttrID]int{
		domain.Framing: 80, domain.Blocking: 60, domain.ArmStrength: 70, domain.ArmAccuracy: 40,
	}, pos(domain.PosC, 100))

	pitcher := makePlayer(map[domain.AttrID]int{
		domain.Velocity: 90, domain.Movement: 70, domain.Control: 62, domain.Stamina: 35,
	}, pos(domain.PosP, 100))
	pitcher.Pitches = []domain.PitchType{
		{Kind: domain.PitchFourSeam, Grade: 55, Usage: 0.6},
		{Kind: domain.PitchSlider, Grade: 80, Usage: 0.4},
	}

	tests := []struct {
		name   string
		player domain.Player
		get    func(Visible) int
		want   int
	}{
		// .30·80 + .25·60 + .20·70 + .15·50 + .10·40 = 64.5 → rounds half away from zero
		{"batting", hitter, func(v Visible) int { return v.Batting }, 65},
		// .80·60 + .20·50 = 58
		{"power", hitter, func(v Visible) int { return v.Power }, 58},
		// .50·90 + .30·70 + .20·40 = 74
		{"running", hitter, func(v Visible) int { return v.Running }, 74},
		// SS: .40·50 + .20·50 + .25·50 + .10·50 + .05·50 = 50, × (0.5 + 0.5·1.00)
		{"fielding", hitter, func(v Visible) int { return v.Fielding }, 50},
		// SS blend: .45·65 + .10·58 + .35·50 + .10·74 = 59.7
		{"overall SS", hitter, func(v Visible) int { return v.Overall }, 60},
		// .35·80 + .30·60 + .20·70 + .15·40 = 66
		{"catching", catcher, func(v Visible) int { return v.Catching }, 66},
		// .25·90 + .30·70 + .30·62 + .15·80 (best pitch) = 74.1
		{"pitching", pitcher, func(v Visible) int { return v.Pitching }, 74},
		{"stamina", pitcher, func(v Visible) int { return v.Stamina }, 35},
		// P blend: .70·74 + .30·50 (batting: all-default hitting attributes) = 66.8
		{"overall P", pitcher, func(v Visible) int { return v.Overall }, 67},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.get(Derive(w, tt.player)); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFieldingIsPositionWeighted(t *testing.T) {
	w := loadConfig(t)
	rangy := map[domain.AttrID]int{domain.Range: 90, domain.Hands: 30}

	v := Derive(w, makePlayer(rangy, pos(domain.PosSS, 100), pos(domain.Pos1B, 100)))
	// SS: 36 + 10 + 7.5 + 5 + 2.5 = 61;  1B: 13.5 + 10 + 15 + 2.5 + 5 = 46
	if v.FieldingByPos[domain.PosSS] != 61 || v.FieldingByPos[domain.Pos1B] != 46 {
		t.Fatalf("FieldingByPos = %v, want SS:61 1B:46", v.FieldingByPos)
	}

	lowProf := Derive(w, makePlayer(rangy, pos(domain.PosSS, 60)))
	// 61 × (0.5 + 0.5·0.60) = 48.8
	if got := lowProf.FieldingByPos[domain.PosSS]; got != 49 {
		t.Errorf("SS fielding at proficiency 60 = %d, want 49", got)
	}
}

func TestDeriveExtremes(t *testing.T) {
	w := loadConfig(t)
	for _, level := range []int{1, 50, 100} {
		attrs := map[domain.AttrID]int{}
		for _, d := range domain.AllAttrs() {
			attrs[d.ID] = level
		}
		// A catcher who can also pitch, so every rating applies.
		p := makePlayer(attrs, pos(domain.PosC, 100), pos(domain.PosP, 100))
		p.Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: level, Usage: 1}}

		v := Derive(w, p)
		got := map[string]int{
			"batting": v.Batting, "power": v.Power, "running": v.Running, "fielding": v.Fielding,
			"catching": v.Catching, "pitching": v.Pitching, "stamina": v.Stamina, "overall": v.Overall,
			"fielding P": v.FieldingByPos[domain.PosP],
		}
		for name, r := range got {
			if r < level-1 || r > level+1 {
				t.Errorf("all attributes %d: %s = %d, want %d±1", level, name, r, level)
			}
		}
	}
}

func TestApplicability(t *testing.T) {
	w := loadConfig(t)
	ss := makePlayer(nil, pos(domain.PosSS, 100))
	v := Derive(w, ss)
	if v.Catching != 0 || v.Pitching != 0 || v.Fielding == 0 {
		t.Fatalf("shortstop got catching=%d pitching=%d fielding=%d, want only fielding",
			v.Catching, v.Pitching, v.Fielding)
	}

	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"catching"`, `"pitching"`} {
		if strings.Contains(string(b), key) {
			t.Errorf("JSON %s should omit %s", b, key)
		}
	}
}

func TestVisibleJSONUsesPositionNames(t *testing.T) {
	w := loadConfig(t)
	p := makePlayer(map[domain.AttrID]int{domain.Range: 90, domain.Hands: 30}, pos(domain.PosSS, 100), pos(domain.Pos1B, 100))
	b, err := json.Marshal(Derive(w, p))
	if err != nil {
		t.Fatal(err)
	}
	if want := `"fieldingByPos":{"1B":46,"SS":61}`; !strings.Contains(string(b), want) {
		t.Errorf("JSON %s does not contain %s", b, want)
	}
}

func TestDeriveAlwaysInRange(t *testing.T) {
	w := loadConfig(t)
	r := rand.New(rand.NewPCG(7, 8))
	allPositions := []domain.Position{
		domain.PosP, domain.PosC, domain.Pos1B, domain.Pos2B, domain.Pos3B,
		domain.PosSS, domain.PosLF, domain.PosCF, domain.PosRF,
	}

	for i := range 2000 {
		attrs := map[domain.AttrID]int{}
		for _, d := range domain.AllAttrs() {
			attrs[d.ID] = d.Min + r.IntN(d.Max-d.Min+1)
		}
		var positions []domain.PositionRating
		for range 1 + r.IntN(3) {
			positions = append(positions, pos(allPositions[r.IntN(len(allPositions))], 1+r.IntN(100)))
		}
		p := makePlayer(attrs, positions...)
		for range r.IntN(4) {
			p.Pitches = append(p.Pitches, domain.PitchType{Kind: domain.PitchCurve, Grade: 1 + r.IntN(100), Usage: 1})
		}

		v := Derive(w, p)
		always := []int{v.Batting, v.Power, v.Running, v.Stamina, v.Overall}
		for _, x := range v.FieldingByPos {
			always = append(always, x)
		}
		if hasPosition(p, domain.PosC) {
			always = append(always, v.Catching)
		} else if v.Catching != 0 {
			t.Fatalf("case %d: non-catcher has catching %d", i, v.Catching)
		}
		if len(p.Pitches) > 0 {
			always = append(always, v.Pitching)
		} else if v.Pitching != 0 {
			t.Fatalf("case %d: non-pitcher has pitching %d", i, v.Pitching)
		}
		for _, x := range always {
			if x < 1 || x > 100 {
				t.Fatalf("case %d: rating %d out of 1..100 in %+v", i, x, v)
			}
		}
	}
}

func TestDerivePanicsOnUnvalidatedWeights(t *testing.T) {
	w := loadConfig(t)
	w.Ratings[Power] = Formula{{"Pwoer", 1}} // skipped Validate on purpose

	defer func() {
		if recover() == nil {
			t.Fatal("want panic for unknown input")
		}
	}()
	Derive(w, makePlayer(nil, pos(domain.Pos1B, 100)))
}
