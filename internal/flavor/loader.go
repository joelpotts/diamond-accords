package flavor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/effects"
	"baseball-sim/internal/engine/mods"
)

// Env is what a flavor event's condition sees: the game (no actor, since
// a flavor event belongs to nobody), the triggering event, and the active
// hindrance or boon.
type Env struct {
	State State             `expr:"state"`
	Event effects.EventView `expr:"event"`
}

// State is the game for flavor conditions: the ability conditions' state
// (state.Inning, state.Wind, state.Park, ...; ScoreDiff is 0 with no
// actor) plus the score's closeness and state.Flavor.
type State struct {
	mods.CondState
	Tied   bool // the score is level (E10.6: the lighter vigil)
	Margin int  // runs between the teams, 0 or more
	Flavor FlavorView
}

// FlavorView is the flavor events now.
type FlavorView struct {
	Active string // the active hindrance or boon's ID, or ""
	Kind   string // its kind: "hindrance", "boon" or "" (E10.6: a clear ends only a hindrance)
}

// Catalog is the loaded flavor events, validated, sorted by ID.
type Catalog struct {
	defs []*Def
	raw  json.RawMessage // canonical JSON of defs: what each game stores
}

// Options tune loading.
type Options struct {
	// Params are the sim parameters modifiers may target besides
	// attributes (engine.Constants.Params keys).
	Params map[string]bool
}

// LoadDir loads every *.yaml file in dir (content/flavor). A missing
// directory is an empty catalog.
func LoadDir(dir string, opts Options) (*Catalog, error) {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return &Catalog{raw: json.RawMessage("[]")}, nil
	}
	return Load(os.DirFS(dir), opts)
}

// Load reads every *.yaml file in fsys's root and validates each event.
// All problems are reported together, each as "file:line id: message".
func Load(fsys fs.FS, opts Options) (*Catalog, error) {
	names, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	c := &Catalog{}
	where := map[string]string{}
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
			continue
		}
		list := doc.Content[0]
		if list.Kind != yaml.SequenceNode {
			errs = append(errs, fmt.Errorf("%s:%d: want a list of flavor events", name, list.Line))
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
			c.defs = append(c.defs, &d)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("flavor: invalid definitions:\n%w", err)
	}
	slices.SortFunc(c.defs, func(a, b *Def) int { return strings.Compare(a.ID, b.ID) })
	if c.defs == nil {
		c.defs = []*Def{} // "[]", not "null"
	}
	raw, err := json.Marshal(c.defs)
	if err != nil {
		return nil, err
	}
	c.raw = raw
	return c, nil
}

// Len is the number of flavor events.
func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}
	return len(c.defs)
}

// IDs lists the flavor events, sorted.
func (c *Catalog) IDs() []string {
	var ids []string
	for _, d := range c.defs {
		ids = append(ids, d.ID)
	}
	return ids
}

// Get returns a flavor event's definition.
func (c *Catalog) Get(id string) (*Def, bool) {
	for _, d := range c.defs {
		if d.ID == id {
			return d, true
		}
	}
	return nil, false
}

// Definition is the canonical JSON of every flavor event: what a game
// stores (setup_snapshot.definitions["flavor"]), so editing content/flavor
// never changes a replay.
func (c *Catalog) Definition() json.RawMessage { return c.raw }
