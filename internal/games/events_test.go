package games_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/eventscfg"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/games"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store/storetest"
)

// withGlobalEvents plans the global hooks from the events config and the
// real flavor events.
func withGlobalEvents(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, 5)
	root := storetest.Root(t)
	c, err := simcfg.Load(filepath.Join(root, "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := flavor.LoadDir(filepath.Join(root, "content", "flavor"), flavor.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		t.Fatal(err)
	}
	e.svc.Builder.Planner = games.Planners{games.GlobalEvents{Flavor: cat}}
	return e
}

func exhibition(t *testing.T, e *env, seed uint64, events string) (string, error) {
	t.Helper()
	req := games.ExhibitionRequest{AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Seed: &seed, Mode: runner.ModeFast}
	if events != "" {
		req.Events = json.RawMessage(events)
	}
	started, err := e.svc.CreateExhibition(context.Background(), req)
	if err != nil {
		return "", err
	}
	e.wait(t)
	return started.GameID, nil
}

func storedHooks(t *testing.T, e *env, id string) hooks.Manifest {
	t.Helper()
	m, err := hooks.ParseManifest(status(t, e.st, id).Hooks)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func types(t *testing.T, e *env, id string) []string {
	t.Helper()
	evs, err := e.st.ListEventsAfter(context.Background(), id, 0, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range evs {
		out = append(out, string(ev.Type))
	}
	return out
}

// An exhibition's events override is merged over the defaults and what
// resulted is stored with the game; "off" stores no global hooks and the
// game has no weather_report.
func TestExhibitionEventsOverride(t *testing.T) {
	e := withGlobalEvents(t)

	def, err := exhibition(t, e, 7, "")
	if err != nil {
		t.Fatal(err)
	}
	m := storedHooks(t, e, def)
	var got []string
	for _, h := range m.Hooks {
		got = append(got, h.ID)
	}
	if !slices.Equal(got, []string{"weather", "wind", "flavor"}) {
		t.Fatalf("default hooks %v", got)
	}

	over, err := exhibition(t, e, 7, `{"wind": {"ft_per_mph": 4.0}, "flavor": {"enabled": false}}`)
	if err != nil {
		t.Fatal(err)
	}
	m = storedHooks(t, e, over)
	if len(m.Hooks) != 2 || m.Hooks[1].ID != "wind" || m.Hooks[1].Params["ftPerMph"] != 4.0 {
		t.Fatalf("override hooks %+v", m.Hooks)
	}

	off, err := exhibition(t, e, 7, `"off"`)
	if err != nil {
		t.Fatal(err)
	}
	if m = storedHooks(t, e, off); len(m.Hooks) != 0 {
		t.Fatalf("off stored %+v", m.Hooks)
	}
	if slices.Contains(types(t, e, off), "weather_report") || slices.Contains(types(t, e, off), "custom") {
		t.Error("an events-off game has weather or flavor events")
	}
	if !slices.Contains(types(t, e, def), "weather_report") {
		t.Error("the default game has no weather_report")
	}
}

func TestExhibitionEventsInvalid(t *testing.T) {
	e := withGlobalEvents(t)
	for _, in := range []string{
		`{"wnid": {}}`,
		`{"flavor": {"events": {"brwonout": {"enabled": false}}}}`,
		`{"weather": {"enabled": false}}`,
		`{"flavor": {"events": {"brownout": {"chance": 1.2}}}}`,
	} {
		if _, err := exhibition(t, e, 1, in); !errors.Is(err, games.ErrBadEvents) {
			t.Errorf("%s: error %v, want ErrBadEvents", in, err)
		}
	}
}

// The config is per-game input: a game stored with its hooks recovers with
// them, whatever the planner's config says by then.
func TestRecoverIgnoresLaterEventsConfig(t *testing.T) {
	e := withGlobalEvents(t)
	id, err := exhibition(t, e, 9, `{"wind": {"ft_per_mph": 5.0}}`)
	if err != nil {
		t.Fatal(err)
	}
	before := status(t, e.st, id).Hooks
	off := eventscfg.Off()
	e.svc.Builder.Planner = games.Planners{games.GlobalEvents{Events: &off}}
	if after := status(t, e.st, id).Hooks; after != before {
		t.Error("stored hooks changed")
	}
	m, err := hooks.ParseManifest(before)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Builder.Prepare(id, 9, mustSnap(t, e, id), &m); err != nil {
		t.Fatalf("prepare from the stored hooks: %v", err)
	}
}

func mustSnap(t *testing.T, e *env, id string) games.Snapshot {
	t.Helper()
	snap, ok, err := games.ParseSnapshot(status(t, e.st, id).SetupSnapshot)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return snap
}
