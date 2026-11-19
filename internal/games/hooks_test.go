package games_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/games"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/runner"
)

// chatty is a test hook that does a bit of everything the engine lets
// hooks do, so a replay that rebuilt it differently would show: it rolls
// its own RNG, emits custom events, sets flags and adds modifiers, with
// amounts from its params and its stored definition.
type chatty struct {
	id     string
	prio   int
	boost  float64 // from the definition
	chance float64 // from the params
}

func (c chatty) ID() string { return c.id }
func (c chatty) Phases() []hooks.Phase {
	return []hooks.Phase{hooks.PhaseInningStart, hooks.PhaseOnEvent}
}
func (c chatty) EventTypes() []string { return []string{"strikeout", "home_run"} }
func (c chatty) Priority() int        { return c.prio }
func (c chatty) Version() string      { return "1.0.0" }
func (c chatty) Handle(hc *hooks.Context) error {
	if hc.RNG.Float64() >= c.chance {
		return nil
	}
	if hc.Phase == hooks.PhaseInningStart {
		hc.AddModifier(mods.Modifier{ID: "boost", Target: mods.Target{Who: mods.Side(hc.Actors.Batting), Attr: "Power"},
			Op: mods.OpAdd, Amount: c.boost, Duration: mods.ThisInning})
		return nil
	}
	n, _ := hc.State.Flags[c.id+"/n"].(float64)
	hc.SetFlag("n", n+1)
	hc.Emit(hooks.CustomEvent{Subtype: "crowd_frenzy", Payload: map[string]any{"n": n + 1}})
	return nil
}

type chattyDef struct {
	Boost float64 `json:"boost"`
}

func newChatty(s hooks.Spec, def chattyDef) chatty {
	chance, _ := s.Params["chance"].(float64)
	return chatty{id: s.ID, prio: s.Priority, boost: def.Boost, chance: chance}
}

func init() {
	hooks.Register("test.games.chatty", "1.0.0", func(s hooks.Spec, env hooks.BuildEnv) (hooks.Hook, error) {
		raw, err := env.Definition(s)
		if err != nil {
			return nil, err
		}
		var def chattyDef
		if err := json.Unmarshal(raw, &def); err != nil {
			return nil, err
		}
		return newChatty(s, def), nil
	})
}

// planner gives every game one chatty hook, with a definition it can
// change between games.
type planner struct{ boost float64 }

func (p *planner) PlanHooks(games.Snapshot) ([]hooks.Spec, map[string]json.RawMessage, error) {
	def, _ := json.Marshal(chattyDef{Boost: p.boost})
	return []hooks.Spec{{
		ID: "debug:chatty", Kind: hooks.KindDebug, Factory: "test.games.chatty", Version: "1.0.0", Priority: 50,
		Definition: "debug:chatty", Params: map[string]any{"chance": 0.7},
	}}, map[string]json.RawMessage{"debug:chatty": def}, nil
}

func withPlanner(t *testing.T, p *planner) *env {
	e := newEnv(t, 5)
	e.svc.Builder.Planner = p
	return e
}

// The planned hooks are stored, and a game killed mid-way recovers to
// exactly the uninterrupted run, hooks and all, even after the content
// they were built from changed.
func TestRecoverRebuildsHooks(t *testing.T) {
	p := &planner{boost: 15}
	e := withPlanner(t, p)
	ref := e.crashed(t, "EX-H", 42, 250)
	if n := countCustom(ref); n == 0 {
		t.Fatal("the reference run has no custom events: the hook isn't running")
	}
	g := status(t, e.st, "EX-H")
	m, err := hooks.ParseManifest(g.Hooks)
	if err != nil || len(m.Hooks) != 1 || m.Hooks[0].Version != "1.0.0" || !strings.HasPrefix(m.Hooks[0].DefinitionHash, "sha256:") {
		t.Fatalf("games.hooks %s (%v)", g.Hooks, err)
	}
	snap, _, _ := games.ParseSnapshot(g.SetupSnapshot)
	if snap.HookSetHash != m.Hash() || len(snap.Definitions) != 1 {
		t.Fatalf("snapshot hash %q, definitions %v", snap.HookSetHash, snap.Definitions)
	}

	p.boost = 40 // the content changes after the game started
	rep, err := e.recoverer().Recover(context.Background(), "EX-H", runner.ModeFast, 0)
	if err != nil || rep.Outcome != games.OutcomeResumed {
		t.Fatalf("%+v %v", rep, err)
	}
	if res := e.wait(t); res.Status != runner.StatusFinal {
		t.Fatalf("result %+v", res)
	}
	sameLog(t, stored(t, e.st, "EX-H"), ref)
}

func countCustom(evs []events.Envelope) int {
	n := 0
	for _, ev := range evs {
		if ev.Type == events.TypeCustom {
			n++
		}
	}
	return n
}

