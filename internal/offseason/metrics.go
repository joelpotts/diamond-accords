package offseason

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// Format is how a metric's value reads.
type Format string

// Formats.
const (
	FormatCount   Format = "count"   // "41"
	FormatAverage Format = "average" // ".287" (3 decimals, no leading zero)
	FormatFeet    Format = "feet"    // "463 ft"
)

// Metric is one rankable value. Metrics read only stat lines and game
// results, never attributes, so they are safe to publish. They are an
// offseason table, separate from the public leaders' stat keys.
type Metric struct {
	Key    string
	Format Format
	Team   func(*TeamStats) float64   // set for team metrics
	Player func(*PlayerStats) float64 // set for player metrics
}

// Display formats a value.
func (m Metric) Display(v float64) string {
	switch m.Format {
	case FormatAverage:
		s := fmt.Sprintf("%.3f", v)
		if strings.HasPrefix(s, "0.") {
			s = s[1:]
		}
		return s
	case FormatFeet:
		return fmt.Sprintf("%d ft", int(math.Round(v)))
	default:
		return fmt.Sprintf("%d", int(math.Round(v)))
	}
}

func tc(f func(*TeamStats) int) Metric {
	return Metric{Format: FormatCount, Team: func(t *TeamStats) float64 { return float64(f(t)) }}
}

func pc(f func(*PlayerStats) int) Metric {
	return Metric{Format: FormatCount, Player: func(p *PlayerStats) float64 { return float64(f(p)) }}
}

func pa(f func(PlayerStats) float64) Metric {
	return Metric{Format: FormatAverage, Player: func(p *PlayerStats) float64 { return f(*p) }}
}

var teamMetrics = withKeys(map[string]Metric{
	"hr":                 tc(func(t *TeamStats) int { return t.HR }),
	"d2b":                tc(func(t *TeamStats) int { return t.D2B }),
	"d3b":                tc(func(t *TeamStats) int { return t.D3B }),
	"sb":                 tc(func(t *TeamStats) int { return t.SB }),
	"cs":                 tc(func(t *TeamStats) int { return t.CS }),
	"bb":                 tc(func(t *TeamStats) int { return t.BB }),
	"so":                 tc(func(t *TeamStats) int { return t.SO }),
	"sf":                 tc(func(t *TeamStats) int { return t.SF }),
	"avg":                {Format: FormatAverage, Team: func(t *TeamStats) float64 { return ratio(t.H, t.AB) }},
	"rs":                 tc(func(t *TeamStats) int { return t.RS }),
	"ra":                 tc(func(t *TeamStats) int { return t.RA }),
	"pitch_so":           tc(func(t *TeamStats) int { return t.PitchSO }),
	"pitch_bb":           tc(func(t *TeamStats) int { return t.PitchBB }),
	"pitch_hr":           tc(func(t *TeamStats) int { return t.PitchHR }),
	"wild_hbp":           tc(func(t *TeamStats) int { return t.WP + t.PitchHBP }),
	"errors":             tc(func(t *TeamStats) int { return t.Errors }),
	"dp_turned":          tc(func(t *TeamStats) int { return t.DPTurned }),
	"one_run_wins":       tc(func(t *TeamStats) int { return t.OneRunWins }),
	"one_run_games":      tc(func(t *TeamStats) int { return t.OneRunGames }),
	"extra_inning_games": tc(func(t *TeamStats) int { return t.ExtraInningGames }),
	"walk_off_losses":    tc(func(t *TeamStats) int { return t.WalkOffLosses }),
	"comeback_wins":      tc(func(t *TeamStats) int { return t.ComebackWins }),
	"blowout_margin":     tc(func(t *TeamStats) int { return t.WorstLossMargin }),
	"win_streak":         tc(func(t *TeamStats) int { return t.BestWinStreak }),
	"loss_streak":        tc(func(t *TeamStats) int { return t.WorstLossStreak }),
	"foul_balls":         tc(func(t *TeamStats) int { return t.Fouls }),
	"bunts":              tc(func(t *TeamStats) int { return t.Bunts }),
	"ability_triggers":   tc(func(t *TeamStats) int { return t.AbilityTriggers }),
})

