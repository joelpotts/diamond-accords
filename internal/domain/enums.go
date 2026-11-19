package domain

import (
	"encoding"
	"fmt"
)

// UTILITY FUNCTIONS
func enumString[T ~uint8](v T, names []string) string {
	if int(v) < len(names) {
		return names[v]
	}

	return fmt.Sprintf("%T(%d)", v, v)
}

func enumMarshal[T ~uint8](v T, names []string) ([]byte, error) {
	if int(v) >= len(names) {
		return nil, fmt.Errorf("invalid %T value %d", v, v)
	}

	return []byte(names[v]), nil
}

func enumUnmarshal[T ~uint8](dst *T, names []string, b []byte) error {
	s := string(b)
	for i, name := range names {
		if name == s {
			*dst = T(i)
			return nil
		}
	}
	return fmt.Errorf("unknown %T %q", *dst, s)
}

// HAND ENUM
type Hand uint8

const (
	HandUnknown Hand = iota
	HandL
	HandR
	HandS
)

var handNames = []string{"", "L", "R", "S"}

func (h Hand) String() string {
	return enumString(h, handNames)
}

func (h Hand) MarshalText() ([]byte, error) {
	return enumMarshal(h, handNames)
}

func (h *Hand) UnmarshalText(b []byte) error {
	return enumUnmarshal(h, handNames, b)
}

// POSITION ENUM
type Position uint8

const (
	PosUnknown Position = iota
	PosP
	PosC
	Pos1B
	Pos2B
	Pos3B
	PosSS
	PosLF
	PosCF
	PosRF
)

var positionNames = []string{"", "P", "C", "1B", "2B", "3B", "SS", "LF", "CF", "RF"}

func (p Position) String() string {
	return enumString(p, positionNames)
}

func (p Position) MarshalText() ([]byte, error) {
	return enumMarshal(p, positionNames)
}

func (p *Position) UnmarshalText(b []byte) error {
	return enumUnmarshal(p, positionNames, b)
}

// PITCH KIND ENUM
type PitchKind uint8

const (
	PitchUnknown PitchKind = iota
	PitchFourSeam
	PitchSinker
	PitchCutter
	PitchSlider
	PitchCurve
	PitchChangeup
	PitchSplitter
	PitchKnuckle
)

var pitchKindNames = []string{"", "FourSeam", "Sinker", "Cutter", "Slider", "Curve", "Changeup", "Splitter", "Knuckle"}

func (k PitchKind) String() string {
	return enumString(k, pitchKindNames)
}

func (k PitchKind) MarshalText() ([]byte, error) {
	return enumMarshal(k, pitchKindNames)
}

func (k *PitchKind) UnmarshalText(b []byte) error {
	return enumUnmarshal(k, pitchKindNames, b)
}

// Group is an attribute group.
type Group uint8

const (
	GroupUnknown Group = iota
	GroupHitting
	GroupRunning
	GroupFielding
	GroupPitching
	GroupGeneral
)

var groupNames = []string{"", "Hitting", "Running", "Fielding", "Pitching", "General"}

func (g Group) String() string {
	return enumString(g, groupNames)
}

func (g Group) MarshalText() ([]byte, error) {
	return enumMarshal(g, groupNames)
}

func (g *Group) UnmarshalText(b []byte) error {
	return enumUnmarshal(g, groupNames, b)
}

// Compile-time checks: the build fails if a method is missing or misspelled.
var (
	_ encoding.TextMarshaler   = Hand(0)
	_ encoding.TextUnmarshaler = (*Hand)(nil)
	_ encoding.TextMarshaler   = Position(0)
	_ encoding.TextUnmarshaler = (*Position)(nil)
	_ encoding.TextMarshaler   = PitchKind(0)
	_ encoding.TextUnmarshaler = (*PitchKind)(nil)
	_ encoding.TextMarshaler   = Group(0)
	_ encoding.TextUnmarshaler = (*Group)(nil)
)
