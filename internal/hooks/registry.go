package hooks

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"baseball-sim/internal/engine/events"
)

// Set is a game's hooks, validated and sorted for dispatch. It never
// changes once built; the per-game run state lives in a Dispatcher.
type Set struct {
	hooks   []Hook           // sorted by (Priority, ID)
	byPhase [numPhases][]int // indexes into hooks, in order
	onEvent map[string][]int // event key → indexes, in order
}

var subtypeRE = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

// NewSet validates hooks and sorts them by (Priority, ID). It rejects
// empty or duplicate IDs, unknown phases, and OnEvent hooks without valid
// event types.
func NewSet(hs []Hook) (*Set, error) {
	sorted := slices.Clone(hs)
	slices.SortStableFunc(sorted, func(a, b Hook) int {
		return cmp.Or(cmp.Compare(a.Priority(), b.Priority()), strings.Compare(a.ID(), b.ID()))
	})
	s := &Set{hooks: sorted, onEvent: map[string][]int{}}
	var errs []error
	seen := map[string]bool{}
	for i, h := range sorted {
		id := h.ID()
		switch {
		case id == "":
			errs = append(errs, errors.New("hooks: a hook has an empty ID"))
			continue
		case seen[id]:
			errs = append(errs, fmt.Errorf("hooks: duplicate hook ID %q", id))
			continue
		}
		seen[id] = true
		phases := slices.Clone(h.Phases())
		slices.Sort(phases)
		phases = slices.Compact(phases)
		if len(phases) == 0 {
			errs = append(errs, fmt.Errorf("hooks: %s: no phases", id))
		}
		for _, ph := range phases {
			if !ph.Valid() {
				errs = append(errs, fmt.Errorf("hooks: %s: unknown phase %d", id, ph))
				continue
			}
			if ph != PhaseOnEvent {
				s.byPhase[ph] = append(s.byPhase[ph], i)
				continue
			}
			f, ok := h.(EventFilter)
			if !ok || len(f.EventTypes()) == 0 {
				errs = append(errs, fmt.Errorf("hooks: %s: OnEvent needs EventTypes", id))
				continue
			}
			types := slices.Clone(f.EventTypes())
			slices.Sort(types)
			for _, t := range slices.Compact(types) {
				if err := ValidEventKey(t); err != nil {
					errs = append(errs, fmt.Errorf("hooks: %s: %w", id, err))
					continue
				}
				s.onEvent[t] = append(s.onEvent[t], i)
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return s, nil
}

// ValidEventKey accepts a catalog event type (including reserved ones a
// later story will emit) or "custom:<subtype>".
func ValidEventKey(k string) error {
	if sub, ok := strings.CutPrefix(k, "custom:"); ok {
		if !subtypeRE.MatchString(sub) {
			return fmt.Errorf("event %q: bad custom subtype", k)
		}
		return nil
	}
	if _, ok := events.Lookup(events.Type(k)); !ok {
		return fmt.Errorf("unknown event type %q", k)
	}
	return nil
}

// Len is the number of hooks.
func (s *Set) Len() int { return len(s.hooks) }

// Hooks returns the hooks in dispatch order.
func (s *Set) Hooks() []Hook { return slices.Clone(s.hooks) }

// Subtyped is implemented by custom event payloads (E8.3), so OnEvent hooks
// can ask for one subtype: "custom:<subtype>".
type Subtyped interface {
	CustomSubtype() string
}

// EventKey is how OnEvent filters name an event: its type, or
// "custom:<subtype>" for a custom event.
func EventKey(ev *events.Event) string {
	if sp, ok := ev.Payload.(Subtyped); ok {
		return "custom:" + sp.CustomSubtype()
	}
	return string(ev.Type)
}
