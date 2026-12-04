// Package state is the game state and the rules of baseball that change
// it: the count, forced advancement, applying a play's runner moves (with
// the third-out and walk-off rules), and half-inning transitions.
//
// It is pure and knows nothing about pitch or batted-ball models: they
// decide what happened, this package applies it. Every function here is
// deterministic and table-tested.
package state

import (
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// Half is the half of an inning (shared with the event envelope).
type Half = events.Half

// Halves.
const (
	Top    = events.Top
	Bottom = events.Bottom
)

// Team indices for the [2] arrays.
const (
	Away = 0
	Home = 1
)

// Bases numbers used by RunnerMove: 0 is the batter, 1-3 the bases, 4 home.
const (
	Batter    = 0
	HomePlate = 4
)

// RunnerRef is a runner on base and the pitcher charged if he scores. An
// empty PlayerID means the base is empty. ResponsiblePitcher is empty for
// the extra-innings automatic runner, whose run is unearned.
type RunnerRef struct {
	PlayerID           domain.PlayerID
	ResponsiblePitcher domain.PlayerID
}

// Empty reports whether no runner is there.
func (r RunnerRef) Empty() bool { return r.PlayerID == "" }

// Alignment maps each fielding position to its player, indexed by
// domain.Position (index 0, PosUnknown, is unused). Fixed for the game.
type Alignment [domain.PosRF + 1]domain.PlayerID

// PitcherState accumulates one team's pitcher for the game. Each team has
// one pitcher who pitches every inning, so these never reset. They feed the
// display and box score only: there is no fatigue.
type PitcherState struct {
	ID           domain.PlayerID
	PitchCount   int
	BattersFaced int
	OutsRecorded int
	RunsAllowed  int
}

// GameState is the whole game at one moment. Bases is a value array, so a
// copy is independent; Clone also copies the line score.
type GameState struct {
	Innings int // regulation length (RuleSet.Innings), for game-end rules

	Inning    int
	Half      Half
	Outs      int
	Balls     int
	Strikes   int
	PitchOfPA int // pitches thrown in the current plate appearance

	Bases [3]RunnerRef // first, second, third

	Score     [2]int   // away, home
	Hits      [2]int   // by batting team
	Errors    [2]int   // by fielding team
	LineScore [2][]int // runs per completed half-inning

	// The current half-inning's totals, for the inning_end payload.
	HalfRuns, HalfHits, HalfErrors int

	Lineups   [2][domain.LineupSize]domain.PlayerID // fixed batting orders
	BatterIdx [2]int                                // next lineup slot (0-8) per team
	Defense   [2]Alignment
	Pitcher   [2]PitcherState

	// The wind (E10.1), and whether the park is a dome (always calm).
	Wind Wind
	Dome bool

	// Pressure: the current plate appearance is a pressure PA (E24.1),
	// decided when it starts: the 7th inning or later with the score
	// within one run, or two outs with a runner on second or third. False
	// between PAs.
	Pressure bool

	Over    bool
	WalkOff bool
	Seq     int64 // next event sequence number

	// Flags are hooks' game-long values, keyed "<hookID>/<key>" (E8.1),
	// holding JSON values only (see hooks.Context.SetFlag). Nil until a
	// hook sets one.
	Flags map[string]any
}

// Batting is the index of the team at bat.
func (s *GameState) Batting() int {
	if s.Half == Top {
		return Away
	}
	return Home
}

// Fielding is the index of the team in the field.
func (s *GameState) Fielding() int { return 1 - s.Batting() }

// IsPressure reports whether a plate appearance starting now is a pressure
// PA (E24.1): late and close (inning 7 or later, the margin within one run,
// extra innings included) or two outs with a runner in scoring position.
func (s *GameState) IsPressure() bool {
	margin := s.Score[Home] - s.Score[Away]
	late := s.Inning >= 7 && margin >= -1 && margin <= 1
	risp := !s.Bases[1].Empty() || !s.Bases[2].Empty()
	return late || (s.Outs == 2 && risp)
}

// BatterID is the batter due up (or at the plate).
func (s *GameState) BatterID() domain.PlayerID {
	b := s.Batting()
	return s.Lineups[b][s.BatterIdx[b]]
}

// PitcherID is the pitcher of the team in the field.
func (s *GameState) PitcherID() domain.PlayerID { return s.Pitcher[s.Fielding()].ID }

// Runners returns the runners' IDs per base ("" when empty).
func (s *GameState) Runners() [3]domain.PlayerID {
	var out [3]domain.PlayerID
	for i, r := range s.Bases {
		out[i] = r.PlayerID
	}
	return out
}

// Clone returns a deep copy: changing it never affects s.
func (s GameState) Clone() GameState {
	c := s // arrays (bases, lineups, defense, pitchers) copy by value
	c.LineScore = [2][]int{slices.Clone(s.LineScore[0]), slices.Clone(s.LineScore[1])}
	if s.Flags != nil {
		c.Flags = make(map[string]any, len(s.Flags))
		for k, v := range s.Flags {
			c.Flags[k] = cloneJSON(v)
		}
	}
	return c
}

// cloneJSON deep-copies a JSON value (maps and slices; scalars are values).
func cloneJSON(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, x := range t {
			m[k] = cloneJSON(x)
		}
		return m
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = cloneJSON(x)
		}
		return out
	}
	return v
}

// BattingSide is the side a batter hits from against a pitcher: switch
// hitters bat opposite the pitcher's throwing hand.
func BattingSide(bats, pitcherThrows domain.Hand) domain.Hand {
	if bats != domain.HandS {
		return bats
	}
	if pitcherThrows == domain.HandL {
		return domain.HandR
	}
	return domain.HandL
}
