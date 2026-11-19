package hooks

import (
	"fmt"
	"strings"
)

// Phase is a point in a game where hooks run (§8.1).
type Phase uint8

// Phases, in the order they happen. PhaseOnEvent is different: it fires
// after every event of the types a hook asks for (EventFilter).
const (
	PhaseGameStart Phase = iota
	PhaseInningStart
	PhasePlateAppearanceStart
	PhaseBeforePitch
	PhasePitchResolved
	PhaseContactMade
	PhaseBallInPlay
	PhaseFieldingAttempt
	PhasePlayResolved
	PhaseRunScored
	PhasePlateAppearanceEnd
	PhaseInningEnd
	PhaseGameEnd
	PhaseOnEvent

	numPhases = int(PhaseOnEvent) + 1
)

var phaseNames = [numPhases]string{
	"GameStart", "InningStart", "PlateAppearanceStart", "BeforePitch", "PitchResolved",
	"ContactMade", "BallInPlay", "FieldingAttempt", "PlayResolved", "RunScored",
	"PlateAppearanceEnd", "InningEnd", "GameEnd", "OnEvent",
}

// String is the phase's name, as written in ability YAML (E9.1).
func (p Phase) String() string {
	if int(p) < numPhases {
		return phaseNames[p]
	}
	return fmt.Sprintf("Phase(%d)", p)
}

// Valid reports whether p is one of the phases above.
func (p Phase) Valid() bool { return int(p) < numPhases }

// ParsePhase parses a phase name, or "OnEvent(<type>)" for an event
// trigger, returning the event type too: "OnEvent(home_run)" or
// "OnEvent(custom:flavor_event)".
func ParsePhase(s string) (Phase, string, error) {
	if rest, ok := strings.CutPrefix(s, "OnEvent("); ok {
		typ, ok := strings.CutSuffix(rest, ")")
		if !ok || typ == "" {
			return 0, "", fmt.Errorf("hooks: phase %q: want OnEvent(<event type>)", s)
		}
		return PhaseOnEvent, typ, nil
	}
	for i, name := range phaseNames {
		if name == s && Phase(i) != PhaseOnEvent {
			return Phase(i), "", nil
		}
	}
	return 0, "", fmt.Errorf("hooks: unknown phase %q", s)
}
