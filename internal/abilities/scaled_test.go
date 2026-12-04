package abilities_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/abilities/code"
	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
)

// The scaled abilities (E24.4).
var scaledIDs = []string{"captain", "huddle_up", "second_wind", "workhorse"}

// scaledHook builds owner's copy of an ability with the owner's
// Leadership, Stamina and Durability in the build env, as a game does.
func scaledHook(t *testing.T, r *abilities.Registry, id string, owner domain.PlayerID, s kit.Scaled) hooks.Hook {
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
	var a domain.Attributes
	a.Set(domain.Leadership, s.Leadership)
	a.Set(domain.Stamina, s.Stamina)
	a.Set(domain.Durability, s.Durability)
	hs, err := hooks.BuildAll(m, hooks.BuildEnv{Definitions: defs, Attrs: map[domain.PlayerID]domain.Attributes{owner: a}})
	if err != nil {
		t.Fatal(err)
	}
	return hs[0]
}

func TestScaledAbilitiesLoad(t *testing.T) {
	r := starters(t)
	want := map[string][]string{"captain": {"Leadership"}, "huddle_up": {"Leadership"}, "workhorse": {"Stamina"}, "second_wind": {"Durability"}}
	// Batch 1 (E24.5).
	for _, id := range []string{"rally_cry", "field_general", "victory_lap", "team_first"} {
		want[id] = []string{"Leadership"}
	}
	for _, id := range []string{"diesel", "bottomless_refill", "full_tank", "overtime"} {
		want[id] = []string{"Stamina"}
	}
	for _, id := range []string{"thick_skin", "short_memory", "dust_off", "back_up_again"} {
		want[id] = []string{"Durability"}
	}
	shipped := append(repoCatalog(t).IDs(), code.Shipped...) // not the tests' own code abilities
	for _, id := range shipped {
		got := r.ScalesWith(id)
		if !slices.Equal(got, want[id]) {
			t.Errorf("%s scales with %v, want %v", id, got, want[id])
		}
	}
	for _, id := range scaledIDs {
		info, ok := r.Info(id)
		if !ok || info.Polarity != "positive" {
			t.Errorf("%s: %+v %v", id, info, ok)
		}
	}
	if got := r.ScalesWith("nope"); got != nil {
		t.Errorf("unknown: %v", got)
	}
}

// A scaled data ability needs its owner's attributes.
func TestScaledAbilityNeedsAttributes(t *testing.T) {
	r := starters(t)
	spec, def, err := r.Spec(domain.AbilityRef{ID: "workhorse"}, "h1", state.Home)
	if err != nil {
		t.Fatal(err)
	}
	spec.DefinitionHash, _ = hooks.DefinitionHash(def)
	m, _ := hooks.NewManifest([]hooks.Spec{spec})
	_, err = hooks.BuildAll(m, hooks.BuildEnv{Definitions: map[string]json.RawMessage{spec.Definition: def}})
	if err == nil || !strings.Contains(err.Error(), "workhorse: no setup attributes for h1") {
		t.Fatalf("err %v", err)
	}
}

// A Stamina-45 Workhorse fires twice (45/20) in five PAs that start with a
// runner on third, and the third has no Control modifier.
func TestWorkhorseScenario(t *testing.T) {
	h := scaledHook(t, starters(t), "workhorse", "h1", kit.Scaled{Stamina: 45})
	s := scene()
	s.Bases[2] = runner("a2")
	fired := 0
	for pa := 1; pa <= 5; pa++ {
		s.BatterIdx[state.Away] = pa
		reqs := call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h)
		if pa <= 2 {
			checkMods(t, "workhorse", reqs, want{mods.Player("h1"), "Control", 8, mods.ThisPA})
			checkAnnounced(t, "workhorse", reqs, 1)
			fired++
		} else {
			checkMods(t, "workhorse", reqs)
			checkAnnounced(t, "workhorse", reqs, 0)
		}
	}
	// The fixed amount still shows in the payload.
	h2 := scaledHook(t, starters(t), "workhorse", "h1", kit.Scaled{Stamina: 45})
	at := payload(t, call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h2))
	if len(at.Effects) != 1 || at.Effects[0].Amount != 8 || at.Effects[0].Scaled {
		t.Errorf("fixed payload %+v", at.Effects)
	}
	// No runner on third: nothing.
	s.Bases[2] = state.RunnerRef{}
	h3 := scaledHook(t, starters(t), "workhorse", "h1", kit.Scaled{Stamina: 100})
	checkMods(t, "workhorse", call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h3))
}

