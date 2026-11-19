package abilities

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/hooks"
)

// Catalog is the loaded data abilities, validated.
type Catalog struct {
	byID map[string]*Def
	defs map[string]json.RawMessage // canonical JSON, by ID
}

// Options tune loading.
type Options struct {
	// Params are the sim parameters modifiers may target besides
	// attributes (engine.Constants.Params keys).
	Params map[string]bool
}

// ParamKeys turns the sim parameters (engine.Constants.Params) into the
// set Options.Params wants.
func ParamKeys[V any](params map[string]V) map[string]bool {
	out := make(map[string]bool, len(params))
	for k := range params {
		out[k] = true
	}
	return out
}

// LoadDir loads every *.yaml file in dir (content/abilities).
func LoadDir(dir string, opts Options) (*Catalog, error) { return Load(os.DirFS(dir), opts) }

// Load reads every *.yaml file in fsys's root and validates each ability.
// All problems are reported together, each as "file:line id: message".
func Load(fsys fs.FS, opts Options) (*Catalog, error) {
	names, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	c := &Catalog{byID: map[string]*Def{}, defs: map[string]json.RawMessage{}}
	where := map[string]string{} // id -> file:line, for duplicates
	var errs []error
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if len(doc.Content) == 0 {
			continue // empty file
		}
		list := doc.Content[0]
		if list.Kind != yaml.SequenceNode {
			errs = append(errs, fmt.Errorf("%s:%d: want a list of abilities", name, list.Line))
			continue
		}
		for _, item := range list.Content {
			at := fmt.Sprintf("%s:%d", name, item.Line)
			var d Def
			problems := unknownKeys(item, defKeys, "")
			if err := item.Decode(&d); err != nil {
				problems = append(problems, err)
			} else {
				d.normalize()
				if err := d.validate(opts.Params); err != nil {
					problems = append(problems, err)
				}
			}
			if prev, dup := where[d.ID]; dup && d.ID != "" {
				problems = append(problems, fmt.Errorf("duplicate id (also at %s)", prev))
			}
			if len(problems) > 0 {
				errs = append(errs, fmt.Errorf("%s %s: %w", at, d.ID, errors.Join(problems...)))
				continue
			}
			where[d.ID] = at
			raw, err := json.Marshal(d)
			if err != nil {
				return nil, err
			}
			c.byID[d.ID], c.defs[d.ID] = &d, raw
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("abilities: invalid definitions:\n%w", err)
	}
	return c, nil
}

// Get returns an ability's definition.
func (c *Catalog) Get(id string) (*Def, bool) {
	d, ok := c.byID[id]
	return d, ok
}

// IDs lists the abilities, sorted.
func (c *Catalog) IDs() []string { return slices.Sorted(maps.Keys(c.byID)) }

// Definition is an ability's canonical JSON: what the abilities table and
// each game store.
func (c *Catalog) Definition(id string) (json.RawMessage, bool) {
	raw, ok := c.defs[id]
	return raw, ok
}

// DefinitionKey is the name an ability's definition is stored under with
// a game (setup_snapshot.definitions).
func DefinitionKey(id string) string { return "ability:" + id }

// HookID is the hook for one player's ability: ability:<id>:<owner>.
func HookID(id string, owner domain.PlayerID) string { return "ability:" + id + ":" + string(owner) }

// Spec is the hook spec for owner's copy of ability id (E8.5), with the
// definition it names. params are the player's ability params
// (player_abilities.params).
func (c *Catalog) Spec(id string, owner domain.PlayerID, params map[string]any) (hooks.Spec, json.RawMessage, error) {
	d, ok := c.byID[id]
	if !ok {
		return hooks.Spec{}, nil, fmt.Errorf("abilities: unknown ability %q (player %s)", id, owner)
	}
	p := map[string]any{"owner": string(owner)}
	if len(params) > 0 {
		p["params"] = params
	}
	return hooks.Spec{
		ID: HookID(id, owner), Kind: hooks.KindAbility, Factory: DataFactory, Version: DataFactoryVersion,
		Priority: *d.Priority, Definition: DefinitionKey(id), Params: p,
	}, c.defs[id], nil
}
