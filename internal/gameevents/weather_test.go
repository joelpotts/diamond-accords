package gameevents_test

import (
	"errors"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/gameevents"
	"baseball-sim/internal/hooks"
)

// counting is a random source that counts its draws.
type counting struct {
	src *rand.PCG
	n   int
}

func (c *counting) Uint64() uint64 { c.n++; return c.src.Uint64() }

func newCounting(seed uint64) (*rand.Rand, *counting) {
	c := &counting{src: rand.NewPCG(seed, 1)}
	return rand.New(c), c
}

var (
	open      = domain.WindExposure{MeanMph: 7, SDMph: 4}
	sheltered = domain.WindExposure{MeanMph: 4, SDMph: 2}
	exposed   = domain.WindExposure{MeanMph: 15, SDMph: 6}
	gusty     = domain.WindExposure{MeanMph: 10, SDMph: 5, Prevailing: domain.WindOutToCF}
)

// Under a dome the wind is calm and nothing is drawn.
func TestDomeIsCalmAndDrawsNothing(t *testing.T) {
	r, c := newCounting(1)
	for range 10000 {
		if w := gameevents.GenerateWind(r, exposed, true); w != state.Calm {
			t.Fatalf("dome wind %+v", w)
		}
	}
	if c.n != 0 {
		t.Errorf("%d draws under a dome", c.n)
	}
}

// 0..30 mph, whole numbers, calm exactly under 3 mph, always valid; the
// same seed gives the same wind.
func TestWindRanges(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 2))
	again := rand.New(rand.NewPCG(2, 2))
	for _, exp := range []domain.WindExposure{open, sheltered, exposed, gusty} {
		for range 10000 {
			w := gameevents.GenerateWind(r, exp, false)
			if w.Mph < 0 || w.Mph > 30 || w.Mph != math.Round(w.Mph) || (w.Mph < 3) != (w.Dir == domain.WindCalm) {
				t.Fatalf("%+v: wind %+v", exp, w)
			}
			if err := w.Validate(false); err != nil {
				t.Fatal(err)
			}
			if w2 := gameevents.GenerateWind(again, exp, false); w2 != w {
				t.Fatalf("same seed, %+v then %+v", w, w2)
			}
		}
	}
}

// An exposed park is at least twice as windy as a sheltered one, and a
// prevailing direction comes up half the time plus its uniform share.
func TestWindDistributions(t *testing.T) {
	if testing.Short() {
		t.Skip("distributions")
	}
	r := rand.New(rand.NewPCG(3, 3))
	mean := func(exp domain.WindExposure) float64 {
		sum := 0.0
		for range 10000 {
			sum += gameevents.GenerateWind(r, exp, false).Mph
		}
		return sum / 10000
	}
	if e, s := mean(exposed), mean(sheltered); e < 2*s {
		t.Errorf("exposed %.1f mph, sheltered %.1f: want at least 2x", e, s)
	}
	prevailing, windy := 0, 0
	dirs := map[domain.WindDir]int{}
	for range 20000 {
		w := gameevents.GenerateWind(r, gusty, false)
		if w.Dir == domain.WindCalm {
			continue
		}
		windy++
		dirs[w.Dir]++
		if w.Dir == domain.WindOutToCF {
			prevailing++
		}
	}
	if share, want := float64(prevailing)/float64(windy), 0.5+0.5/8; math.Abs(share-want) > 0.03 {
		t.Errorf("prevailing on %.3f of windy games, want %.3f ± 0.03", share, want)
	}
	if len(dirs) != 8 {
		t.Errorf("directions seen: %v", dirs)
	}
}

