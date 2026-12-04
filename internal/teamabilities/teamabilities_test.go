package teamabilities_test

import (
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	engmods "baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/teamabilities"
)

// spiteMeta is a test team ability: +5 Contact for the team, in games
// against params.against only, announced before first pitch.
var spiteMeta = teamabilities.Meta{
	Name: "Spite", Description: "Plays harder against the {opponent}.", Family: "Grudge",
	Faction: "Accord League", Origin: "Test data.", Version: "1", Announce: teamabilities.AnnouncePregame,
	AppliesTo: func(params map[string]any, opponent domain.TeamID) bool {
		against, _ := params["against"].(string)
		return string(opponent) == against
	},
}

type spite struct{ teamabilities.Base }

func (*spite) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseInningStart} }
func (s *spite) Handle(hc *hooks.Context) error {
	s.Start(hc)
	return nil
}

// sparkMeta announces the first time its team trails.
var sparkMeta = teamabilities.Meta{
	Name: "Spark", Description: "Something extra when behind.", Family: "Underdog",
	Faction: "Accord League", Origin: "Test data.", Version: "2", Announce: teamabilities.AnnounceFirstTrigger, Importance: 2,
}

type spark struct{ teamabilities.Base }

func (*spark) Phases() []hooks.Phase {
	return []hooks.Phase{hooks.PhaseInningStart, hooks.PhaseBeforePitch}
}
func (s *spark) Handle(hc *hooks.Context) error {
	if s.Start(hc) {
		return nil
	}
	diff := hc.State.Score[s.Side] - hc.State.Score[1-s.Side]
	s.FirstTrigger(hc, diff < 0)
	return nil
}

func init() {
	teamabilities.Register("test_spite", func(team domain.TeamID, side int, _ map[string]any) (teamabilities.TeamHook, error) {
		return &spite{Base: teamabilities.Base{ID: "test_spite", Meta: spiteMeta, Team: team, Side: side, Modifiers: []engmods.Modifier{
			teamabilities.TeamModifier("test_spite.contact", teamabilities.Source("test_spite"), side, "Contact", 5, ""),
		}}}, nil
	}, spiteMeta)
	teamabilities.Register("test_spark", func(team domain.TeamID, side int, _ map[string]any) (teamabilities.TeamHook, error) {
		return &spark{Base: teamabilities.Base{ID: "test_spark", Meta: sparkMeta, Team: team, Side: side}}, nil
	}, sparkMeta)
	teamabilities.RegisterAwarder("test_last", func(in teamabilities.AwardInput) []teamabilities.Grant {
		if in.Last == "" {
			return nil
		}
		return []teamabilities.Grant{{AbilityID: "test_spark", TeamID: in.Last, Source: "last_place"}}
	})
	teamabilities.RegisterAwarder("test_runner_up", func(in teamabilities.AwardInput) []teamabilities.Grant {
		if in.RunnerUp == "" {
			return nil
		}
		return []teamabilities.Grant{{AbilityID: "test_spite", TeamID: in.RunnerUp, Source: "runner_up",
			Params: map[string]any{"against": string(in.Champion), "roll": in.RNG.IntN(1000)}}}
	})
}

func TestPlan(t *testing.T) {
	grants := []teamabilities.Grant{
		{AbilityID: "test_spite", TeamID: "B", Params: map[string]any{"against": "A"}, Source: "runner_up"},
		{AbilityID: "test_spark", TeamID: "C", Source: "last_place"},
	}
	specs, err := teamabilities.Plan(grants, "A", "B")
	if err != nil || len(specs) != 1 {
		t.Fatalf("A at B: %+v %v", specs, err)
	}
	s := specs[0]
	if s.ID != "team:test_spite:B" || s.Kind != hooks.KindTeam || s.Factory != "teamabilities.test_spite" || s.Version != "1" ||
		s.Priority != 90 || s.Params["team"] != "B" || s.Params["side"] != 1 {
		t.Errorf("spec %+v", s)
	}
	if specs, _ := teamabilities.Plan(grants, "B", "D"); len(specs) != 0 {
		t.Errorf("B vs D: spite applies only against A: %+v", specs)
	}
	if specs, _ := teamabilities.Plan(grants, "C", "D"); len(specs) != 1 || specs[0].Params["side"] != 0 {
		t.Errorf("C at D: %+v", specs)
	}
	hs, err := teamabilities.BuildHooks(grants, "A", "B")
	if err != nil || len(hs) != 1 || hs[0].ID() != "team:test_spite:B" || hs[0].(hooks.SourceHook).Source() != "team:test_spite" {
		t.Fatalf("hooks %v %v", hs, err)
	}
	if _, err := teamabilities.Plan([]teamabilities.Grant{{AbilityID: "nope", TeamID: "A", Source: "x"}}, "A", "B"); err == nil {
		t.Error("an unknown ability planned")
	}
}