// A stored hook set that can't be rebuilt fails the game:
// hook_set_mismatch, never a silently different game.
func TestRecoverRefusesAChangedHookSet(t *testing.T) {
	for name, c := range map[string]struct{ tamper, why string }{
		"other version": {`UPDATE games SET hooks = replace(hooks, '"version":"1.0.0"', '"version":"0.9.0"') WHERE id = ?`,
			"is version 1.0.0, the game was played with 0.9.0"},
		"unknown factory": {`UPDATE games SET hooks = replace(hooks, 'test.games.chatty', 'test.games.gone') WHERE id = ?`,
			"unknown factory"},
		"changed definition": {`UPDATE games SET setup_snapshot = json_set(setup_snapshot, '$.definitions."debug:chatty".boost', 99)
		                        WHERE id = ?`, "changed"},
	} {
		t.Run(name, func(t *testing.T) {
			e := withPlanner(t, &planner{boost: 15})
			e.failOK = true
			e.crashed(t, "EX-M", 42, 100)
			if _, err := e.st.WriteDB().Exec(c.tamper, "EX-M"); err != nil {
				t.Fatal(err)
			}
			rep, err := e.recoverer().Recover(context.Background(), "EX-M", runner.ModeFast, 0)
			if err != nil || rep.Outcome != games.OutcomeFailed || !strings.HasPrefix(rep.Reason, "hook_set_mismatch: ") ||
				!strings.Contains(rep.Reason, c.why) {
				t.Fatalf("%+v %v", rep, err)
			}
			g := status(t, e.st, "EX-M")
			if g.Status != "failed" || g.FailureReason == nil || !strings.HasPrefix(*g.FailureReason, "hook_set_mismatch") {
				t.Errorf("game %s %v", g.Status, g.FailureReason)
			}
		})
	}
}

// The same inputs give the same hook-set hash; a different param doesn't.
func TestHookSetHashIsStable(t *testing.T) {
	e := withPlanner(t, &planner{boost: 15})
	ctx := context.Background()
	a, err := e.svc.Builder.Build(ctx, "EX-1", e.teams[0], e.teams[1], 1, games.RosterSeason)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := e.svc.Builder.Build(ctx, "EX-2", e.teams[0], e.teams[1], 2, games.RosterSeason)
	if a.Snapshot.HookSetHash == "" || a.Snapshot.HookSetHash != b.Snapshot.HookSetHash {
		t.Errorf("hashes %q %q", a.Snapshot.HookSetHash, b.Snapshot.HookSetHash)
	}
	e.svc.Builder.Planner = &planner{boost: 16}
	c, _ := e.svc.Builder.Build(ctx, "EX-3", e.teams[0], e.teams[1], 1, games.RosterSeason)
	if c.Snapshot.HookSetHash == a.Snapshot.HookSetHash {
		t.Error("a different definition gave the same hash")
	}
}

// Hooks built from specs play the same games as hooks constructed
// directly (100 seeds).
func TestSpecBuiltHooksMatchLiveOnes(t *testing.T) {
	e := withPlanner(t, &planner{boost: 15})
	ctx := context.Background()
	for seed := uint64(1); seed <= 100; seed++ {
		prep, err := e.svc.Builder.Build(ctx, fmt.Sprint("EX-", seed), e.teams[0], e.teams[1], seed, games.RosterSeason)
		if err != nil {
			t.Fatal(err)
		}
		live := prep.Setup
		live.Hooks = []hooks.Hook{newChatty(prep.Manifest.Hooks[0], chattyDef{Boost: 15})}
		if enginetest.Hash(enginetest.RunGame(t, prep.Setup)) != enginetest.Hash(enginetest.RunGame(t, live)) {
			t.Fatalf("seed %d: spec-built hooks play a different game", seed)
		}
	}
}

// Replaying a failed game plans its hooks again.
func TestReplayReplansHooks(t *testing.T) {
	p := &planner{boost: 15}
	e := withPlanner(t, p)
	e.failOK = true
	e.crashed(t, "EX-P", 42, 100)
	if _, err := e.st.WriteDB().Exec(`UPDATE games SET hooks = replace(hooks, '"version":"1.0.0"', '"version":"0.9.0"') WHERE id = ?`, "EX-P"); err != nil {
		t.Fatal(err)
	}
	if rep, _ := e.recoverer().Recover(context.Background(), "EX-P", runner.ModeFast, 0); rep.Outcome != games.OutcomeFailed {
		t.Fatalf("not failed: %+v", rep)
	}
	e.failOK = false
	if _, err := e.svc.Replay(context.Background(), "EX-P", runner.ModeFast, nil); err != nil {
		t.Fatal(err)
	}
	if res := e.wait(t); res.Status != runner.StatusFinal {
		t.Fatalf("replay %+v", res)
	}
	m, _ := hooks.ParseManifest(status(t, e.st, "EX-P").Hooks)
	if len(m.Hooks) != 1 || m.Hooks[0].Version != "1.0.0" {
		t.Errorf("replanned hooks %+v", m.Hooks)
	}
}
