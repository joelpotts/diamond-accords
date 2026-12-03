package abilities

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/effects"
	"baseball-sim/internal/hooks"
)

// Owners: the role the owning player must be in for the ability to be
// checked (a pre-filter before its condition).
const (
	OwnerBatter  = kit.RoleBatter
	OwnerPitcher = kit.RolePitcher
	OwnerFielder = kit.RoleFielder
	OwnerRunner  = kit.RoleRunner
	OwnerAny     = kit.RoleAny
)

// Draw groups for draw_for: who the player generator may give the ability.
const (
	DrawPosition = "position" // the eight position players
	DrawPitcher  = "pitcher"
)

// Announce modes: when an ability says it fired (an ability_triggered
// custom event, E9.4).
const (
	AnnounceAlways      = "always"        // every time it fires
	AnnounceNone        = "none"          // never
	AnnounceOncePerGame = "once_per_game" // the first time only
	AnnounceDeferred    = "on"            // later, on a follow-up event: {on: <type>, when: <expr>}
)

// Factions an ability can come from (lore.md). Internal design data: never
// shown or served.
var Factions = []string{
	"OmniDyne", "Synthexa", "NovaCast", "Aurelian", "Gulp", "Helios",
	"Byte Knights", "Order of the Horsehide", "Null Pointers", "Runoffs", "Chrome Mongrels",
	"Church of the Infinite Inning", "Phreak Show", "Bleacher Battalions", "Accord League", "unaffiliated",
}

var idRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Def is a data ability (E9.1): YAML in content/abilities, stored as
// canonical JSON with each game that uses it (E8.5).
type Def struct {
	ID          string `yaml:"id" json:"id"`
	Name        string `yaml:"name" json:"name"`
	Description string `yaml:"description" json:"description"` // user-facing
	Faction     string `yaml:"faction" json:"faction"`         // internal only
	Origin      string `yaml:"origin" json:"origin"`           // internal only
	Version     int    `yaml:"version" json:"version"`
	Owner       string `yaml:"owner" json:"owner"`
	// DrawFor is who the generator may give it: position players, pitchers
	// or both. Defaults from Owner.
	DrawFor      []string         `yaml:"draw_for" json:"drawFor"`
	Trigger      string           `yaml:"trigger" json:"trigger"`
	Condition    string           `yaml:"condition" json:"condition,omitempty"`
	ProcChance   *float64         `yaml:"proc_chance" json:"procChance"`
	Effects      []effects.Effect `yaml:"effects" json:"effects"`
	NarrationKey string           `yaml:"narration_key" json:"narrationKey,omitempty"`
	Announce     Announce         `yaml:"announce" json:"announce"`
	Importance   int              `yaml:"importance" json:"importance"`
	Polarity     string           `yaml:"polarity" json:"polarity"`
	Priority     *int             `yaml:"priority" json:"priority"`
	// Limit and LimitFrom cap how many times a game it fires (E24.4): a
	// fixed number, or one that scales with the owner's Leadership,
	// Stamina or Durability. At most one; neither means no limit.
	Limit     int            `yaml:"limit" json:"limit,omitempty"`
	LimitFrom *kit.LimitFrom `yaml:"limit_from" json:"limitFrom,omitempty"`
	// Arm makes it fire only after an arming event: the event arms it, its
	// trigger fires it, and firing disarms it (E24.4, "after X, next time Y").
	Arm *Arm `yaml:"arm" json:"arm,omitempty"`
}

// Arm is the event that arms an ability, and an optional condition on it.
type Arm struct {
	On   string `yaml:"on" json:"on"`
	When string `yaml:"when" json:"when,omitempty"`
}