func TestValidate(t *testing.T) {
	ok := []teamabilities.Grant{{AbilityID: "test_spark", TeamID: "A", Source: "last_place"}}
	if err := teamabilities.Validate(ok, []domain.TeamID{"A", "B"}); err != nil {
		t.Fatal(err)
	}
	bad := []teamabilities.Grant{
		{AbilityID: "nope", TeamID: "A", Source: "x"},
		{AbilityID: "test_spark", TeamID: "Z", Source: "x"},
		{AbilityID: "test_spark", TeamID: "Z", Source: ""},
	}
	err := teamabilities.Validate(bad, []domain.TeamID{"A", "B"})
	for _, want := range []string{"unknown team ability \"nope\"", "team \"Z\" isn't in the league", "granted to Z twice", "source is required"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q in %v", want, err)
		}
	}
}

// run calls a hook at a phase with a state and returns what it emitted.
func run(t *testing.T, h hooks.Hook, phase hooks.Phase, st state.GameState) (emitted []hooks.CustomEvent, modifiers int) {
	t.Helper()
	hc := &hooks.Context{Phase: phase, State: st}
	if err := h.Handle(hc); err != nil {
		t.Fatal(err)
	}
	for _, r := range hc.Requests() {
		switch r.Kind {
		case hooks.RequestEmit:
			emitted = append(emitted, r.Emit)
		case hooks.RequestModifier:
			modifiers++
		}
	}
	return emitted, modifiers
}

func TestPregameAndFirstTrigger(t *testing.T) {
	hs, err := teamabilities.BuildHooks([]teamabilities.Grant{
		{AbilityID: "test_spite", TeamID: "B", Params: map[string]any{"against": "A"}, Source: "runner_up"},
		{AbilityID: "test_spark", TeamID: "A", Source: "last_place"},
	}, "A", "B")
	if err != nil {
		t.Fatal(err)
	}
	spark, spite := hs[0], hs[1] // team order: A, B
	top1 := state.GameState{Inning: 1, Half: events.Top}
	em, mods := run(t, spite, hooks.PhaseInningStart, top1)
	if len(em) != 1 || mods != 1 || em[0].Subtype != "team_ability_active" || em[0].NarrationKey != "team_ability.test_spite.active" ||
		!slices.Equal(em[0].Tags, []string{"team_ability", "team_ability:test_spite"}) {
		t.Fatalf("pregame %+v %d", em, mods)
	}
	if em[0].Payload["teamId"] != "B" || em[0].Payload["side"] != "home" || em[0].Payload["trigger"] != "pregame" || em[0].Payload["family"] != "Grudge" {
		t.Errorf("payload %v", em[0].Payload)
	}
	if em, mods := run(t, spite, hooks.PhaseInningStart, state.GameState{Inning: 2, Half: events.Top}); len(em) != 0 || mods != 0 {
		t.Error("announced twice")
	}

	if em, _ := run(t, spark, hooks.PhaseInningStart, top1); len(em) != 0 {
		t.Error("a first_trigger ability announced pregame")
	}
	level := state.GameState{Inning: 1, Half: events.Top}
	if em, _ := run(t, spark, hooks.PhaseBeforePitch, level); len(em) != 0 {
		t.Error("announced while level")
	}
	behind := state.GameState{Inning: 3, Half: events.Bottom}
	behind.Score[1] = 2
	em, _ = run(t, spark, hooks.PhaseBeforePitch, behind)
	if len(em) != 1 || em[0].Payload["trigger"] != "first_trigger" || em[0].Importance != 2 {
		t.Fatalf("first trigger %+v", em)
	}
	if em, _ := run(t, spark, hooks.PhaseBeforePitch, behind); len(em) != 0 {
		t.Error("announced twice")
	}
}

func TestAward(t *testing.T) {
	in := teamabilities.AwardInput{Closed: 4, Champion: "A", RunnerUp: "B", Last: "F"}
	a := teamabilities.Award(in, 99)
	b := teamabilities.Award(in, 99)
	// The real Grudge (E21.4) and Underdog (E21.5) award too: sorted by
	// team, then ability.
	if len(a) != 4 || a[0].AbilityID != "grudge" || a[1].AbilityID != "test_spite" || a[1].TeamID != "B" ||
		a[2].Source != "last_place" || a[3].AbilityID != "test_spark" || a[3].TeamID != "F" || a[1].Params["against"] != "A" {
		t.Fatalf("grants %+v", a)
	}
	if a[1].Params["roll"] != b[1].Params["roll"] {
		t.Error("not deterministic")
	}
	if c := teamabilities.Award(in, 100); c[1].Params["roll"] == a[1].Params["roll"] && c[1].Params["roll"] == teamabilities.Award(in, 101)[1].Params["roll"] {
		t.Error("the next season's seed doesn't reach the awarder's stream")
	}
	if len(teamabilities.Award(teamabilities.AwardInput{Closed: 1}, 1)) != 0 {
		t.Error("grants without results")
	}
}
