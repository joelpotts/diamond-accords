package abilities_test

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/abilities/code"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/narration"
)

// The nine starters (E9.3): seven data, two code.
var (
	starterIDs = []string{"bases_loaded_calm", "cannon_arm", "clutch_gene", "grudge_holder", "human_vacuum",
		"moonshot", "night_owl", "speed_demon", "strikeout_artist"}
	starterData = []string{"bases_loaded_calm", "clutch_gene", "human_vacuum", "moonshot", "night_owl", "speed_demon", "strikeout_artist"}
)

func repoCatalog(t testing.TB) *abilities.Catalog {
	t.Helper()
	c, err := abilities.LoadDir("../../content/abilities", abilities.Options{Params: abilities.ParamKeys(constants(t).Params)})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func starters(t testing.TB) *abilities.Registry {
	t.Helper()
	r, err := abilities.NewRegistry(repoCatalog(t))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// All nine load with a faction and an origin, the two code ones are
// registered, and every narration key they use has at least 3 lines.
func TestStartersLoad(t *testing.T) {
	c := repoCatalog(t)
	if got := onlyStarters(c.IDs()); !slices.Equal(got, starterData) {
		t.Errorf("data abilities %v, want %v", got, starterData)
	}
	if !slices.Equal(code.Shipped, []string{"cannon_arm", "grudge_holder"}) {
		t.Errorf("code abilities %v", code.Shipped)
	}
	r := starters(t)
	keys := map[string]bool{}
	for _, id := range starterIDs {
		info, ok := r.Info(id)
		if !ok {
			t.Fatalf("%s isn't registered", id)
		}
		var faction, origin, key string
		if d, ok := c.Get(id); ok {
			faction, origin, key = d.Faction, d.Origin, d.NarrationKey
			for _, e := range d.Effects {
				if e.Emit != nil && e.Emit.NarrationKey != "" {
					keys[e.Emit.NarrationKey] = true
				}
			}
			if d.Version < 1 || d.Polarity != "positive" {
				t.Errorf("%s: version %d polarity %s", id, d.Version, d.Polarity)
			}
		} else {
			m, _ := abilities.CodeMeta(id)
			faction, origin, key = m.Faction, m.Origin, m.NarrationKey
			if info.Kind != abilities.KindCode {
				t.Errorf("%s: kind %s", id, info.Kind)
			}
		}
		if faction == "" || origin == "" || info.Polarity != "positive" {
			t.Errorf("%s: faction %q origin %q polarity %s", id, faction, origin, info.Polarity)
		}
		if key != "ability."+id+".trigger" {
			t.Errorf("%s: narration key %q", id, key)
		}
		keys[key] = true
	}
	lib, _, err := narration.Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatal(err)
	}
	for key := range keys {
		n := 0
		for _, e := range lib.Entries(key) {
			n += len(e.Lines)
		}
		if n < 3 {
			t.Errorf("%s: %d lines, want at least 3", key, n)
		}
	}
}

// Who may roll what: pitchers get pitcher, batter and any abilities;
// position players batter, runner, fielder and any abilities.
func TestStartersDrawable(t *testing.T) {
	r := starters(t)
	pitcher := []string{"bases_loaded_calm", "clutch_gene", "grudge_holder", "moonshot", "night_owl", "strikeout_artist"}
	position := []string{"cannon_arm", "clutch_gene", "human_vacuum", "moonshot", "night_owl", "speed_demon"}
	if got := r.Drawable(abilities.DrawPitcher); !slices.Equal(onlyStarters(got), pitcher) {
		t.Errorf("pitchers draw %v, want %v", got, pitcher)
	}
	if got := r.Drawable(abilities.DrawPosition); !slices.Equal(onlyStarters(got), position) {
		t.Errorf("position players draw %v, want %v", got, position)
	}
}

// onlyStarters drops the test fixtures' code abilities (registry_test.go).
func onlyStarters(ids []string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !slices.Contains(starterIDs, id) })
}

// ---------------------------------------------------------------- scripted scenarios

// scene is a contrived game state: top of the 1st, away batting. Away
// players a1..a9 bat in that order and play P, C, 1B, 2B, 3B, SS, LF, CF
// and RF; home players h1..h9 likewise. So a1 bats first and h1 pitches.
func scene() state.GameState {
	s := state.GameState{Innings: 9, Inning: 1, Half: state.Top}
	for side, prefix := range []string{"a", "h"} {
		for i := range domain.LineupSize {
			id := domain.PlayerID(fmt.Sprintf("%s%d", prefix, i+1))
			s.Lineups[side][i] = id
			s.Defense[side][domain.Position(i+1)] = id
		}
		s.Pitcher[side].ID = s.Defense[side][domain.PosP]
	}
	return s
}

