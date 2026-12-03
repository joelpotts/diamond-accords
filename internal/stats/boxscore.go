// Package stats computes box scores and stat lines from a game's event log
// (D3: the log is the source of truth, so stats can always be recomputed).
// It is pure: no I/O, no clock, only the events package and the stdlib.
// The scoring rules are in rules.go and docs/stats.md.
package stats

import (
	"errors"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// ErrMalformed is returned (wrapped) for an event log FromEvents can't
// score: missing game_start or lineups, a seq gap, an unknown player.
var ErrMalformed = errors.New("stats: malformed event log")

// Sides index the [2] arrays.
const (
	Away = 0
	Home = 1
)

// BoxScore is a game's box score.
type BoxScore struct {
	GameID    string            `json:"gameId"`
	LineScore [2][]int          `json:"lineScore"` // runs per half-inning played, away then home
	Totals    [2]TeamTotals     `json:"totals"`
	Batting   [2][]BattingLine  `json:"batting"`  // 9 per team, in batting order
	Pitching  [2]PitchingLine   `json:"pitching"` // one per team
	Fielding  [2][]FieldingLine `json:"fielding"` // 9 per team, in batting order
	Decisions Decisions         `json:"decisions"`
	Team      [2]TeamGame       `json:"team"` // team facts the player lines don't hold (E18.1)
	Innings   int               `json:"innings"`
	Final     bool              `json:"final"` // the log ends with game_end
}

// TeamTotals is a team's line-score totals.
type TeamTotals struct {
	R   int `json:"r"`
	H   int `json:"h"`
	E   int `json:"e"` // errors committed by this team
	LOB int `json:"lob"`
}

// TeamGame is what a team did in a game beyond its line-score totals,
// for the Audit's team categories (E18.1).
type TeamGame struct {
	DPTurned    int  `json:"dpTurned"`    // double (and triple) plays turned, each play once
	MaxDeficit  int  `json:"maxDeficit"`  // the most runs the team trailed by at any point; 0 = never behind
	WalkOffLoss bool `json:"walkOffLoss"` // lost on a walk-off (always the away team)
}

// BattingLine is one batter's game.
type BattingLine struct {
	PlayerID     domain.PlayerID `json:"playerId"`
	TeamID       domain.TeamID   `json:"teamId"`
	BattingOrder int             `json:"battingOrder"` // 1-9
	Position     domain.Position `json:"position"`
	PA           int             `json:"pa"`
	AB           int             `json:"ab"`
	R            int             `json:"r"`
	H            int             `json:"h"`
	D2B          int             `json:"d2b"`
	D3B          int             `json:"d3b"`
	HR           int             `json:"hr"`
	RBI          int             `json:"rbi"`
	BB           int             `json:"bb"`
	SO           int             `json:"so"`
	HBP          int             `json:"hbp"`
	SB           int             `json:"sb"`
	CS           int             `json:"cs"`
	SF           int             `json:"sf"`
	SH           int             `json:"sh"`
	LOB          int             `json:"lob"`

	// The Audit's counters (E18.1).
	PitchesSeen     int `json:"pitchesSeen"`     // every pitch thrown to the batter
	Fouls           int `json:"fouls"`           // foul balls, foul bunts included
	Bunts           int `json:"bunts"`           // balls bunted into play
	WTFlyouts       int `json:"wtFlyouts"`       // balls caught in the air in the warning_track zone
	HRLongFt        int `json:"hrLongFt"`        // the longest home run of the game, feet; 0 = none
	AbilityTriggers int `json:"abilityTriggers"` // the player's ability_triggered events
}

// Decision is a pitcher's decision: W, L or none.
type Decision string

// Decisions.
const (
	Win  Decision = "W"
	Loss Decision = "L"
)

// PitchingLine is one pitcher's game. Each team has one pitcher, who
// pitches the whole game (README assumption 4).
type PitchingLine struct {
	PlayerID domain.PlayerID `json:"playerId"`
	TeamID   domain.TeamID   `json:"teamId"`
	Outs     int             `json:"outs"`
	BF       int             `json:"bf"` // batters faced
	H        int             `json:"h"`
	R        int             `json:"r"`
	ER       int             `json:"er"`
	BB       int             `json:"bb"`
	SO       int             `json:"so"`
	HBP      int             `json:"hbp"`
	HR       int             `json:"hr"`
	Pitches  int             `json:"pitches"`
	Strikes  int             `json:"strikes"`
	WP       int             `json:"wp"` // wild pitches (E18.1)
	Decision Decision        `json:"decision,omitempty"`
}

// FieldingLine is one fielder's game at one position.
type FieldingLine struct {
	PlayerID domain.PlayerID `json:"playerId"`
	TeamID   domain.TeamID   `json:"teamId"`
	Position domain.Position `json:"position"`
	PO       int             `json:"po"`
	A        int             `json:"a"`
	E        int             `json:"e"`
	DP       int             `json:"dp"`
}

// Decisions names the winning and losing pitchers of a final game.
type Decisions struct {
	W domain.PlayerID `json:"w,omitempty"`
	L domain.PlayerID `json:"l,omitempty"`
}

// FromEvents scores a game from its event log, which must start at seq 1
// (game_start) with no gaps. A log that stops before game_end (a game in
// progress) is scored as far as it goes, with Final false and no
// decisions.
func FromEvents(evts []events.Envelope) (BoxScore, error) {
	if len(evts) == 0 {
		return BoxScore{}, fmt.Errorf("%w: no events", ErrMalformed)
	}
	s := newScorer()
	for i, ev := range evts {
		if ev.Seq != int64(i+1) {
			return BoxScore{}, fmt.Errorf("%w: event %d has seq %d", ErrMalformed, i+1, ev.Seq)
		}
		if err := s.observe(ev); err != nil {
			return BoxScore{}, fmt.Errorf("%w: seq %d (%s): %v", ErrMalformed, ev.Seq, ev.Type, err)
		}
	}
	return s.finish()
}

// LineScore is the runs per half-inning, away then home: the cheap part of
// a box score, for games in progress (E6.7). It needs no lineups.
func LineScore(evts []events.Envelope) [2][]int {
	var ls [2][]int
	for _, ev := range evts {
		switch p := ev.Payload.(type) {
		case events.InningStart:
			side := battingSide(p.Half)
			ls[side] = append(ls[side], 0)
		case events.RunScored:
			side := battingSide(ev.SimTime.Half)
			if n := len(ls[side]); n > 0 {
				ls[side][n-1]++
			}
		}
	}
	return ls
}

func battingSide(h events.Half) int {
	if h == events.Bottom {
		return Home
	}
	return Away
}
