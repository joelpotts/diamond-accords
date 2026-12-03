package abilities

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/expr-lang/expr/vm"

	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/effects"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// The hook factory for data abilities (E8.5). Its version is the
// interpreter's: bump it whenever a definition would play differently. An
// ability's own version is part of its stored definition.
const (
	DataFactory        = "abilities.data"
	DataFactoryVersion = "1"
)

func init() { hooks.Register(DataFactory, DataFactoryVersion, buildDataHook) }

// buildDataHook builds one player's ability from its spec and the
// definition stored with the game, so an edited YAML file can't change a
// replay.
func buildDataHook(s hooks.Spec, env hooks.BuildEnv) (hooks.Hook, error) {
	raw, err := env.Definition(s)
	if err != nil {
		return nil, err
	}
	var d Def
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("definition: %w", err)
	}
	owner, _ := s.Params["owner"].(string)
	if owner == "" {
		return nil, fmt.Errorf("spec %s: no owner", s.ID)
	}
	params, _ := s.Params["params"].(map[string]any)
	var scaled kit.Scaled
	if len(d.ScalesWith()) > 0 {
		a, ok := env.Attrs[domain.PlayerID(owner)]
		if !ok {
			return nil, fmt.Errorf("%s: no setup attributes for %s", d.ID, owner)
		}
		scaled = kit.ScaledOf(a)
	}
	return newDataHook(&d, domain.PlayerID(owner), params, scaled)
}

// dataHook is one player's data ability in one game. It keeps per-game
// state (announced once, an announcement waiting for its follow-up event,
// armed, the fires counted against a limit); a recovery rebuilds it and
// replays from the start, so it comes back the same.
type dataHook struct {
	def     *Def
	owner   domain.PlayerID
	params  map[string]any
	trigger effects.Trigger
	cond    *vm.Program
	when    *vm.Program // announce.when
	armWhen *vm.Program // arm.when
	// effects are the definition's with every amount_from resolved for the
	// owner (E24.4); scaled marks which, so announcements hide them.
	effects []effects.Effect
	scaled  []bool
	limit   kit.Limiter

	announced bool
	pending   bool
	armed     bool
}

// newDataHook builds the hook, resolving the scaled amounts and the limit
// once from the owner's game-start attributes.
func newDataHook(d *Def, owner domain.PlayerID, params map[string]any, s kit.Scaled) (*dataHook, error) {
	h := &dataHook{def: d, owner: owner, params: params}
	h.effects = make([]effects.Effect, len(d.Effects))
	h.scaled = make([]bool, len(d.Effects))
	for i, e := range d.Effects {
		h.effects[i] = e
		if m := e.Modifier; m != nil && m.AmountFrom != nil {
			r := *m
			r.Amount, r.AmountFrom = float64(m.AmountFrom.Amount(s)), nil
			h.effects[i].Modifier, h.scaled[i] = &r, true
		}
	}
	h.limit.Max = d.Limit
	if d.LimitFrom != nil {
		h.limit.Max = d.LimitFrom.Limit(s)
	}
	var err error
	if d.Arm != nil && d.Arm.When != "" {
		if h.armWhen, err = effects.Compile(d.Arm.When); err != nil {
			return nil, err
		}
	}
	if h.trigger, err = effects.ParseTrigger(d.Trigger); err != nil {
		return nil, err
	}
	if d.Condition != "" {
		if h.cond, err = effects.Compile(d.Condition); err != nil {
			return nil, err
		}
	}
	if d.Announce.When != "" {
		if h.when, err = effects.Compile(d.Announce.When); err != nil {
			return nil, err
		}
	}
	return h, nil
}

func (h *dataHook) ID() string      { return HookID(h.def.ID, h.owner) }
func (h *dataHook) Priority() int   { return *h.def.Priority }
func (h *dataHook) Version() string { return DataFactoryVersion }
func (h *dataHook) Source() string  { return "ability:" + h.def.ID }

func (h *dataHook) Phases() []hooks.Phase {
	ph := []hooks.Phase{h.trigger.Phase}
	if (h.def.Announce.Mode == AnnounceDeferred || h.def.Arm != nil) && h.trigger.Phase != hooks.PhaseOnEvent {
		ph = append(ph, hooks.PhaseOnEvent)
	}
	return ph
}