func runner(id domain.PlayerID) state.RunnerRef { return state.RunnerRef{PlayerID: id} }

// hook builds owner's copy of an ability through its spec, as a game does.
func hook(t *testing.T, r *abilities.Registry, id string, owner domain.PlayerID) hooks.Hook {
	t.Helper()
	side := state.Away
	if strings.HasPrefix(string(owner), "h") {
		side = state.Home
	}
	spec, def, err := r.Spec(domain.AbilityRef{ID: id}, owner, side)
	if err != nil {
		t.Fatal(err)
	}
	defs := map[string]json.RawMessage{}
	if def != nil {
		if spec.DefinitionHash, err = hooks.DefinitionHash(def); err != nil {
			t.Fatal(err)
		}
		defs[spec.Definition] = def
	}
	m, err := hooks.NewManifest([]hooks.Spec{spec})
	if err != nil {
		t.Fatal(err)
	}
	hs, err := hooks.BuildAll(m, hooks.BuildEnv{Definitions: defs})
	if err != nil {
		t.Fatal(err)
	}
	return hs[0]
}

// call is one scripted hook call: the phase, the state, the event (for
// OnEvent and the ball-in-play phases) and the fielder or runner involved.
// It returns what the hook asked for.
type call struct {
	phase   hooks.Phase
	state   state.GameState
	event   events.Payload
	fielder domain.PlayerID
	rng     uint64
}

func (c call) run(t *testing.T, h hooks.Hook) []hooks.Request {
	t.Helper()
	s := c.state
	hc := &hooks.Context{
		Phase: c.phase, State: s, RNG: rand.New(rand.NewPCG(c.rng, 7)),
		Actors: hooks.Actors{Batter: s.BatterID(), Pitcher: s.PitcherID(), Fielder: c.fielder, Batting: s.Batting()},
	}
	if c.event != nil {
		hc.Event = &events.Event{Type: c.event.EventType(), Payload: c.event,
			State: events.StateSnapshot{Inning: s.Inning, Half: s.Half, BatterID: s.BatterID(), PitcherID: s.PitcherID()}}
	}
	if err := h.Handle(hc); err != nil {
		t.Fatal(err)
	}
	return hc.Requests()
}

// want is one expected modifier.
type want struct {
	who    mods.Who
	attr   string
	amount float64
	dur    mods.Duration
}

// checkMods: the requests add exactly these modifiers, from the ability.
func checkMods(t *testing.T, id string, reqs []hooks.Request, ws ...want) {
	t.Helper()
	var got []want
	for _, r := range reqs {
		if r.Kind != hooks.RequestModifier {
			continue
		}
		m := r.Modifier
		if m.Source != "ability:"+id {
			t.Errorf("%s: modifier source %q", id, m.Source)
		}
		got = append(got, want{m.Target.Who, m.Target.Attr, m.Amount, m.Duration})
	}
	if !slices.Equal(got, ws) {
		t.Errorf("%s: modifiers %+v, want %+v", id, got, ws)
	}
}

// announcements are the ability_triggered events requested.
func announcements(reqs []hooks.Request) []hooks.CustomEvent {
	var out []hooks.CustomEvent
	for _, r := range reqs {
		if r.Kind == hooks.RequestEmit && r.Emit.Subtype == "ability_triggered" {
			out = append(out, r.Emit)
		}
	}
	return out
}

func checkAnnounced(t *testing.T, what string, reqs []hooks.Request, n int) {
	t.Helper()
	if got := len(announcements(reqs)); got != n {
		t.Errorf("%s: %d announcements, want %d", what, got, n)
	}
}

func TestClutchGeneScenario(t *testing.T) {
	r := starters(t)
	h := hook(t, r, "clutch_gene", "a1")
	late := scene()
	late.Inning = 7
	late.Bases[1] = runner("a9")
	reqs := call{phase: hooks.PhasePlateAppearanceStart, state: late}.run(t, h)
	checkMods(t, "clutch_gene", reqs, want{mods.Player("a1"), "Contact", 12, mods.ThisPA})
	checkAnnounced(t, "clutch_gene", reqs, 1)
	if a := announcements(reqs); len(a) == 1 && (a[0].NarrationKey != "ability.clutch_gene.trigger" || a[0].Importance != 1) {
		t.Errorf("announcement %+v", a[0])
	}
	// Announced every time (always).
	checkAnnounced(t, "clutch_gene again", call{phase: hooks.PhasePlateAppearanceStart, state: late}.run(t, h), 1)

	sixth := late
	sixth.Inning = 6
	firstOnly := late
	firstOnly.Bases = [3]state.RunnerRef{runner("a9")}
	notUp := late
	notUp.BatterIdx[state.Away] = 1
	for name, c := range map[string]call{
		"6th inning":      {phase: hooks.PhasePlateAppearanceStart, state: sixth},
		"runner on first": {phase: hooks.PhasePlateAppearanceStart, state: firstOnly},
		"not the batter":  {phase: hooks.PhasePlateAppearanceStart, state: notUp},
		"wrong phase":     {phase: hooks.PhaseBeforePitch, state: late},
	} {
		if reqs := c.run(t, h); len(reqs) > 0 {
			t.Errorf("clutch_gene, %s: %+v", name, reqs)
		}
	}
}

