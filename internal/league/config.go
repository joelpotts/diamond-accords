// Package league defines a season (E11.1): its validated configuration, the
// league structure (leagues, divisions, teams) and creating the season's rows.
// The schedule generator (E11.2), slot assignment (E11.3) and the scheduler
// (E11.4) build on it. The config and the derived values are pure Go with no
// database types, so schedule generation stays unit-testable.
package league

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	configfiles "baseball-sim/config"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/eventscfg"
	"baseball-sim/internal/teamabilities"
)

// Duration is a time.Duration written as "1h" or "5m30s" in YAML and JSON.
type Duration time.Duration

// D is the standard library duration.
func (d Duration) D() time.Duration { return time.Duration(d) }

// MarshalJSON writes "1h0m0s".
func (d Duration) MarshalJSON() ([]byte, error) { return json.Marshal(time.Duration(d).String()) }

// UnmarshalJSON reads a duration string.
func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("duration %s: want a string like \"1h\"", b)
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("duration %q: %w", s, err)
	}
	*d = Duration(v)
	return nil
}

// Seed is a uint64 seed: a JSON string or number in, a string out (uint64
// seeds exceed JavaScript's 2^53).
type Seed uint64

// MarshalJSON writes the seed as a string.
func (s Seed) MarshalJSON() ([]byte, error) { return json.Marshal(strconv.FormatUint(uint64(s), 10)) }

// UnmarshalJSON accepts "123" or 123.
func (s *Seed) UnmarshalJSON(b []byte) error {
	v, err := strconv.ParseUint(strings.Trim(string(b), `"`), 10, 64)
	if err != nil {
		return fmt.Errorf("seed %s: want a whole number from 0 to 2^64-1", b)
	}
	*s = Seed(v)
	return nil
}

// Weekday is a day of the week, written "saturday" in YAML and JSON.
type Weekday time.Weekday

// String is the lower-case name.
func (d Weekday) String() string { return strings.ToLower(time.Weekday(d).String()) }

// MarshalJSON writes "saturday".
func (d Weekday) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON reads a weekday name, in any case.
func (d *Weekday) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("weekday %s: want a name like \"saturday\"", b)
	}
	for w := time.Sunday; w <= time.Saturday; w++ {
		if strings.EqualFold(s, w.String()) {
			*d = Weekday(w)
			return nil
		}
	}
	return fmt.Errorf("weekday %q: want sunday to saturday", s)
}

var _ json.Marshaler = Weekday(0)
var _ json.Unmarshaler = (*Weekday)(nil)

// Weights are how much more often a team meets each kind of opponent
// (E11.2): within its division, elsewhere in its league, across leagues.
type Weights struct {
	Division    float64 `json:"division"`
	League      float64 `json:"league"`
	Interleague float64 `json:"interleague"`
}

// Rules are the game rules a season plays by: the engine's RuleSet without
// the debug and test-only fields. There is no designated hitter (the pitcher
// bats) and the automatic runner is off by default.
type Rules struct {
	Innings           int  `json:"innings"`
	ExtraInningRunner bool `json:"extraInningRunner"`
	InfieldFly        bool `json:"infieldFly"`
}

// Engine is the rule set games of the season run with.
func (r Rules) Engine() engine.RuleSet {
	rs := engine.DefaultRules()
	rs.Innings, rs.ExtraInningRunner, rs.InfieldFly = r.Innings, r.ExtraInningRunner, r.InfieldFly
	return rs
}

