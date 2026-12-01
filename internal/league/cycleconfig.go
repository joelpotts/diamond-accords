package league

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"go.yaml.in/yaml/v3"
)

// CycleConfig is when each week's steps happen (config/cycle.*.yaml, E16.4).
// Times are offsets from each season's start: the Audit at StartsAt +
// AuditAfter, the Reveal at StartsAt + RevealAfter and season N+1 at StartsAt
// + Period, so an outage never skips a season.
type CycleConfig struct {
	Anchor      Anchor          `json:"anchor"` // a time, or "now" (the dev cycle: the current slot at first boot)
	Period      Duration        `json:"period"`
	AuditAfter  Duration        `json:"auditAfter"`
	RevealAfter Duration        `json:"revealAfter"`
	Season      json.RawMessage `json:"season"` // merged onto Default() for every season
}

// Anchor is a fixed instant seasons start from (anchor + k × period), or Now
// for "now".
type Anchor struct {
	At  time.Time
	Now bool
}

// MarshalJSON writes "now" or the RFC 3339 time.
func (a Anchor) MarshalJSON() ([]byte, error) {
	if a.Now {
		return json.Marshal("now")
	}
	return json.Marshal(a.At.UTC().Format(time.RFC3339))
}

// UnmarshalJSON reads "now" or an RFC 3339 time.
func (a *Anchor) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("anchor %s: want \"now\" or an RFC 3339 time", b)
	}
	if s == "now" {
		*a = Anchor{Now: true}
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return fmt.Errorf("anchor %q: want \"now\" or an RFC 3339 time", s)
	}
	*a = Anchor{At: t.UTC()}
	return nil
}

// CycleTimes are one season's step times.
type CycleTimes struct {
	StartsAt, CloseAt, AuditAt, RevealAt, NextSeasonAt time.Time
}

// LoadCycleConfig reads a cycle config file (YAML; unknown keys are errors).
// It doesn't check it against the league: call Validate.
func LoadCycleConfig(path string) (CycleConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return CycleConfig{}, fmt.Errorf("league: cycle config: %w", err)
	}
	c, err := ParseCycleConfig(raw)
	if err != nil {
		return CycleConfig{}, fmt.Errorf("league: cycle config %s: %w", path, err)
	}
	return c, nil
}

// ParseCycleConfig is LoadCycleConfig for bytes.
func ParseCycleConfig(raw []byte) (CycleConfig, error) {
	var m map[string]any
	if err := yaml.Unmarshal(raw, &m); err != nil {
		return CycleConfig{}, err
	}
	var c CycleConfig
	if season, ok := m["season"]; ok {
		delete(m, "season")
		if season != nil {
			b, err := json.Marshal(season)
			if err != nil {
				return CycleConfig{}, fmt.Errorf("season: %w", err)
			}
			c.Season = b
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return CycleConfig{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return CycleConfig{}, err
	}
	return c, nil
}

// SeasonBase is Default() with the Season overrides applied.
func (c CycleConfig) SeasonBase() (SeasonConfig, error) {
	if len(c.Season) == 0 {
		return Default(), nil
	}
	return Default().Merge(c.Season)
}

// shaped is the season base with the league's shape.
func (c CycleConfig) shaped(teams, leagues, divisions int) (SeasonConfig, error) {
	base, err := c.SeasonBase()
	if err != nil {
		return SeasonConfig{}, err
	}
	base.Teams, base.Leagues, base.DivisionsPerLeague = teams, leagues, divisions
	return base, nil
}

// Validate reports every problem, naming the key. teams, leagues and
// divisions are the league's shape (gen.LeagueFile.Shape).
func (c CycleConfig) Validate(teams, leagues, divisions int) error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if c.Period <= 0 {
		add("period (%v): want more than 0", c.Period.D())
	}
	if c.AuditAfter <= 0 || c.AuditAfter >= c.RevealAfter || c.RevealAfter >= c.Period {
		add("auditAfter (%v), revealAfter (%v), period (%v): want 0 < auditAfter < revealAfter < period",
			c.AuditAfter.D(), c.RevealAfter.D(), c.Period.D())
	}
	if !c.Anchor.Now && c.Anchor.At.IsZero() {
		add("anchor: required (a time, or \"now\")")
	}
	base, err := c.shaped(teams, leagues, divisions)
	if err != nil {
		add("season: %w", err)
		return fmt.Errorf("league: cycle config: %w", errors.Join(errs...))
	}
	start := base.StartsAt
	if !c.Anchor.Now && !c.Anchor.At.IsZero() {
		start = c.Anchor.At
	}
	base.StartsAt = start
	if err := base.Validate(); err != nil {
		add("season (with the league's shape, starting at %s): %w", start.Format(time.RFC3339), err)
	} else {
		t := c.Times(base, start)
		if t.CloseAt.After(t.AuditAt) {
			add("season: the last game-day ends at %s, after the Audit at %s (auditAfter %v)",
				t.CloseAt.Format(time.RFC3339), t.AuditAt.Format(time.RFC3339), c.AuditAfter.D())
		}
	}
	if base.SeasonDuration > c.Period {
		add("season.seasonDuration (%v) is longer than period (%v)", base.SeasonDuration.D(), c.Period.D())
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("league: cycle config: %w", errors.Join(errs...))
}

// Times are the step times of a season starting at startsAt. CloseAt is when
// the last game-day's slot ends (Friday 18:00 by default): the close runs
// when the season completes, and CloseAt is the time it records.
func (c CycleConfig) Times(base SeasonConfig, startsAt time.Time) CycleTimes {
	startsAt = startsAt.UTC()
	base.StartsAt = startsAt
	t := CycleTimes{
		StartsAt:     startsAt,
		CloseAt:      base.EndsAt(),
		AuditAt:      startsAt.Add(c.AuditAfter.D()),
		RevealAt:     startsAt.Add(c.RevealAfter.D()),
		NextSeasonAt: startsAt.Add(c.Period.D()),
	}
	if last, ok := base.SlotTime(base.GameDays()); ok {
		t.CloseAt = last.Add(base.SlotLength.D())
	}
	return t
}

// FirstSeasonStart is season 1's start: the latest anchor + k×period not
// after now whose AuditAt is still ahead, else the next one (booting on a
// Wednesday starts this week's season, under way; on a Saturday, next
// Monday's). With Anchor.Now, the start of the playing slot now falls in.
func (c CycleConfig) FirstSeasonStart(base SeasonConfig, now time.Time) time.Time {
	now = now.UTC()
	if c.Anchor.Now {
		slot := base.SlotLength.D()
		if slot <= 0 {
			return now
		}
		day := now.Truncate(24 * time.Hour)
		t := day.Add(now.Sub(day) / slot * slot)
		for i := 0; base.IsRestDay(t) && i < 10000; i++ {
			t = t.Add(slot)
		}
		return t
	}
	period := c.Period.D()
	k := now.Sub(c.Anchor.At) / period
	if now.Before(c.Anchor.At.Add(k * period)) { // floor for times before the anchor
		k--
	}
	start := c.Anchor.At.Add(k * period)
	if !now.Before(start.Add(c.AuditAfter.D())) {
		start = start.Add(period)
	}
	return start
}
