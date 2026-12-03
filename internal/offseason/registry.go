package offseason

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// Implementations.
const (
	ImplData = "data"
	ImplCode = "code"
)

var codeItems = struct {
	sync.RWMutex
	m map[string]Item
}{m: map[string]Item{}}

// Register adds a code item. Call it from an init in
// internal/offseason/items. An invalid Meta or a duplicate ID panics: both
// are programmer errors.
func Register(it Item) {
	m := it.Meta()
	m.normalize()
	if err := m.validate(); err != nil {
		panic("offseason: Register " + m.ID + ": " + err.Error())
	}
	codeItems.Lock()
	defer codeItems.Unlock()
	if _, dup := codeItems.m[m.ID]; dup {
		panic("offseason: code item " + m.ID + " registered twice")
	}
	codeItems.m[m.ID] = normalized{it, m}
}

// normalized serves a code item's Meta with the defaults filled.
type normalized struct {
	Item
	m Meta
}

func (n normalized) Meta() Meta { return n.m }

// CodeItemIDs lists the registered code items, sorted.
func CodeItemIDs() []string {
	codeItems.RLock()
	defer codeItems.RUnlock()
	return slices.Sorted(maps.Keys(codeItems.m))
}

// Registry is every item, data and code, under one set of IDs.
type Registry struct {
	items map[string]Item
	impl  map[string]string
	ids   []string
}

// NewRegistry combines the data catalog (nil: none) with the registered
// code items. An ID used by both is an error.
func NewRegistry(data *ItemCatalog) (*Registry, error) {
	r := &Registry{items: map[string]Item{}, impl: map[string]string{}}
	if data != nil {
		for id, it := range data.byID {
			r.items[id], r.impl[id] = it, ImplData
		}
	}
	codeItems.RLock()
	defer codeItems.RUnlock()
	var clash []string
	for id, it := range codeItems.m {
		if _, dup := r.items[id]; dup {
			clash = append(clash, id)
			continue
		}
		r.items[id], r.impl[id] = it, ImplCode
	}
	if len(clash) > 0 {
		slices.Sort(clash)
		return nil, fmt.Errorf("offseason: both a data and a code item: %s", strings.Join(clash, ", "))
	}
	r.ids = slices.Sorted(maps.Keys(r.items))
	return r, nil
}

// Get returns an item.
func (r *Registry) Get(id string) (Item, bool) {
	it, ok := r.items[id]
	return it, ok
}

// Impl is an item's implementation: ImplData or ImplCode.
func (r *Registry) Impl(id string) string { return r.impl[id] }

// IDs lists every item, sorted.
func (r *Registry) IDs() []string { return slices.Clone(r.ids) }

// Pool lists the items in a pool, sorted.
func (r *Registry) Pool(pool string) []string {
	var out []string
	for _, id := range r.ids {
		if r.items[id].Meta().Pool == pool {
			out = append(out, id)
		}
	}
	return out
}

// WithAnyTag lists, sorted, the items in pool with any of tags.
func (r *Registry) WithAnyTag(pool string, tags []string) []string {
	var out []string
	for _, id := range r.Pool(pool) {
		if slices.ContainsFunc(r.items[id].Meta().Tags, func(t string) bool { return slices.Contains(tags, t) }) {
			out = append(out, id)
		}
	}
	return out
}

// Version is the hex SHA-256 over every item's (id, impl, version) in ID
// order: it changes when an item is added, removed or versioned.
func (r *Registry) Version() string {
	h := sha256.New()
	for _, id := range r.ids {
		fmt.Fprintf(h, "%s\x00%s\x00%d\n", id, r.impl[id], r.items[id].Meta().Version)
	}
	return hex.EncodeToString(h.Sum(nil))
}
