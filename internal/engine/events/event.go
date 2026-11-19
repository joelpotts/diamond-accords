// Package events defines the engine's event envelope and payloads: the one
// contract shared by storage, the SSE hub, narration, stats and the Vue
// client (§7). The engine emits typed payloads through an Emitter; each
// event carries the game state *after* it, so a late joiner never has to
// recompute anything.
//
// The package is pure (no I/O). docs/events.md, the TypeScript types in
// web/src/types/events.ts and docs/examples/events-sample.ndjson are
// generated from it:
//
//go:generate go run ./gen -root ../../..
package events

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"

	"baseball-sim/internal/domain"
)

// SchemaVersion is the version of the event format, stored with each game
// (games.schema_version). Bump it on any incompatible payload change.
const SchemaVersion = 1

// Type names an event, e.g. "pitch" or "home_run".
type Type string

// Category groups event types: game, at_bat, pitch, play, outcome, running
// or custom.
type Category string

// Categories.
const (
	CategoryGame    Category = "game"
	CategoryAtBat   Category = "at_bat"
	CategoryPitch   Category = "pitch"
	CategoryPlay    Category = "play"
	CategoryOutcome Category = "outcome"
	CategoryRunning Category = "running"
	CategoryCustom  Category = "custom"
)

// Half is the half of an inning.
type Half string

// Halves.
const (
	Top    Half = "top"
	Bottom Half = "bottom"
)

// SourceEngine is the Source of events the engine itself emits. Hooks and
// abilities use "hook:<id>" and "ability:<id>".
const SourceEngine = "engine"

// SimTime locates an event in the game.
type SimTime struct {
	Inning    int  `json:"inning" doc:"inning number, from 1"`
	Half      Half `json:"half" doc:"top or bottom"`
	PitchOfPA int  `json:"pitchOfPA" doc:"pitches thrown so far in the current plate appearance"`
}

// StateSnapshot is the game state after an event. It holds only values (no
// pointers, slices or maps), so every copy is independent: changing the
// engine's state later can't alter an event already emitted.
type StateSnapshot struct {
	Inning     int             `json:"inning" doc:"inning number"`
	Half       Half            `json:"half" doc:"top or bottom"`
	Outs       int             `json:"outs" doc:"0-3"`
	Balls      int             `json:"balls" doc:"0-3"`
	Strikes    int             `json:"strikes" doc:"0-2"`
	Bases      Bases           `json:"bases" doc:"runners on first, second and third; null when empty"`
	Score      Score           `json:"score" doc:"runs so far"`
	BatterID   domain.PlayerID `json:"batterId" doc:"current batter"`
	PitcherID  domain.PlayerID `json:"pitcherId" doc:"current pitcher"`
	PitchCount int             `json:"pitchCount" doc:"the current pitcher's pitches this game"`
	// Wind is the last weather_report's (E10.1); absent before it, and in
	// games without the weather hook.
	Wind *Wind `json:"wind,omitempty" doc:"the wind, from the weather_report on; absent before it and in games without the weather hook (E10.1)"`
}

// Wind is the wind in the state snapshot. Shared between snapshots: never
// change one after it's handed out.
type Wind struct {
	Mph float64        `json:"mph" doc:"speed, mph"`
	Dir domain.WindDir `json:"dir" doc:"where it blows (WindDir)"`
}

// Score is the game score.
type Score struct {
	Away int `json:"away" doc:"visiting team's runs"`
	Home int `json:"home" doc:"home team's runs"`
}

// Bases holds the runner on first, second and third; "" means empty. In
// JSON an empty base is null: ["p_1001", null, null].
type Bases [3]domain.PlayerID

