package offseason

import "slices"

// Tags are shared by categories and items (M5 plan §7, plus gear, §8.7).
var Tags = []string{"power", "contact", "eye", "speed", "defense", "pitching", "control",
	"clutch", "composure", "stamina", "toughness", "team", "underdog", "oddity", "gear"}

// IsTag reports whether t is one of Tags.
func IsTag(t string) bool { return slices.Contains(Tags, t) }