// SeasonConfig is how big a season is and how fast it runs (§13.1). Defaults
// are config/season.default.yaml; a season gives only what it changes, and
// the fully resolved config is stored with the season, so it never depends
// on a file that changes later.
type SeasonConfig struct {
	Name               string    `json:"name"`
	Seed               Seed      `json:"seed"`
	StartsAt           time.Time `json:"startsAt"`
	Teams              int       `json:"teams"`
	Leagues            int       `json:"leagues"`
	DivisionsPerLeague int       `json:"divisionsPerLeague"`
	GamesPerTeam       int       `json:"gamesPerTeam"`
	SeasonDuration     Duration  `json:"seasonDuration"`
	SlotLength         Duration  `json:"slotLength"`
	RestDays           []Weekday `json:"restDays"`       // UTC weekdays with no game-days
	PaceMultiplier     float64   `json:"paceMultiplier"` // 1 is live; 0 is unpaced
	SeriesLength       [2]int    `json:"seriesLength"`   // min, max games in a series
	OpponentWeights    Weights   `json:"opponentWeights"`
	MaxConcurrentGames int       `json:"maxConcurrentGames"` // passed to runner.Manager
	// Leaders' qualification for rate stats (E12.1): plate appearances and
	// outs per game the player's team has played.
	QualifyPAPerGame   float64          `json:"qualifyPAPerGame"`
	QualifyOutsPerGame float64          `json:"qualifyOutsPerGame"`
	Rules              Rules            `json:"ruleset"`
	Events             eventscfg.Config `json:"events"` // the wind and flavor events (E10.5)
	Hopper             HopperConfig     `json:"hopper"` // the Hopper Draw (E22.1); never public
	// TeamAbilities are the season's team ability grants (E21.3), sorted by
	// team then ability; never public (the API serves badges instead).
	TeamAbilities []teamabilities.Grant `json:"teamAbilities,omitempty"`
}

// HopperConfig tunes the Hopper Draw (E22.1).
type HopperConfig struct {
	// ReturnChance is each slot's chance to draw a pool player instead of a
	// new one, 0-1.
	ReturnChance float64 `json:"returnChance"`
}

// paced is about how long a live game takes at pace 1 (§13.1: 10-15 minutes).
const pacedGameLength = 15 * time.Minute

// Default is config/season.default.yaml: 20 teams, 114 games, Monday to Friday.
func Default() SeasonConfig { return mustParse(configfiles.SeasonDefaultYAML) }

// Dev is config/season.dev.yaml: 6 teams, 20 games, a two-minute slot.
func Dev() SeasonConfig { return mustParse(configfiles.SeasonDevYAML) }

func mustParse(raw []byte) SeasonConfig {
	base := SeasonConfig{Events: eventscfg.Defaults()}
	c, err := base.Merge(raw)
	if err != nil {
		panic(fmt.Sprintf("league: embedded season config: %v", err)) // a test checks the files
	}
	return c
}

