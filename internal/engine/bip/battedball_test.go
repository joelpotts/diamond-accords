package bip

import (
	"math/rand/v2"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/engine/state"
)

// Every boundary of the hit types and quality buckets (plan §6.4).
func TestClassify(t *testing.T) {
	cfg := constants().BIP.BattedBall
	hitTypes := []struct {
		la   float64
		want events.HitType
	}{
		{-30, events.GroundBall}, {9.99, events.GroundBall}, {10, events.LineDrive}, {24.99, events.LineDrive},
		{25, events.FlyBall}, {50, events.FlyBall}, {50.01, events.PopUp}, {80, events.PopUp},
	}
	for _, c := range hitTypes {
		if got, _ := Classify(90, c.la, cfg); got != c.want {
			t.Errorf("LA %v: %s, want %s", c.la, got, c.want)
		}
	}
	qualities := []struct {
		ev, la float64
		want   events.Quality
	}{
		{74.9, 20, events.QualityWeak}, {60, 20, events.QualityWeak},
		{75, 20, events.QualityFlare}, {94.9, 20, events.QualityFlare}, {80, 10, events.QualityFlare}, {80, 30, events.QualityFlare},
		{95, 20, events.QualitySolid}, {95, 8, events.QualitySolid}, {97.9, 40, events.QualitySolid},
		{98, 28, events.QualityBarrel}, {98, 26, events.QualityBarrel}, {98, 30, events.QualityBarrel},
		{98, 25.9, events.QualitySolid}, {98, 30.1, events.QualitySolid}, // the window at 98 mph is 26-30°
		{108, 16, events.QualityBarrel}, {108, 40, events.QualityBarrel}, {108, 15.9, events.QualitySolid},
		{116, 8, events.QualityBarrel}, {120, 50, events.QualityBarrel}, {120, 7.9, events.QualityTopped}, // capped at 8-50°
		{120, 50.1, events.QualityUnder},
		{90, 30.1, events.QualityUnder}, {60, 45, events.QualityUnder}, {94.9, 40, events.QualityUnder},
		{90, 9.9, events.QualityTopped}, {60, -20, events.QualityTopped}, {94.9, 8, events.QualityTopped},
	}
	for _, c := range qualities {
		if _, got := Classify(c.ev, c.la, cfg); got != c.want {
			t.Errorf("EV %v LA %v: %s, want %s", c.ev, c.la, got, c.want)
		}
	}
}

func TestDirectionOf(t *testing.T) {
	cases := []struct {
		spray float64
		bats  domain.Hand
		want  Direction
	}{
		{-20, domain.HandR, Pull}, {-15, domain.HandR, Pull}, {-14.9, domain.HandR, Center}, {0, domain.HandL, Center},
		{14.9, domain.HandL, Center}, {20, domain.HandR, Oppo}, {20, domain.HandL, Pull}, {-40, domain.HandL, Oppo},
	}
	for _, c := range cases {
		if got := DirectionOf(c.spray, c.bats); got != c.want {
			t.Errorf("spray %v, bats %s: %s, want %s", c.spray, c.bats, got, c.want)
		}
	}
}

// average is an average batter against an average pitcher.
func average(bats domain.Hand, q float64) Input {
	return Input{
		Batter:   BatterView{Power: 50, Gap: 50, Bats: bats, Traits: domain.Traits{PullPct: 0.40, GroundBallPct: 0.44}},
		Pitcher:  PitcherView{Throws: domain.HandR},
		Pitch:    PitchInfo{Kind: domain.PitchFourSeam, Grade: 50, Location: events.Location{Z: 2.5}},
		ContactQ: q,
	}
}

// Generate takes exactly three Float64 draws, whatever the constants and
// the input.
func TestGenerateDrawCount(t *testing.T) {
	wild := constants().BIP.BattedBall
	wild.EV.Base, wild.EV.SD, wild.LA.SD, wild.Spray.PullK = 119, 40, 3, 400
	for _, cfg := range []Config{constants().BIP.BattedBall, wild} {
		a, b := rand.New(rand.NewPCG(1, 2)), rand.New(rand.NewPCG(1, 2))
		for i := range 2000 {
			in := average([]domain.Hand{domain.HandR, domain.HandL}[i%2], float64(i%101)/100)
			in.Batter.Power = float64(1 + i%100)
			Generate(in, a, cfg)
			b.Float64()
			b.Float64()
			b.Float64()
		}
		if a.Float64() != b.Float64() {
			t.Fatal("Generate doesn't draw exactly 3 times")
		}
	}
}

// bands are the plan's targets (§6.4) for an average league, per batted
// ball.
type bands struct {
	ev                     float64
	gb, ld, fb, pu, barrel float64
	pull, spray            float64
}

// sample draws n batted balls with contact quality spread like the pitch
// model's (about N(0.5, 0.15)) and tallies the bands.
func sample(n int, seed uint64, in func(i int, q float64) Input) bands {
	cfg := constants().BIP.BattedBall
	r := rand.New(rand.NewPCG(seed, 99))
	var b bands
	for i := range n {
		q := 0.5 + 0.15*r.NormFloat64()
		x := in(i, q)
		bb := Generate(x, r, cfg)
		b.ev += bb.ExitVelo
		b.spray += bb.Spray
		switch bb.HitType {
		case events.GroundBall:
			b.gb++
		case events.LineDrive:
			b.ld++
		case events.FlyBall:
			b.fb++
		default:
			b.pu++
		}
		if bb.Quality == events.QualityBarrel {
			b.barrel++
		}
		if DirectionOf(bb.Spray, x.Batter.Bats) == Pull {
			b.pull++
		}
	}
	f := float64(n)
	return bands{b.ev / f, b.gb / f, b.ld / f, b.fb / f, b.pu / f, b.barrel / f, b.pull / f, b.spray / f}
}