func TestSpeedDemonScenario(t *testing.T) {
	r := starters(t)
	h := hook(t, r, "speed_demon", "a5")
	for _, base := range []int{0, 1} {
		s := scene()
		s.Bases[base] = runner("a5")
		reqs := call{phase: hooks.PhaseBeforePitch, state: s}.run(t, h)
		checkMods(t, "speed_demon", reqs,
			want{mods.Player("a5"), "Stealing", 15, mods.ThisPitch}, want{mods.Player("a5"), "BaseRunning", 5, mods.ThisPitch})
		checkAnnounced(t, "speed_demon on base", reqs, 0) // only on its stolen base (E2b.5)
	}
	third := scene()
	third.Bases[2] = runner("a5")
	if reqs := (call{phase: hooks.PhaseBeforePitch, state: third}).run(t, h); len(reqs) > 0 {
		t.Errorf("speed_demon on third: %+v", reqs)
	}
	if reqs := (call{phase: hooks.PhaseBeforePitch, state: scene()}).run(t, h); len(reqs) > 0 {
		t.Errorf("speed_demon off base: %+v", reqs)
	}
	// Waiting for a stolen base: other events don't announce it.
	s := scene()
	s.Bases[0] = runner("a5")
	call{phase: hooks.PhaseBeforePitch, state: s}.run(t, h)
	checkAnnounced(t, "speed_demon on an out", call{phase: hooks.PhaseOnEvent, state: s,
		event: events.Out{BatterID: "a1", Kind: events.OutGround, FielderIDs: []domain.PlayerID{"h6"}}}.run(t, h), 0)
}

func TestHumanVacuumScenario(t *testing.T) {
	r := starters(t)
	h := hook(t, r, "human_vacuum", "h6") // home shortstop
	// On contact (E2b.3): the ball is known, the fielder isn't yet, so
	// the boost is on for the race whoever ends up making the play.
	grounder := events.BallInPlay{BatterID: "a1", PitcherID: "h1", HitType: events.GroundBall}
	reqs := call{phase: hooks.PhaseContactMade, state: scene(), event: grounder}.run(t, h)
	checkMods(t, "human_vacuum", reqs,
		want{mods.Player("h6"), "Range", 15, mods.ThisPitch}, want{mods.Player("h6"), "Reaction", 10, mods.ThisPitch})
	checkAnnounced(t, "human_vacuum on the grounder", reqs, 0)
	// A fly out to the owner doesn't announce it; the ground out does, once.
	fly := events.Out{BatterID: "a1", Kind: events.OutFly, FielderIDs: []domain.PlayerID{"h6"}, OutsOnPlay: 1}
	ground := events.Out{BatterID: "a1", Kind: events.OutGround, FielderIDs: []domain.PlayerID{"h6", "h3"}, OutsOnPlay: 1}
	checkAnnounced(t, "human_vacuum on a fly out", call{phase: hooks.PhaseOnEvent, state: scene(), event: fly}.run(t, h), 0)
	checkAnnounced(t, "human_vacuum on the ground out", call{phase: hooks.PhaseOnEvent, state: scene(), event: ground}.run(t, h), 1)
	checkAnnounced(t, "human_vacuum, a second out", call{phase: hooks.PhaseOnEvent, state: scene(), event: ground}.run(t, h), 0)

	fliesOut := grounder
	fliesOut.HitType = events.FlyBall
	if reqs := (call{phase: hooks.PhaseContactMade, state: scene(), event: fliesOut}).run(t, h); len(reqs) > 0 {
		t.Errorf("human_vacuum on a fly ball: %+v", reqs)
	}
	if reqs := (call{phase: hooks.PhaseBallInPlay, state: scene(), event: grounder, fielder: "h6"}).run(t, h); len(reqs) > 0 {
		t.Errorf("human_vacuum after the play is decided: %+v", reqs)
	}
	lf := hook(t, r, "human_vacuum", "h7") // an outfielder never uses it
	if reqs := (call{phase: hooks.PhaseContactMade, state: scene(), event: grounder}).run(t, lf); len(reqs) > 0 {
		t.Errorf("human_vacuum in left field: %+v", reqs)
	}
}

