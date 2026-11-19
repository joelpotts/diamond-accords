package flavor

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/expr-lang/expr/vm"

	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/effects"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/gameevents"
	"baseball-sim/internal/hooks"
)

// The flavor hook (E10.4).
const (
	HookID         = "flavor"
	Factory        = "gameevents.flavor"
	FactoryVersion = "1"
	Priority       = 50 // after the weather (10), before abilities (100)
	DefinitionKey  = "flavor"
	Subtype        = "flavor_event"
	// pasPerHalf is how far into a half-inning a random moment can be: the
	// 1st to 3rd plate appearance.
	pasPerHalf = 3
)

func init() { hooks.Register(Factory, FactoryVersion, build) }

// Params tune a game's flavor events (E10.5 sets them per season).
type Params struct {
	RatePerGame float64                `json:"ratePerGame"` // random events per game on average (Poisson)
	MaxPerGame  int                    `json:"maxPerGame"`
	MaxActive   int                    `json:"maxActive"` // hindrances and boons running at once
	Events      map[string]EventParams `json:"events,omitempty"`
}

// EventParams override one event's definition; nil keeps it.
type EventParams struct {
	Enabled *bool    `json:"enabled,omitempty"`
	Weight  *float64 `json:"weight,omitempty"`
	Chance  *float64 `json:"chance,omitempty"`
}

// DefaultParams: about one random event a game, at most three, one
// hindrance or boon at a time.
func DefaultParams() Params { return Params{RatePerGame: 1, MaxPerGame: 3, MaxActive: 1} }

func (p Params) validate() error {
	switch {
	case math.IsNaN(p.RatePerGame) || p.RatePerGame < 0 || p.RatePerGame > 20:
		return fmt.Errorf("ratePerGame %v: want 0..20", p.RatePerGame)
	case p.MaxPerGame < 0 || p.MaxActive < 1:
		return fmt.Errorf("maxPerGame %d, maxActive %d: want >= 0 and >= 1", p.MaxPerGame, p.MaxActive)
	}
	for id, e := range p.Events {
		if e.Weight != nil && !(*e.Weight >= 0) || e.Chance != nil && !(*e.Chance >= 0 && *e.Chance <= 1) {
			return fmt.Errorf("events.%s: weight >= 0 and chance 0..1", id)
		}
	}
	return nil
}

// Spec is the flavor hook's spec for a game in park, with the catalog's
// definitions (stored with the game) and params. Nil when the catalog is
// empty: no flavor events, no hook.
func Spec(c *Catalog, p Params, park domain.Park) (*hooks.Spec, json.RawMessage, error) {
	if c.Len() == 0 {
		return nil, nil, nil
	}
	if err := p.validate(); err != nil {
		return nil, nil, err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, nil, err
	}
	var params map[string]any
	if err := json.Unmarshal(b, &params); err != nil {
		return nil, nil, err
	}
	params["park"] = gameevents.WeatherSpec(park).Params // the exposure, for wind shifts
	return &hooks.Spec{
		ID: HookID, Kind: hooks.KindGlobal, Factory: Factory, Version: FactoryVersion, Priority: Priority,
		Definition: DefinitionKey, Params: params,
	}, c.Definition(), nil
}

// event is one enabled flavor event, ready to run.
type event struct {
	def    *Def
	random bool
	trig   effects.Trigger
	cond   *vm.Program
	weight float64
	chance float64
}

// moment is a planned random flavor event: a half-inning and a plate
// appearance in it (1-3).
type moment struct {
	Inning int    `json:"inning"`
	Half   string `json:"half"`
	PA     int    `json:"pa"`
}

// hook is one game's flavor events. Its state is per game; a recovery
// rebuilds it and replays from the start.
type hook struct {
	params    Params
	defs      map[string]*Def // every definition, enabled or not, by ID
	exposure  domain.WindExposure
	dome      bool
	random    []*event // trigger random
	triggered []*event // a phase or OnEvent
	phases    []hooks.Phase
	types     []string

	plan     []moment
	half     moment   // the current half-inning (PA counts in it)
	active   []string // hindrances and boons running, in the order they started
	deferred *event   // a random wind shift waiting for the inning to end
}