var playerMetrics = withKeys(map[string]Metric{
	"pa":                    pc(func(p *PlayerStats) int { return p.PA }),
	"ab":                    pc(func(p *PlayerStats) int { return p.AB }),
	"r":                     pc(func(p *PlayerStats) int { return p.R }),
	"h":                     pc(func(p *PlayerStats) int { return p.H }),
	"d2b":                   pc(func(p *PlayerStats) int { return p.D2B }),
	"d3b":                   pc(func(p *PlayerStats) int { return p.D3B }),
	"hr":                    pc(func(p *PlayerStats) int { return p.HR }),
	"rbi":                   pc(func(p *PlayerStats) int { return p.RBI }),
	"bb":                    pc(func(p *PlayerStats) int { return p.BB }),
	"so":                    pc(func(p *PlayerStats) int { return p.SO }),
	"hbp":                   pc(func(p *PlayerStats) int { return p.HBP }),
	"sb":                    pc(func(p *PlayerStats) int { return p.SB }),
	"cs":                    pc(func(p *PlayerStats) int { return p.CS }),
	"sf":                    pc(func(p *PlayerStats) int { return p.SF }),
	"errors":                pc(func(p *PlayerStats) int { return p.Errors }),
	"rbi_one_run":           pc(func(p *PlayerStats) int { return p.RBIOneRun }),
	"chances":               pc(func(p *PlayerStats) int { return p.Chances }),
	"avg":                   pa(PlayerStats.AVG),
	"obp":                   pa(PlayerStats.OBP),
	"slg":                   pa(PlayerStats.SLG),
	"ops":                   pa(PlayerStats.OPS),
	"longest_hr":            {Format: FormatFeet, Player: func(p *PlayerStats) float64 { return float64(p.HRLongFt) }},
	"pitch_so":              pc(func(p *PlayerStats) int { return p.PitchSO }),
	"pitch_bb":              pc(func(p *PlayerStats) int { return p.PitchBB }),
	"pitch_hr":              pc(func(p *PlayerStats) int { return p.PitchHR }),
	"pitch_hbp":             pc(func(p *PlayerStats) int { return p.PitchHBP }),
	"wp":                    pc(func(p *PlayerStats) int { return p.WP }),
	"outs":                  pc(func(p *PlayerStats) int { return p.Outs }),
	"pitches":               pc(func(p *PlayerStats) int { return p.Pitches }),
	"lob":                   pc(func(p *PlayerStats) int { return p.LOB }),
	"sh":                    pc(func(p *PlayerStats) int { return p.SH }),
	"foul_balls":            pc(func(p *PlayerStats) int { return p.Fouls }),
	"pitches_seen":          pc(func(p *PlayerStats) int { return p.PitchesSeen }),
	"warning_track_flyouts": pc(func(p *PlayerStats) int { return p.WTFlyouts }),
	"bunts":                 pc(func(p *PlayerStats) int { return p.Bunts }),
	"ability_triggers":      pc(func(p *PlayerStats) int { return p.AbilityTriggers }),
})

func withKeys(m map[string]Metric) map[string]Metric {
	for k, v := range m {
		v.Key = k
		m[k] = v
	}
	return m
}

// TeamMetric returns a team metric by key.
func TeamMetric(key string) (Metric, bool) {
	m, ok := teamMetrics[key]
	return m, ok
}

// PlayerMetric returns a player metric by key (also the keys item
// content's "by stats" targets use, E19.1).
func PlayerMetric(key string) (Metric, bool) {
	m, ok := playerMetrics[key]
	return m, ok
}

// TeamMetricKeys lists the team metric keys, sorted.
func TeamMetricKeys() []string { return slices.Sorted(maps.Keys(teamMetrics)) }

// PlayerMetricKeys lists the player metric keys, sorted.
func PlayerMetricKeys() []string { return slices.Sorted(maps.Keys(playerMetrics)) }
