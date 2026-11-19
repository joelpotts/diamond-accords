package runner

import (
	"baseball-sim/internal/config"
	"baseball-sim/internal/engine/events"
)

// PacingConfig is how long each event stays on screen, in milliseconds at
// pace 1.0 (§10.2). Config: RUNNER_PACING_*.
type PacingConfig struct {
	PitchMs             int // pitch (ball, strike, foul, in play)
	BIPMs               int // ball_in_play
	BIPImportantBonusMs int // added to ball_in_play and play results with importance >= 2
	HomeRunMs           int
	GameEndMs           int
	InningEndMs         int
	DefaultMs           int // everything not listed
	MinorMs             int // bookkeeping: fielded, throw, catch, runner_advance, plate_appearance_start
	CustomDefaultMs     int // custom events without a display hint
	MaxDelayMs          int // cap on one custom event's display time (E8.3)
	MaxTotalDelayMs     int // cap on a game's custom events in all; past it they get CustomDefaultMs at most
}

// DefaultPacing is the plan's table.
func DefaultPacing() PacingConfig {
	return PacingConfig{
		PitchMs: 1000, BIPMs: 1500, BIPImportantBonusMs: 1000, HomeRunMs: 3000, GameEndMs: 3000,
		InningEndMs: 2500, DefaultMs: 1000, MinorMs: 500, CustomDefaultMs: 2000,
		MaxDelayMs: 30000, MaxTotalDelayMs: 120000,
	}
}

// PacingFromConfig converts the RUNNER_PACING_* settings. The two structs
// have the same fields, so this is a plain conversion: adding a field to
// one and not the other stops it compiling.
func PacingFromConfig(p config.RunnerPacing) PacingConfig { return PacingConfig(p) }

// displayHinter is a payload that asks for its own display time: custom
// events from hooks (E8.3); 0 means no preference.
type displayHinter interface{ DisplayMs() int }

// importantBonusTypes are play results that get the bonus at importance >=
// 2: doubles and triples, double plays, errors.
var importantBonusTypes = map[events.Type]bool{
	events.TypeHit: true, events.TypeOut: true, events.TypeError: true, events.TypeSacrifice: true,
}

var minorTypes = map[events.Type]bool{
	events.TypeFielded: true, events.TypeThrow: true, events.TypeCatch: true,
	events.TypeRunnerAdvance: true, events.TypePlateAppearanceStart: true,
}

// customBudget caps a game's custom events in all (MaxTotalDelayMs; 0 is
// no cap): once a game has spent its budget, each further custom event is
// shown for at most CustomDefaultMs, so pauses can't push a game past its
// slot. It returns the display time to use and records it.
type customBudget struct{ spent int }

func (b *customBudget) take(p PacingConfig, ms int) int {
	if p.MaxTotalDelayMs > 0 && b.spent+ms > p.MaxTotalDelayMs {
		ms = min(ms, max(p.MaxTotalDelayMs-b.spent, p.CustomDefaultMs))
	}
	b.spent += ms
	return ms
}

// DisplayMs is how long ev is shown at pace 1.0. The envelope stores this
// unscaled value, so a replay can re-pace it.
func (p PacingConfig) DisplayMs(ev events.Envelope) int {
	bonus := 0
	if ev.Importance >= 2 {
		bonus = p.BIPImportantBonusMs
	}
	switch {
	case ev.Type == events.TypePitch:
		return p.PitchMs
	case ev.Type == events.TypeBallInPlay:
		return p.BIPMs + bonus
	case ev.Type == events.TypeHomeRun:
		return p.HomeRunMs
	case ev.Type == events.TypeGameEnd:
		return p.GameEndMs
	case ev.Type == events.TypeInningEnd:
		return p.InningEndMs
	case ev.Type == events.TypeCustom:
		if h, ok := ev.Payload.(displayHinter); ok && h.DisplayMs() > 0 {
			if p.MaxDelayMs > 0 {
				return min(h.DisplayMs(), p.MaxDelayMs)
			}
			return h.DisplayMs()
		}
		return p.CustomDefaultMs
	case minorTypes[ev.Type]:
		return p.MinorMs
	case importantBonusTypes[ev.Type]:
		return p.DefaultMs + bonus
	}
	return p.DefaultMs
}