func TestCannonArmScenario(t *testing.T) {
	r := starters(t)
	h := hook(t, r, "cannon_arm", "h8") // home center fielder
	s := scene()
	s.Bases[0], s.Bases[2] = runner("a5"), runner("a6")
	bip := events.BallInPlay{BatterID: "a1", PitcherID: "h1", HitType: events.LineDrive, FielderID: "h8"}
	reqs := call{phase: hooks.PhaseBallInPlay, state: s, event: bip, fielder: "h8"}.run(t, h)
	// The runners on base, by ID; never the batter-runner (a1).
	checkMods(t, "cannon_arm", reqs,
		want{mods.Player("h8"), "ArmStrength", 15, mods.ThisPitch}, want{mods.Player("h8"), "ArmAccuracy", 10, mods.ThisPitch},
		want{mods.Player("a5"), "BaseRunning", -10, mods.ThisPitch}, want{mods.Player("a6"), "BaseRunning", -10, mods.ThisPitch})
	checkAnnounced(t, "cannon_arm on the ball in play", reqs, 0)

	if reqs := (call{phase: hooks.PhaseBallInPlay, state: s, event: bip, fielder: "h7"}).run(t, h); len(reqs) > 0 {
		t.Errorf("cannon_arm, another fielder: %+v", reqs)
	}
	inf := hook(t, r, "cannon_arm", "h4") // an infielder never uses it
	if reqs := (call{phase: hooks.PhaseBallInPlay, state: s, event: bip, fielder: "h4"}).run(t, inf); len(reqs) > 0 {
		t.Errorf("cannon_arm at second base: %+v", reqs)
	}

	for name, c := range map[string]struct {
		out  events.Out
		want int
	}{
		"doubled off":      {events.Out{Kind: events.OutLine, FielderIDs: []domain.PlayerID{"h8"}, OutsOnPlay: 2}, 1},
		"thrown out (8-2)": {events.Out{Kind: events.OutTag, FielderIDs: []domain.PlayerID{"h8", "h2"}, OutsOnPlay: 1}, 1},
		"a plain catch":    {events.Out{Kind: events.OutFly, FielderIDs: []domain.PlayerID{"h8"}, OutsOnPlay: 1}, 0},
		"someone else's":   {events.Out{Kind: events.OutLine, FielderIDs: []domain.PlayerID{"h7"}, OutsOnPlay: 2}, 0},
	} {
		reqs := call{phase: hooks.PhaseOnEvent, state: s, event: c.out}.run(t, h)
		checkAnnounced(t, "cannon_arm, "+name, reqs, c.want)
		if a := announcements(reqs); len(a) == 1 && a[0].Importance != 2 {
			t.Errorf("cannon_arm importance %d, want 2 (a big play)", a[0].Importance)
		}
	}
}

func TestStrikeoutArtistScenario(t *testing.T) {
	r := starters(t)
	h := hook(t, r, "strikeout_artist", "h1")
	two := scene()
	two.Strikes = 2
	reqs := call{phase: hooks.PhaseBeforePitch, state: two}.run(t, h)
	checkMods(t, "strikeout_artist", reqs, want{mods.Player("h1"), "Movement", 10, mods.ThisPitch})
	checkAnnounced(t, "strikeout_artist on the pitch", reqs, 0)
	one := scene()
	one.Strikes = 1
	if reqs := (call{phase: hooks.PhaseBeforePitch, state: one}).run(t, h); len(reqs) > 0 {
		t.Errorf("strikeout_artist with one strike: %+v", reqs)
	}
	// Announced on the owner's strikeouts with runners on, not the others.
	k := events.Strikeout{BatterID: "a1", PitcherID: "h1", Swinging: true}
	checkAnnounced(t, "strikeout_artist, bases empty", call{phase: hooks.PhaseOnEvent, state: two, event: k}.run(t, h), 0)
	call{phase: hooks.PhaseBeforePitch, state: two}.run(t, h)
	on := two
	on.Bases[1] = runner("a9")
	checkAnnounced(t, "strikeout_artist, runner on", call{phase: hooks.PhaseOnEvent, state: on, event: k}.run(t, h), 1)

	away := hook(t, r, "strikeout_artist", "a1") // batting, not pitching
	if reqs := (call{phase: hooks.PhaseBeforePitch, state: two}).run(t, away); len(reqs) > 0 {
		t.Errorf("strikeout_artist while batting: %+v", reqs)
	}
}