// MarshalJSON writes empty bases as null.
func (b Bases) MarshalJSON() ([]byte, error) {
	var out [3]*domain.PlayerID
	for i := range b {
		if b[i] != "" {
			out[i] = &b[i]
		}
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads null as an empty base.
func (b *Bases) UnmarshalJSON(data []byte) error {
	var in [3]*domain.PlayerID
	if err := json.Unmarshal(data, &in); err != nil {
		return fmt.Errorf("bases: %w", err)
	}
	for i := range in {
		b[i] = ""
		if in[i] != nil {
			b[i] = *in[i]
		}
	}
	return nil
}

// Payload is the type-specific part of an event.
type Payload interface {
	EventType() Type
}

// Event is one engine event in its wire and storage form (§7.1).
type Event struct {
	GameID     string        `json:"gameId" doc:"game"`
	Seq        int64         `json:"seq" doc:"1 for game_start, then contiguous with no gaps; the SSE id"`
	Type       Type          `json:"type" doc:"event type; selects the payload"`
	Category   Category      `json:"category" doc:"game, at_bat, pitch, play, outcome, running or custom"`
	Importance int           `json:"importance" doc:"0 routine pitch, 1 notable, 2 big play, 3 home run / game end; drives pacing and highlighting"`
	SimTime    SimTime       `json:"simTime" doc:"where in the game the event happened"`
	Payload    Payload       `json:"payload" doc:"type-specific fields"`
	State      StateSnapshot `json:"state" doc:"game state after the event"`
	Narration  string        `json:"narration,omitempty" doc:"broadcast line; set by the narrator, absent from engine output"`
	DisplayMs  int           `json:"displayMs,omitempty" doc:"how long to show the event; set by the runner, absent from engine output"`
	Source     string        `json:"source" doc:"engine, hook:<id> or ability:<id>"`
	Tags       []string      `json:"tags,omitempty" doc:"sorted, no duplicates; absent when none"`
	Debug      *Debug        `json:"debug,omitempty" doc:"engine debugging; only with the DebugModifiers rule, never stored"`
}

// Debug is engine debugging output on an event (E8.2).
type Debug struct {
	Modifiers []AppliedModifier `json:"modifiers" doc:"modifiers that changed a roll for this event, in the order they were added"`
}

// AppliedModifier is one modifier that changed a roll.
type AppliedModifier struct {
	ID     string  `json:"id" doc:"modifier ID"`
	Source string  `json:"source" doc:"who added it, e.g. ability:clutch_gene"`
	Attr   string  `json:"attr" doc:"attribute or sim parameter"`
	Op     string  `json:"op" doc:"add, multiply or set"`
	Amount float64 `json:"amount" doc:"the change"`
}

// Envelope is the plan's name for the wire form of an Event.
type Envelope = Event

// UnmarshalJSON decodes the payload into the struct registered for the
// event's type. Unknown types and unknown fields are errors: the format is
// a contract, and silently dropping data would hide a mismatch.
func (e *Event) UnmarshalJSON(data []byte) error {
	type plain Event // same fields, without this method (avoids recursion)
	var raw struct {
		plain
		Payload json.RawMessage `json:"payload"`
	}
	if err := strictUnmarshal(data, &raw); err != nil {
		return err
	}
	p, err := DecodePayload(raw.Type, raw.Payload)
	if err != nil {
		return err
	}
	*e = Event(raw.plain)
	e.Payload = p
	return nil
}

// DecodePayload parses a payload stored apart from its envelope (e.g. the
// game_events.payload column) into the registered Go type for t, with the
// same strictness as Decode.
func DecodePayload(t Type, data []byte) (Payload, error) {
	info, ok := Lookup(t)
	if !ok {
		return nil, fmt.Errorf("events: unknown type %q", t)
	}
	if info.New == nil {
		return nil, fmt.Errorf("events: type %q is reserved; its payload is not defined yet (%s)", t, info.Story)
	}
	p := info.New()
	if err := strictUnmarshal(data, p); err != nil {
		return nil, fmt.Errorf("events: %s payload: %w", t, err)
	}
	return derefPayload(p), nil
}

// Decode parses one event, with its payload as the registered Go type.
func Decode(data []byte) (Event, error) {
	var e Event
	err := json.Unmarshal(data, &e)
	return e, err
}

func strictUnmarshal(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// Round1 rounds to one decimal place. Emit measurements (exit velocity,
// launch angle, spray, velocity) already rounded so the JSON stays short
// and stable.
func Round1(x float64) float64 { return math.Round(x*10) / 10 }
