package abilities_test

import (
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
)

// iceVeins is the test fixture code ability (not a shipped one): the
// pitcher gets +8 Composure on late, close pitches with runners on, and
// says so once a game.
type iceVeins struct {
	owner     domain.PlayerID
	announced bool
}

func (*iceVeins) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseBeforePitch} }
func (h *iceVeins) Handle(hc *hooks.Context) error {
	if !kit.OwnerIs(hc, h.owner, kit.RolePitcher) {
		return nil
	}
	env := mods.NewCondEnv(&hc.State, h.owner)
	if !env.State.IsLateAndClose || env.State.RunnersOn == 0 {
		return nil
	}
	hc.AddModifier(kit.SelfModifier("ice_veins:"+string(h.owner), "ability:ice_veins", h.owner, "Composure", mods.OpAdd, 8, mods.ThisPitch))
	if !h.announced {
		h.announced = true
		kit.Announce(hc, kit.Announcement{AbilityID: "ice_veins", Name: "Ice Veins", Version: "1.0.0", Owner: h.owner,
			Polarity: "positive", Trigger: "BeforePitch", NarrationKey: "ability.ice_veins.trigger"})
	}
	return nil
}

// panicky is a code ability that panics on its first pitch.
type panicky struct{}

func (panicky) Phases() []hooks.Phase       { return []hooks.Phase{hooks.PhaseBeforePitch} }
func (panicky) Handle(*hooks.Context) error { panic("broken ability") }

// listener uses OnEvent, so the registry must pass EventTypes through.
type listener struct{ n *int }

func (listener) Phases() []hooks.Phase            { return []hooks.Phase{hooks.PhaseOnEvent} }
func (listener) EventTypes() []string             { return []string{"home_run"} }
func (l listener) Handle(hc *hooks.Context) error { *l.n++; return nil }

var homeRunsHeard int

func meta(name string) abilities.Meta {
	return abilities.Meta{Name: name, Description: "A test ability.", Faction: "unaffiliated", Origin: "Made for a test.",
		Version: "1.0.0", Owner: abilities.OwnerPitcher}
}

func init() {
	abilities.Register("ice_veins", func(owner domain.PlayerID, _ int, _ map[string]any, _ kit.Scaled) (abilities.CodeHook, error) {
		return &iceVeins{owner: owner}, nil
	}, meta("Ice Veins"))
	abilities.Register("panicky", func(domain.PlayerID, int, map[string]any, kit.Scaled) (abilities.CodeHook, error) {
		return panicky{}, nil
	}, meta("Panicky"))
	abilities.Register("listener", func(domain.PlayerID, int, map[string]any, kit.Scaled) (abilities.CodeHook, error) {
		return listener{n: &homeRunsHeard}, nil
	}, meta("Listener"))
}

// withAbility gives one player an ability in a copy of a team.
func withAbility(ts engine.TeamSnapshot, id domain.PlayerID, ability string) engine.TeamSnapshot {
	players := make(map[domain.PlayerID]domain.Player, len(ts.Players))
	for k, p := range ts.Players {
		players[k] = p.Clone()
	}
	p := players[id]
	p.Abilities = append(p.Abilities, domain.AbilityRef{ID: ability})
	players[id] = p
	ts.Players = players
	return ts
}

