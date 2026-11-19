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
