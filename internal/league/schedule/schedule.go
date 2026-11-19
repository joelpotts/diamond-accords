// Package schedule builds a season's schedule (E11.2): which teams meet, in
// series of two to four games, on which game-day, and who is at home.
//
// Generate is a pure function of the season config, the league structure and
// the season's seed: no database, no clock and no global randomness, so the
// same input gives the same schedule byte for byte (checked like an engine
// package, see purity_test.go). E11.3 gives the game-days times and the
// games their seeds; E11.4 plays them.
package schedule

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"baseball-sim/internal/league"
)

// TeamID is a team's ID, as in league.Structure.
type TeamID = string

// ScheduledGame is one game of the schedule: league.ScheduledGame, so the
// league package can give the games slots and store them (E11.3) without
// importing this one.
type ScheduledGame = league.ScheduledGame

// Schedule is every game of a season, sorted by (GameDay, Home).
type Schedule struct {
	Games    []ScheduledGame
	GameDays int
}

// Hash is a short fingerprint of the games (their order included): the same
// schedule always has the same hash, so tests and simcli compare two
// schedules, or a schedule against a golden value, with one string.
func (s Schedule) Hash() string {
	h := sha256.New()
	fmt.Fprintf(h, "%d\n", s.GameDays)
	for _, g := range s.Games {
		fmt.Fprintf(h, "%d %s %s %d %d\n", g.GameDay, g.Away, g.Home, g.SeriesID, g.GameInSeries)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Options tune Generate. The zero value means the defaults.
type Options struct {
	MaxRoadTrip  int // most consecutive away game-days (default 10)
	MaxHomeStand int // most consecutive home game-days (default 10)
	MaxAttempts  int // tries with the next derived seed before giving up (default 25)
}

func (o Options) withDefaults() Options {
	if o.MaxRoadTrip <= 0 {
		o.MaxRoadTrip = 10
	}
	if o.MaxHomeStand <= 0 {
		o.MaxHomeStand = 10
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 25
	}
	return o
}

// preferredSeries is the series length used whenever the game-days allow.
const preferredSeries = 3

// maxOffRun is the longest stretch a team of an odd-sized league should sit
// out. It is used when the game-days can be split that way.
const maxOffRun = 2

// slot is a team's place in the layout: its league and division, or the bye
// (the dummy team an odd-sized league plays on its off days).
type slot struct {
	id               TeamID
	league, division string
	bye              bool
}

func layoutOf(s league.Structure, withBye bool) []slot {
	var out []slot
	for _, l := range s.Leagues {
		for _, d := range l.Divisions {
			for _, t := range d.Teams {
				out = append(out, slot{id: t, league: l.ID, division: d.ID})
			}
		}
	}
	if withBye {
		out = append(out, slot{bye: true})
	}
	return out
}
