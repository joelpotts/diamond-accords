package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"baseball-sim/internal/domain"
)

// CustomSubtypes are the custom event subtypes reserved so far. Hooks may
// emit others, as long as they match SubtypePattern; narration warns about
// lines for subtypes nobody emits.
var CustomSubtypes = []string{
	"delay",               // a pacing pause (Interrupt with no subtype, E8.3)
	"flavor_event",        // a flavor event: hindrance, boon or action (E10.4)
	"ability_triggered",   // an ability fired (E9.4)
	"crowd_frenzy",        // the Moonshot ability's crowd moment (E9.3)
	"gear_moment",         // a Custom or Prototype piece's first useful moment in a game (E20.3)
	"team_ability_active", // a team ability announces itself: before first pitch or when it first triggers (E21.3)
}

// SubtypePattern is what a custom subtype must look like.
var SubtypePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

// customKeys are the payload keys Custom owns; Fields may not use them.
var customKeys = map[string]bool{"subtype": true, "narrationKey": true, "delayMs": true, "displayMsHint": true}

// Custom is the payload of a custom event: one emitted by a hook or an
// ability rather than the engine (E8.3). In JSON its Fields sit next to
// the named keys in one flat object, e.g.
//
//	{"subtype": "flavor_event", "delayMs": 8000, "eventId": "escaped_specimen"}
type Custom struct {
	Subtype       string         `json:"subtype" doc:"what kind of custom event: delay, flavor_event, ability_triggered, ... (^[a-z][a-z0-9_]{1,40}$)"`
	NarrationKey  string         `json:"narrationKey,omitempty" doc:"narration key to use first, e.g. flavor.brownout"`
	DelayMs       int            `json:"delayMs,omitempty" doc:"a pause in play: ms to hold the event on screen at pace 1"`
	DisplayMsHint int            `json:"displayMsHint,omitempty" doc:"display time asked for, ms at pace 1, when it isn't a pause"`
	Fields        map[string]any `json:"-" extra:"true" doc:"the subtype's own fields (JSON values), alongside the keys above"`
}

// EventType implements Payload.
func (Custom) EventType() Type { return TypeCustom }

// CustomSubtype names the subtype, for OnEvent("custom:<subtype>").
func (c Custom) CustomSubtype() string { return c.Subtype }

// DisplayMs is the display time the event asks for at pace 1: the delay,
// else the hint, else 0 (the runner's default).
func (c Custom) DisplayMs() int {
	if c.DelayMs > 0 {
		return c.DelayMs
	}
	return c.DisplayMsHint
}

// Validate checks the subtype, the numbers and that Fields doesn't reuse a
// named key.
func (c Custom) Validate() error {
	var errs []error
	if !SubtypePattern.MatchString(c.Subtype) {
		errs = append(errs, fmt.Errorf("subtype %q doesn't match %s", c.Subtype, SubtypePattern))
	}
	if c.DelayMs < 0 || c.DisplayMsHint < 0 {
		errs = append(errs, errors.New("negative delay or display hint"))
	}
	for k := range c.Fields {
		if customKeys[k] {
			errs = append(errs, fmt.Errorf("field %q is reserved", k))
		}
	}
	return errors.Join(errs...)
}

// MarshalJSON writes one flat object. encoding/json sorts map keys, so the
// output is the same every time.
func (c Custom) MarshalJSON() ([]byte, error) {
	m := make(map[string]any, len(c.Fields)+4)
	maps.Copy(m, c.Fields)
	m["subtype"] = c.Subtype
	if c.NarrationKey != "" {
		m["narrationKey"] = c.NarrationKey
	}
	if c.DelayMs != 0 {
		m["delayMs"] = c.DelayMs
	}
	if c.DisplayMsHint != 0 {
		m["displayMsHint"] = c.DisplayMsHint
	}
	return json.Marshal(m)
}