func TestGrudgeHolderScenario(t *testing.T) {
	r := starters(t)
	h := hook(t, r, "grudge_holder", "h1")
	s := scene()
	s.BatterIdx[state.Away] = 2 // a3 at the plate
	hr := events.HomeRun{BatterID: "a3", Distance: 410, RBI: 1}
	reqs := call{phase: hooks.PhaseOnEvent, state: s, event: hr}.run(t, h)
	checkMods(t, "grudge_holder", reqs, want{mods.Player("a3"), "Contact", -15, mods.ThisGame}, want{mods.Player("a3"), "Power", -10, mods.ThisGame})
	for _, rq := range reqs {
		if rq.Kind == hooks.RequestModifier && rq.Modifier.Stacking != mods.Max {
			t.Errorf("stacking %v, want max", rq.Modifier.Stacking)
		}
	}
	checkAnnounced(t, "grudge_holder on the home run", reqs, 0)

	// Announced at a3's next plate appearance, once a game; not for a4.
	other := scene()
	other.BatterIdx[state.Away] = 3
	checkAnnounced(t, "grudge_holder, another batter", call{phase: hooks.PhasePlateAppearanceStart, state: other}.run(t, h), 0)
	checkAnnounced(t, "grudge_holder, a3 back up", call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h), 1)
	checkAnnounced(t, "grudge_holder, a3 again", call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h), 0)
	// A second home run: the same curse again (max stacking keeps it the
	// same), no second announcement.
	call{phase: hooks.PhaseOnEvent, state: s, event: hr}.run(t, h)
	checkAnnounced(t, "grudge_holder after a second home run", call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h), 0)

	// A home run off a different pitcher curses nobody.
	notPitching := hook(t, r, "grudge_holder", "a1")
	if reqs := (call{phase: hooks.PhaseOnEvent, state: s, event: hr}).run(t, notPitching); len(reqs) > 0 {
		t.Errorf("grudge_holder off another pitcher: %+v", reqs)
	}
}

func TestNightOwlScenario(t *testing.T) {
	r := starters(t)
	h := hook(t, r, "night_owl", "a1")
	sixth := scene()
	sixth.Inning = 6
	if reqs := (call{phase: hooks.PhasePlateAppearanceStart, state: sixth}).run(t, h); len(reqs) > 0 {
		t.Errorf("night_owl in the 6th: %+v", reqs)
	}
	// The boost every plate appearance from the 7th; the announcement once.
	for inning, n := range []int{7: 1, 9: 0} {
		if inning < 7 {
			continue
		}
		s := scene()
		s.Inning = inning
		reqs := call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h)
		checkMods(t, "night_owl", reqs, want{mods.Player("a1"), "Contact", 8, mods.ThisPA}, want{mods.Player("a1"), "Power", 5, mods.ThisPA})
		checkAnnounced(t, fmt.Sprintf("night_owl in the %d", inning), reqs, n)
	}
}

func TestBasesLoadedCalmScenario(t *testing.T) {
	r := starters(t)
	h := hook(t, r, "bases_loaded_calm", "h1")
	loaded := scene()
	loaded.Bases = [3]state.RunnerRef{runner("a7"), runner("a8"), runner("a9")}
	reqs := call{phase: hooks.PhaseBeforePitch, state: loaded}.run(t, h)
	checkMods(t, "bases_loaded_calm", reqs,
		want{mods.Player("h1"), "Composure", 12, mods.ThisPitch}, want{mods.Player("h1"), "Control", 5, mods.ThisPitch})
	checkAnnounced(t, "bases_loaded_calm, first", reqs, 1)
	checkAnnounced(t, "bases_loaded_calm, again", call{phase: hooks.PhaseBeforePitch, state: loaded}.run(t, h), 0)

	two := loaded
	two.Bases[2] = state.RunnerRef{}
	if reqs := (call{phase: hooks.PhaseBeforePitch, state: two}).run(t, h); len(reqs) > 0 {
		t.Errorf("bases_loaded_calm, two on: %+v", reqs)
	}
	if reqs := (call{phase: hooks.PhaseBeforePitch, state: loaded}).run(t, hook(t, r, "bases_loaded_calm", "a1")); len(reqs) > 0 {
		t.Errorf("bases_loaded_calm while batting: %+v", reqs)
	}
}