func within(t *testing.T, name string, v, lo, hi float64) {
	t.Helper()
	if v < lo || v > hi {
		t.Errorf("%s %.4f, want %v-%v", name, v, lo, hi)
	}
}

// Over 20,000 batted balls (fixed seeds, so not flaky): the plan's bands,
// right-handed batters pull to left field and left-handed ones to right,
// and Power moves exit velocity.
func TestGenerateDistribution(t *testing.T) {
	const n = 20000
	// A typical repertoire, at heights spread around the zone.
	kinds := []domain.PitchKind{domain.PitchFourSeam, domain.PitchSinker, domain.PitchSlider, domain.PitchChangeup, domain.PitchCurve}
	all := sample(n, 1, func(i int, q float64) Input {
		in := average([]domain.Hand{domain.HandR, domain.HandL}[i%2], q)
		in.Pitch.Kind = kinds[i%len(kinds)]
		in.Pitch.Location.Z = 1.7 + 1.6*float64(i%17)/16
		return in
	})
	// The inputs only approximate real games' (contact quality, pitch mix,
	// heights), so the hit types get 2 points of slack here; simcli
	// calibrate checks the exact bands over real games (E13.1).
	const slack = 0.02
	within(t, "mean EV", all.ev, 87, 90)
	within(t, "GB", all.gb, 0.42-slack, 0.46+slack)
	within(t, "LD", all.ld, 0.19-slack, 0.24+slack)
	within(t, "FB", all.fb, 0.24-slack, 0.30+slack)
	within(t, "PU", all.pu, 0.07-slack, 0.12+slack)
	within(t, "barrel", all.barrel, 0.05, 0.09)
	within(t, "pull share", all.pull, 0.38, 0.45)

	rhb := sample(n, 2, func(_ int, q float64) Input { return average(domain.HandR, q) })
	lhb := sample(n, 3, func(_ int, q float64) Input { return average(domain.HandL, q) })
	if !(rhb.spray < 0 && lhb.spray > 0) {
		t.Errorf("mean spray: right-handed %.1f, left-handed %.1f", rhb.spray, lhb.spray)
	}
	power := func(p float64) func(int, float64) Input {
		return func(_ int, q float64) Input {
			in := average(domain.HandR, q)
			in.Batter.Power = p
			return in
		}
	}
	if gap := sample(n, 4, power(90)).ev - sample(n, 4, power(30)).ev; gap < 4 {
		t.Errorf("Power 90 vs 30: %.2f mph apart, want at least 4", gap)
	}
	// Sinkers keep the ball down; poor contact goes the other way.
	sinker := sample(n, 5, func(_ int, q float64) Input {
		in := average(domain.HandR, q)
		in.Pitch.Kind = domain.PitchSinker
		return in
	})
	if !(sinker.gb > rhb.gb) {
		t.Errorf("sinkers: %.3f grounders, fastballs %.3f", sinker.gb, rhb.gb)
	}
	weak := sample(n, 2, func(_ int, _ float64) Input { return average(domain.HandR, 0.2) })
	if !(weak.spray > rhb.spray) {
		t.Errorf("weak contact sprays %.1f, average %.1f: want it toward the opposite field", weak.spray, rhb.spray)
	}
}

// countingStreams hands out the game's streams and lets a test peek at
// where each one is.
type countingStreams struct{ s *rng.RNG }

func (c countingStreams) Stream(name string) *rand.Rand { return c.s.Stream(name) }

// Changing the batted-ball constants changes nothing on the other streams:
// after the same balls in play under two configs, every stream is at the
// same place (each draws a fixed number of times per ball in play).
func TestStreamIsolation(t *testing.T) {
	a := constants().BIP
	b := a
	b.BattedBall.EV.Base, b.BattedBall.LA.Base, b.BattedBall.Spray.PullK = 95, 25, 10
	b.Outcomes = append([]engine.OutcomeRow(nil), a.Outcomes...)
	for i := range b.Outcomes {
		b.Outcomes[i].Single /= 2
	}
	var defense state.Alignment
	for pos := domain.PosP; pos <= domain.PosRF; pos++ {
		defense[pos] = domain.PlayerID("f" + pos.String())
	}
	play := func(c engine.BIPConstants) map[string][]float64 {
		streams := countingStreams{rng.New(42)}
		r := NewTableResolver(c)
		for i := range 1000 {
			v := engine.PlayView{Outs: i % 3, BatterID: "b", PitcherID: "p", BattingSide: domain.HandR, Defense: defense, Players: fakeSource{}}
			if i%2 == 1 {
				v.Bases[0] = "r1"
			}
			r.ResolveBIP(v, engine.ContactInfo{Quality: float64(i%100) / 100, Grade: 50}, streams)
		}
		next := map[string][]float64{}
		for _, name := range []string{rng.BattedBall, rng.Fielding, rng.Running, rng.Pitch, rng.Swing, rng.Contact} {
			s := streams.Stream(name)
			for range 1000 {
				next[name] = append(next[name], s.Float64())
			}
		}
		return next
	}
	pa, pb := play(a), play(b)
	for name, xs := range pa {
		for i, x := range xs {
			if pb[name][i] != x {
				t.Fatalf("stream %s differs at %d after changing the batted-ball constants", name, i)
			}
		}
	}
}

// Grounders find more holes when hit harder.
func TestHoleChance(t *testing.T) {
	if HoleChance(constants().BIP, 105) <= HoleChance(constants().BIP, 75) {
		t.Error("hard grounders should find more holes")
	}
}
