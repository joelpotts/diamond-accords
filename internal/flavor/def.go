// Package flavor is flavor events (E10.4): things that happen to a whole
// game, defined as data in content/flavor. A hindrance lowers every
// player's attributes for a while, a boon raises them, and an action
// pauses play, shifts the wind or ends the hindrance or boon early. They
// always hit every player in the game, on both teams: fair by
// construction. One global hook, flavor, runs them all (hook.go).
package flavor

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/effects"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// Kinds.
const (
	KindHindrance = "hindrance"
	KindBoon      = "boon"
	KindAction    = "action"
)

// TriggerRandom is a pre-rolled random moment (Params.RatePerGame).
const TriggerRandom = "random"

var (
	idRE      = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	variantRE = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
)

// Def is one flavor event: YAML in content/flavor, stored as canonical
// JSON with every game that can have it (E8.5).
type Def struct {
	ID      string `yaml:"id" json:"id"`
	Name    string `yaml:"name" json:"name"`
	Faction string `yaml:"faction" json:"faction"` // internal only: who caused it (lore §0)
	Origin  string `yaml:"origin" json:"origin"`   // internal only: how, for writers
	Kind    string `yaml:"kind" json:"kind"`
	// Trigger is "random" (default) or a phase / OnEvent(<type>).
	Trigger   string `yaml:"trigger" json:"trigger"`
	Condition string `yaml:"condition" json:"condition,omitempty"`
	// Weight is the chance of being picked at a random moment, relative to
	// the others. Default 1.
	Weight *float64 `yaml:"weight" json:"weight"`
	// Chance is the proc chance per qualifying trigger (phase and OnEvent
	// triggers). Default 1.
	Chance       *float64         `yaml:"chance" json:"chance"`
	Importance   int              `yaml:"importance" json:"importance"`
	Effects      []effects.Effect `yaml:"effects" json:"effects,omitempty"` // hindrance, boon: modifiers on everyone
	Actions      []Action         `yaml:"actions" json:"actions,omitempty"` // action
	NarrationKey string           `yaml:"narration_key" json:"narrationKey"`
	// Variants are payload fields picked at random when it fires (E10.6),
	// e.g. specimen: [a two-headed squirrel, a glowing raccoon]. Narration
	// reads them as {{.Payload.<field>}}.
	Variants map[string][]string `yaml:"variants" json:"variants,omitempty"`
}

// Action is one thing an action event does.
type Action struct {
	Delay     *Delay    `yaml:"delay,omitempty" json:"delay,omitempty"`
	WindShift *struct{} `yaml:"wind_shift,omitempty" json:"windShift,omitempty"`
	Clear     *struct{} `yaml:"clear,omitempty" json:"clear,omitempty"`
}

// Delay pauses play (E8.3 Interrupt), then a second line.
type Delay struct {
	Ms     int    `yaml:"ms" json:"ms"`
	EndKey string `yaml:"end_key" json:"endKey"` // default flavor.<id>.end
}

// MaxDelayMs caps one pause: the runner's default cap on one event's
// display time (RUNNER_PACING_MAX_DELAY_MS).
const MaxDelayMs = 30000

// HasModifiers reports a hindrance or boon.
func (d *Def) HasModifiers() bool { return d.Kind == KindHindrance || d.Kind == KindBoon }

// Has reports whether an action event does a kind of action.
func (d *Def) Has(kind string) bool {
	for _, a := range d.Actions {
		switch {
		case kind == "delay" && a.Delay != nil, kind == "wind_shift" && a.WindShift != nil, kind == "clear" && a.Clear != nil:
			return true
		}
	}
	return false
}

func (d *Def) normalize() {
	if d.Trigger == "" {
		d.Trigger = TriggerRandom
	}
	if d.Weight == nil {
		one := 1.0
		d.Weight = &one
	}
	if d.Chance == nil {
		one := 1.0
		d.Chance = &one
	}
	if d.Importance == 0 {
		d.Importance = 1
	}
	if d.NarrationKey == "" {
		d.NarrationKey = "flavor." + d.ID
	}
	for i := range d.Effects {
		if m := d.Effects[i].Modifier; m != nil {
			if m.Target == "" {
				m.Target = effects.TargetAll
			}
			if m.Stacking == "" {
				m.Stacking = "replace"
			}
		}
	}
	for _, a := range d.Actions {
		if a.Delay != nil && a.Delay.EndKey == "" {
			a.Delay.EndKey = d.NarrationKey + ".end"
		}
	}
}

// allowedDuration: short and readable, never the whole game.
func allowedDuration(s string) bool {
	return s == "ThisPA" || s == "ThisInning" || strings.HasPrefix(s, "NEvents(")
}