func TestMoonshotScenario(t *testing.T) {
	r := starters(t)
	s := scene()
	long := events.HomeRun{BatterID: "a1", Distance: 452, RBI: 1}
	fired := 0
	const n = 4000
	for seed := range uint64(n) {
		h := hook(t, r, "moonshot", "a1")
		reqs := call{phase: hooks.PhaseOnEvent, state: s, event: long, rng: seed}.run(t, h)
		if len(reqs) == 0 {
			continue
		}
		fired++
		var frenzy bool
		for _, rq := range reqs {
			frenzy = frenzy || rq.Kind == hooks.RequestEmit && rq.Emit.Subtype == "crowd_frenzy" && rq.Emit.NarrationKey == "custom.crowd_frenzy"
		}
		if !frenzy {
			t.Fatalf("no crowd_frenzy: %+v", reqs)
		}
		checkMods(t, "moonshot", reqs, want{mods.Side(state.Away), "Clutch", 5, mods.ThisInning})
		if a := announcements(reqs); len(a) != 1 || a[0].Importance != 2 {
			t.Fatalf("announcement %+v, want one of importance 2", a)
		}
	}
	if rate := float64(fired) / n; math.Abs(rate-0.25) > 0.02 {
		t.Errorf("fired on %.3f of long home runs, want 0.25", rate)
	}
	// Short of 440 ft: nothing, and no roll.
	short := long
	short.Distance = 439
	if reqs := (call{phase: hooks.PhaseOnEvent, state: s, event: short}).run(t, hook(t, r, "moonshot", "a1")); len(reqs) > 0 {
		t.Errorf("moonshot at 439 ft: %+v", reqs)
	}
}

// ---------------------------------------------------------------- in games

// allNine gives every starter to one player a side: abilities position
// players may roll go to different position players (rotating with the
// seed), pitcher-only ones to the pitcher. It returns the setup and who
// owns what.
func allNine(t testing.TB, r *abilities.Registry, seed uint64, debug bool) (engine.Setup, map[string][]domain.PlayerID) {
	t.Helper()
	s := enginetest.RandomSetup(seed, constants(t))
	s.Rules.DebugModifiers = debug
	position := r.Drawable(abilities.DrawPosition)
	owners := map[string][]domain.PlayerID{} // away owner, home owner
	for _, ts := range []*engine.TeamSnapshot{&s.Away, &s.Home} {
		var fielders []domain.PlayerID
		for _, slot := range ts.Lineup() {
			if slot.Position != domain.PosP {
				fielders = append(fielders, slot.PlayerID)
			}
		}
		k := 0
		for _, id := range starterIDs {
			owner := ts.Pitcher()
			if slices.Contains(position, id) {
				owner = fielders[(int(seed)+k)%len(fielders)]
				k++
			}
			*ts = withAbility(*ts, owner, id)
			owners[id] = append(owners[id], owner)
		}
	}
	hs, err := r.BuildRoster(s.Away, s.Home)
	if err != nil {
		t.Fatal(err)
	}
	s.Hooks = hs
	return s, owners
}

