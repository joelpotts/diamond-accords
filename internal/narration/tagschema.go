package narration

import (
	"fmt"
	"strings"
	"unicode"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/bip"
	"baseball-sim/internal/engine/events"
)

// hitTypeTags maps the engine's batted-ball types to tag values.
var hitTypeTags = map[events.HitType]string{
	events.GroundBall: "grounder", events.LineDrive: "liner", events.FlyBall: "fly", events.PopUp: "popup",
}

// customSubtypes are the reserved custom event subtypes (E8.3): the only
// values the subtype tag takes.
var customSubtypes = events.CustomSubtypes

// flavorKinds are the flavor event kinds (E10.4).
var flavorKinds = []string{"hindrance", "boon", "action"}

// milestoneKs are the strikeout totals that earn a k_count_<n> milestone.
var milestoneKs = []int{5, 10, 15}

// TagSchema lists every tag key with every value the tagger can produce.
// The template validator (E4.2) rejects `when` filters outside it, and a
// test checks the tagger never produces anything outside it.
func TagSchema() map[string][]string {
	var counts []string
	for b := 0; b <= 3; b++ {
		for s := 0; s <= 2; s++ {
			counts = append(counts, fmt.Sprintf("%d-%d", b, s))
		}
	}
	var hitTypes []string
	for _, h := range enumValues("HitType") {
		hitTypes = append(hitTypes, hitTypeTags[events.HitType(h)])
	}
	var pitchKinds []string
	for k := domain.PitchFourSeam; k <= domain.PitchKnuckle; k++ {
		pitchKinds = append(pitchKinds, snake(k.String()))
	}
	var milestones = []string{"first_hit_of_game", "team_first_hit", "player_first_hit", "third_k_of_inning"}
	for _, n := range milestoneKs {
		milestones = append(milestones, fmt.Sprintf("k_count_%d", n))
	}
	milestones = append(milestones, storyMilestones()...)
	var eventTypes []string
	for _, info := range events.Catalog {
		eventTypes = append(eventTypes, string(info.Type))
	}
	return map[string][]string{
		"event":         eventTypes,
		"half_runs":     {"none", "some", "big"},
		"hit_type":      hitTypes,
		"quality":       enumValues("Quality"),
		"direction":     {"pull", "center", "oppo"},
		"zone":          bip.ZoneNames(),
		"distance_band": {"short", "medium", "deep", "very_deep", "moonshot"},
		"count":         counts,
		"count_after":   counts,
		"pa_end":        {"walk", "strikeout"},
		"pitch_kind":    pitchKinds,
		"outs":          {"0", "1", "2", "3"},
		"outs_after":    {"0", "1", "2", "3"},
		"runners_on":    {"0", "1", "2", "3"},
		"half":          enumValues("Half"),
		"inning_phase":  {"early", "middle", "late", "extras"},
		"situation": {
			"bases_empty", "runners_on", "risp", "bases_loaded", "two_outs", "two_strikes", "full_count",
			"late_close", "walkoff_chance", "rbi_opportunity", "blowout",
			"inning_over", "lead_change", "go_ahead", "game_tying", "walk_off",
		},
		"milestone":    milestones,
		"margin":       {"diving", "close_play", "close_play_at_plate", "off_wall", "infield_fly"},
		"wind":         {"dome", "calm", "blowing_out", "blowing_in", "crosswind", "strong"},
		"end_reason":   {"regulation", "walk_off", "extra_innings"},
		"subtype":      customSubtypes,
		"flavor_kind":  flavorKinds,
		"flavor_phase": {"start", "end"},
		"error_kind":   {"fielding", "throwing"},
		"legacy":       legacyTags,
	}
}

func enumValues(name string) []string {
	for _, e := range events.Enums {
		if e.Name == name {
			return e.Values
		}
	}
	panic("narration: no enum " + name)
}

// snake turns "FourSeam" into "four_seam".
func snake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