// A Durability-30 Second Wind batter (once a game) gets +8 Contact only in
// the plate appearance right after their first strikeout.
func TestSecondWindScenario(t *testing.T) {
	h := scaledHook(t, starters(t), "second_wind", "a3", kit.Scaled{Durability: 30})
	s := scene()
	s.BatterIdx[state.Away] = 2 // a3 bats
	pa := func() []hooks.Request { return call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h) }
	strikeout := func(batter domain.PlayerID) {
		call{phase: hooks.PhaseOnEvent, state: s, event: events.Strikeout{BatterID: batter, PitcherID: "h1"}}.run(t, h)
	}
	checkMods(t, "second_wind", pa()) // not armed
	strikeout("a4")                   // someone else's: doesn't arm it
	checkMods(t, "second_wind", pa())
	strikeout("a3")
	checkMods(t, "second_wind", pa(), want{mods.Player("a3"), "Contact", 8, mods.ThisPA})
	checkMods(t, "second_wind", pa()) // fired: disarmed
	strikeout("a3")                   // the second strikeout: the limit is used up
	checkMods(t, "second_wind", pa())

	// Durability 50: twice a game (50/25).
	h = scaledHook(t, starters(t), "second_wind", "a3", kit.Scaled{Durability: 50})
	fires := 0
	for range 3 {
		strikeout("a3")
		fires += len(announcements(pa()))
	}
	if fires != 2 {
		t.Errorf("Durability 50: %d fires in three tries, want 2", fires)
	}
}

