package chaos

import (
	"math/rand/v2"
	"os"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

var constants = sync.OnceValue(func() engine.Constants {
	data, err := os.ReadFile("../../../config/sim.yaml")
	if err != nil {
		panic(err)
	}
	var c engine.Constants
	if err := yaml.Unmarshal(data, &c); err != nil {
		panic(err)
	}
	if err := c.Validate(); err != nil {
		panic(err)
	}
	return c
})

// players is average players with some attributes set.
type players map[domain.PlayerID]map[domain.AttrID]float64

func (p players) Player(id domain.PlayerID) domain.Player { return domain.Player{ID: id} }
func (p players) Eff(id domain.PlayerID, a domain.AttrID) float64 {
	if v, ok := p[id][a]; ok {
		return v
	}
	return 50
}
func (players) Param(string) float64 { return 0 }

// fixed is a source whose Float64 is always x.
type fixed float64

func (f fixed) Uint64() uint64 { return uint64(float64(f) * (1 << 53)) } // Float64 reads the low 53 bits

// fixedStreams hands out streams that always draw x.
type fixedStreams float64

func (f fixedStreams) Stream(string) *rand.Rand { return rand.New(fixed(f)) }

func view(ps players, bases [3]domain.PlayerID) engine.PitchView {
	v := engine.PitchView{BatterID: "b", PitcherID: "p", CatcherID: "c", Bases: bases, Players: ps}
	v.Defense[domain.PosSS], v.Defense[domain.Pos2B], v.Defense[domain.Pos3B], v.Defense[domain.Pos1B] = "ss", "2b", "3b", "1b"
	return v
}

// Attempts read only attributes and which bases are taken: the same
// draws give the same attempt whatever the inning, half, outs, count or
// batter (with the same attributes). A runner steals with a ten-run lead
// in the ninth just the same.
func TestAttemptsIgnoreTheSituation(t *testing.T) {
	r := NewResolver(constants().Chaos)
	bases := [3]domain.PlayerID{"r1", "", ""}
	base := view(players{}, bases)
	situations := []func(*engine.PitchView){
		func(v *engine.PitchView) { v.Inning, v.Half = 9, events.Bottom },
		func(v *engine.PitchView) { v.Outs = 2 },
		func(v *engine.PitchView) { v.Balls, v.Strikes = 3, 2 },
		func(v *engine.PitchView) { v.BatterID = "another" },
		func(v *engine.PitchView) { v.PitchCount = 140 },
	}
	for _, x := range []float64{0.001, 0.01, 0.03, 0.05, 0.2, 0.9} {
		want := r.PrePitch(base, fixedStreams(x))
		for i, change := range situations {
			v := base
			change(&v)
			if got := r.PrePitch(v, fixedStreams(x)); got != want {
				t.Errorf("draws %v, situation %d: %+v, want %+v", x, i, got, want)
			}
		}
	}
	// With the draw low enough, he goes; the batter doesn't bunt then.
	if pre := r.PrePitch(base, fixedStreams(0.001)); pre.StealFrom != 1 || pre.Bunt || pre.PickoffBase != 0 {
		t.Errorf("a sure steal: %+v", pre)
	}
	// Bases empty: no steal, no throw over; a bunt may still come.
	if pre := r.PrePitch(view(players{}, [3]domain.PlayerID{}), fixedStreams(0.001)); pre.StealFrom != 0 || pre.PickoffBase != 0 || !pre.Bunt {
		t.Errorf("bases empty: %+v", pre)
	}
	// Second base taken: the runner on first can't go.
	if pre := r.PrePitch(view(players{}, [3]domain.PlayerID{"r1", "r2", ""}), fixedStreams(0.001)); pre.StealFrom != 2 {
		t.Errorf("first and second: %+v, want the lead runner going", pre)
	}
}

// A Stealing-90/Speed-90 runner tries at least twice as often and makes it
// at least 10 points more often than a 20/20 one; a Holding-90 pitcher
// draws fewer attempts and picks off more runners; a Blocking-90 catcher
// lets fewer pitches by.
func TestAttributesMatter(t *testing.T) {
	c := constants().Chaos
	fast, slow := StealChance(c.Steal, 90, 90, 50, 50), StealChance(c.Steal, 20, 20, 50, 50)
	if fast < 2*slow {
		t.Errorf("steal attempts: 90s %.4f, 20s %.4f", fast, slow)
	}
	r := NewResolver(c)
	success := func(stealing, speed float64) float64 {
		ps := players{"r1": {domain.Stealing: stealing, domain.Speed: speed}}
		v := view(ps, [3]domain.PlayerID{"r1", "", ""})
		streams := rng.New(7)
		safe := 0
		for range 20000 {
			if !r.Steal(v, 1, engine.PitchOutcome{}, streams).Out {
				safe++
			}
		}
		return float64(safe) / 20000
	}
	if f, s := success(90, 90), success(20, 20); f-s < 0.10 {
		t.Errorf("steal success: 90s %.3f, 20s %.3f", f, s)
	}
	if StealChance(c.Steal, 50, 50, 50, 90) >= StealChance(c.Steal, 50, 50, 50, 20) {
		t.Error("a good hold should draw fewer attempts")
	}
	pickoffs := func(holding float64) float64 {
		ps := players{"p": {domain.Holding: holding}}
		v := view(ps, [3]domain.PlayerID{"r1", "", ""})
		streams := rng.New(9)
		outs := 0
		for range 20000 {
			if r.Pickoff(v, 1, streams).Out {
				outs++
			}
		}
		return PickoffChance(c.Pickoff, 50, holding) * float64(outs) / 20000
	}
	if pickoffs(90) <= pickoffs(20) {
		t.Error("a good move should pick off more runners")
	}
	away := func(blocking float64) int {
		ps := players{"c": {domain.Blocking: blocking}}
		v := view(ps, [3]domain.PlayerID{"r1", "", ""})
		streams := rng.New(11)
		n := 0
		for range 50000 {
			if got, _ := r.GetAway(v, engine.PitchOutcome{Kind: domain.PitchCurve, Location: events.Location{X: 0.2, Z: 1.4}}, streams); got {
				n++
			}
		}
		return n
	}
	if a, b := away(90), away(20); a >= b {
		t.Errorf("pitches by a Blocking-90 catcher %d, a Blocking-20 one %d", a, b)
	}
}

// Wild pitch or passed ball, by where the pitch was.
func TestWildOrPassed(t *testing.T) {
	r := NewResolver(constants().Chaos)
	v := view(players{}, [3]domain.PlayerID{"r1", "", ""})
	for _, c := range []struct {
		loc  events.Location
		wild bool
	}{
		{events.Location{X: 0, Z: 0.8}, true},   // in the dirt
		{events.Location{X: 1.6, Z: 2.5}, true}, // well wide
		{events.Location{X: 0.2, Z: 2.5}, false},
	} {
		away, wild := r.GetAway(v, engine.PitchOutcome{Location: c.loc}, fixedStreams(0))
		if !away || wild != c.wild {
			t.Errorf("%+v: away %v, wild %v", c.loc, away, wild)
		}
	}
	if away, _ := r.GetAway(v, engine.PitchOutcome{}, fixedStreams(0.999)); away {
		t.Error("a high draw should keep it in front of him")
	}
}

// The steal race: a slow runner against a great arm is out; a fast one
// against a slow delivery is safe. The tag at second goes to the shortstop.
func TestStealRace(t *testing.T) {
	r := NewResolver(constants().Chaos)
	slow := players{"r1": {domain.Stealing: 10, domain.Speed: 10}, "c": {domain.ArmStrength: 95}, "p": {domain.Holding: 95}}
	if out := r.Steal(view(slow, [3]domain.PlayerID{"r1", "", ""}), 1, engine.PitchOutcome{}, fixedStreams(0.5)); !out.Out || out.TaggerID != "ss" {
		t.Errorf("slow runner: %+v", out)
	}
	fast := players{"r1": {domain.Stealing: 95, domain.Speed: 95}, "c": {domain.ArmStrength: 10}, "p": {domain.Holding: 10}}
	if out := r.Steal(view(fast, [3]domain.PlayerID{"r1", "", ""}), 1, engine.PitchOutcome{}, fixedStreams(0.5)); out.Out {
		t.Errorf("fast runner: %+v", out)
	}
}
