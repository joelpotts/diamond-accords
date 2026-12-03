package offseason

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"

	"go.yaml.in/yaml/v3"
)

// Category kinds, scopes and orders.
const (
	KindSerious = "serious" // rewards good play
	KindGoofy   = "goofy"   // rewards odd, bad or unlucky play

	ScopeTeam   = "team"   // ranked by team totals
	ScopePlayer = "player" // ranked by each team's best player

	OrderMost   = "most"   // highest value ranks 1
	OrderFewest = "fewest" // lowest value ranks 1
)

// MinPerKind is the fewest categories of each kind a pool may have: a full
// draw of DrawSerious + the rest must still be possible after excluding
// last week's.
const MinPerKind = 2 * DrawSerious

// Category is one stat category (content/categories/*.yaml). Name and
// Award are public; the award references the lore, never explains it.
type Category struct {
	ID    string   `yaml:"id" json:"id"`       // ^[a-z][a-z0-9_]*$, stable forever (stored)
	Name  string   `yaml:"name" json:"name"`   // public: "Most home runs"
	Award string   `yaml:"award" json:"award"` // public: "The Moonshot Medal"
	Kind  string   `yaml:"kind" json:"kind"`   // serious | goofy
	Scope string   `yaml:"scope" json:"scope"` // team | player
	Stat  string   `yaml:"stat" json:"stat"`   // a metric key for the scope (metrics.go)
	Order string   `yaml:"order" json:"order"` // most | fewest
	Tags  []string `yaml:"tags" json:"tags"`   // 1-3 of Tags, no repeats
}

// Metric is the category's metric. Valid for a loaded category.
func (c Category) Metric() Metric {
	if c.Scope == ScopePlayer {
		m, _ := PlayerMetric(c.Stat)
		return m
	}
	m, _ := TeamMetric(c.Stat)
	return m
}

// CategoryPool is the loaded, validated categories.
type CategoryPool struct {
	byID    map[string]Category
	ids     []string
	version string
}

var (
	idPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	categoryKeys = map[string]bool{"id": true, "name": true, "award": true, "kind": true, "scope": true, "stat": true, "order": true, "tags": true}
)

// LoadCategories reads every *.yaml file in fsys's root (content/categories)
// and validates the pool. All problems are reported together, each as
// "file:line id: message".
func LoadCategories(fsys fs.FS) (*CategoryPool, error) {
	names, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	p := &CategoryPool{byID: map[string]Category{}}
	where := map[string]string{}  // id -> file:line
	awards := map[string]string{} // award -> file:line
	kinds := map[string]int{}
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
			errs = append(errs, fmt.Errorf("%s:%d: want a list of categories", name, list.Line))
			continue
		}
		for _, item := range list.Content {
			at := fmt.Sprintf("%s:%d", name, item.Line)
			var c Category
			problems := unknownKeys(item)
			if err := item.Decode(&c); err != nil {
				problems = append(problems, err)
			} else {
				problems = append(problems, c.validate()...)
			}
			if prev, dup := where[c.ID]; dup && c.ID != "" {
				problems = append(problems, fmt.Errorf("duplicate id (also at %s)", prev))
			}
			if prev, dup := awards[c.Award]; dup && c.Award != "" {
				problems = append(problems, fmt.Errorf("award %q already used (at %s)", c.Award, prev))
			}
			if len(problems) > 0 {
				errs = append(errs, fmt.Errorf("%s %s: %w", at, c.ID, errors.Join(problems...)))
				continue
			}
			where[c.ID], awards[c.Award] = at, at
			p.byID[c.ID] = c
			kinds[c.Kind]++
		}
	}
	if len(errs) == 0 {
		for _, k := range []string{KindSerious, KindGoofy} {
			if kinds[k] < MinPerKind {
				errs = append(errs, fmt.Errorf("pool: %d %s, want at least %d", kinds[k], k, MinPerKind))
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("offseason: invalid categories:\n%w", err)
	}
	p.ids = slices.Sorted(maps.Keys(p.byID))
	all := make([]Category, len(p.ids))
	for i, id := range p.ids {
		all[i] = p.byID[id]
	}
	canon, err := json.Marshal(all)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(canon)
	p.version = hex.EncodeToString(sum[:])
	return p, nil
}

func (c Category) validate() []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if !idPattern.MatchString(c.ID) {
		add("id %q: want ^[a-z][a-z0-9_]*$", c.ID)
	}
	if c.Name == "" {
		add("name is empty")
	}
	if c.Award == "" {
		add("award is empty")
	}
	if c.Kind != KindSerious && c.Kind != KindGoofy {
		add("kind %q: want serious or goofy", c.Kind)
	}
	if c.Order != OrderMost && c.Order != OrderFewest {
		add("order %q: want most or fewest", c.Order)
	}
	switch c.Scope {
	case ScopeTeam:
		if _, ok := TeamMetric(c.Stat); !ok {
			add("stat %q: not a team metric", c.Stat)
		}
	case ScopePlayer:
		if _, ok := PlayerMetric(c.Stat); !ok {
			add("stat %q: not a player metric", c.Stat)
		}
	default:
		add("scope %q: want team or player", c.Scope)
	}
	if n := len(c.Tags); n < 1 || n > 3 {
		add("tags: %d, want 1 to 3", n)
	}
	for i, t := range c.Tags {
		if !IsTag(t) {
			add("tag %q: unknown", t)
		}
		if slices.Contains(c.Tags[:i], t) {
			add("tag %q: repeated", t)
		}
	}
	return errs
}

// unknownKeys reports keys a category has that the format doesn't.
func unknownKeys(n *yaml.Node) []error {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	var errs []error
	for i := 0; i+1 < len(n.Content); i += 2 {
		if k := n.Content[i]; !categoryKeys[k.Value] {
			errs = append(errs, fmt.Errorf("line %d: unknown key %s", k.Line, k.Value))
		}
	}
	return errs
}

// Get returns a category by ID.
func (p *CategoryPool) Get(id string) (Category, bool) {
	c, ok := p.byID[id]
	return c, ok
}

// IDs lists the categories' IDs, sorted.
func (p *CategoryPool) IDs() []string { return slices.Clone(p.ids) }

// Version is the hex SHA-256 of the canonical JSON of all categories in ID
// order: it changes when any category does.
func (p *CategoryPool) Version() string { return p.version }
