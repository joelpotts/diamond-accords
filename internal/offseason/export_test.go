package offseason

// NewRegistryOf is a registry of exactly these items, without the global
// code items (tests with fakes).
func NewRegistryOf(items ...Item) *Registry {
	r := &Registry{items: map[string]Item{}, impl: map[string]string{}}
	for _, it := range items {
		id := it.Meta().ID
		r.items[id], r.impl[id] = it, ImplCode
		r.ids = append(r.ids, id)
	}
	return r
}