// Merge returns c with override applied: YAML or JSON in the shape of the
// config, giving only the fields to change (the `events` block merges field
// by field too). Unknown keys are errors naming the key. The result is not
// validated: Validate it.
func (c SeasonConfig) Merge(override []byte) (SeasonConfig, error) {
	var v any
	if err := yaml.Unmarshal(override, &v); err != nil {
		return SeasonConfig{}, fmt.Errorf("season config: %w", err)
	}
	if v == nil {
		return c, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return SeasonConfig{}, errors.New("season config: want an object")
	}
	out := c
	// events merges through its own merge, so a season can change one value.
	if ev, ok := m["events"]; ok {
		delete(m, "events")
		b, err := json.Marshal(ev)
		if err != nil {
			return SeasonConfig{}, fmt.Errorf("season config: events: %w", err)
		}
		if out.Events, err = c.Events.Merge(b); err != nil {
			return SeasonConfig{}, err
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return SeasonConfig{}, fmt.Errorf("season config: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return SeasonConfig{}, fmt.Errorf("season config: %w", err)
	}
	out.StartsAt = out.StartsAt.UTC()
	return out, nil
}

// ---------------------------------------------------------------- derived values

// perGameDay is how many games one game-day holds: every team plays at most
// once, so half the teams, rounded down.
func (c SeasonConfig) perGameDay() int { return c.Teams / 2 }

// TotalGames is every game of the season: teams × games per team / 2.
func (c SeasonConfig) TotalGames() int { return c.Teams * c.GamesPerTeam / 2 }

// GameDays is how many game-days the season has: one per game for each team
// when the number of teams is even; with an odd number one team sits out each
// day, so the games need more days.
func (c SeasonConfig) GameDays() int {
	if c.Teams%2 == 0 {
		return c.GamesPerTeam
	}
	per := c.perGameDay()
	if per == 0 {
		return 0
	}
	return (c.TotalGames() + per - 1) / per
}

// IsRestDay says whether t falls on a rest day (UTC): no game-day starts then.
func (c SeasonConfig) IsRestDay(t time.Time) bool {
	return slices.Contains(c.RestDays, Weekday(t.UTC().Weekday()))
}

// SlotStarts is the start of every playing slot, in order: from StartsAt, one
// every SlotLength until the season's duration is up, leaving out the slots
// that start on a rest day. Game-day n starts at SlotStarts()[n-1], so every
// game of a game-day starts together, on a slot boundary.
func (c SeasonConfig) SlotStarts() []time.Time {
	if c.SlotLength <= 0 {
		return nil
	}
	var out []time.Time
	end := c.EndsAt()
	for t := c.StartsAt; !t.Add(c.SlotLength.D()).After(end); t = t.Add(c.SlotLength.D()) { // whole slots only
		if !c.IsRestDay(t) {
			out = append(out, t)
		}
	}
	return out
}

// SlotTime is when game-day n (1-based) starts. ok is false if the season
// has no such game-day: n is out of range or there are too few playing slots.
func (c SeasonConfig) SlotTime(gameDay int) (t time.Time, ok bool) {
	if gameDay < 1 || gameDay > c.GameDays() {
		return time.Time{}, false
	}
	slots := c.SlotStarts()
	if gameDay > len(slots) {
		return time.Time{}, false
	}
	return slots[gameDay-1], true
}

// Slots is how many playing slots the season has: the slots of SlotLength in
// its duration that do not start on a rest day.
func (c SeasonConfig) Slots() int { return len(c.SlotStarts()) }

// BufferSlots is the spare slots after the last game-day: never scheduled,
// room to catch up after downtime. There is no rain, so no make-up games.
func (c SeasonConfig) BufferSlots() int { return c.Slots() - c.GameDays() }

// EndsAt is when the season's duration is up.
func (c SeasonConfig) EndsAt() time.Time { return c.StartsAt.Add(c.SeasonDuration.D()) }

// ---------------------------------------------------------------- validation

// Validate checks the config and reports every problem, naming the keys.
func (c SeasonConfig) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if r := c.Hopper.ReturnChance; r < 0 || r > 1 {
		add("hopper.returnChance (%v): want 0 to 1", r)
	}
	if err := teamabilities.Validate(c.TeamAbilities, nil); err != nil {
		errs = append(errs, err)
	}
	if strings.TrimSpace(c.Name) == "" {
		add("name: must not be empty")
	}
	if c.StartsAt.IsZero() {
		add("startsAt: required")
	}
	if c.Teams < 2 {
		add("teams (%d): want at least 2", c.Teams)
	}
	if c.Leagues < 1 || c.DivisionsPerLeague < 1 {
		add("leagues (%d) and divisionsPerLeague (%d): want at least 1 each", c.Leagues, c.DivisionsPerLeague)
	} else if c.Teams%(c.Leagues*c.DivisionsPerLeague) != 0 {
		add("teams (%d) not divisible by leagues×divisions (%d)", c.Teams, c.Leagues*c.DivisionsPerLeague)
	}
	if c.GamesPerTeam < 1 {
		add("gamesPerTeam (%d): want at least 1", c.GamesPerTeam)
	}
	if c.Teams > 0 && c.GamesPerTeam > 0 && c.Teams*c.GamesPerTeam%2 != 0 {
		add("teams×gamesPerTeam (%d×%d = %d) must be even, or a game would have no opponent", c.Teams, c.GamesPerTeam, c.Teams*c.GamesPerTeam)
	}
	if c.SeasonDuration <= 0 {
		add("seasonDuration (%v): want more than 0", c.SeasonDuration.D())
	}
	if c.SlotLength <= 0 {
		add("slotLength (%v): want more than 0", c.SlotLength.D())
	}
	restOK := true
	seen := map[Weekday]bool{}
	for _, d := range c.RestDays {
		if seen[d] {
			add("restDays: %s twice", d)
			restOK = false
		}
		seen[d] = true
	}
	if len(seen) == 7 {
		add("restDays: all seven days are rest days, so there is nowhere to play")
		restOK = false
	}
	if restOK && c.SlotLength > 0 && !c.StartsAt.IsZero() {
		day := c.StartsAt.UTC().Truncate(24 * time.Hour)
		if c.StartsAt.UTC().Sub(day)%c.SlotLength.D() != 0 {
			add("startsAt (%s) is not on a slot boundary: slots start at multiples of slotLength (%v) after midnight UTC", c.StartsAt.Format(time.RFC3339), c.SlotLength.D())
		} else if c.IsRestDay(c.StartsAt) {
			add("startsAt (%s) is on a %s, a rest day", c.StartsAt.Format(time.RFC3339), c.StartsAt.UTC().Weekday())
		}
	}
	if restOK && c.SeasonDuration > 0 && c.SlotLength > 0 && c.Teams >= 2 && c.GamesPerTeam >= 1 {
		if slots := c.Slots(); slots < c.GameDays() {
			add("%d game-days, but only %d playing slots of %v between startsAt and %s (rest days: %v)", c.GameDays(), slots, c.SlotLength.D(), c.EndsAt().Format(time.RFC3339), c.RestDays)
		}
	}
	if c.PaceMultiplier < 0 || math.IsNaN(c.PaceMultiplier) || math.IsInf(c.PaceMultiplier, 0) {
		add("paceMultiplier (%v): want 0 or more", c.PaceMultiplier)
	}
	if c.SeriesLength[0] < 1 || c.SeriesLength[0] > c.SeriesLength[1] {
		add("seriesLength %v: want 1 <= min <= max", c.SeriesLength)
	}
	w := c.OpponentWeights
	switch {
	case w.Division < 0 || w.League < 0 || w.Interleague < 0:
		add("opponentWeights %+v: weights must not be negative", w)
	case w.Division+w.League+w.Interleague == 0:
		add("opponentWeights %+v: not all zero", w)
	}
	for _, q := range []struct {
		key string
		v   float64
	}{{"qualifyPAPerGame", c.QualifyPAPerGame}, {"qualifyOutsPerGame", c.QualifyOutsPerGame}} {
		if q.v < 0 || math.IsNaN(q.v) || math.IsInf(q.v, 0) {
			add("%s (%v): want 0 or more", q.key, q.v)
		}
	}
	if c.MaxConcurrentGames < 0 {
		add("maxConcurrentGames (%d): want 0 or more", c.MaxConcurrentGames)
	}
	if c.Rules.Innings < 1 {
		add("ruleset.innings (%d): want at least 1", c.Rules.Innings)
	}
	if err := c.Events.Validate(nil); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Warnings are problems that don't stop a season: at the pace asked for, a
// game (about 15 minutes at pace 1) doesn't fit in a slot.
func (c SeasonConfig) Warnings() []string {
	var out []string
	if c.PaceMultiplier > 0 && c.SlotLength > 0 {
		game := time.Duration(float64(pacedGameLength) * c.PaceMultiplier)
		if game > c.SlotLength.D() {
			out = append(out, fmt.Sprintf("a paced game (about %v at paceMultiplier %v) is longer than slotLength %v: games will run into the next slot",
				game.Round(time.Second), c.PaceMultiplier, c.SlotLength.D()))
		}
	}
	return out
}
