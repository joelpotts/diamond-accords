// Package effects is what abilities (E9.1) and flavor events (E10.4) have
// in common: triggers, typed expr conditions over the game, and the effects
// a trigger can have (modifiers, custom events). Each loader decodes its
// own YAML around these pieces; a hook built from one evaluates them.
package effects

import (
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"

	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// Env is what an ability's condition sees (E9.1): the game from the
// owner's point of view (the same state and actor a modifier's condition
// sees), the triggering event, and the player's ability params.
type Env struct {
	State  mods.CondState `expr:"state"`
	Actor  mods.CondActor `expr:"actor"`
	Event  EventView      `expr:"event"`
	Params map[string]any `expr:"params"`
}

// EventView is the triggering event, typed: for OnEvent triggers and the
// ball-in-play phases. Fields an event doesn't have read as zero values.
type EventView struct {
	Type      string
	Subtype   string // custom events
	EventId   string // flavor events (E10.4)
	Kind      string // flavor events: hindrance, boon or action; outs: ground, fly, line, pop, force, tag or dp
	HitType   string // ground_ball, line_drive, fly_ball, popup
	Quality   string
	Zone      string
	Distance  float64 // home runs, feet
	ExitVelo  float64
	FielderId string // field names as ability authors write them
	RunnerId  string
	BatterId  string
	PitcherId string
	Side      string // the team at bat when it happened: "away" or "home"
	// LeadChanged: on run_scored, the run put the batting team ahead from
	// tied or behind.
	LeadChanged bool
}

// NewEventView describes ev for conditions; nil gives the zero view.
func NewEventView(ev *events.Event) EventView {
	if ev == nil {
		return EventView{}
	}
	v := EventView{Type: string(ev.Type), Side: "away"}
	if ev.State.Half == events.Bottom {
		v.Side = "home"
	}
	switch p := ev.Payload.(type) {
	case events.Custom:
		v.Subtype = p.Subtype
		v.EventId, _ = p.Fields["eventId"].(string)
		v.Kind, _ = p.Fields["kind"].(string)
	case events.BallInPlay:
		v.HitType, v.Quality, v.Zone = string(p.HitType), string(p.Quality), p.Zone
		v.ExitVelo, v.FielderId, v.BatterId, v.PitcherId = p.ExitVelo, string(p.FielderID), string(p.BatterID), string(p.PitcherID)
	case events.HomeRun:
		v.Distance, v.Zone, v.BatterId = p.Distance, p.Zone, string(p.BatterID)
		v.PitcherId = string(ev.State.PitcherID)
	case events.Hit:
		v.BatterId, v.FielderId, v.Zone = string(p.BatterID), string(p.FielderID), p.Zone
		v.PitcherId = string(ev.State.PitcherID)
	case events.Out:
		v.BatterId, v.Zone, v.Kind = string(p.BatterID), p.Zone, string(p.Kind)
		if len(p.FielderIDs) > 0 {
			v.FielderId = string(p.FielderIDs[0])
		}
		v.PitcherId = string(ev.State.PitcherID)
	case events.Strikeout:
		v.BatterId, v.PitcherId = string(p.BatterID), string(p.PitcherID)
	case events.Walk:
		v.BatterId, v.PitcherId = string(p.BatterID), string(p.PitcherID)
	case events.HitByPitch: // E24.5: Back Up Again arms on it
		v.BatterId, v.PitcherId = string(p.BatterID), string(p.PitcherID)
	case events.Pitch:
		v.BatterId, v.PitcherId = string(p.BatterID), string(p.PitcherID)
	case events.Fielded:
		v.FielderId = string(p.FielderID)
	case events.Error:
		v.FielderId = string(p.FielderID)
	case events.RunnerAdvance:
		v.RunnerId = string(p.RunnerID)
	case events.StolenBase: // E24.5: Speed Demon and Full Tank announce on the owner's steal
		v.RunnerId = string(p.RunnerID)
	case events.CaughtStealing:
		v.RunnerId = string(p.RunnerID)
	case events.RunScored:
		v.RunnerId, v.BatterId, v.PitcherId = string(p.RunnerID), string(p.BatterID), string(p.ResponsiblePitcherID)
		after := ev.State.Score
		before := after
		if ev.State.Half == events.Top {
			before.Away--
		} else {
			before.Home--
		}
		v.LeadChanged = leader(after) != 0 && leader(after) != leader(before)
	}
	return v
}

// leader: -1 away ahead, 1 home ahead, 0 tied.
func leader(s events.Score) int {
	switch {
	case s.Away > s.Home:
		return -1
	case s.Home > s.Away:
		return 1
	}
	return 0
}

// ---------------------------------------------------------------- conditions

var programs sync.Map // env type + source -> *vm.Program; compiled programs are safe to share

// Compile compiles an ability condition against Env, once per source: a
// game builds its hooks from stored definitions (E8.5), so the same
// conditions compile again and again. Time builtins are disabled, as for
// modifiers, so replays match.
func Compile(src string) (*vm.Program, error) { return CompileFor(src, Env{}) }

// CompileFor compiles a condition against another environment, e.g. flavor
// events' (E10.4), with the same rules and cache.
func CompileFor(src string, env any) (*vm.Program, error) {
	key := fmt.Sprintf("%T\x00%s", env, src)
	if p, ok := programs.Load(key); ok {
		return p.(*vm.Program), nil
	}
	p, err := expr.Compile(src, expr.Env(env), expr.AsBool(),
		expr.DisableBuiltin("now"), expr.DisableBuiltin("date"),
		expr.DisableBuiltin("duration"), expr.DisableBuiltin("timezone"))
	if err != nil {
		return nil, fmt.Errorf("condition %q: %w", src, err)
	}
	programs.Store(key, p)
	return p, nil
}

// EvalAny runs a compiled condition against any environment.
func EvalAny(p *vm.Program, env any) (bool, error) {
	out, err := expr.Run(p, env)
	if err != nil {
		return false, err
	}
	b, ok := out.(bool)
	if !ok {
		return false, fmt.Errorf("condition returned %T", out)
	}
	return b, nil
}

// Eval runs a compiled condition.
func Eval(p *vm.Program, env Env) (bool, error) { return EvalAny(p, env) }

// ---------------------------------------------------------------- triggers

// Trigger is when a definition is checked: a phase, or OnEvent(<type>).
type Trigger struct {
	Phase hooks.Phase
	Event string // for PhaseOnEvent: "home_run", "custom:<subtype>"
}

// ParseTrigger parses "PlateAppearanceStart" or "OnEvent(home_run)".
func ParseTrigger(s string) (Trigger, error) {
	ph, ev, err := hooks.ParsePhase(s)
	if err != nil {
		return Trigger{}, err
	}
	if ph == hooks.PhaseOnEvent {
		if err := hooks.ValidEventKey(ev); err != nil {
			return Trigger{}, fmt.Errorf("trigger %q: %w", s, err)
		}
	}
	return Trigger{Phase: ph, Event: ev}, nil
}

// Matches reports whether the trigger fires for this call: its phase, and
// for OnEvent its event (by type, or custom subtype).
func (t Trigger) Matches(hc *hooks.Context) bool {
	if hc.Phase != t.Phase {
		return false
	}
	if t.Phase != hooks.PhaseOnEvent {
		return true
	}
	return hc.Event != nil && (string(hc.Event.Type) == t.Event || hooks.EventKey(hc.Event) == t.Event)
}

// ---------------------------------------------------------------- effects

// Targets of a modifier effect, relative to the owner.
const (
	TargetSelf     = "self"     // the owner
	TargetTeam     = "team"     // the owner's team (all nine)
	TargetOpponent = "opponent" // the other team
	TargetAll      = "all"      // everyone
)

// Effect is one thing a trigger does: a modifier or a custom event.
type Effect struct {
	Modifier *ModifierEffect `yaml:"modifier,omitempty" json:"modifier,omitempty"`
	Emit     *EmitEffect     `yaml:"emit,omitempty" json:"emit,omitempty"`
}

// ModifierEffect is a modifier as written in YAML (E8.2 Modifier).
type ModifierEffect struct {
	Target string  `yaml:"target,omitempty" json:"target,omitempty"` // self (default), team, opponent, all
	Attr   string  `yaml:"attr" json:"attr"`
	Op     string  `yaml:"op" json:"op"`
	Amount float64 `yaml:"amount" json:"amount"`
	// AmountFrom scales the amount with the owner's Leadership, Stamina or
	// Durability (E24.4), instead of Amount. Only with op add.
	AmountFrom *kit.AmountFrom `yaml:"amount_from,omitempty" json:"amountFrom,omitempty"`
	Duration   string          `yaml:"duration" json:"duration"`
	Stacking   string          `yaml:"stacking,omitempty" json:"stacking,omitempty"` // default replace
	Condition  string          `yaml:"condition,omitempty" json:"condition,omitempty"`
}

// EmitEffect is a custom event as written in YAML (E8.3).
type EmitEffect struct {
	Subtype      string         `yaml:"subtype" json:"subtype"`
	NarrationKey string         `yaml:"narration_key,omitempty" json:"narrationKey,omitempty"`
	Importance   int            `yaml:"importance,omitempty" json:"importance,omitempty"`
	Payload      map[string]any `yaml:"payload,omitempty" json:"payload,omitempty"`
}

// Validate checks an effect. params are the sim parameters a modifier may
// target besides attributes.
func (e Effect) Validate(params map[string]bool) error {
	switch {
	case (e.Modifier == nil) == (e.Emit == nil):
		return errors.New("an effect is exactly one of modifier or emit")
	case e.Modifier != nil:
		return e.Modifier.validate(params)
	}
	return e.Emit.validate()
}

func (m *ModifierEffect) validate(params map[string]bool) error {
	var errs []error
	switch m.Target {
	case "", TargetSelf, TargetTeam, TargetOpponent, TargetAll:
	default:
		errs = append(errs, fmt.Errorf("target %q: want self, team, opponent or all", m.Target))
	}
	if def, ok := domain.AttrByKey(m.Attr); ok && def.AbilityOnly {
		errs = append(errs, mods.AbilityOnlyError(def.Key))
	} else if ok && def.ID == domain.Consistency {
		errs = append(errs, mods.ErrConsistencyModifier)
	} else if !ok && !params[m.Attr] {
		errs = append(errs, fmt.Errorf("unknown attribute or parameter %q", m.Attr))
	}
	op, err := mods.ParseOp(m.Op)
	if err != nil {
		errs = append(errs, err)
	}
	switch {
	case m.AmountFrom != nil:
		if m.Amount != 0 {
			errs = append(errs, errors.New("both amount and amount_from: want exactly one"))
		}
		if err == nil && op != mods.OpAdd {
			errs = append(errs, fmt.Errorf("amount_from with op %s: only add", m.Op))
		}
		if err := m.AmountFrom.Validate(); err != nil {
			errs = append(errs, err)
		}
	case math.IsNaN(m.Amount) || math.IsInf(m.Amount, 0) || op == mods.OpMultiply && m.Amount <= 0:
		errs = append(errs, fmt.Errorf("amount %v", m.Amount))
	}
	if _, err := mods.ParseDuration(m.Duration); err != nil {
		errs = append(errs, err)
	}
	if m.Stacking != "" {
		if _, err := mods.ParseStackRule(m.Stacking); err != nil {
			errs = append(errs, err)
		}
	}
	if m.Condition != "" {
		if err := mods.CheckCondition(m.Condition); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (e *EmitEffect) validate() error {
	c := events.Custom{Subtype: e.Subtype}
	if err := c.Validate(); err != nil {
		return err
	}
	if e.Importance < 0 || e.Importance > 3 {
		return fmt.Errorf("importance %d, want 0-3", e.Importance)
	}
	if _, err := hooks.NormalizeJSON(e.Payload); err != nil {
		return fmt.Errorf("payload: %w", err)
	}
	return nil
}

// Modifier is the effect as a modifier for owner (on side), with the given
// ID and source. Call only on a validated effect.
func (m *ModifierEffect) Modifier(id, source string, owner domain.PlayerID, side int) mods.Modifier {
	op, _ := mods.ParseOp(m.Op)
	dur, _ := mods.ParseDuration(m.Duration)
	stack := mods.Replace
	if m.Stacking != "" {
		stack, _ = mods.ParseStackRule(m.Stacking)
	}
	var who mods.Who
	switch m.Target {
	case TargetTeam:
		who = mods.Side(side)
	case TargetOpponent:
		who = mods.Side(1 - side)
	case TargetAll:
		who = mods.All()
	default:
		who = mods.Player(owner)
	}
	return mods.Modifier{
		ID: id, Target: mods.Target{Who: who, Attr: m.Attr}, Op: op, Amount: m.Amount, Duration: dur,
		Condition: m.Condition, Source: source, Stacking: stack,
	}
}

// Event is the effect as a custom event.
func (e *EmitEffect) Event() hooks.CustomEvent {
	imp := e.Importance
	if imp == 0 {
		imp = 1
	}
	return hooks.CustomEvent{Subtype: e.Subtype, NarrationKey: e.NarrationKey, Importance: imp, Payload: e.Payload}
}