// UnmarshalJSON reads the flat object back: the named keys into their
// fields, everything else into Fields (numbers as float64).
func (c *Custom) UnmarshalJSON(data []byte) error {
	var named struct {
		Subtype       string `json:"subtype"`
		NarrationKey  string `json:"narrationKey"`
		DelayMs       int    `json:"delayMs"`
		DisplayMsHint int    `json:"displayMsHint"`
	}
	if err := json.Unmarshal(data, &named); err != nil {
		return fmt.Errorf("custom payload: %w", err)
	}
	var all map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&all); err != nil {
		return fmt.Errorf("custom payload: %w", err)
	}
	if named.Subtype == "" {
		return errors.New("custom payload: no subtype")
	}
	*c = Custom{Subtype: named.Subtype, NarrationKey: named.NarrationKey, DelayMs: named.DelayMs, DisplayMsHint: named.DisplayMsHint}
	for k, v := range all {
		if !customKeys[k] {
			if c.Fields == nil {
				c.Fields = map[string]any{}
			}
			c.Fields[k] = v
		}
	}
	return nil
}

// FlatFields is the payload as templates see it (E4.2 .Payload): Fields
// plus the named keys.
func (c Custom) FlatFields() map[string]any {
	m := make(map[string]any, len(c.Fields)+4)
	maps.Copy(m, c.Fields)
	m["subtype"] = c.Subtype
	if c.NarrationKey != "" {
		m["narrationKey"] = c.NarrationKey
	}
	if c.DelayMs != 0 {
		m["delayMs"] = c.DelayMs
	}
	return m
}

// AbilityTriggered is the payload of a custom event with subtype
// ability_triggered (E9.4): an ability fired. Its fields sit next to the
// custom event's named keys (Custom.Fields); NewAbilityTriggered and
// ParseAbilityTriggered convert. An ability's faction and origin are
// internal and never in it.
type AbilityTriggered struct {
	AbilityID      string          `json:"abilityId" doc:"the ability, e.g. clutch_gene"`
	AbilityName    string          `json:"abilityName" doc:"its display name"`
	AbilityVersion string          `json:"abilityVersion" doc:"its version"`
	PlayerID       domain.PlayerID `json:"playerId" doc:"the player whose ability it is"`
	Side           string          `json:"side" doc:"their team: away or home"`
	Polarity       string          `json:"polarity" doc:"positive or negative"`
	Trigger        string          `json:"trigger" doc:"what fired it: a phase, or OnEvent(<type>)"`
	Effects        []AbilityEffect `json:"effects" doc:"the modifiers it added, if any"`
}

// AbilityEffect is one modifier an ability added.
type AbilityEffect struct {
	Attr     string  `json:"attr" doc:"attribute or sim parameter"`
	Op       string  `json:"op" doc:"add, multiply or set"`
	Amount   float64 `json:"amount,omitempty" doc:"the change; omitted when scaled"`
	Duration string  `json:"duration" doc:"ThisPitch, ThisPA, ThisInning, ThisGame, UntilRemoved or NEvents(n)"`
	Target   string  `json:"target" doc:"self, team, opponent or all"`
	// Scaled hides an amount that came from the owner's Leadership,
	// Stamina or Durability (E24.4): it would reveal a band of a hidden
	// attribute.
	Scaled bool `json:"scaled,omitempty" doc:"the amount scales with a hidden attribute, so it isn't shown (E24.4)"`
}

var _ json.Marshaler = AbilityEffect{}

// MarshalJSON leaves out amount only when the effect is scaled (E24.4), so
// a fixed amount, even 0, is always in the payload, as before.
func (e AbilityEffect) MarshalJSON() ([]byte, error) {
	if e.Scaled {
		return json.Marshal(struct {
			Attr     string `json:"attr"`
			Op       string `json:"op"`
			Duration string `json:"duration"`
			Target   string `json:"target"`
			Scaled   bool   `json:"scaled"`
		}{e.Attr, e.Op, e.Duration, e.Target, true})
	}
	return json.Marshal(struct {
		Attr     string  `json:"attr"`
		Op       string  `json:"op"`
		Amount   float64 `json:"amount"`
		Duration string  `json:"duration"`
		Target   string  `json:"target"`
	}{e.Attr, e.Op, e.Amount, e.Duration, e.Target})
}

