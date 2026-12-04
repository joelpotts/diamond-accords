package domain

import (
	"encoding/json"
	"errors"
	"fmt"
)

type AttrID uint8

const (
	// Hitting
	Contact AttrID = iota
	Power
	Eye
	AvoidK
	Gap
	VsLHP
	VsRHP
	Bunting
	Clutch
	// Running
	Speed
	BaseRunning
	Stealing
	// Fielding
	Range
	Reaction
	Hands
	ArmStrength
	ArmAccuracy
	Framing
	Blocking
	// Pitching
	Velocity
	Movement
	Control
	Stamina
	Composure
	Holding
	// General
	Durability
	Consistency
	Leadership

	NumAttrs
)

type AttrDef struct {
	ID          AttrID
	Key         string
	Group       Group
	Min, Max    int
	Default     int
	Description string
	// AbilityOnly: never read by the engine; only abilities scale with it,
	// from its game-start value (E24.4).
	AbilityOnly bool
}

func (d AttrDef) Clamp(v int) int {
	return min(max(v, d.Min), d.Max)
}

func std(id AttrID, key string, g Group, desc string) AttrDef {
	return AttrDef{
		ID:          id,
		Key:         key,
		Group:       g,
		Min:         1,
		Max:         100,
		Default:     50,
		Description: desc,
	}
}

func platoon(id AttrID, key, desc string) AttrDef {
	return AttrDef{
		ID:          id,
		Key:         key,
		Group:       GroupHitting,
		Min:         -15,
		Max:         15,
		Default:     0,
		Description: desc,
	}
}

func abilityOnly(d AttrDef) AttrDef {
	d.AbilityOnly = true
	return d
}

// registry is the single source of truth for hidden attributes.
// It is unexported so no other package can modify it; use the accessors.
var registry = [NumAttrs]AttrDef{
	Contact:     std(Contact, "Contact", GroupHitting, "Probability of contact when swinging"),
	Power:       std(Power, "Power", GroupHitting, "Exit velocity mean"),
	Eye:         std(Eye, "Eye", GroupHitting, "Swing decisions on balls vs strikes"),
	AvoidK:      std(AvoidK, "AvoidK", GroupHitting, "Fouling off two-strike pitches"),
	Gap:         std(Gap, "Gap", GroupHitting, "Line-drive tendency and extra-base hit share"),
	VsLHP:       platoon(VsLHP, "VsLHP", "Platoon adjustment vs left-handed pitchers"),
	VsRHP:       platoon(VsRHP, "VsRHP", "Platoon adjustment vs right-handed pitchers"),
	Bunting:     std(Bunting, "Bunting", GroupHitting, "Sacrifice/bunt success"),
	Clutch:      std(Clutch, "Clutch", GroupHitting, "Contact, Power and Eye in pressure plate appearances (late and close, or two outs with RISP)"),
	Speed:       std(Speed, "Speed", GroupRunning, "Home-to-first time, outfield coverage"),
	BaseRunning: std(BaseRunning, "BaseRunning", GroupRunning, "Extra-base decisions, tag-ups"),
	Stealing:    std(Stealing, "Stealing", GroupRunning, "Jump and steal success"),
	Range:       std(Range, "Range", GroupFielding, "Fielder movement speed and coverage"),
	Reaction:    std(Reaction, "Reaction", GroupFielding, "Time before the fielder starts moving"),
	Hands:       std(Hands, "Hands", GroupFielding, "Converting reachable balls into outs; error rate"),
	ArmStrength: std(ArmStrength, "ArmStrength", GroupFielding, "Throw velocity"),
	ArmAccuracy: std(ArmAccuracy, "ArmAccuracy", GroupFielding, "Throwing error rate"),
	Framing:     std(Framing, "Framing", GroupFielding, "Catchers: stolen strikes"),
	Blocking:    std(Blocking, "Blocking", GroupFielding, "Catchers: passed balls and wild pitches"),
	Velocity:    std(Velocity, "Velocity", GroupPitching, "Fastball speed band"),
	Movement:    std(Movement, "Movement", GroupPitching, "Weak contact, whiffs"),
	Control:     std(Control, "Control", GroupPitching, "Strike-zone rate, walk rate, HBP"),
	Stamina:     abilityOnly(std(Stamina, "Stamina", GroupPitching, "Ability-only: how many times a game some pitcher abilities fire (Workhorse)")),
	Composure:   std(Composure, "Composure", GroupPitching, "Pitchers: how much a bad inning rattles them (high shrugs it off)"),
	Holding:     std(Holding, "Holding", GroupPitching, "Holding runners, pickoffs"),
	Durability:  abilityOnly(std(Durability, "Durability", GroupGeneral, "Ability-only: how often some abilities bounce back (Second Wind)")),
	Consistency: std(Consistency, "Consistency", GroupGeneral, "Spread of the per-game form offset: higher is steadier"),
	Leadership:  abilityOnly(std(Leadership, "Leadership", GroupGeneral, "Ability-only: how much some abilities help teammates (Captain, Huddle Up)")),
}