// Over 1,000 games with all nine abilities on both sides: each whose
// engine dependency is present fires, none announces more than 6 times a
// game per owner on average, Night Owl and Bases-Loaded Calm stay in
// their lanes, and Moonshot announces only with its frenzy.
func TestStartersInGames(t *testing.T) {
	if testing.Short() {
		t.Skip("1,000 games")
	}
	r := starters(t)
	const games = 1000
	announced, active := map[string]int{}, map[string]int{}
	for seed := uint64(1); seed <= games; seed++ {
		s, owners := allNine(t, r, seed, true)
		perOwner := map[string]int{}
		loadedBefore := false // the bases were loaded at the latest BeforePitch
		throwOver := false    // a pickoff throw (E2b.5) came between BeforePitch and the pitch
		var prev events.Event
		loaded := func(e events.Event) bool {
			return e.State.Bases[0] != "" && e.State.Bases[1] != "" && e.State.Bases[2] != ""
		}
		for _, ev := range enginetest.RunGame(t, s) {
			switch ev.Type {
			case events.TypePickoffAttempt:
				loadedBefore, throwOver = loaded(prev), true
			case events.TypePitch:
				if !throwOver {
					loadedBefore = loaded(prev)
				}
				throwOver = false
			}
			prev = ev
			for _, tag := range ev.Tags {
				if id, ok := strings.CutPrefix(tag, "ability_active:"); ok {
					active[id]++
				}
			}
			if ev.Debug != nil {
				for _, m := range ev.Debug.Modifiers {
					switch m.Source {
					case "ability:night_owl":
						if ev.State.Inning < 7 {
							t.Fatalf("seed %d: night_owl active in the %d", seed, ev.State.Inning)
						}
					case "ability:bases_loaded_calm":
						if !loadedBefore || !slices.Contains(owners["bases_loaded_calm"], ev.State.PitcherID) {
							t.Fatalf("seed %d, event %d: bases_loaded_calm without the bases loaded (%v)", seed, ev.Seq, ev.State.Bases)
						}
					}
				}
			}
			c, ok := ev.Payload.(events.Custom)
			if !ok || c.Subtype != "ability_triggered" {
				continue
			}
			at, err := events.ParseAbilityTriggered(c)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(owners[at.AbilityID], at.PlayerID) {
				t.Fatalf("seed %d: %s announced for %s, owners %v", seed, at.AbilityID, at.PlayerID, owners[at.AbilityID])
			}
			announced[at.AbilityID]++
			perOwner[at.AbilityID+":"+string(at.PlayerID)]++
			if at.AbilityID == "night_owl" && ev.State.Inning < 7 {
				t.Fatalf("seed %d: night_owl announced in the %d", seed, ev.State.Inning)
			}
		}
		for key, n := range perOwner {
			id, _, _ := strings.Cut(key, ":")
			if (id == "night_owl" || id == "bases_loaded_calm") && n > 1 {
				t.Fatalf("seed %d: %s announced %d times for one owner", seed, id, n)
			}
		}
	}
	// Speed Demon announces on steals (E2b.5) and Cannon Arm acts on
	// throws (E2b.4): neither exists yet. Speed Demon's BaseRunning still
	// counts on balls in play.
	for _, id := range []string{"bases_loaded_calm", "clutch_gene", "grudge_holder", "human_vacuum", "moonshot", "night_owl", "strikeout_artist"} {
		if announced[id] == 0 {
			t.Errorf("%s never announced in %d games", id, games)
		}
	}
	if active["speed_demon"] == 0 {
		t.Error("speed_demon never changed a roll")
	}
	for _, id := range starterIDs {
		if rate := float64(announced[id]) / (2 * games); rate > 6 {
			t.Errorf("%s: %.2f announcements per owner per game, want at most 6", id, rate)
		}
		t.Logf("%-18s %5.2f announcements, %6.2f active events per owner per game", id, float64(announced[id])/(2*games), float64(active[id])/(2*games))
	}
}

// Grudge Holder in real games: a batter who homers off the owner has the
// curse on every later swing, only that batter, and the announcement comes
// once, right before their next plate appearance.
func TestGrudgeHolderInGames(t *testing.T) {
	r := starters(t)
	homers, announced := 0, 0
	for seed := uint64(1); seed <= 200 && (homers < 5 || announced < 3); seed++ {
		base := enginetest.RandomSetup(seed, constants(t))
		base.Rules.DebugModifiers = true
		owner := base.Home.Pitcher()
		base.Home = withAbility(base.Home, owner, "grudge_holder")
		hs, err := r.BuildRoster(base.Away, base.Home)
		if err != nil {
			t.Fatal(err)
		}
		base.Hooks = hs
		evs := enginetest.RunGame(t, base)
		cursed := map[domain.PlayerID]bool{} // batter -> announced
		for i, ev := range evs {
			switch p := ev.Payload.(type) {
			case events.HomeRun:
				if ev.State.PitcherID == owner {
					homers++
					if _, ok := cursed[p.BatterID]; !ok {
						cursed[p.BatterID] = false
					}
				}
			case events.Pitch:
				// A bunt reads Bunting, not Contact (E2b.6).
				swung := !p.Bunt && (p.Result == events.ResultSwingingStrike || p.Result == events.ResultFoul || p.Result == events.ResultInPlay)
				_, isCursed := cursed[p.BatterID]
				hasCurse := false
				if ev.Debug != nil {
					for _, m := range ev.Debug.Modifiers {
						hasCurse = hasCurse || m.Source == "ability:grudge_holder" && m.Attr == "Contact"
					}
				}
				if hasCurse && !isCursed {
					t.Fatalf("seed %d: the curse on %s, who never homered off the owner", seed, p.BatterID)
				}
				contact := base.Away.Players[p.BatterID].Attrs.Get(domain.Contact)
				if isCursed && swung && contact > 1 && !hasCurse {
					t.Fatalf("seed %d, event %d: cursed %s swung without the curse", seed, ev.Seq, p.BatterID)
				}
			case events.Custom:
				at, err := events.ParseAbilityTriggered(p)
				if err != nil || at.AbilityID != "grudge_holder" {
					continue
				}
				announced++
				next := evs[i+1].Payload.(events.PlateAppearanceStart) // announced as the PA starts
				if done, ok := cursed[next.BatterID]; !ok || done {
					t.Fatalf("seed %d: announced for %s (cursed %v)", seed, next.BatterID, cursed)
				}
				cursed[next.BatterID] = true
			}
		}
	}
	if homers < 5 || announced < 3 {
		t.Errorf("%d home runs off the owner and %d announcements: too few to tell", homers, announced)
	}
}

