package narration

import (
	"fmt"
	"math"
	"strings"
	"text/template"
)

// Helpers are the functions templates can call. All are pure and
// locale-independent.
var Helpers = template.FuncMap{
	"ordinal":     Ordinal,
	"mph":         Mph,
	"pitchName":   PitchName,
	"possessive":  Possessive,
	"inningText":  InningText,
	"outsText":    OutsText,
	"posName":     PosName,
	"zoneText":    ZoneText,
	"plural":      Plural,
	"words":       Words,
	"qualityText": QualityText,
}

var qualityTexts = map[string]string{
	"weak": "weak", "topped": "topped", "under": "soft", "flare": "flared", "solid": "solid", "barrel": "crushed",
}

// QualityText: "barrel" → "crushed", for "a crushed line drive".
func QualityText(q string) string {
	if t, ok := qualityTexts[q]; ok {
		return t
	}
	return Words(q)
}

// Words: "ground_ball" → "ground ball".
func Words(s string) string { return strings.ReplaceAll(s, "_", " ") }

// Ordinal: 1 → "1st", 2 → "2nd", 11 → "11th", 23 → "23rd".
func Ordinal(n int) string {
	suffix := "th"
	switch n % 100 {
	case 11, 12, 13:
	default:
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return fmt.Sprintf("%d%s", n, suffix)
}

// Mph: 97.4 → "97 mph", 97.5 → "98 mph".
func Mph(v float64) string { return fmt.Sprintf("%d mph", int(math.Round(v))) }

var pitchNames = map[string]string{
	"fourseam": "four-seamer", "sinker": "sinker", "cutter": "cutter", "slider": "slider",
	"curve": "curveball", "changeup": "changeup", "splitter": "splitter", "knuckle": "knuckleball",
}

// PitchName turns a pitch kind ("FourSeam", "four_seam") into its spoken
// name ("four-seamer").
func PitchName(kind string) string {
	k := strings.ToLower(strings.ReplaceAll(kind, "_", ""))
	if n, ok := pitchNames[k]; ok {
		return n
	}
	return strings.ToLower(strings.ReplaceAll(kind, "_", " "))
}

// Possessive: "Rivera" → "Rivera's", "Jones" → "Jones'".
func Possessive(name string) string {
	if strings.HasSuffix(name, "s") || strings.HasSuffix(name, "S") {
		return name + "'"
	}
	return name + "'s"
}

// InningText: ("top", 6) → "top of the 6th".
func InningText(half string, inning int) string {
	return fmt.Sprintf("%s of the %s", half, Ordinal(inning))
}

// OutsText: 0 → "nobody out", 1 → "one away", 2 → "two away", 3 → "three outs".
func OutsText(outs int) string {
	switch outs {
	case 0:
		return "nobody out"
	case 1:
		return "one away"
	case 2:
		return "two away"
	}
	return "three outs"
}

var posNames = map[string]string{
	"P": "pitcher", "C": "catcher", "1B": "first baseman", "2B": "second baseman", "3B": "third baseman",
	"SS": "shortstop", "LF": "left fielder", "CF": "center fielder", "RF": "right fielder",
}

// PosName: "SS" → "shortstop".
func PosName(pos string) string {
	if n, ok := posNames[pos]; ok {
		return n
	}
	return pos
}

var zoneTexts = map[string]string{
	"left_center_gap": "the left-center gap", "right_center_gap": "the right-center gap",
	"left_line": "the left-field line", "right_line": "the right-field line",
	"left_field": "left field", "right_field": "right field", "center": "center field",
	"third_base": "third base", "shortstop": "shortstop", "pitcher": "the mound", "second_base": "second base",
	"first_base": "first base", "third_base_hole": "the hole at third", "shortstop_hole": "the hole at short",
	"up_the_middle": "the middle", "second_base_hole": "the hole at second",
	"first_base_line": "the first-base line", "infield_in": "the infield",
	"upper_deck": "the upper deck", "warning_track": "the warning track", "deep": "deep",
}

// ZoneText: "left_center_gap" → "the left-center gap", ready to follow "to" or "toward".
func ZoneText(zone string) string {
	if t, ok := zoneTexts[zone]; ok {
		return t
	}
	return strings.ReplaceAll(zone, "_", " ")
}

// Plural: (1, "run", "runs") → "1 run", (2, ...) → "2 runs".
func Plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
