package mods

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"

	"baseball-sim/internal/domain"
)

// Active is a modifier in force.
type Active struct {
	Modifier
	Owner      string // the hook that added it; only it can remove it
	AddedSeq   int64  // the seq of the next event when it was added
	AddedOrder int64  // increases with every add: the application order
	Remaining  int    // events left, for NEvents

	attr    domain.AttrID
	isParam bool
	prog    *vm.Program
	failed  bool   // its condition errored once (reported once, then skipped)
	tracked bool   // record it when it changes a value (Table.Track)
	tag     string // its analytics tag, from Track
	touched uint64 // the Table.gen it was last recorded in
}

// Applied is a modifier that changed a value, for debug payloads and
// analytics tags (E9.4).
type Applied struct {
	ID, Source, Attr string
	Op               Op
	Amount           float64
	Tag              string // from Track; "" for none
}

// ErrorFunc receives a modifier whose condition failed at run time. The
// modifier doesn't apply; the error is reported once.
type ErrorFunc func(a *Active, err error)

// Table holds a game's active modifiers and computes effective values.
// Not safe for concurrent use: a game runs on one goroutine.
type Table struct {
	params  map[string]ParamDef
	active  []*Active // in AddedOrder
	order   int64
	progs   map[string]*vm.Program // compiled conditions, by source
	env     EnvFunc
	onError ErrorFunc

	track   func(source string) (record bool, tag string) // which modifiers to record, with their tag; nil: none
	touched []*Active                                     // this event's, each once (Active.touched == gen)
	gen     uint64
	applied []Applied // TakeApplied's buffer

	version uint64     // bumped whenever a value may have changed
	cache   []cacheVal // by Ref.Slot and attribute
	nCond   int        // active modifiers with a condition: values then depend on the state
	nEvents int        // active NEvents modifiers
}

// MaxPlayers is how many players a game has (two teams of nine): the
// range of Ref.Slot.
const MaxPlayers = 18

// Ref is a player as the table needs it: ID (for targets and conditions),
// team side, and a slot 0..MaxPlayers-1 that indexes the cache.
type Ref struct {
	ID   domain.PlayerID
	Side int
	Slot int
}

type cacheVal struct {
	version uint64 // 0: empty (versions start at 1)
	v       float64
	applied []*Active
}

// NewTable returns an empty table. params are the sim parameters
// modifiers may target; env builds condition environments (nil: any
// conditional modifier is rejected).
func NewTable(params map[string]ParamDef, env EnvFunc, onError ErrorFunc) *Table {
	return &Table{
		params: params, env: env, onError: onError,
		progs: map[string]*vm.Program{}, cache: make([]cacheVal, MaxPlayers*int(domain.NumAttrs)),
		version: 1,
	}
}

// Track sets which modifiers TakeApplied reports when they change a value,
// by source, and the tag each carries (debug payloads want all; E9.4's
// tags only some). It's called once per modifier, when it's added. nil
// records none.
func (t *Table) Track(want func(source string) (record bool, tag string)) { t.track = want }

// Len is the number of active modifiers.
func (t *Table) Len() int { return len(t.active) }

// Active returns copies of the active modifiers, in application order.
func (t *Table) Active() []Active {
	out := make([]Active, len(t.active))
	for i, a := range t.active {
		out[i] = *a
	}
	return out
}