// Moonshot procs on about 25% of home runs of 440 ft or more (± 5% over
// at least 400).
func TestMoonshotProcRate(t *testing.T) {
	if testing.Short() {
		t.Skip("thousands of games")
	}
	r := starters(t)
	qualifying, frenzies := 0, 0
	for seed := uint64(1); qualifying < 400; seed++ {
		s := enginetest.RandomSetup(seed, constants(t))
		for _, ts := range []*engine.TeamSnapshot{&s.Away, &s.Home} {
			for _, slot := range ts.Lineup() {
				*ts = withAbility(*ts, slot.PlayerID, "moonshot")
			}
		}
		hs, err := r.BuildRoster(s.Away, s.Home)
		if err != nil {
			t.Fatal(err)
		}
		s.Hooks = hs
		for _, ev := range enginetest.RunGame(t, s) {
			switch p := ev.Payload.(type) {
			case events.HomeRun:
				if p.Distance >= 440 {
					qualifying++
				}
			case events.Custom:
				if p.Subtype == "crowd_frenzy" {
					frenzies++
				}
			}
		}
	}
	if rate := float64(frenzies) / float64(qualifying); math.Abs(rate-0.25) > 0.05 {
		t.Errorf("%d frenzies on %d qualifying home runs (%.3f), want 0.25 ± 0.05", frenzies, qualifying, rate)
	}
}

// A game with all nine abilities is byte-identical across runs.
func TestStartersDeterminism(t *testing.T) {
	r := starters(t)
	for seed := uint64(1); seed <= 100; seed++ {
		a, _ := allNine(t, r, seed, false)
		b, _ := allNine(t, r, seed, false)
		if enginetest.Hash(enginetest.RunGame(t, a)) != enginetest.Hash(enginetest.RunGame(t, b)) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
	}
}

// Generated leagues: the configured shares within ± 3 points, pitchers
// with batter abilities as well as pitcher ones, nobody with a negative
// ability, and no position player with a pitcher-only one.
func TestGeneratedLeagueAbilities(t *testing.T) {
	r := starters(t)
	names, err := gen.LoadNames("../../content/names")
	if err != nil {
		t.Fatal(err)
	}
	cfg := gen.DefaultConfig(names)
	// Without this package's test fixtures (registry_test.go).
	cfg.Abilities.Pool = gen.AbilityPool{
		Position: onlyStarters(r.Drawable(abilities.DrawPosition)), Pitcher: onlyStarters(r.Drawable(abilities.DrawPitcher)),
	}
	pitcherOnly := []string{"bases_loaded_calm", "grudge_holder", "strikeout_artist"}
	positionOnly := []string{"cannon_arm", "human_vacuum", "speed_demon"}
	var counts [2][3]int // pitchers, position players × 0, 1, 2 abilities
	pitcherBatting := 0
	for seed := uint64(1); seed <= 60; seed++ {
		gl, err := gen.GenerateLeague(gen.LeagueOptions{Seed: seed, Teams: 30, Leagues: 2, DivisionsPerLeague: 3}, cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range gl.Players {
			kind, forbidden := 1, pitcherOnly
			if p.CanPitch() {
				kind, forbidden = 0, positionOnly
			}
			counts[kind][len(p.Abilities)]++
			for _, a := range p.Abilities {
				info, ok := r.Info(a.ID)
				if !ok || info.Polarity != "positive" || slices.Contains(forbidden, a.ID) || !slices.Contains(starterIDs, a.ID) {
					t.Fatalf("%s (pitcher %v) holds %s", p.ID, p.CanPitch(), a.ID)
				}
				if kind == 0 && info.Owner == abilities.OwnerBatter {
					pitcherBatting++
				}
			}
		}
	}
	for kind, c := range counts {
		n := float64(c[0] + c[1] + c[2])
		one, two := float64(c[1])/n, float64(c[2])/n
		if math.Abs(one-cfg.Abilities.One) > 0.03 || math.Abs(two-cfg.Abilities.Two) > 0.03 {
			t.Errorf("%s: one %.3f two %.3f of %.0f, want %.2f and %.2f ± 0.03", []string{"pitchers", "position players"}[kind], one, two, n, cfg.Abilities.One, cfg.Abilities.Two)
		}
	}
	if pitcherBatting == 0 {
		t.Error("no pitcher holds a batter ability")
	}
}