func (d *Def) validate(params map[string]bool) error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if !idRE.MatchString(d.ID) {
		add("id %q: want %s", d.ID, idRE)
	}
	if strings.TrimSpace(d.Name) == "" {
		add("name is required")
	}
	if !slices.Contains(abilities.Factions, d.Faction) {
		add("faction %q isn't one of the lore's (%s)", d.Faction, strings.Join(abilities.Factions, ", "))
	}
	if strings.TrimSpace(d.Origin) == "" {
		add("origin is required (one in-world sentence; internal only)")
	}
	var trig effects.Trigger
	if d.Trigger != TriggerRandom {
		var err error
		if trig, err = effects.ParseTrigger(d.Trigger); err != nil {
			errs = append(errs, err)
		}
	}
	if d.Condition != "" {
		if _, err := effects.CompileFor(d.Condition, Env{}); err != nil {
			errs = append(errs, err)
		}
	}
	if w := *d.Weight; math.IsNaN(w) || w < 0 || math.IsInf(w, 0) {
		add("weight %v: want 0 or more", w)
	}
	if c := *d.Chance; math.IsNaN(c) || c < 0 || c > 1 {
		add("chance %v: want 0 to 1", c)
	}
	if d.Importance < 0 || d.Importance > 3 {
		add("importance %d: want 0-3", d.Importance)
	}
	for name, vs := range d.Variants {
		switch {
		case !variantRE.MatchString(name):
			add("variants.%s: want a field name like %s", name, variantRE)
		case slices.Contains(events.FlavorReserved, name):
			add("variants.%s: the payload already has that field", name)
		case len(vs) == 0 || slices.ContainsFunc(vs, func(v string) bool { return strings.TrimSpace(v) == "" }):
			add("variants.%s: want a list of non-empty values", name)
		}
	}
	switch d.Kind {
	case KindHindrance, KindBoon:
		if len(d.Effects) == 0 || len(d.Actions) > 0 {
			add("a %s has modifier effects and no actions", d.Kind)
		}
		for i, e := range d.Effects {
			if err := d.validateEffect(e, params); err != nil {
				add("effect %d: %v", i+1, err)
			}
		}
	case KindAction:
		if len(d.Actions) == 0 || len(d.Effects) > 0 {
			add("an action has actions and no effects")
		}
		for i, a := range d.Actions {
			n := 0
			for _, set := range []bool{a.Delay != nil, a.WindShift != nil, a.Clear != nil} {
				if set {
					n++
				}
			}
			if n != 1 {
				add("action %d: want exactly one of delay, wind_shift or clear", i+1)
			}
			if a.Delay != nil && (a.Delay.Ms <= 0 || a.Delay.Ms > MaxDelayMs) {
				add("action %d: delay %d ms, want 1..%d", i+1, a.Delay.Ms, MaxDelayMs)
			}
		}
		// The wind changes only between half-innings (E10.1 SetWind).
		if d.Has("wind_shift") && d.Trigger != TriggerRandom &&
			trig.Phase != hooks.PhaseInningStart && trig.Phase != hooks.PhaseInningEnd {
			add("wind_shift needs trigger random, InningStart or InningEnd")
		}
	default:
		add("kind %q: want hindrance, boon or action", d.Kind)
	}
	return errors.Join(errs...)
}

// validateEffect: a modifier on everyone, short, and in the kind's
// direction (a hindrance only lowers, a boon only raises).
func (d *Def) validateEffect(e effects.Effect, params map[string]bool) error {
	if e.Modifier == nil {
		return errors.New("only modifier effects")
	}
	if err := e.Validate(params); err != nil {
		return err
	}
	m := e.Modifier
	var errs []error
	if m.Target != effects.TargetAll {
		errs = append(errs, fmt.Errorf("target %q: flavor events hit every player (all)", m.Target))
	}
	if !allowedDuration(m.Duration) {
		errs = append(errs, fmt.Errorf("duration %s: want ThisPA, ThisInning or NEvents(n)", m.Duration))
	}
	op, _ := mods.ParseOp(m.Op)
	lowers := op == mods.OpAdd && m.Amount < 0 || op == mods.OpMultiply && m.Amount < 1
	raises := op == mods.OpAdd && m.Amount > 0 || op == mods.OpMultiply && m.Amount > 1
	switch {
	case op == mods.OpSet:
		errs = append(errs, errors.New("op set: want add or multiply"))
	case d.Kind == KindHindrance && !lowers:
		errs = append(errs, fmt.Errorf("a hindrance only lowers attributes (%s %v)", m.Op, m.Amount))
	case d.Kind == KindBoon && !raises:
		errs = append(errs, fmt.Errorf("a boon only raises attributes (%s %v)", m.Op, m.Amount))
	}
	return errors.Join(errs...)
}

// Allowed keys, for strict decoding with line numbers.
var (
	defKeys = keys("id", "name", "faction", "origin", "kind", "trigger", "condition", "weight", "chance",
		"importance", "effects", "actions", "narration_key", "variants")
	effectKeys   = keys("modifier")
	modifierKeys = keys("target", "attr", "op", "amount", "duration", "stacking", "condition")
	actionKeys   = keys("delay", "wind_shift", "clear")
	delayKeys    = keys("ms", "end_key")
)

func keys(ks ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range ks {
		m[k] = true
	}
	return m
}

// unknownKeys reports keys a mapping has that allowed doesn't, recursing
// into effects and actions.
func unknownKeys(n *yaml.Node, allowed map[string]bool, path string) []error {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	var errs []error
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !allowed[k.Value] {
			errs = append(errs, fmt.Errorf("line %d: unknown key %s%s", k.Line, path, k.Value))
			continue
		}
		switch k.Value {
		case "effects":
			for _, e := range v.Content {
				errs = append(errs, unknownKeys(e, effectKeys, "effects.")...)
			}
		case "modifier":
			errs = append(errs, unknownKeys(v, modifierKeys, "modifier.")...)
		case "actions":
			for _, a := range v.Content {
				errs = append(errs, unknownKeys(a, actionKeys, "actions.")...)
			}
		case "delay":
			errs = append(errs, unknownKeys(v, delayKeys, "delay.")...)
		}
	}
	return errs
}