// EventTypes are the trigger's event, a deferred announcement's and the
// arming event.
func (h *dataHook) EventTypes() []string {
	var ts []string
	if h.trigger.Phase == hooks.PhaseOnEvent {
		ts = append(ts, h.trigger.Event)
	}
	if h.def.Announce.Mode == AnnounceDeferred && !slices.Contains(ts, h.def.Announce.On) {
		ts = append(ts, h.def.Announce.On)
	}
	if h.def.Arm != nil && !slices.Contains(ts, h.def.Arm.On) {
		ts = append(ts, h.def.Arm.On)
	}
	return ts
}

// isEvent reports whether hc is an on-event call for key (an event type or
// a custom key).
func isEvent(hc *hooks.Context, key string) bool {
	return hc.Phase == hooks.PhaseOnEvent && hc.Event != nil &&
		(string(hc.Event.Type) == key || hooks.EventKey(hc.Event) == key)
}

func (h *dataHook) Handle(hc *hooks.Context) error {
	if h.trigger.Matches(hc) {
		if err := h.fire(hc); err != nil {
			return err
		}
	}
	// Arming comes after the trigger, so one event can't arm and fire.
	if a := h.def.Arm; a != nil && !h.armed && !h.limit.Done() && isEvent(hc, a.On) {
		ok := true
		if h.armWhen != nil {
			var err error
			if ok, err = effects.Eval(h.armWhen, h.env(hc)); err != nil {
				return fmt.Errorf("%s arm.when: %w", h.def.ID, err)
			}
		}
		h.armed = ok
	}
	if h.pending && isEvent(hc, h.def.Announce.On) {
		ok := true
		if h.when != nil {
			var err error
			if ok, err = effects.Eval(h.when, h.env(hc)); err != nil {
				return fmt.Errorf("%s announce.when: %w", h.def.ID, err)
			}
		}
		if ok {
			h.pending = false
			h.announce(hc)
		}
	}
	return nil
}

// fire runs the ability: owner pre-filter, the limit and arming (a used-up
// or unarmed ability checks nothing and draws nothing), condition, proc
// roll (only when it could go either way, so an ability that always or
// never fires draws nothing), then the effects and the announcement.
func (h *dataHook) fire(hc *hooks.Context) error {
	if !kit.OwnerIs(hc, h.owner, h.def.Owner) {
		return nil
	}
	if h.limit.Done() || h.def.Arm != nil && !h.armed {
		return nil
	}
	env := h.env(hc)
	if h.cond != nil {
		ok, err := effects.Eval(h.cond, env)
		if err != nil {
			return fmt.Errorf("%s condition: %w", h.def.ID, err)
		}
		if !ok {
			return nil
		}
	}
	if !kit.Proc(hc, *h.def.ProcChance) {
		return nil
	}
	side := 0
	if env.Actor.IsHome {
		side = 1
	}
	h.limit.Take()
	h.armed = false
	for i, e := range h.effects {
		switch {
		case e.Modifier != nil:
			id := h.def.ID + ":" + string(h.owner) + ":" + strconv.Itoa(i)
			hc.AddModifier(e.Modifier.Modifier(id, h.Source(), h.owner, side))
		case e.Emit != nil:
			hc.Emit(e.Emit.Event())
		}
	}
	switch h.def.Announce.Mode {
	case AnnounceAlways:
		h.announce(hc)
	case AnnounceOncePerGame:
		if !h.announced {
			h.announced = true
			h.announce(hc)
		}
	case AnnounceDeferred:
		h.pending = true
	}
	return nil
}

func (h *dataHook) env(hc *hooks.Context) effects.Env {
	c := mods.NewCondEnv(&hc.State, h.owner)
	return effects.Env{State: c.State, Actor: c.Actor, Event: effects.NewEventView(hc.Event), Params: h.params}
}

// announce emits ability_triggered (kit.Announce; E9.4 makes the payload
// official).
func (h *dataHook) announce(hc *hooks.Context) {
	d := h.def
	effs := make([]events.AbilityEffect, 0, len(h.effects))
	for i, e := range h.effects {
		if m := e.Modifier; m != nil {
			ae := events.AbilityEffect{Attr: m.Attr, Op: m.Op, Amount: m.Amount, Duration: m.Duration, Target: m.Target}
			if h.scaled[i] {
				ae.Amount, ae.Scaled = 0, true // a hidden attribute's band (E24.4)
			}
			effs = append(effs, ae)
		}
	}
	kit.Announce(hc, kit.Announcement{
		AbilityID: d.ID, Name: d.Name, Version: strconv.Itoa(d.Version), Owner: h.owner, Polarity: d.Polarity,
		Trigger: d.Trigger, NarrationKey: d.NarrationKey, Importance: d.Importance, Effects: effs,
	})
}