func build(s hooks.Spec, env hooks.BuildEnv) (hooks.Hook, error) {
	raw, err := env.Definition(s)
	if err != nil {
		return nil, err
	}
	var defs []*Def
	if err := json.Unmarshal(raw, &defs); err != nil {
		return nil, fmt.Errorf("definitions: %w", err)
	}
	b, err := json.Marshal(s.Params)
	if err != nil {
		return nil, err
	}
	h := &hook{params: DefaultParams(), defs: map[string]*Def{}}
	for _, d := range defs {
		h.defs[d.ID] = d
	}
	if err := json.Unmarshal(b, &h.params); err != nil {
		return nil, fmt.Errorf("params: %w", err)
	}
	if err := h.params.validate(); err != nil {
		return nil, err
	}
	park, _ := s.Params["park"].(map[string]any)
	h.exposure.MeanMph, _ = park["meanMph"].(float64)
	h.exposure.SDMph, _ = park["sdMph"].(float64)
	h.dome, _ = park["dome"].(bool)
	if p, ok := park["prevailing"].(string); ok {
		h.exposure.Prevailing = domain.WindDir(p)
	}

	phases := []hooks.Phase{hooks.PhaseGameStart, hooks.PhasePlateAppearanceStart, hooks.PhaseInningEnd}
	for _, d := range defs { // sorted by ID: the order events are checked in
		ep := h.params.Events[d.ID]
		if ep.Enabled != nil && !*ep.Enabled {
			continue
		}
		e := &event{def: d, random: d.Trigger == TriggerRandom, weight: *d.Weight, chance: *d.Chance}
		if ep.Weight != nil {
			e.weight = *ep.Weight
		}
		if ep.Chance != nil {
			e.chance = *ep.Chance
		}
		if d.Condition != "" {
			if e.cond, err = effects.CompileFor(d.Condition, Env{}); err != nil {
				return nil, err
			}
		}
		if e.random {
			h.random = append(h.random, e)
			continue
		}
		if e.trig, err = effects.ParseTrigger(d.Trigger); err != nil {
			return nil, err
		}
		h.triggered = append(h.triggered, e)
		if !slices.Contains(phases, e.trig.Phase) {
			phases = append(phases, e.trig.Phase)
		}
		if e.trig.Phase == hooks.PhaseOnEvent && !slices.Contains(h.types, e.trig.Event) {
			h.types = append(h.types, e.trig.Event)
		}
	}
	h.phases = phases
	return h, nil
}

func (*hook) ID() string              { return HookID }
func (h *hook) Phases() []hooks.Phase { return h.phases }
func (*hook) Priority() int           { return Priority }
func (*hook) Version() string         { return FactoryVersion }
func (h *hook) EventTypes() []string  { return h.types }

func (h *hook) Handle(hc *hooks.Context) error {
	h.refresh(hc)
	switch hc.Phase {
	case hooks.PhaseGameStart:
		h.planGame(hc)
	case hooks.PhasePlateAppearanceStart:
		if cur := halfOf(hc); cur.Inning != h.half.Inning || cur.Half != h.half.Half {
			h.half = cur
		}
		h.half.PA++
		if slices.Contains(h.plan, h.half) {
			if err := h.pickRandom(hc); err != nil {
				return err
			}
		}
	case hooks.PhaseInningEnd:
		if e := h.deferred; e != nil {
			h.deferred = nil
			h.fire(hc, e)
		}
	}
	for _, e := range h.triggered {
		if !e.trig.Matches(hc) {
			continue
		}
		ok, err := h.qualifies(hc, e)
		if err != nil {
			return err
		}
		if ok && kit.Proc(hc, e.chance) {
			h.fire(hc, e)
		}
	}
	return nil
}

// refresh drops the hindrances and boons whose modifiers have all expired
// (or were removed), at the start of a call. Within the call h.active is
// kept up to date by fire: the call's own requests aren't applied yet.
// The modifier IDs are flavor:<id>:<n>.
func (h *hook) refresh(hc *hooks.Context) {
	if len(h.active) == 0 {
		return
	}
	ids := hc.ActiveModifiers()
	h.active = slices.DeleteFunc(h.active, func(id string) bool {
		return !slices.ContainsFunc(ids, func(m string) bool { return strings.HasPrefix(m, "flavor:"+id+":") })
	})
}

func halfOf(hc *hooks.Context) moment {
	return moment{Inning: hc.State.Inning, Half: string(hc.State.Half)}
}

// planGame rolls the random moments: how many (Poisson, capped), which
// half-innings, and which plate appearance in each. Always the same draws
// whichever events are enabled, so disabling one doesn't reshuffle the
// plan: one for the count, a permutation of the regulation half-innings,
// then one per moment.
func (h *hook) planGame(hc *hooks.Context) {
	r := hc.RNG
	halves := 2 * max(hc.State.Innings, 1)
	n := poisson(r.Float64(), h.params.RatePerGame)
	n = min(n, h.params.MaxPerGame, halves)
	order := r.Perm(halves)[:n]
	slices.Sort(order)
	h.plan = h.plan[:0]
	for _, i := range order {
		half := "top"
		if i%2 == 1 {
			half = "bottom"
		}
		h.plan = append(h.plan, moment{Inning: i/2 + 1, Half: half, PA: 1 + r.IntN(pasPerHalf)})
	}
	hc.SetFlag("plan", h.plan)
}

// poisson is the inverse CDF of Poisson(rate) at u: one draw.
func poisson(u, rate float64) int {
	p := math.Exp(-rate)
	cdf := p
	k := 0
	for u > cdf && k < 100 {
		k++
		p *= rate / float64(k)
		cdf += p
	}
	return k
}

