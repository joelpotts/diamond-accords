package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"baseball-sim/internal/domain"
)

// ErrHookSetMismatch means a stored hook set can't be built as it was: an
// unknown factory, another factory version, a changed definition, or a
// hook that doesn't match its spec. Recovery marks such a game failed
// (hook_set_mismatch) rather than play a different game.
var ErrHookSetMismatch = errors.New("hook set mismatch")

// Versioned is implemented by hooks that report a version. BuildAll checks
// it against the spec.
type Versioned interface {
	Version() string
}

// BuildEnv is what a factory can read besides its spec: the definitions
// stored with the game (setup_snapshot.definitions) and its players'
// attributes.
type BuildEnv struct {
	Definitions map[string]json.RawMessage
	// Attrs are the game's players' attributes from the setup (E24.4), for
	// abilities that scale with Leadership, Stamina or Durability. Never
	// stored in a spec: specs are public, attributes are hidden.
	Attrs map[domain.PlayerID]domain.Attributes
}

// Definition returns the definition s names, checked against its hash.
func (e BuildEnv) Definition(s Spec) (json.RawMessage, error) {
	if s.Definition == "" {
		return nil, fmt.Errorf("hooks: spec %q names no definition", s.ID)
	}
	raw, ok := e.Definitions[s.Definition]
	if !ok {
		return nil, fmt.Errorf("%w: %s: definition %q not stored with the game", ErrHookSetMismatch, s.ID, s.Definition)
	}
	return raw, nil
}

// FactoryFunc builds a hook from its spec. It must be pure and
// deterministic: replays and recovery call it again and must get the same
// hook. It reads nothing but the spec and env (no files, no clock).
type FactoryFunc func(s Spec, env BuildEnv) (Hook, error)

type factory struct {
	version string
	fn      FactoryFunc
}

var registry = struct {
	sync.RWMutex
	m map[string]factory
}{m: map[string]factory{}}

// Register adds a hook factory under name, at version (bump it on any
// change to what its hooks do). Call it from init. A duplicate name
// panics: it's a programming error.
func Register(name, version string, fn FactoryFunc) {
	registry.Lock()
	defer registry.Unlock()
	if name == "" || version == "" || fn == nil {
		panic("hooks: Register needs a name, a version and a function")
	}
	if _, dup := registry.m[name]; dup {
		panic("hooks: factory " + name + " registered twice")
	}
	registry.m[name] = factory{version: version, fn: fn}
}

// FactoryVersion is a registered factory's version.
func FactoryVersion(name string) (string, bool) {
	registry.RLock()
	defer registry.RUnlock()
	f, ok := registry.m[name]
	return f.version, ok
}

// BuildAll builds a manifest's hooks, in order. It fails with
// ErrHookSetMismatch if a factory is unknown, a factory's version differs
// from the stored one (v1 requires an exact match), a stored definition is
// missing or its hash differs, or a built hook's ID, priority or version
// doesn't match its spec.
func BuildAll(m Manifest, env BuildEnv) ([]Hook, error) {
	if m.FormatVersion != ManifestFormat {
		return nil, fmt.Errorf("%w: format %d, want %d", ErrHookSetMismatch, m.FormatVersion, ManifestFormat)
	}
	out := make([]Hook, 0, len(m.Hooks))
	var errs []error
	for _, s := range m.Hooks {
		h, err := build(s, env)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, h)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return out, nil
}

func build(s Spec, env BuildEnv) (Hook, error) {
	registry.RLock()
	f, ok := registry.m[s.Factory]
	registry.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %s: unknown factory %q", ErrHookSetMismatch, s.ID, s.Factory)
	}
	if f.version != s.Version {
		return nil, fmt.Errorf("%w: %s: factory %s is version %s, the game was played with %s",
			ErrHookSetMismatch, s.ID, s.Factory, f.version, s.Version)
	}
	if s.Definition != "" || s.DefinitionHash != "" {
		raw, err := env.Definition(s)
		if err != nil {
			return nil, err
		}
		got, err := DefinitionHash(raw)
		if err != nil {
			return nil, err
		}
		if got != s.DefinitionHash {
			return nil, fmt.Errorf("%w: %s: definition %q changed (hash %s, stored %s)",
				ErrHookSetMismatch, s.ID, s.Definition, got, s.DefinitionHash)
		}
	}
	h, err := f.fn(s, env)
	if err != nil {
		return nil, fmt.Errorf("hooks: build %s: %w", s.ID, err)
	}
	switch {
	case h.ID() != s.ID:
		return nil, fmt.Errorf("%w: %s: factory %s built hook %q", ErrHookSetMismatch, s.ID, s.Factory, h.ID())
	case h.Priority() != s.Priority:
		return nil, fmt.Errorf("%w: %s: priority %d, spec says %d", ErrHookSetMismatch, s.ID, h.Priority(), s.Priority)
	}
	if v, ok := h.(Versioned); ok && v.Version() != s.Version {
		return nil, fmt.Errorf("%w: %s: hook version %s, spec says %s", ErrHookSetMismatch, s.ID, v.Version(), s.Version)
	}
	return h, nil
}
