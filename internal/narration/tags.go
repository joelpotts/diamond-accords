package narration

import (
	"slices"

	"baseball-sim/internal/engine/events"
)

// Tags are an event's context tags (E4.1): tag key → values, e.g.
// {"quality": ["solid"], "situation": ["risp", "two_outs"]}. Templates
// filter on them with `when`. Value lists are kept sorted and free of
// duplicates, so tags compare and print deterministically.
type Tags map[string][]string

// Add records values under key, keeping the list sorted and unique.
func (t Tags) Add(key string, values ...string) {
	for _, v := range values {
		vs := t[key]
		i, found := slices.BinarySearch(vs, v)
		if !found {
			t[key] = slices.Insert(vs, i, v)
		}
	}
}

// Has reports whether key has value.
func (t Tags) Has(key, value string) bool {
	_, found := slices.BinarySearch(t[key], value)
	return found
}

// Values returns key's values (nil when none).
func (t Tags) Values(key string) []string { return t[key] }

// Value returns key's single value, or "" (for one-valued keys like zone).
func (t Tags) Value(key string) string {
	if vs := t[key]; len(vs) > 0 {
		return vs[0]
	}
	return ""
}

// flattenedKeys are the multi-valued keys whose values also go into the
// envelope's tags field (§7.1).
var flattenedKeys = []string{"situation", "milestone", "margin"}

// Flatten returns the situation, milestone and margin values, sorted and
// unique: what the envelope's tags field carries.
func (t Tags) Flatten() []string {
	var out []string
	for _, k := range flattenedKeys {
		out = append(out, t[k]...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ApplyTo merges the flattened tags into the event's tags (keeping any the
// engine already set, e.g. ability tags), sorted and unique.
func (t Tags) ApplyTo(ev *events.Event) {
	merged := append(slices.Clone(ev.Tags), t.Flatten()...)
	slices.Sort(merged)
	ev.Tags = slices.Compact(merged)
	if len(ev.Tags) == 0 {
		ev.Tags = nil
	}
}