// OwnedBy lists the IDs of owner's active modifiers, sorted and unique.
func (t *Table) OwnedBy(owner string) []string {
	var ids []string
	for _, a := range t.active {
		if a.Owner == owner {
			ids = append(ids, a.ID)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Invalidate marks cached values stale: call it whenever the game state a
// condition can read has changed. Without conditional modifiers values
// don't depend on the state, so it does nothing.
func (t *Table) Invalidate() {
	if t.nCond > 0 {
		t.version++
	}
}

// changed records that the active list changed.
func (t *Table) changed() {
	t.version++
	t.nCond, t.nEvents = 0, 0
	for _, a := range t.active {
		if a.prog != nil {
			t.nCond++
		}
		if a.Duration.Kind == DurEvents {
			t.nEvents++
		}
	}
}

// Validate checks a modifier without adding it.
func (t *Table) Validate(m Modifier) error {
	_, _, _, err := t.resolve(m)
	return err
}

func (t *Table) resolve(m Modifier) (attr domain.AttrID, isParam bool, prog *vm.Program, err error) {
	var errs []error
	if m.ID == "" {
		errs = append(errs, errors.New("empty ID"))
	}
	if def, ok := domain.AttrByKey(m.Target.Attr); ok {
		attr = def.ID
		if def.AbilityOnly {
			errs = append(errs, AbilityOnlyError(def.Key))
		}
		if def.ID == domain.Consistency {
			errs = append(errs, ErrConsistencyModifier)
		}
	} else if _, ok := t.params[m.Target.Attr]; ok {
		isParam = true
	} else {
		errs = append(errs, fmt.Errorf("unknown attribute or parameter %q", m.Target.Attr))
	}
	switch m.Target.Who.Kind {
	case WhoPlayer:
		if m.Target.Who.Player == "" {
			errs = append(errs, errors.New("player target without a player"))
		}
	case WhoSide:
		if m.Target.Who.Side != 0 && m.Target.Who.Side != 1 {
			errs = append(errs, fmt.Errorf("side %d: want 0 (away) or 1 (home)", m.Target.Who.Side))
		}
	case WhoAll:
	default:
		errs = append(errs, errors.New("no target"))
	}
	if _, ok := opNames[m.Op]; !ok {
		errs = append(errs, fmt.Errorf("unknown op %d", m.Op))
	}
	if math.IsNaN(m.Amount) || math.IsInf(m.Amount, 0) {
		errs = append(errs, fmt.Errorf("amount %v is not finite", m.Amount))
	} else if m.Op == OpMultiply && m.Amount <= 0 {
		errs = append(errs, fmt.Errorf("multiply by %v: must be more than 0", m.Amount))
	}
	if _, ok := durNames[m.Duration.Kind]; !ok {
		errs = append(errs, errors.New("no duration"))
	} else if m.Duration.Kind == DurEvents && m.Duration.N < 1 {
		errs = append(errs, fmt.Errorf("NEvents(%d): want at least 1", m.Duration.N))
	}
	if _, ok := stackNames[m.Stacking]; !ok {
		errs = append(errs, fmt.Errorf("unknown stacking %d", m.Stacking))
	}
	if m.Condition != "" {
		if t.env == nil {
			errs = append(errs, errors.New("conditions aren't available"))
		} else if prog, err = t.program(m.Condition); err != nil {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return 0, false, nil, fmt.Errorf("mods: modifier %q: %w", m.ID, err)
	}
	return attr, isParam, prog, nil
}

func (t *Table) program(src string) (*vm.Program, error) {
	if p, ok := t.progs[src]; ok {
		return p, nil
	}
	p, err := compileCondition(src)
	if err != nil {
		return nil, err
	}
	t.progs[src] = p
	return p, nil
}

// Add validates m and makes it active, applying its stacking rule against
// any active modifier with the same ID and target. seq is the next event's
// seq.
func (t *Table) Add(m Modifier, owner string, seq int64) error {
	attr, isParam, prog, err := t.resolve(m)
	if err != nil {
		return err
	}
	switch m.Stacking {
	case Replace:
		t.active = slices.DeleteFunc(t.active, func(a *Active) bool { return sameKey(a.Modifier, m) })
	case Max:
		mag := magnitude(m)
		for _, a := range t.active {
			if sameKey(a.Modifier, m) && magnitude(a.Modifier) > mag {
				return nil // a bigger one is already in force
			}
		}
		t.active = slices.DeleteFunc(t.active, func(a *Active) bool { return sameKey(a.Modifier, m) })
	}
	t.order++
	t.active = append(t.active, &Active{
		Modifier: m, Owner: owner, AddedSeq: seq, AddedOrder: t.order, Remaining: m.Duration.N,
		attr: attr, isParam: isParam, prog: prog,
	})
	if t.track != nil {
		a := t.active[len(t.active)-1]
		a.tracked, a.tag = t.track(m.Source)
	}
	t.changed()
	return nil
}

func sameKey(a, b Modifier) bool { return a.ID == b.ID && a.Target == b.Target }

// magnitude is how far a modifier moves a value from "no change".
func magnitude(m Modifier) float64 {
	if m.Op == OpMultiply {
		return math.Abs(m.Amount - 1)
	}
	return math.Abs(m.Amount)
}

// Remove removes the modifiers with id that owner added. It returns how
// many it removed.
func (t *Table) Remove(id, owner string) int {
	n := len(t.active)
	t.active = slices.DeleteFunc(t.active, func(a *Active) bool { return a.ID == id && a.Owner == owner })
	if removed := n - len(t.active); removed > 0 {
		t.changed()
		return removed
	}
	return 0
}

// Expire removes the modifiers whose duration ends at this boundary
// (DurPitch, DurPA or DurInning).
func (t *Table) Expire(kind DurationKind) {
	n := len(t.active)
	t.active = slices.DeleteFunc(t.active, func(a *Active) bool { return a.Duration.Kind == kind })
	if len(t.active) != n {
		t.changed()
	}
}

// EventEmitted counts an event against NEvents modifiers, removing those
// that run out, and marks values stale (the state changed).
func (t *Table) EventEmitted() {
	t.Invalidate()
	if t.nEvents == 0 {
		return
	}
	n := len(t.active)
	t.active = slices.DeleteFunc(t.active, func(a *Active) bool {
		if a.Duration.Kind != DurEvents {
			return false
		}
		a.Remaining--
		return a.Remaining <= 0
	})
	if len(t.active) != n {
		t.changed()
	}
}

// Attr is player p's effective attribute: base changed by the modifiers
// that target p (by ID, team side or everyone) and whose conditions hold,
// then clamped to the attribute's range. Unrounded.
func (t *Table) Attr(p Ref, attr domain.AttrID, base int) float64 {
	v, applied := t.attr(p, attr, base)
	t.touch(applied)
	return v
}

// Peek is Attr without recording the modifiers as having changed a value:
// for reads that only decide engine bookkeeping (E24.2's broadcast check),
// so they don't tag events or fill the debug list.
func (t *Table) Peek(p Ref, attr domain.AttrID, base int) float64 {
	v, _ := t.attr(p, attr, base)
	return v
}

func (t *Table) attr(p Ref, attr domain.AttrID, base int) (float64, []*Active) {
	if len(t.active) == 0 {
		return float64(base), nil
	}
	var c *cacheVal
	if p.Slot >= 0 && p.Slot < MaxPlayers {
		c = &t.cache[p.Slot*int(domain.NumAttrs)+int(attr)]
		if c.version == t.version {
			return c.v, c.applied
		}
	}
	def := attr.Def()
	v, applied := t.compute(float64(base), func(a *Active) bool {
		return !a.isParam && a.attr == attr && a.targets(p.ID, p.Side)
	}, p.ID)
	v = clamp(v, float64(def.Min), float64(def.Max))
	if c != nil {
		*c = cacheVal{version: t.version, v: v, applied: applied}
	}
	return v, applied
}

// Param is a sim parameter's effective value: its neutral value changed by
// the modifiers on it, clamped to its range. Unknown keys read 0.
func (t *Table) Param(key string) float64 {
	def, ok := t.params[key]
	if !ok {
		return 0
	}
	if len(t.active) == 0 {
		return def.Neutral
	}
	v, applied := t.compute(def.Neutral, func(a *Active) bool { return a.isParam && a.Target.Attr == key }, "")
	t.touch(applied)
	return clamp(v, def.Min, def.Max)
}

func (t *Table) compute(base float64, match func(*Active) bool, actor domain.PlayerID) (float64, []*Active) {
	sum, prod := base, 1.0
	var set *Active
	var applied []*Active
	for _, a := range t.active {
		if !match(a) || !t.holds(a, actor) {
			continue
		}
		switch a.Op {
		case OpAdd:
			sum += a.Amount
		case OpMultiply:
			prod *= a.Amount
		case OpSet:
			set = a // the latest added wins
		}
		if a.tracked {
			applied = append(applied, a)
		}
	}
	if set != nil {
		return set.Amount, applied
	}
	return sum * prod, applied
}

func (a *Active) targets(p domain.PlayerID, side int) bool {
	switch a.Target.Who.Kind {
	case WhoPlayer:
		return a.Target.Who.Player == p
	case WhoSide:
		return a.Target.Who.Side == side
	}
	return true // WhoAll
}

// holds evaluates a's condition for actor.
func (t *Table) holds(a *Active, actor domain.PlayerID) bool {
	if a.prog == nil {
		return true
	}
	if a.failed {
		return false
	}
	out, err := expr.Run(a.prog, t.env(actor))
	if err == nil {
		b, ok := out.(bool)
		if ok {
			return b
		}
		err = fmt.Errorf("condition returned %T, not bool", out)
	}
	a.failed = true
	if t.onError != nil {
		t.onError(a, err)
	}
	return false
}

// touch records modifiers that changed a value, each once per event.
func (t *Table) touch(applied []*Active) {
	for _, a := range applied {
		if a.touched != t.gen+1 {
			a.touched = t.gen + 1
			t.touched = append(t.touched, a)
		}
	}
}

// TakeApplied returns the distinct modifiers that changed a value since the
// last call, in application order, and resets the record. The slice is
// reused: it's valid until the next call.
func (t *Table) TakeApplied() []Applied {
	t.gen++
	if len(t.touched) == 0 {
		return nil
	}
	if len(t.touched) > 1 {
		slices.SortFunc(t.touched, func(a, b *Active) int { return int(a.AddedOrder - b.AddedOrder) })
	}
	t.applied = t.applied[:0]
	for _, a := range t.touched {
		t.applied = append(t.applied, Applied{ID: a.ID, Source: a.Source, Attr: a.Target.Attr, Op: a.Op, Amount: a.Amount, Tag: a.tag})
	}
	t.touched = t.touched[:0]
	return t.applied
}

func clamp(v, lo, hi float64) float64 { return math.Min(math.Max(v, lo), hi) }

// ErrConsistencyModifier rejects a modifier on Consistency: it sets the
// spread of daily form, drawn once at game start (E24.3). The message
// starts with the attribute's name, like AbilityOnlyError's.
var ErrConsistencyModifier = errors.New("Consistency is read once at game start (daily form, E24.3): a modifier on it would do nothing") //nolint:staticcheck // ST1005: the attribute's name

// AbilityOnlyError is the error for a modifier on an attribute only
// abilities read, at game start (E24.4): the modifier would do nothing.
func AbilityOnlyError(attr string) error {
	return fmt.Errorf("%s is read only by abilities, at game start (E24.4): a modifier on it would do nothing", attr)
}