// ScalesWith lists the attributes the ability scales with (limit_from and
// every amount_from), sorted and unique: what E19.2's requires_scaled and
// E20.1's Prototype check read.
func (d *Def) ScalesWith() []string {
	var out []string
	if d.LimitFrom != nil {
		out = append(out, d.LimitFrom.Attr)
	}
	for _, e := range d.Effects {
		if m := e.Modifier; m != nil && m.AmountFrom != nil {
			out = append(out, m.AmountFrom.Attr)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Announce is when the ability announces itself: a mode, or (mode "on") a
// follow-up event type and an optional condition on it.
type Announce struct {
	Mode string `json:"mode"`
	On   string `json:"on,omitempty"`
	When string `json:"when,omitempty"`
}

// UnmarshalYAML reads "always", "none", "once_per_game" or
// {on: <event type>, when: <expr>}.
func (a *Announce) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		a.Mode = n.Value
		return nil
	case yaml.MappingNode:
		var m struct {
			On   string `yaml:"on"`
			When string `yaml:"when"`
		}
		if err := n.Decode(&m); err != nil {
			return err
		}
		*a = Announce{Mode: AnnounceDeferred, On: m.On, When: m.When}
		return nil
	}
	return fmt.Errorf("line %d: announce: want a mode or {on, when}", n.Line)
}

// normalize fills the defaults.
func (d *Def) normalize() {
	if d.Version == 0 {
		d.Version = 1
	}
	if d.ProcChance == nil {
		one := 1.0
		d.ProcChance = &one
	}
	if d.Importance == 0 {
		d.Importance = 1
	}
	if d.Polarity == "" {
		d.Polarity = "positive"
	}
	if d.Priority == nil {
		p := 100
		d.Priority = &p
	}
	if d.LimitFrom != nil && d.LimitFrom.Min == 0 {
		d.LimitFrom.Min = 1
	}
	if d.Announce.Mode == "" {
		d.Announce.Mode = AnnounceNone
		if d.NarrationKey != "" {
			d.Announce.Mode = AnnounceAlways
		}
	}
	if len(d.DrawFor) == 0 {
		switch d.Owner {
		case OwnerPitcher:
			d.DrawFor = []string{DrawPitcher}
		case OwnerFielder, OwnerRunner:
			d.DrawFor = []string{DrawPosition}
		default:
			d.DrawFor = []string{DrawPosition, DrawPitcher}
		}
	}
	for i := range d.Effects {
		if m := d.Effects[i].Modifier; m != nil {
			if m.Target == "" {
				m.Target = effects.TargetSelf
			}
			if m.Stacking == "" {
				m.Stacking = "replace"
			}
		}
	}
}

// validate checks a normalized definition. params are the sim parameters
// modifiers may target.
func (d *Def) validate(params map[string]bool) error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if !idRE.MatchString(d.ID) {
		add("id %q: want %s", d.ID, idRE)
	}
	if strings.TrimSpace(d.Name) == "" || strings.TrimSpace(d.Description) == "" {
		add("name and description are required")
	}
	if !slices.Contains(Factions, d.Faction) {
		add("faction %q isn't one of the lore's (%s)", d.Faction, strings.Join(Factions, ", "))
	}
	if strings.TrimSpace(d.Origin) == "" {
		add("origin is required (one in-world sentence; internal only)")
	}
	if d.Version < 1 {
		add("version %d: want 1 or more", d.Version)
	}
	switch d.Owner {
	case OwnerBatter, OwnerPitcher, OwnerFielder, OwnerRunner, OwnerAny:
	default:
		add("owner %q: want batter, pitcher, fielder, runner or any", d.Owner)
	}
	for _, g := range d.DrawFor {
		if g != DrawPosition && g != DrawPitcher {
			add("draw_for %q: want position or pitcher", g)
		}
	}
	if _, err := effects.ParseTrigger(d.Trigger); err != nil {
		errs = append(errs, err)
	}
	if d.Condition != "" {
		if _, err := effects.Compile(d.Condition); err != nil {
			errs = append(errs, err)
		}
	}
	if p := *d.ProcChance; math.IsNaN(p) || p < 0 || p > 1 {
		add("proc_chance %v: want 0 to 1", p)
	}
	if len(d.Effects) == 0 {
		add("at least one effect is required")
	}
	for i, e := range d.Effects {
		if err := e.Validate(params); err != nil {
			add("effect %d: %v", i+1, err)
		}
	}
	switch d.Announce.Mode {
	case AnnounceAlways, AnnounceNone, AnnounceOncePerGame:
	case AnnounceDeferred:
		if err := hooks.ValidEventKey(d.Announce.On); err != nil {
			add("announce.on: %v", err)
		}
		if d.Announce.When != "" {
			if _, err := effects.Compile(d.Announce.When); err != nil {
				add("announce.when: %v", err)
			}
		}
	default:
		add("announce %q: want always, none, once_per_game or {on, when}", d.Announce.Mode)
	}
	if d.Announce.Mode != AnnounceNone && d.NarrationKey == "" {
		add("announce %s needs a narration_key", d.Announce.Mode)
	}
	if d.Limit < 0 {
		add("limit %d: want 1 or more, or none", d.Limit)
	}
	if d.Limit != 0 && d.LimitFrom != nil {
		add("both limit and limit_from: want at most one")
	}
	if d.LimitFrom != nil {
		if err := d.LimitFrom.Validate(); err != nil {
			errs = append(errs, err)
		}
	}
	if d.Arm != nil {
		if err := hooks.ValidEventKey(d.Arm.On); err != nil {
			add("arm.on: %v", err)
		}
		if d.Arm.When != "" {
			if _, err := effects.Compile(d.Arm.When); err != nil {
				add("arm.when: %v", err)
			}
		}
	}
	if d.Importance < 0 || d.Importance > 3 {
		add("importance %d: want 0-3", d.Importance)
	}
	if d.Polarity != "positive" && d.Polarity != "negative" {
		add("polarity %q: want positive or negative", d.Polarity)
	}
	return errors.Join(errs...)
}

// allowed keys, for strict decoding with line numbers.
var (
	defKeys = keys("id", "name", "description", "faction", "origin", "version", "owner", "draw_for", "trigger",
		"condition", "proc_chance", "effects", "narration_key", "announce", "importance", "polarity", "priority",
		"limit", "limit_from", "arm")
	effectKeys     = keys("modifier", "emit")
	modifierKeys   = keys("target", "attr", "op", "amount", "amount_from", "duration", "stacking", "condition")
	emitKeys       = keys("subtype", "narration_key", "importance", "payload")
	announceKeys   = keys("on", "when")
	armKeys        = keys("on", "when")
	amountFromKeys = keys("attr", "above", "per", "min", "max")
	limitFromKeys  = keys("attr", "per", "min", "max")
)

func keys(ks ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range ks {
		m[k] = true
	}
	return m
}

// unknownKeys reports keys a mapping node has that allowed doesn't,
// recursing into effects and announce.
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
		case "emit":
			errs = append(errs, unknownKeys(v, emitKeys, "emit.")...)
		case "announce":
			errs = append(errs, unknownKeys(v, announceKeys, "announce.")...)
		case "arm":
			errs = append(errs, unknownKeys(v, armKeys, "arm.")...)
		case "amount_from":
			errs = append(errs, unknownKeys(v, amountFromKeys, "amount_from.")...)
		case "limit_from":
			errs = append(errs, unknownKeys(v, limitFromKeys, "limit_from.")...)
		}
	}
	return errs
}