// pickRandom picks a random event at a planned moment, by weight among
// those that qualify now. Always one draw, even when none does.
func (h *hook) pickRandom(hc *hooks.Context) error {
	x := hc.RNG.Float64()
	var cands []*event
	total := 0.0
	for _, e := range h.random {
		ok, err := h.qualifies(hc, e)
		if err != nil {
			return err
		}
		if ok && e.weight > 0 {
			cands = append(cands, e)
			total += e.weight
		}
	}
	x *= total
	for _, e := range cands {
		if x < e.weight || e == cands[len(cands)-1] {
			if e.def.Has("wind_shift") {
				h.deferred = e // the wind changes only between half-innings
				return nil
			}
			h.fire(hc, e)
			return nil
		}
		x -= e.weight
	}
	return nil
}

// qualifies: its condition holds, a hindrance or boon has room (max
// active), and a clear has something to clear.
func (h *hook) qualifies(hc *hooks.Context, e *event) (bool, error) {
	if e.def.HasModifiers() && len(h.active) >= h.params.MaxActive {
		return false, nil
	}
	if e.def.Has("clear") && len(h.active) == 0 {
		return false, nil
	}
	if e.cond == nil {
		return true, nil
	}
	ok, err := effects.EvalAny(e.cond, h.env(hc))
	if err != nil {
		return false, fmt.Errorf("%s condition: %w", e.def.ID, err)
	}
	return ok, nil
}

func (h *hook) env(hc *hooks.Context) Env {
	c := mods.NewCondEnv(&hc.State, "")
	margin := hc.State.Score[state.Home] - hc.State.Score[state.Away]
	env := Env{State: State{CondState: c.State, Tied: margin == 0, Margin: max(margin, -margin)},
		Event: effects.NewEventView(hc.Event)}
	if len(h.active) > 0 {
		env.State.Flavor.Active = h.active[len(h.active)-1]
		if d, ok := h.defs[env.State.Flavor.Active]; ok {
			env.State.Flavor.Kind = d.Kind
		}
	}
	return env
}

// fire runs a flavor event: its modifiers on everyone, or its actions, and
// the flavor_event (two with a pause: the start, held for the delay, then
// the end).
func (h *hook) fire(hc *hooks.Context, e *event) {
	d := e.def
	p := events.FlavorEvent{EventID: d.ID, Name: d.Name, Kind: d.Kind, Phase: "start"}
	tags := []string{"flavor", "flavor:" + d.ID, "flavor_kind:" + d.Kind}
	src := "flavor:" + d.ID
	for i, eff := range d.Effects {
		m := eff.Modifier
		hc.AddModifier(m.Modifier(fmt.Sprintf("%s:%d", src, i), src, "", 0))
		p.Effects = append(p.Effects, events.FlavorEffect{Attr: m.Attr, Op: m.Op, Amount: m.Amount, Duration: m.Duration})
	}
	if d.HasModifiers() {
		h.active = append(h.active, d.ID)
	}
	var delay *Delay
	var wind bool
	for _, a := range d.Actions {
		switch {
		case a.Delay != nil && delay == nil:
			delay = a.Delay
		case a.WindShift != nil:
			wind = true
		case a.Clear != nil && len(h.active) > 0 && p.Cleared == "":
			p.Cleared = h.active[len(h.active)-1]
			h.active = h.active[:len(h.active)-1]
		}
	}
	p.Variants = h.pickVariants(hc, d)
	var w state.Wind
	if wind { // a draw only for a wind shift
		w = gameevents.GenerateWind(hc.RNG, h.exposure, h.dome)
		p.Wind = &events.Wind{Mph: w.Mph, Dir: w.Direction()}
	}

	if delay != nil {
		hc.Interrupt(hooks.Interruption{Subtype: Subtype, DelayMs: delay.Ms, NarrationKey: d.NarrationKey,
			Importance: d.Importance, Payload: p.Fields(), Tags: tags, Reason: "flavor:" + d.ID})
	} else {
		hc.Emit(hooks.CustomEvent{Subtype: Subtype, NarrationKey: d.NarrationKey, Importance: d.Importance,
			Payload: p.Fields(), Tags: tags})
	}
	if p.Cleared != "" {
		for _, id := range hc.ActiveModifiers() {
			if strings.HasPrefix(id, "flavor:"+p.Cleared+":") {
				hc.RemoveModifier(id)
			}
		}
	}
	if wind {
		hc.SetWind(w)
	}
	if delay != nil {
		end := events.FlavorEvent{EventID: d.ID, Name: d.Name, Kind: d.Kind, Phase: "end", Variants: p.Variants}
		hc.Emit(hooks.CustomEvent{Subtype: Subtype, NarrationKey: delay.EndKey, Importance: d.Importance,
			Payload: end.Fields(), Tags: tags})
	}
}

// pickVariants draws one value per variants field, in field order: one
// draw each, and none for an event without variants.
func (h *hook) pickVariants(hc *hooks.Context, d *Def) map[string]string {
	if len(d.Variants) == 0 {
		return nil
	}
	names := make([]string, 0, len(d.Variants))
	for name := range d.Variants {
		names = append(names, name)
	}
	slices.Sort(names)
	out := make(map[string]string, len(names))
	for _, name := range names {
		vs := d.Variants[name]
		out[name] = vs[hc.RNG.IntN(len(vs))]
	}
	return out
}