// Fields is the payload as Custom fields (JSON values).
func (a AbilityTriggered) Fields() map[string]any {
	b, _ := json.Marshal(a)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// ParseAbilityTriggered reads an ability_triggered event's payload.
func ParseAbilityTriggered(c Custom) (AbilityTriggered, error) {
	var a AbilityTriggered
	if c.Subtype != "ability_triggered" {
		return a, fmt.Errorf("events: custom %q is not ability_triggered", c.Subtype)
	}
	b, err := json.Marshal(c.Fields)
	if err != nil {
		return a, err
	}
	err = json.Unmarshal(b, &a)
	return a, err
}

// FlavorEvent is the payload of a custom event with subtype flavor_event
// (E10.4): something that happens to the whole game. Its source is
// hook:flavor. Like abilities, a flavor event's faction and origin are
// internal and never in it.
type FlavorEvent struct {
	EventID string         `json:"eventId" doc:"the flavor event, e.g. brownout"`
	Name    string         `json:"name" doc:"its display name"`
	Kind    string         `json:"kind" doc:"hindrance, boon or action"`
	Phase   string         `json:"phase" doc:"start, or end: the line after a pause"`
	Effects []FlavorEffect `json:"effects,omitempty" doc:"a hindrance's or boon's modifiers, on every player in the game"`
	Wind    *Wind          `json:"wind,omitempty" doc:"a wind shift's new wind"`
	Cleared string         `json:"cleared,omitempty" doc:"the hindrance or boon a clear ended"`
	// Variants are the event's picked variants (E10.6), e.g. specimen: "a
	// very polite goose". Fields() puts each at the payload's top level,
	// for narration ({{.Payload.specimen}}).
	Variants map[string]string `json:"-"`
}

// FlavorReserved are the flavor_event payload's own field names: a
// variant can't use one.
var FlavorReserved = []string{"subtype", "narrationKey", "delayMs", "reason",
	"eventId", "name", "kind", "phase", "effects", "wind", "cleared"}

// FlavorEffect is one modifier a hindrance or boon puts on every player.
type FlavorEffect struct {
	Attr     string  `json:"attr" doc:"attribute or sim parameter"`
	Op       string  `json:"op" doc:"add or multiply"`
	Amount   float64 `json:"amount" doc:"the change"`
	Duration string  `json:"duration" doc:"ThisPA, ThisInning or NEvents(n)"`
}

// Fields is the payload as Custom fields (JSON values).
func (f FlavorEvent) Fields() map[string]any {
	b, _ := json.Marshal(f)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for k, v := range f.Variants {
		if !slices.Contains(FlavorReserved, k) {
			m[k] = v
		}
	}
	return m
}

// ParseFlavorEvent reads a flavor_event's payload.
func ParseFlavorEvent(c Custom) (FlavorEvent, error) {
	var f FlavorEvent
	if c.Subtype != "flavor_event" {
		return f, fmt.Errorf("events: custom %q is not flavor_event", c.Subtype)
	}
	b, err := json.Marshal(c.Fields)
	if err != nil {
		return f, err
	}
	if err = json.Unmarshal(b, &f); err != nil {
		return f, err
	}
	for k, v := range c.Fields {
		if s, ok := v.(string); ok && !slices.Contains(FlavorReserved, k) {
			if f.Variants == nil {
				f.Variants = map[string]string{}
			}
			f.Variants[k] = s
		}
	}
	return f, nil
}

// TeamAbilityActive is a team_ability_active's payload (E21.3): a team's
// ability for the season announcing itself in a game.
type TeamAbilityActive struct {
	AbilityID      string          `json:"abilityId" doc:"the team ability, e.g. grudge"`
	AbilityName    string          `json:"abilityName" doc:"its display name"`
	AbilityVersion string          `json:"abilityVersion" doc:"its version"`
	Family         string          `json:"family" doc:"Grudge, Underdog or Injunction"`
	TeamID         domain.TeamID   `json:"teamId" doc:"the team it belongs to"`
	Side           string          `json:"side" doc:"away or home"`
	PlayerID       domain.PlayerID `json:"playerId,omitempty" doc:"the player it's about, when it's one player (the pitcher)"`
	Trigger        string          `json:"trigger" doc:"pregame or first_trigger"`
	Effects        []AbilityEffect `json:"effects" doc:"its modifiers, target team"`
}

// Fields is the payload as Custom fields (JSON values).
func (t TeamAbilityActive) Fields() map[string]any {
	b, _ := json.Marshal(t)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// ParseTeamAbilityActive reads a team_ability_active event's payload.
func ParseTeamAbilityActive(c Custom) (TeamAbilityActive, error) {
	var t TeamAbilityActive
	if c.Subtype != "team_ability_active" {
		return t, fmt.Errorf("events: custom %q is not team_ability_active", c.Subtype)
	}
	b, err := json.Marshal(c.Fields)
	if err != nil {
		return t, err
	}
	err = json.Unmarshal(b, &t)
	return t, err
}

// GearMoment is a gear_moment's payload (E20.3): the first time in a game
// a Custom or Prototype piece helps its holder. Public facts only.
type GearMoment struct {
	Serial   string          `json:"serial" doc:"the piece, e.g. piston-bat-0042"`
	Name     string          `json:"name" doc:"its display name, e.g. Hot Sauce's Thunderclap Bat"`
	Ref      string          `json:"ref" doc:"the name as narration says it: with \"the\" for a Prototype (the Hover-Cleats MK-II), without for a Custom name"`
	Rarity   string          `json:"rarity" doc:"custom or prototype"`
	Slot     string          `json:"slot" doc:"bat, glove or kit"`
	PlayerID domain.PlayerID `json:"playerId" doc:"its holder"`
	Side     string          `json:"side" doc:"their team: away or home"`
	Stolen   bool            `json:"stolen" doc:"the holder got it by the Heist, Repossession or a seizure"`
}

// Fields is the payload as Custom fields (JSON values).
func (g GearMoment) Fields() map[string]any {
	b, _ := json.Marshal(g)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// SubtypePayload documents a custom subtype's own fields (docs/events.md,
// web/src/types/events.ts).
type SubtypePayload struct {
	Subtype string
	Story   string
	Example any // a struct with json and doc tags
}

// SubtypePayloads are the custom subtypes whose fields are defined.
var SubtypePayloads = []SubtypePayload{
	{Subtype: "ability_triggered", Story: "E9.4", Example: AbilityTriggered{
		AbilityID: "clutch_gene", AbilityName: "Clutch Gene", AbilityVersion: "1", PlayerID: "p_1042", Side: "away",
		Polarity: "positive", Trigger: "PlateAppearanceStart",
		Effects: []AbilityEffect{{Attr: "Contact", Op: "add", Amount: 12, Duration: "ThisPA", Target: "self"}},
	}},
	{Subtype: "team_ability_active", Story: "E21.3", Example: TeamAbilityActive{
		AbilityID: "grudge", AbilityName: "The Grudge", AbilityVersion: "1", Family: "Grudge",
		TeamID: "omnidyne-ironclads", Side: "home", Trigger: "pregame",
		Effects: []AbilityEffect{{Attr: "Contact", Op: "add", Amount: 3, Duration: "ThisGame", Target: "team"}},
	}},
	{Subtype: "gear_moment", Story: "E20.3", Example: GearMoment{
		Serial: "piston-bat-0042", Name: "Hot Sauce's Thunderclap Bat", Ref: "Hot Sauce's Thunderclap Bat",
		Rarity: "custom", Slot: "bat", PlayerID: "p_1042", Side: "away", Stolen: false,
	}},
	{Subtype: "flavor_event", Story: "E10.4", Example: FlavorEvent{
		EventID: "brownout", Name: "Brownout", Kind: "hindrance", Phase: "start",
		Effects: []FlavorEffect{{Attr: "Hands", Op: "add", Amount: -8, Duration: "ThisInning"}},
	}},
}