func constants(t testing.TB) engine.Constants {
	t.Helper()
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// withWeather is a random game with the weather hook, built through its
// spec as the server does, in park (the home park when zero).
func withWeather(t testing.TB, seed uint64, park *domain.Park, extra ...hooks.Hook) engine.Setup {
	t.Helper()
	s := enginetest.RandomSetup(seed, constants(t))
	if park != nil {
		s.Park = *park
	}
	p := s.Park
	if p.Name == "" {
		p = s.Home.Team.Park
	}
	m, err := hooks.NewManifest([]hooks.Spec{gameevents.WeatherSpec(p)})
	if err != nil {
		t.Fatal(err)
	}
	hs, err := hooks.BuildAll(m, hooks.BuildEnv{})
	if err != nil {
		t.Fatal(err)
	}
	s.Hooks = append(hs, extra...)
	return s
}

// One weather_report per game, right after the lineups, from hook:weather,
// and from it on every event's state.wind is the reported wind.
func TestWeatherReportInGames(t *testing.T) {
	dome := domain.Park{Name: "The Greenhouse", HRFactor: 1, HitFactor: 1, Dome: true,
		Wind: domain.WindExposure{MeanMph: 15, SDMph: 6}}
	for seed := uint64(1); seed <= 50; seed++ {
		var park *domain.Park
		if seed%5 == 0 {
			park = &dome
		}
		evs := enginetest.RunGame(t, withWeather(t, seed, park))
		var report *events.WeatherReport
		for i, ev := range evs {
			if ev.Type != events.TypeWeatherReport {
				continue
			}
			if report != nil || i != 2 || evs[1].Type != events.TypeLineupsAnnounced || ev.Source != "hook:weather" {
				t.Fatalf("seed %d: weather_report at %d, source %q", seed, i, ev.Source)
			}
			w := ev.Payload.(events.WeatherReport)
			report = &w
		}
		if report == nil {
			t.Fatalf("seed %d: no weather_report", seed)
		}
		if park != nil && (!report.Dome || report.WindDir != domain.WindCalm || report.WindMph != 0) {
			t.Fatalf("seed %d: dome report %+v", seed, report)
		}
		for i, ev := range evs {
			w := ev.State.Wind
			if i < 2 && w != nil {
				t.Fatalf("seed %d: %s has a wind before the report", seed, ev.Type)
			}
			if i >= 2 && (w == nil || w.Mph != report.WindMph || w.Dir != report.WindDir) {
				t.Fatalf("seed %d: %s state.wind %+v, report %+v", seed, ev.Type, w, report)
			}
		}
	}
}

// stripWeather drops the weather report and the wind from a game, and
// renumbers seq: what a game without the hook would be.
func stripWeather(evs []events.Event) []events.Event {
	var out []events.Event
	for _, ev := range evs {
		if ev.Type == events.TypeWeatherReport {
			continue
		}
		ev.State.Wind = nil
		ev.Seq = int64(len(out) + 1)
		out = append(out, ev)
	}
	return out
}

// The weather hook draws on its own stream: without wind effects (E10.3)
// a game with it is the game without it, plus the report and the wind in
// the state. The same seed gives the same game.
func TestWeatherChangesNoRolls(t *testing.T) {
	for seed := uint64(1); seed <= 100; seed++ {
		with := enginetest.RunGame(t, withWeather(t, seed, nil))
		without := enginetest.RunGame(t, enginetest.RandomSetup(seed, constants(t)))
		if enginetest.Hash(stripWeather(with)) != enginetest.Hash(without) {
			t.Fatalf("seed %d: the weather hook changed the game", seed)
		}
		if enginetest.Hash(with) != enginetest.Hash(enginetest.RunGame(t, withWeather(t, seed, nil))) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
	}
}

// setWind is a test hook that asks for a wind at one phase.
type setWind struct {
	id    string
	phase hooks.Phase
	wind  state.Wind
}

func (h setWind) ID() string            { return h.id }
func (h setWind) Phases() []hooks.Phase { return []hooks.Phase{h.phase} }
func (setWind) Priority() int           { return 50 }
func (setWind) Version() string         { return "1" }
func (h setWind) Handle(hc *hooks.Context) error {
	hc.SetWind(h.wind)
	return nil
}

// play runs a game and returns its events and the hook diagnostics.
func play(t *testing.T, s engine.Setup) ([]events.Event, []hooks.Diagnostic) {
	t.Helper()
	g, err := engine.New(s)
	if err != nil {
		t.Fatal(err)
	}
	var all []events.Event
	for {
		evs, err := g.Next()
		if errors.Is(err, engine.ErrGameOver) {
			return all, g.Diagnostics()
		}
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, evs...)
	}
}

