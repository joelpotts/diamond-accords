// Package configfiles embeds the config files that code reads as defaults
// (the rest are read from disk).
package configfiles

import _ "embed"

// EventsYAML is config/events.yaml: the default global-events config (E10.5).
//
//go:embed events.yaml
var EventsYAML []byte

// SeasonDefaultYAML and SeasonDevYAML are config/season.default.yaml (20 teams,
// 114 games, Monday to Friday) and config/season.dev.yaml (6 teams, 20 games): season configs
// (E11.1).
//
//go:embed season.default.yaml
var SeasonDefaultYAML []byte

//go:embed season.dev.yaml
var SeasonDevYAML []byte

// RatingsYAML is config/ratings.yaml: the visible-rating weights (E1.2),
// for tests and harnesses that build weights without reading disk
// (ratings.ParseWeights).
//
//go:embed ratings.yaml
var RatingsYAML []byte

// GearYAML is config/gear.yaml: the gear rarity weights and the starting
// gear rate (E20.1).
//
//go:embed gear.yaml
var GearYAML []byte