func registry(t *testing.T) *abilities.Registry {
	t.Helper()
	r, err := abilities.NewRegistry(plan(t))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRegisterRules(t *testing.T) {
	mustPanic := func(name string, f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s: no panic", name)
			}
		}()
		f()
	}
	noop := func(domain.PlayerID, int, map[string]any, kit.Scaled) (abilities.CodeHook, error) {
		return panicky{}, nil
	}
	mustPanic("duplicate", func() { abilities.Register("ice_veins", noop, meta("Again")) })
	bad := meta("Bad")
	bad.Faction = "Pepsi"
	mustPanic("bad faction", func() { abilities.Register("bad_faction", noop, bad) })
	mustPanic("bad id", func() { abilities.Register("Bad-ID", noop, meta("X")) })

	// A data ability with a code ability's ID: the registry refuses.
	c, err := load(strings.Replace(valid, "id: x", "id: ice_veins", 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := abilities.NewRegistry(c); err == nil || !strings.Contains(err.Error(), "ice_veins") {
		t.Errorf("collision: %v", err)
	}
}

func TestRegistrySpecsAndInfo(t *testing.T) {
	r := registry(t)
	if ids := r.IDs(); !slices.Contains(ids, "ice_veins") || !slices.Contains(ids, "clutch_gene") {
		t.Errorf("ids %v", ids)
	}
	spec, def, err := r.Spec(domain.AbilityRef{ID: "ice_veins"}, "p_9", state.Home)
	if err != nil || def != nil || spec.ID != "ability:ice_veins:p_9" || spec.Factory != "abilities.code.ice_veins" ||
		spec.Version != "1.0.0" || spec.Kind != hooks.KindAbility || spec.Priority != 100 {
		t.Errorf("code spec %+v %s %v", spec, def, err)
	}
	if spec, def, err := r.Spec(domain.AbilityRef{ID: "clutch_gene"}, "p_1", state.Away); err != nil || def == nil || spec.Factory != abilities.DataFactory {
		t.Errorf("data spec %+v %v", spec, err)
	}
	if _, _, err := r.Spec(domain.AbilityRef{ID: "telekinesis"}, "p_4", 0); err == nil ||
		!strings.Contains(err.Error(), "p_4") || !strings.Contains(err.Error(), "telekinesis") {
		t.Errorf("unknown: %v", err)
	}
	if i, ok := r.Info("ice_veins"); !ok || i.Kind != abilities.KindCode || i.Name != "Ice Veins" || !slices.Equal(i.DrawFor, []string{"pitcher"}) {
		t.Errorf("code info %+v", i)
	}
	if i, ok := r.Info("clutch_gene"); !ok || i.Kind != abilities.KindData || i.Version != "1" {
		t.Errorf("data info %+v", i)
	}
}

// A roster with ice_veins: its hook is ability:ice_veins:<player>, its
// events say ability:ice_veins, and it only boosts late, close pitches by
// its owner with runners on.
func TestIceVeinsInAGame(t *testing.T) {
	r := registry(t)
	boosted, announced := 0, 0
	for seed := uint64(1); seed <= 40; seed++ {
		s := enginetest.RandomSetup(seed, constants(t))
		owner := s.Home.Pitcher()
		s.Home = withAbility(s.Home, owner, "ice_veins")
		s.Rules.DebugModifiers = true
		hs, err := r.BuildRoster(s.Away, s.Home)
		if err != nil {
			t.Fatal(err)
		}
		if len(hs) != 1 || hs[0].ID() != "ability:ice_veins:"+string(owner) {
			t.Fatalf("hooks %v", hs)
		}
		s.Hooks = hs
		for _, ev := range enginetest.RunGame(t, s) {
			if ev.Debug != nil {
				boosted++
				m := ev.Debug.Modifiers[0]
				if m.Source != "ability:ice_veins" || m.Attr != "Composure" || ev.State.PitcherID != owner || ev.State.Inning < 7 {
					t.Fatalf("seed %d: boost %+v in the %d by %s", seed, m, ev.State.Inning, ev.State.PitcherID)
				}
			}
			if ev.Type == events.TypeCustom {
				announced++
				if ev.Source != "ability:ice_veins" {
					t.Fatalf("source %s", ev.Source)
				}
			}
		}
	}
	if boosted == 0 || announced == 0 {
		t.Errorf("never fired: %d boosts, %d announcements", boosted, announced)
	}
}

// A code ability that panics is switched off; the game still finishes.
// OnEvent code abilities get their events.
func TestCodeAbilityFailuresAndEvents(t *testing.T) {
	r := registry(t)
	s := enginetest.RandomSetup(3, constants(t))
	s.Away = withAbility(s.Away, s.Away.Pitcher(), "panicky")
	s.Home = withAbility(s.Home, s.Home.Pitcher(), "listener")
	hs, err := r.BuildRoster(s.Away, s.Home)
	if err != nil {
		t.Fatal(err)
	}
	s.Hooks = hs
	g, err := engine.New(s)
	if err != nil {
		t.Fatal(err)
	}
	homeRunsHeard = 0
	var evs []events.Event
	for {
		batch, err := g.Next()
		if err != nil {
			break
		}
		evs = append(evs, batch...)
	}
	if evs[len(evs)-1].Type != events.TypeGameEnd {
		t.Fatal("the game didn't finish")
	}
	d := g.Diagnostics()
	if len(d) != 1 || !d[0].Panic || !strings.HasPrefix(d[0].HookID, "ability:panicky:") {
		t.Errorf("diagnostics %+v", d)
	}
	hrs := 0
	for _, ev := range evs {
		if ev.Type == events.TypeHomeRun {
			hrs++
		}
	}
	if homeRunsHeard != hrs {
		t.Errorf("listener heard %d of %d home runs", homeRunsHeard, hrs)
	}
}

// An unknown ability on a roster fails, naming the player and the ability.
func TestPlanRosterUnknownAbility(t *testing.T) {
	s := enginetest.RandomSetup(1, constants(t))
	p := s.Away.Lineup()[2].PlayerID
	s.Away = withAbility(s.Away, p, "telekinesis")
	_, _, err := registry(t).PlanRoster(s.Away, s.Home)
	if err == nil || !strings.Contains(err.Error(), string(p)) || !strings.Contains(err.Error(), "telekinesis") {
		t.Errorf("err %v", err)
	}
}
