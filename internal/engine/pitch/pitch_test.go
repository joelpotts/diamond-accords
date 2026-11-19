package pitch

import (
	"math"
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

func near(a, b float64) bool { return math.Abs(a-b) < 1e-12 }

// With every rating at 50 and a neutral count, each rate is its base.
func TestAverageEqualsBase(t *testing.T) {
	c := constants().Pitch
	checks := []struct {
		name      string
		got, want float64
	}{
		{"zone", ZoneProb(c, 50, 0, 0), c.ZoneRate.Base},
		{"swing in zone", SwingProb(c, true, 50, 50, 50, 0, 0, 0.5), c.SwingInZone.Base},
		{"chase", SwingProb(c, false, 50, 50, 50, 0, 0, 0.5), c.SwingOutZone.Base},
		{"contact in zone", ContactProb(c, true, 50, 50, 50, 50, 0), c.ContactInZone.Base},
		{"contact out of zone", ContactProb(c, false, 50, 50, 50, 50, 0), c.ContactOutZone.Base},
		{"foul", FoulProb(c, 0, 50), c.FoulShare.Base},
		{"two-strike foul", FoulProb(c, 2, 50), c.FoulShare.Base + c.FoulShare.TwoStrikeAvoidKBonus},
		{"hbp", HBPProb(c, 50), c.HBP.Base},
		{"framing", FramingProb(c, 50), c.Framing.StrikeRate},
	}
	for _, ch := range checks {
		if !near(ch.got, ch.want) {
			t.Errorf("%s = %v, want base %v", ch.name, ch.got, ch.want)
		}
	}
}

// increasing reports whether f rises strictly across ratings 1..100.
func increasing(f func(r float64) float64) bool {
	prev := f(1)
	for r := 2.0; r <= 100; r++ {
		if f(r) <= prev {
			return false
		}
		prev = f(r)
	}
	return true
}

func TestMonotonicity(t *testing.T) {
	c := constants().Pitch
	neg := func(f func(float64) float64) func(float64) float64 { return func(r float64) float64 { return -f(r) } }
	tests := []struct {
		name string
		f    func(r float64) float64
	}{
		{"higher Contact raises P(contact)", func(r float64) float64 { return ContactProb(c, true, r, 50, 50, 50, 0) }},
		{"higher Contact raises P(contact) out of the zone", func(r float64) float64 { return ContactProb(c, false, r, 50, 50, 50, 0) }},
		{"higher Control raises the zone rate", func(r float64) float64 { return ZoneProb(c, r, 1, 1) }},
		{"higher Control lowers HBP", neg(func(r float64) float64 { return HBPProb(c, r) })},
		{"higher Eye lowers the chase rate", neg(func(r float64) float64 { return SwingProb(c, false, r, 50, 50, 1, 1, 0.5) })},
		{"higher AvoidK raises the two-strike foul share", func(r float64) float64 { return FoulProb(c, 2, r) }},
		{"higher Framing raises borderline strikes", func(r float64) float64 { return FramingProb(c, r) }},
		{"better Movement lowers P(contact)", neg(func(r float64) float64 { return ContactProb(c, true, 50, r, 50, 50, 0) })},
		{"higher Velocity rating throws harder", func(r float64) float64 { return Velocity(c, r, 0, 0) }},
	}
	for _, tt := range tests {
		if !increasing(tt.f) {
			t.Errorf("%s: not monotonic", tt.name)
		}
	}
	// Count effects.
	if !(ZoneProb(c, 50, 3, 0) > ZoneProb(c, 50, 0, 0) && ZoneProb(c, 50, 0, 2) < ZoneProb(c, 50, 0, 0)) {
		t.Error("pitchers should come in when behind and expand when ahead")
	}
	if !(SwingProb(c, false, 50, 50, 50, 1, 2, 0.5) > SwingProb(c, false, 50, 50, 50, 1, 1, 0.5)) {
		t.Error("batters should chase more with two strikes")
	}
	if !(SwingProb(c, true, 50, 50, 50, 3, 0, 0.5) < SwingProb(c, true, 50, 50, 50, 2, 0, 0.5)) {
		t.Error("3-0 should be a take")
	}
	if !(PlatoonDiff(c, domain.HandR, domain.HandR, 0) < PlatoonDiff(c, domain.HandL, domain.HandR, 0)) {
		t.Error("same-side matchups should be harder")
	}
}

// fakePlayers is a PlayerSource whose Eff can be overridden.
type fakePlayers struct {
	players map[domain.PlayerID]domain.Player
	eff     func(id domain.PlayerID, a domain.AttrID) int // nil: the player's own attributes
}

func (f fakePlayers) Player(id domain.PlayerID) domain.Player { return f.players[id] }
func (f fakePlayers) Eff(id domain.PlayerID, a domain.AttrID) float64 {
	if f.eff != nil {
		return float64(f.eff(id, a))
	}
	p := f.players[id]
	return float64(p.Attrs.Get(a))
}

func (fakePlayers) Param(string) float64 { return 0 }

func average(id domain.PlayerID, pitches ...domain.PitchType) domain.Player {
	return domain.Player{ID: id, Bats: domain.HandR, Throws: domain.HandR, Attrs: domain.DefaultAttributes(),
		Pitches: pitches, Traits: domain.Traits{PullPct: 0.4, GroundBallPct: 0.44, Aggressiveness: 0.5}}
}

func view(players engine.PlayerSource, balls, strikes int) engine.PitchView {
	return engine.PitchView{
		Inning: 1, Half: events.Top, Balls: balls, Strikes: strikes,
		BatterID: "b", PitcherID: "p", CatcherID: "c", BattingSide: domain.HandR, Players: players,
	}
}

var repertoire = []domain.PitchType{
	{Kind: domain.PitchFourSeam, Grade: 50, Usage: 3},
	{Kind: domain.PitchSlider, Grade: 50, Usage: 2, VeloOff: -8},
	{Kind: domain.PitchChangeup, Grade: 50, Usage: 1, VeloOff: -10},
}

func players() fakePlayers {
	return fakePlayers{players: map[domain.PlayerID]domain.Player{
		"b": average("b"), "p": average("p", repertoire...), "c": average("c"),
	}}
}

// tally resolves n pitches at a fixed count and counts results.
func tally(r *Resolver, src engine.PlayerSource, n int) map[events.PitchResult]int {
	out := map[events.PitchResult]int{}
	streams := rng.New(1)
	for range n {
		out[r.ResolvePitch(view(src, 1, 1), streams).Result]++
	}
	return out
}

// Every rating read goes through Eff: a stub Eff that returns 100 for the
// batter's Contact changes the outcomes, although the players' own
// attributes are all 50.
func TestEveryReadGoesThroughEff(t *testing.T) {
	r := NewResolver(constants().Pitch)
	base := tally(r, players(), 20000)
	stub := players()
	stub.eff = func(id domain.PlayerID, a domain.AttrID) int {
		if id == "b" && a == domain.Contact {
			return 100
		}
		return 50
	}
	boosted := tally(r, stub, 20000)
	if boosted[events.ResultSwingingStrike] >= base[events.ResultSwingingStrike]*3/4 {
		t.Errorf("stub Eff didn't change whiffs: %d vs %d", boosted[events.ResultSwingingStrike], base[events.ResultSwingingStrike])
	}
}

func TestPitchOutcomesAreValid(t *testing.T) {
	r := NewResolver(constants().Pitch)
	streams := rng.New(7)
	src := players()
	kinds := map[domain.PitchKind]bool{}
	for i := range 20000 {
		o := r.ResolvePitch(view(src, i%4, i%3), streams)
		kinds[o.Kind] = true
		valid := false
		for _, k := range repertoire {
			valid = valid || k.Kind == o.Kind
		}
		if !valid {
			t.Fatalf("pitch %s isn't in the repertoire", o.Kind)
		}
		if (o.Result == events.ResultInPlay) != (o.Contact != nil) {
			t.Fatalf("result %s with contact %v", o.Result, o.Contact)
		}
		inZone := math.Abs(o.Location.X) <= halfZoneWidthFt+1e-9 && math.Abs(o.Location.Z-zoneCenterFt) <= halfZoneHeightFt+1e-9
		if inZone != o.InZone {
			t.Fatalf("location %+v but InZone %v", o.Location, o.InZone)
		}
		if o.Result == events.ResultCalledStrike && !o.InZone && o.Intent != "edge" {
			t.Fatalf("called strike on a %s pitch", o.Intent)
		}
		if o.Result == events.ResultHBP && o.InZone {
			t.Fatal("HBP on a strike")
		}
		if o.Velocity < 70 || o.Velocity > 105 {
			t.Fatalf("velocity %v", o.Velocity)
		}
	}
	if len(kinds) != len(repertoire) {
		t.Errorf("only threw %v", kinds)
	}
}

// Streams are separate: changing only the swing constants leaves pitch
// selection, location and velocity exactly as they were.
func TestSwingConstantsDontMovePitches(t *testing.T) {
	c := constants().Pitch
	other := c
	other.SwingInZone.Base, other.SwingOutZone.Base = 0.9, 0.05
	a, b := NewResolver(c), NewResolver(other)
	sa, sb := rng.New(3), rng.New(3)
	differentResults := false
	for i := range 500 {
		v := view(players(), i%4, i%3)
		pa, pb := a.ResolvePitch(v, sa), b.ResolvePitch(v, sb)
		if pa.Kind != pb.Kind || pa.Location != pb.Location || pa.Velocity != pb.Velocity || pa.InZone != pb.InZone {
			t.Fatalf("pitch %d moved: %+v vs %+v", i, pa, pb)
		}
		differentResults = differentResults || pa.Result != pb.Result
	}
	if !differentResults {
		t.Error("the swing change had no effect at all")
	}
}

func TestDeterministic(t *testing.T) {
	r := NewResolver(constants().Pitch)
	run := func() []engine.PitchOutcome {
		s := rng.New(11)
		var out []engine.PitchOutcome
		for i := range 300 {
			o := r.ResolvePitch(view(players(), i%4, i%3), s)
			o.Contact = nil // compare values, not pointers
			out = append(out, o)
		}
		return out
	}
	a, b := run(), run()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("pitch %d differs", i)
		}
	}
}

func BenchmarkResolvePitch(b *testing.B) {
	r := NewResolver(constants().Pitch)
	s := rng.New(1)
	v := view(players(), 1, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		r.ResolvePitch(v, s)
	}
}