var byKey = func() map[string]AttrID {
	m := make(map[string]AttrID, NumAttrs)
	for _, d := range registry {
		m[d.Key] = d.ID
	}
	return m
}()

func (id AttrID) Def() AttrDef {
	return registry[id]
}

func (id AttrID) String() string {
	if id >= NumAttrs {
		return fmt.Sprintf("AttrID(%d)", id)
	}
	return registry[id].Key
}

func AttrByKey(key string) (AttrDef, bool) {
	id, ok := byKey[key]
	if !ok {
		return AttrDef{}, false
	}
	return registry[id], true
}

func AllAttrs() []AttrDef {
	cp := registry
	return cp[:]
}

// AbilityOnlyAttrs are the attributes the engine never reads (Leadership,
// Stamina and Durability, E24.4), in registry order: only abilities scale
// with them.
func AbilityOnlyAttrs() []AttrDef {
	var out []AttrDef
	for _, d := range registry {
		if d.AbilityOnly {
			out = append(out, d)
		}
	}
	return out
}

func AttrsInGroup(g Group) []AttrDef {
	var out []AttrDef
	for _, d := range registry {
		if d.Group == g {
			out = append(out, d)
		}
	}
	return out
}

// Attributes holds one value per hidden attribute, indexed by AttrID.
type Attributes [NumAttrs]int16

// DefaultAttributes returns attributes with every value at its default.
func DefaultAttributes() Attributes {
	var a Attributes
	for _, d := range registry {
		a[d.ID] = int16(d.Default)
	}
	return a
}

// Get returns the value of attribute id.
func (a Attributes) Get(id AttrID) int { return int(a[id]) }

// Set stores v for attribute id, clamped to the attribute's range.
func (a *Attributes) Set(id AttrID, v int) { a[id] = int16(registry[id].Clamp(v)) }

// Clamp forces every value into its attribute's range.
func (a *Attributes) Clamp() {
	for _, d := range registry {
		a[d.ID] = int16(d.Clamp(int(a[d.ID])))
	}
}

// Validate reports every value outside its attribute's range.
func (a Attributes) Validate() error {
	var errs []error
	for _, d := range registry {
		if v := int(a[d.ID]); v < d.Min || v > d.Max {
			errs = append(errs, fmt.Errorf("attribute %s = %d, want %d..%d", d.Key, v, d.Min, d.Max))
		}
	}
	return errors.Join(errs...) // nil when errs is empty
}

// MarshalJSON encodes attributes as {"Key": value, ...} with sorted keys.
func (a Attributes) MarshalJSON() ([]byte, error) {
	m := make(map[string]int, NumAttrs)
	for _, d := range registry {
		m[d.Key] = int(a[d.ID])
	}
	return json.Marshal(m) // encoding/json sorts map keys
}

// UnmarshalJSON rejects unknown keys and out-of-range values, and fills
// missing keys with their defaults so old snapshots keep loading.
func (a *Attributes) UnmarshalJSON(b []byte) error {
	var m map[string]int
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("attributes: %w", err)
	}
	out := DefaultAttributes()
	for k, v := range m {
		d, ok := AttrByKey(k)
		if !ok {
			return fmt.Errorf("attributes: unknown attribute %q", k)
		}
		if v < d.Min || v > d.Max {
			return fmt.Errorf("attributes: %s = %d, want %d..%d", k, v, d.Min, d.Max)
		}
		out[d.ID] = int16(v)
	}
	*a = out
	return nil
}

// Compile-time checks for the custom JSON methods above.
var (
	_ json.Marshaler   = Attributes{}
	_ json.Unmarshaler = (*Attributes)(nil)
)