// SetWind works only between plate appearances, and a dome stays calm:
// anything else is refused with a diagnostic and changes nothing.
func TestSetWindRules(t *testing.T) {
	strong := state.Wind{Mph: 20, Dir: domain.WindOutToLF}
	// Mid plate appearance: refused, and the weather hook's wind stands.
	evs, diags := play(t, withWeather(t, 4, nil, setWind{"mid_pa", hooks.PhaseBeforePitch, strong}))
	if len(diags) == 0 || !strings.Contains(diags[0].Message, "only at GameStart, InningStart or InningEnd") {
		t.Fatalf("diagnostics %+v", diags)
	}
	reported := evs[2].Payload.(events.WeatherReport)
	if last := evs[len(evs)-1].State.Wind; last.Mph != reported.WindMph || last.Dir != reported.WindDir {
		t.Fatalf("wind changed to %+v", last)
	}

	// Between half-innings: applied, with a new weather_report from that hook.
	evs, diags = play(t, withWeather(t, 4, nil, setWind{"shift", hooks.PhaseInningEnd, strong}))
	shifts := 0
	for _, ev := range evs {
		if ev.Type == events.TypeWeatherReport && ev.Source == "hook:shift" {
			shifts++
		}
	}
	if len(diags) > 0 || shifts == 0 || *evs[len(evs)-1].State.Wind != (events.Wind{Mph: 20, Dir: domain.WindOutToLF}) {
		t.Fatalf("shift: %d reports, diagnostics %+v, last wind %+v", shifts, diags, evs[len(evs)-1].State.Wind)
	}

	// Under a dome, and invalid winds: refused.
	dome := domain.Park{Name: "Dome", HRFactor: 1, HitFactor: 1, Dome: true}
	for name, c := range map[string]struct {
		park *domain.Park
		wind state.Wind
		want string
	}{
		"dome":     {&dome, strong, "dome"},
		"too fast": {nil, state.Wind{Mph: 41, Dir: domain.WindOutToCF}, "0..40"},
		"calm 10":  {nil, state.Wind{Mph: 10, Dir: domain.WindCalm}, "calm exactly"},
		"bad dir":  {nil, state.Wind{Mph: 10, Dir: "sideways"}, "direction"},
		"windy 2":  {nil, state.Wind{Mph: 2, Dir: domain.WindLToR}, "calm exactly"},
		"negative": {nil, state.Wind{Mph: -1, Dir: domain.WindCalm}, "0..40"},
	} {
		evs, diags := play(t, withWeather(t, 4, c.park, setWind{"bad", hooks.PhaseInningStart, c.wind}))
		if len(diags) == 0 || !strings.Contains(diags[0].Message, c.want) {
			t.Errorf("%s: diagnostics %+v", name, diags)
		}
		for _, ev := range evs {
			if ev.Type == events.TypeWeatherReport && ev.Source == "hook:bad" {
				t.Errorf("%s: reported", name)
			}
		}
	}
}

// Determinism with the weather hook, over 100 seeds and both teams'
// parks.
func TestWeatherDeterminism(t *testing.T) {
	for seed := uint64(1); seed <= 100; seed++ {
		a := enginetest.RunGame(t, withWeather(t, seed, nil))
		b := enginetest.RunGame(t, withWeather(t, seed, nil))
		if enginetest.Hash(a) != enginetest.Hash(b) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
	}
}

// A spec missing its exposure doesn't build.
func TestWeatherSpecParams(t *testing.T) {
	spec := gameevents.WeatherSpec(domain.Park{Name: "x", Wind: gusty})
	if spec.Params["prevailing"] != "out_to_cf" || spec.Priority != 10 || spec.Kind != hooks.KindGlobal {
		t.Fatalf("spec %+v", spec)
	}
	delete(spec.Params, "dome")
	m, err := hooks.NewManifest([]hooks.Spec{spec})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hooks.BuildAll(m, hooks.BuildEnv{}); err == nil {
		t.Error("built without dome")
	}
}
