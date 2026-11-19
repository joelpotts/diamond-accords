package engine

import (
	"errors"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/hooks"
)

// Setup is everything a game needs, fixed at game start (D10). The runner
// builds it.
type Setup struct {
	GameID     string
	Seed       uint64
	Away, Home TeamSnapshot
	Park       domain.Park // defaults to the home team's park
	Rules      RuleSet
	// Version is the engine version the caller computed with
	// Version(Constants). New checks it, so a replay can't silently run with
	// different constants than the original game.
	Version   string
	Constants Constants
	// Pitch and BIP decide what happens on each pitch and ball in play.
	// Required until E2.3 and E2.4 provide defaults.
	Pitch PitchResolver
	BIP   BIPResolver
	// Chaos rolls the running game before each pitch and after it (E2b.5,
	// E2b.6): steals, pickoffs, bunts, wild pitches and passed balls. Nil:
	// none (test stubs).
	Chaos ChaosResolver
	// Hooks extend the game: abilities, the wind, flavor events (E8.1).
	// Their order comes from their Priority and ID, not this slice. Hooks
	// with randomness draw only from their own streams, so adding one
	// changes no other roll.
	Hooks []hooks.Hook
}

// RuleSet holds the game's rule options.
type RuleSet struct {
	Innings           int  // regulation innings, 9
	ExtraInningRunner bool // automatic runner on second in extra innings; off by default
	MaxInnings        int  // safety cap for tests (e.g. 50); 0 = none
	// DebugModifiers adds the modifiers that changed each roll to the
	// event's envelope (debug.modifiers, E8.2). Off by default; a per-game
	// rule, so not part of the engine version.
	DebugModifiers bool
	// InfieldFly applies the infield fly rule (E2b.7): with fewer than two
	// outs and runners on first and second, a pop-up an infielder can
	// catch with ordinary effort is an out, caught or not.
	InfieldFly bool
}

// DefaultRules are the v1 rules: nine innings, no automatic runner, the
// infield fly rule.
func DefaultRules() RuleSet { return RuleSet{Innings: 9, InfieldFly: true} }

// TeamSnapshot is an immutable copy of a team and its nine players, taken
// at game start (D10), so later roster or rating changes never touch a game
// in progress or its replay.
type TeamSnapshot struct {
	Team    domain.Team
	Players map[domain.PlayerID]domain.Player // the nine, by ID
}

// NewTeamSnapshot deep-copies team and players and validates them: a valid
// team (nine players, every position once, a pitcher at P) and a player
// for every roster spot.
func NewTeamSnapshot(team domain.Team, players []domain.Player) (TeamSnapshot, error) {
	ts := TeamSnapshot{Team: team.Clone(), Players: make(map[domain.PlayerID]domain.Player, len(players))}
	for _, p := range players {
		ts.Players[p.ID] = p.Clone()
	}
	if err := ts.validate(); err != nil {
		return TeamSnapshot{}, err
	}
	return ts, nil
}

func (ts TeamSnapshot) validate() error {
	if err := ts.Team.Validate(); err != nil {
		return fmt.Errorf("team %s: %w", ts.Team.ID, err)
	}
	for _, id := range ts.Team.Roster {
		if _, ok := ts.Players[id]; !ok {
			return fmt.Errorf("team %s: no player data for %s", ts.Team.ID, id)
		}
	}
	return nil
}

// Lineup is the fixed batting order.
func (ts TeamSnapshot) Lineup() [domain.LineupSize]domain.LineupSlot { return ts.Team.Lineup }

// Pitcher is the team's one pitcher.
func (ts TeamSnapshot) Pitcher() domain.PlayerID { return ts.Team.Pitcher() }

func (s Setup) validate() error {
	var errs []error
	if s.GameID == "" {
		errs = append(errs, errors.New("empty GameID"))
	}
	if err := s.Away.validate(); err != nil {
		errs = append(errs, fmt.Errorf("away: %w", err))
	}
	if err := s.Home.validate(); err != nil {
		errs = append(errs, fmt.Errorf("home: %w", err))
	}
	if s.Away.Team.ID != "" && s.Away.Team.ID == s.Home.Team.ID {
		errs = append(errs, errors.New("a team can't play itself"))
	}
	if s.Rules.Innings < 1 {
		errs = append(errs, fmt.Errorf("rules: %d innings", s.Rules.Innings))
	}
	if s.Pitch == nil || s.BIP == nil {
		errs = append(errs, errors.New("pitch and ball-in-play resolvers are required"))
	}
	if err := s.Constants.Validate(); err != nil {
		errs = append(errs, fmt.Errorf("invalid constants: %w", err))
	} else if want := Version(s.Constants); s.Version != want {
		errs = append(errs, fmt.Errorf("%w: setup says %q, constants give %q", ErrVersionMismatch, s.Version, want))
	}
	return errors.Join(errs...)
}
