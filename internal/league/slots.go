package league

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/store/db"
)

// ScheduledGame is one game of a season's schedule: who plays whom on which
// game-day (E11.2 builds them; schedule.ScheduledGame is this type).
type ScheduledGame struct {
	GameDay      int // 1-based
	Away, Home   string
	SeriesID     int // 1-based, in order of the first game-day
	GameInSeries int // 1..the series' length
}

// GameRow is a scheduled game as it is stored (E11.3): its ID, when it
// starts and the seed it is played with.
type GameRow struct {
	ID          string
	SeasonID    SeasonID
	GameDay     int
	AwayTeamID  string
	HomeTeamID  string
	ScheduledAt time.Time // UTC, the start of its game-day's slot
	Seed        uint64
}

// GameID is a season game's ID: the season's and the game's number in
// schedule order, e.g. "2026-S1-G0457".
func GameID(season SeasonID, n int) string { return fmt.Sprintf("%s-G%04d", season, n) }

// AssignSlots gives a season's games their IDs, start times and seeds (plan
// §13.2 steps 4-5). Games are numbered in (game-day, home team) order. Every
// game of a game-day starts at the same time, the start of its slot
// (SeasonConfig.SlotTime): one slot per slotLength, skipping rest days, no
// stagger. It is pure: no clock and no database. A game-day outside the
// season or past the last playing slot is an error.
func AssignSlots(season SeasonID, cfg SeasonConfig, games []ScheduledGame) ([]GameRow, error) {
	sorted := slices.Clone(games)
	slices.SortStableFunc(sorted, func(a, b ScheduledGame) int {
		return cmp.Or(cmp.Compare(a.GameDay, b.GameDay), cmp.Compare(a.Home, b.Home))
	})
	slots := cfg.SlotStarts()
	out := make([]GameRow, 0, len(sorted))
	for i, g := range sorted {
		if g.GameDay < 1 || g.GameDay > cfg.GameDays() || g.GameDay > len(slots) {
			return nil, fmt.Errorf("league: game-day %d is outside the season's %d game-days (%d playing slots)", g.GameDay, cfg.GameDays(), len(slots))
		}
		id := GameID(season, i+1)
		out = append(out, GameRow{
			ID: id, SeasonID: season, GameDay: g.GameDay, AwayTeamID: g.Away, HomeTeamID: g.Home,
			ScheduledAt: slots[g.GameDay-1].UTC(), Seed: GameSeed(uint64(cfg.Seed), id),
		})
	}
	return out, nil
}

// timeFormat is how scheduled_at is stored: UTC, whole seconds, one fixed
// layout, so string order is time order (ORDER BY scheduled_at).
const timeFormat = "2006-01-02T15:04:05Z"

// PersistSchedule stores a season's games, status scheduled, and moves the
// season to scheduled. It runs on the caller's write transaction (CreateSeason
// passes it the one that creates the season), so a failure leaves nothing.
// The games' engine version, hooks and setup are placeholders until they
// start (E11.4).
func PersistSchedule(ctx context.Context, q *db.Queries, season SeasonID, rows []GameRow) error {
	for _, r := range rows {
		day, at := int64(r.GameDay), r.ScheduledAt.UTC().Format(timeFormat)
		if err := q.InsertScheduledGame(ctx, db.InsertScheduledGameParams{
			ID: r.ID, SeasonID: &season, GameDay: &day, AwayTeamID: r.AwayTeamID, HomeTeamID: r.HomeTeamID,
			ScheduledAt: &at, Seed: int64(r.Seed), SchemaVersion: events.SchemaVersion,
		}); err != nil {
			return fmt.Errorf("league: game %s: %w", r.ID, err)
		}
	}
	n, err := q.UpdateSeasonStatus(ctx, db.UpdateSeasonStatusParams{Status: StatusScheduled, ID: season})
	if err != nil {
		return fmt.Errorf("league: season %s status: %w", season, err)
	}
	if n == 0 {
		return fmt.Errorf("league: season %s does not exist", season)
	}
	return nil
}

// GenerateFunc builds a season's games from its config and league structure,
// with a report to log. schedule.Games is the real one; league cannot import
// it (the schedule package builds on league).
type GenerateFunc func(cfg SeasonConfig, layout Structure) (games []ScheduledGame, report string, err error)

// ScheduleWith is the Scheduler that CreateSeason runs to schedule a new
// season: generate its games with generate, give them IDs, times and seeds
// (AssignSlots) and store them (PersistSchedule), in the season's own
// transaction. The generator's report is logged.
func ScheduleWith(generate GenerateFunc, log *slog.Logger) Scheduler {
	return schedulerFunc(func(ctx context.Context, q *db.Queries, season SeasonID, cfg SeasonConfig, layout Structure) error {
		games, report, err := generate(cfg, layout)
		if err != nil {
			return err
		}
		rows, err := AssignSlots(season, cfg, games)
		if err != nil {
			return err
		}
		if err := PersistSchedule(ctx, q, season, rows); err != nil {
			return err
		}
		if log != nil {
			log.Info("season scheduled", "season", season, "games", len(rows), "first", rows[0].ScheduledAt, "last", rows[len(rows)-1].ScheduledAt, "report", report)
		}
		return nil
	})
}

type schedulerFunc func(ctx context.Context, q *db.Queries, season SeasonID, cfg SeasonConfig, layout Structure) error

func (f schedulerFunc) Schedule(ctx context.Context, q *db.Queries, season SeasonID, cfg SeasonConfig, layout Structure) error {
	return f(ctx, q, season, cfg, layout)
}

var _ Scheduler = schedulerFunc(nil)