// payload parses the one ability_triggered request.
func payload(t *testing.T, reqs []hooks.Request) events.AbilityTriggered {
	t.Helper()
	an := announcements(reqs)
	if len(an) != 1 {
		t.Fatalf("%d announcements", len(an))
	}
	at, err := events.ParseAbilityTriggered(events.Custom{Subtype: an[0].Subtype, Fields: an[0].Payload})
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// A Leadership-80 Captain on second gives the batter +6 Contact for the
// plate appearance, and the payload hides the amount.
func TestCaptainScenario(t *testing.T) {
	h := scaledHook(t, starters(t), "captain", "a1", kit.Scaled{Leadership: 80})
	s := scene()
	s.BatterIdx[state.Away] = 1 // a2 bats
	s.Bases[1] = runner("a1")
	reqs := call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h)
	checkMods(t, "captain", reqs, want{mods.Side(state.Away), "Contact", 6, mods.ThisPA})

	// Through the engine's modifier table: the batter's Contact is +6.
	table := mods.NewTable(nil, nil, nil)
	for i, r := range reqs {
		if r.Kind == hooks.RequestModifier {
			if err := table.Add(r.Modifier, "ability:captain", int64(i)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := table.Attr(mods.Ref{ID: "a2", Side: state.Away, Slot: -1}, domain.Contact, 50); got != 56 {
		t.Errorf("a2 Contact %v, want 56", got)
	}

	// The announcement: scaled, no amount, in the payload's JSON too.
	at := payload(t, reqs)
	if len(at.Effects) != 1 || !at.Effects[0].Scaled || at.Effects[0].Amount != 0 {
		t.Errorf("payload effects %+v", at.Effects)
	}
	raw, _ := json.Marshal(announcements(reqs)[0].Payload)
	if strings.Contains(string(raw), `"amount"`) || !strings.Contains(string(raw), `"scaled":true`) {
		t.Errorf("payload JSON %s", raw)
	}

	// The owner at the plate gets nothing; not on base, nothing.
	s.Bases[1] = state.RunnerRef{}
	s.BatterIdx[state.Away] = 0
	checkMods(t, "captain", call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h))

	// The scale: Leadership 1 -> +2, 100 -> +8.
	for _, c := range []struct{ lead, amount int }{{1, 2}, {65, 3}, {100, 8}} {
		hc := scaledHook(t, starters(t), "captain", "a1", kit.Scaled{Leadership: c.lead})
		s := scene()
		s.BatterIdx[state.Away] = 1
		s.Bases[0] = runner("a1")
		checkMods(t, "captain", call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, hc),
			want{mods.Side(state.Away), "Contact", float64(c.amount), mods.ThisPA})
	}
}

// Huddle Up: after a home run off the owner, the fielders get Range and
// Hands until the half-inning ends; Leadership 70 means +4, twice a game.
func TestHuddleUpScenario(t *testing.T) {
	h := scaledHook(t, starters(t), "huddle_up", "h1", kit.Scaled{Leadership: 70})
	s := scene()
	hr := func() []hooks.Request {
		return call{phase: hooks.PhaseOnEvent, state: s, event: events.HomeRun{BatterID: "a4", Distance: 410}}.run(t, h)
	}
	reqs := hr()
	checkMods(t, "huddle_up", reqs, want{mods.Side(state.Home), "Range", 4, mods.ThisInning}, want{mods.Side(state.Home), "Hands", 4, mods.ThisInning})
	at := payload(t, reqs)
	if len(at.Effects) != 2 || !at.Effects[0].Scaled || !at.Effects[1].Scaled {
		t.Errorf("payload %+v", at.Effects)
	}
	table := mods.NewTable(nil, nil, nil)
	for i, r := range reqs {
		if r.Kind != hooks.RequestModifier {
			continue
		}
		if err := table.Add(r.Modifier, "ability:huddle_up", int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	ss := mods.Ref{ID: "h6", Side: state.Home, Slot: -1}
	table.Expire(mods.DurPitch)
	table.Expire(mods.DurPA)
	if got := table.Attr(ss, domain.Range, 50); got != 54 {
		t.Errorf("after the plate appearance: Range %v, want 54", got)
	}
	table.Expire(mods.DurInning)
	if got := table.Attr(ss, domain.Range, 50); got != 50 {
		t.Errorf("after the half-inning: Range %v, want 50", got)
	}
	checkMods(t, "huddle_up", hr(), want{mods.Side(state.Home), "Range", 4, mods.ThisInning}, want{mods.Side(state.Home), "Hands", 4, mods.ThisInning})
	checkMods(t, "huddle_up", hr()) // Leadership 70 / 30: twice

	// A home run off the other pitcher: nothing.
	h = scaledHook(t, starters(t), "huddle_up", "a1", kit.Scaled{Leadership: 70})
	checkMods(t, "huddle_up", call{phase: hooks.PhaseOnEvent, state: s, event: events.HomeRun{BatterID: "a4"}}.run(t, h))
}

// workhorseCode is a test-only code ability (not shipped) built from the
// kit helpers: the pitcher gets Control scaled by Leadership, at most
// Stamina/20 times a game.
type workhorseCode struct {
	owner  domain.PlayerID
	amount int
	limit  kit.Limiter
}

func (*workhorseCode) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhasePlateAppearanceStart} }
func (h *workhorseCode) Handle(hc *hooks.Context) error {
	if !kit.OwnerIs(hc, h.owner, kit.RolePitcher) || !h.limit.Take() {
		return nil
	}
	hc.AddModifier(kit.SelfModifier("test_scaled:"+string(h.owner), "ability:test_scaled", h.owner, "Control", mods.OpAdd, float64(h.amount), mods.ThisPA))
	return nil
}

func init() {
	m := meta("Test Scaled")
	m.ScalesWith = []string{"Stamina", "Leadership"}
	abilities.Register("test_scaled", func(owner domain.PlayerID, _ int, _ map[string]any, s kit.Scaled) (abilities.CodeHook, error) {
		amount := kit.AmountFrom{Attr: "Leadership", Per: 10, Min: 1, Max: 5}
		limit := kit.LimitFrom{Attr: "Stamina", Per: 20, Min: 1}
		if err := errors.Join(amount.Validate(), limit.Validate()); err != nil {
			return nil, err
		}
		return &workhorseCode{owner: owner, amount: amount.Amount(s), limit: kit.Limiter{Max: limit.Limit(s)}}, nil
	}, m)
}

// The kit helpers in a code ability: Stamina 60 -> 3 fires, Leadership 80
// -> +3 each.
func TestScaledCodeAbility(t *testing.T) {
	r := starters(t)
	if got := r.ScalesWith("test_scaled"); !slices.Equal(got, []string{"Leadership", "Stamina"}) {
		t.Errorf("ScalesWith %v", got)
	}
	h := scaledHook(t, r, "test_scaled", "h1", kit.Scaled{Stamina: 60, Leadership: 80})
	s := scene()
	fires := 0
	for range 5 {
		reqs := call{phase: hooks.PhasePlateAppearanceStart, state: s}.run(t, h)
		for _, q := range reqs {
			if q.Kind == hooks.RequestModifier {
				fires++
				if q.Modifier.Amount != 3 {
					t.Errorf("amount %v, want 3", q.Modifier.Amount)
				}
			}
		}
	}
	if fires != 3 {
		t.Errorf("%d fires, want 3", fires)
	}
	// Without the owner's attributes it can't be built.
	spec, _, _ := r.Spec(domain.AbilityRef{ID: "test_scaled"}, "h1", state.Home)
	man, _ := hooks.NewManifest([]hooks.Spec{spec})
	if _, err := hooks.BuildAll(man, hooks.BuildEnv{}); err == nil || !strings.Contains(err.Error(), "no setup attributes for h1") {
		t.Errorf("err %v", err)
	}
	// Only the three ability-only attributes.
	defer func() {
		if recover() == nil {
			t.Error("ScalesWith Contact registered")
		}
	}()
	bad := meta("Bad Scale")
	bad.ScalesWith = []string{"Contact"}
	abilities.Register("bad_scale", func(domain.PlayerID, int, map[string]any, kit.Scaled) (abilities.CodeHook, error) {
		return panicky{}, nil
	}, bad)
}
