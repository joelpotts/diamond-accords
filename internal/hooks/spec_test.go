package hooks_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"baseball-sim/internal/hooks"
)

// specHook is what the test factories build.
type specHook struct {
	id      string
	prio    int
	version string
}

func (h specHook) ID() string                  { return h.id }
func (h specHook) Phases() []hooks.Phase       { return []hooks.Phase{hooks.PhaseGameStart} }
func (h specHook) Priority() int               { return h.prio }
func (h specHook) Handle(*hooks.Context) error { return nil }
func (h specHook) Version() string             { return h.version }

func init() {
	hooks.Register("test.spec", "1.0.0", func(s hooks.Spec, env hooks.BuildEnv) (hooks.Hook, error) {
		if s.Definition != "" {
			if _, err := env.Definition(s); err != nil {
				return nil, err
			}
		}
		return specHook{id: s.ID, prio: s.Priority, version: "1.0.0"}, nil
	})
	// Builds a hook whose priority ignores its spec.
	hooks.Register("test.fixed", "1", func(s hooks.Spec, _ hooks.BuildEnv) (hooks.Hook, error) {
		return specHook{id: s.ID, prio: 999, version: "1"}, nil
	})
	// Builds a hook whose ID doesn't match its spec.
	hooks.Register("test.liar", "1", func(s hooks.Spec, _ hooks.BuildEnv) (hooks.Hook, error) {
		return specHook{id: "someone-else", prio: s.Priority, version: "1"}, nil
	})
}

func TestManifestOrderAndRoundTrip(t *testing.T) {
	m, err := hooks.NewManifest([]hooks.Spec{
		{ID: "wind", Kind: hooks.KindGlobal, Factory: "test.spec", Version: "1.0.0", Priority: 30,
			Params: map[string]any{"ftPerMph": 3, "nested": map[string]any{"b": 1, "a": []int{2}}}},
		{ID: "weather", Kind: hooks.KindGlobal, Factory: "test.spec", Version: "1.0.0", Priority: 10},
		{ID: "ability:x:p_1", Kind: hooks.KindAbility, Factory: "test.spec", Version: "1.0.0", Priority: 30},
	})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, s := range m.Hooks {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, ",") != "weather,ability:x:p_1,wind" {
		t.Errorf("order %v, want (priority, ID)", ids)
	}
	raw, err := m.JSON()
	if err != nil {
		t.Fatal(err)
	}
	back, err := hooks.ParseManifest(raw)
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := back.JSON()
	if raw2 != raw || back.Hash() != m.Hash() {
		t.Errorf("round trip changed it:\n%s\n%s", raw, raw2)
	}
	if !strings.HasPrefix(m.Hash(), "sha256:") {
		t.Errorf("hash %q", m.Hash())
	}
	// Any param change changes the hash; the same specs in another order don't.
	again, _ := hooks.NewManifest([]hooks.Spec{m.Hooks[2], m.Hooks[0], m.Hooks[1]})
	if again.Hash() != m.Hash() {
		t.Error("the hash depends on input order")
	}
	changed := m.Hooks[2]
	changed.Params = map[string]any{"ftPerMph": 4}
	other, _ := hooks.NewManifest([]hooks.Spec{m.Hooks[0], m.Hooks[1], changed})
	if other.Hash() == m.Hash() {
		t.Error("a param change didn't change the hash")
	}
}

func TestManifestRejects(t *testing.T) {
	ok := hooks.Spec{ID: "a", Kind: hooks.KindGlobal, Factory: "f", Version: "1"}
	for name, specs := range map[string][]hooks.Spec{
		"duplicate":  {ok, ok},
		"no factory": {{ID: "a", Kind: hooks.KindGlobal, Version: "1"}},
		"bad kind":   {{ID: "a", Kind: "other", Factory: "f", Version: "1"}},
		"bad params": {{ID: "a", Kind: hooks.KindGlobal, Factory: "f", Version: "1", Params: map[string]any{"f": func() {}}}},
	} {
		if _, err := hooks.NewManifest(specs); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Games stored before E8.5 have "[]": no hooks.
	for _, raw := range []string{"", "[]", " [] "} {
		m, err := hooks.ParseManifest(raw)
		if err != nil || len(m.Hooks) != 0 || m.FormatVersion != hooks.ManifestFormat {
			t.Errorf("ParseManifest(%q) = %+v, %v", raw, m, err)
		}
	}
	if _, err := hooks.ParseManifest(`{"formatVersion":2,"hooks":[]}`); !errors.Is(err, hooks.ErrHookSetMismatch) {
		t.Errorf("format 2: %v", err)
	}
	if _, err := hooks.ParseManifest(`{"formatVersion":1,"hooks":[],"extra":1}`); err == nil {
		t.Error("unknown key accepted")
	}
}

func TestBuildAll(t *testing.T) {
	def := json.RawMessage(`{"id": "clutch_gene",  "amount": 12}`)
	hash, err := hooks.DefinitionHash(def)
	if err != nil {
		t.Fatal(err)
	}
	if h2, _ := hooks.DefinitionHash(json.RawMessage(`{"id":"clutch_gene","amount":12}`)); h2 != hash {
		t.Error("whitespace changed the definition hash")
	}
	env := hooks.BuildEnv{Definitions: map[string]json.RawMessage{"ability:clutch_gene": def}}
	good := hooks.Spec{ID: "ability:clutch_gene:p_1", Kind: hooks.KindAbility, Factory: "test.spec", Version: "1.0.0",
		Priority: 100, Definition: "ability:clutch_gene", DefinitionHash: hash}
	m, _ := hooks.NewManifest([]hooks.Spec{good})
	hs, err := hooks.BuildAll(m, env)
	if err != nil || len(hs) != 1 || hs[0].ID() != good.ID {
		t.Fatalf("BuildAll: %v %v", hs, err)
	}

	mismatch := func(name string, s hooks.Spec, env hooks.BuildEnv) {
		t.Helper()
		m, err := hooks.NewManifest([]hooks.Spec{s})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := hooks.BuildAll(m, env); !errors.Is(err, hooks.ErrHookSetMismatch) {
			t.Errorf("%s: %v, want ErrHookSetMismatch", name, err)
		}
	}
	s := good
	s.Factory = "test.nope"
	mismatch("unknown factory", s, env)
	s = good
	s.Version = "0.9.0"
	mismatch("other version", s, env)
	s = good
	s.DefinitionHash = "sha256:00"
	mismatch("changed definition", s, env)
	mismatch("definition not stored", good, hooks.BuildEnv{})
	s = good
	s.Factory, s.Version, s.Definition, s.DefinitionHash = "test.liar", "1", "", ""
	mismatch("ID differs", s, env)
	s = good
	s.Factory, s.Version, s.Definition, s.DefinitionHash = "test.fixed", "1", "", ""
	mismatch("priority differs", s, env) // test.fixed always builds priority 999
	if v, ok := hooks.FactoryVersion("test.spec"); !ok || v != "1.0.0" {
		t.Errorf("FactoryVersion = %q %v", v, ok)
	}
}

func TestRegisterTwicePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	hooks.Register("test.spec", "2", func(hooks.Spec, hooks.BuildEnv) (hooks.Hook, error) { return nil, nil })
}
