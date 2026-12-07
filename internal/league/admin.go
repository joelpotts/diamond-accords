package league

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"baseball-sim/internal/games"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// Admin is what the admin season endpoints call (E11.7): creating a season
// and operating it through the scheduler, plus its status and failed games.
// Every action is logged with the season or game and actor "admin".
type Admin struct {
	Store     *store.Store
	Scheduler *SeasonScheduler
	// Generate builds a new season's games: schedule.Games (league can't
	// import the schedule package, which builds on it).
	Generate GenerateFunc
	// RosterFrom is the season rosters are copied from (default
	// DefaultRosterSeason, the seed command's).
	RosterFrom string
	// Stakes are the Grievance stakes (E21.1) a new season files with; nil:
	// no Grievances.
	Stakes []string
	Logger *slog.Logger
	Now    func() time.Time // default time.Now
}

// SeasonCreated reports a new season.
type SeasonCreated struct {
	ID         SeasonID
	Status     string
	GameDays   int
	TotalGames int
	StartsAt   time.Time
	EndsAt     time.Time
	Report     string // the schedule generator's report (E11.2)
}

// SeasonStatus is a season's progress for the admin panel.
type SeasonStatus struct {
	ID, Name, Status string
	StartsAt, EndsAt time.Time
	GameDays         int
	TotalGames       int
	CurrentGameDay   int    // the latest game-day with a started game; 0 before the first
	NextSlotAt       string // RFC3339 start of the next scheduled game; "" when none is left
	Live, Fast       int    // games running now, by mode
	Queued           int    // games due but not started yet
	Behind           int    // of those, games late enough to catch up in fast mode
	Scheduled        int
	Final            int
	Failed           int
	PaceMultiplier   float64
}

// FailedGame is a game that broke and waits for an admin (E3.5 replays it).
type FailedGame struct {
	ID       string
	SeasonID string // "" for an exhibition
	GameDay  int
	Away     string // team abbreviations
	Home     string
	AwayID   string
	HomeID   string
	Reason   string
	EndedAt  string
}

func (a *Admin) log() *slog.Logger {
	if a.Logger != nil {
		return a.Logger
	}
	return slog.Default()
}

func (a *Admin) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *Admin) action(action string, args ...any) {
	a.log().Info("admin action", append([]any{"action", action, "actor", "admin"}, args...)...)
}

// ErrCycleManaged: on the persistent league (config/league.yaml) the weekly
// cycle creates every season (E16.4); the admin can't.
var ErrCycleManaged = errors.New("league: this league runs on the weekly cycle (config/league.yaml); seasons are created by the server")

// CreateSeason creates a season from the default config with override
// applied (YAML or JSON, only the keys that change): its rosters, schedule,
// slots and seeds in one transaction (E11.1-E11.3). The season is left
// scheduled. A config that is invalid, doesn't fit the stored league or
// can't be scheduled returns an error wrapping ErrInvalidConfig.
func (a *Admin) CreateSeason(ctx context.Context, override []byte) (SeasonCreated, error) {
	if meta, err := a.Store.LeagueMeta(ctx); err != nil {
		return SeasonCreated{}, err
	} else if meta.Source == store.SourceFile {
		return SeasonCreated{}, ErrCycleManaged
	}
	cfg, err := Default().Merge(override)
	if err != nil {
		return SeasonCreated{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	if err := cfg.Validate(); err != nil {
		return SeasonCreated{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	var report string
	generate := func(cfg SeasonConfig, layout Structure) ([]ScheduledGame, string, error) {
		games, rep, err := a.Generate(cfg, layout)
		if err != nil {
			return nil, "", fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
		report = rep
		return games, rep, nil
	}
	id, err := CreateSeason(ctx, a.Store, cfg, CreateOptions{RosterFrom: a.RosterFrom, Scheduler: ScheduleWith(generate, a.Logger), Stakes: a.Stakes})
	if err != nil {
		return SeasonCreated{}, err
	}
	a.action("create season", "season_id", id, "teams", cfg.Teams, "games_per_team", cfg.GamesPerTeam, "starts_at", cfg.StartsAt)
	return SeasonCreated{
		ID: id, Status: StatusScheduled, GameDays: cfg.GameDays(), TotalGames: cfg.TotalGames(),
		StartsAt: cfg.StartsAt, EndsAt: cfg.EndsAt(), Report: report,
	}, nil
}

// Start moves a scheduled season to running (a running one: no change) and
// returns how many of its games are already due: they catch up (E11.4).
func (a *Admin) Start(ctx context.Context, season SeasonID) (behind int, err error) {
	if err := a.Scheduler.Start(ctx, season); err != nil {
		return 0, err
	}
	a.action("start season", "season_id", season)
	n, err := a.Store.R.CountDueSeasonGames(ctx, db.CountDueSeasonGamesParams{SeasonID: &season, ScheduledAt: ptr(formatTime(a.now()))})
	return int(n), err
}

// Pause pauses a running season (a paused one: no change).
func (a *Admin) Pause(ctx context.Context, season SeasonID) error {
	if err := a.Scheduler.Pause(ctx, season); err != nil {
		return err
	}
	a.action("pause season", "season_id", season)
	return nil
}

// Resume resumes a paused season (a running one: no change). Time spent
// paused is not added to the schedule: games now overdue catch up.
func (a *Admin) Resume(ctx context.Context, season SeasonID) error {
	if err := a.Scheduler.Resume(ctx, season); err != nil {
		return err
	}
	a.action("resume season", "season_id", season)
	return nil
}

// SetPace changes a season's pace multiplier.
func (a *Admin) SetPace(ctx context.Context, season SeasonID, pace float64) error {
	if err := a.Scheduler.SetPace(ctx, season, pace); err != nil {
		return err
	}
	a.action("set season pace", "season_id", season, "pace", pace)
	return nil
}

// FastForward runs a season's games through game-day through (0: all) in
// fast mode and returns how many that is.
func (a *Admin) FastForward(ctx context.Context, season SeasonID, through int) (int, error) {
	n, err := a.Scheduler.FastForward(ctx, season, through)
	if err != nil {
		return 0, err
	}
	a.action("fast-forward season", "season_id", season, "through_game_day", through, "games", n)
	return n, nil
}

// ForceRun starts one scheduled season game now. A season game that failed
// returns games.ErrGameFailed (replay it), a final one games.ErrGameFinal;
// an exhibition returns ErrNotSeasonGame.
func (a *Admin) ForceRun(ctx context.Context, gameID string, mode runner.Mode) error {
	if mode == "" {
		mode = runner.ModeLive
	}
	err := a.Scheduler.ForceRun(ctx, gameID, mode)
	if errors.Is(err, ErrGameNotScheduled) {
		if g, gErr := a.Store.R.GetSeasonGame(ctx, gameID); gErr == nil {
			switch g.Status {
			case store.StatusFailed:
				return fmt.Errorf("%w: %s", games.ErrGameFailed, gameID)
			case store.StatusFinal:
				return fmt.Errorf("%w: %s", games.ErrGameFinal, gameID)
			}
		}
	}
	if err != nil {
		return err
	}
	a.action("force-run game", "game_id", gameID, "mode", mode)
	return nil
}

// Status reports a season's progress.
func (a *Admin) Status(ctx context.Context, season SeasonID) (SeasonStatus, error) {
	row, err := a.Store.R.GetSeason(ctx, season)
	if err != nil {
		return SeasonStatus{}, seasonNotFound(season, err)
	}
	cfg, err := parseConfig(season, row.Config)
	if err != nil {
		return SeasonStatus{}, err
	}
	p, err := a.Store.R.SeasonProgress(ctx, &season)
	if err != nil {
		return SeasonStatus{}, err
	}
	now := a.now()
	queued, err := a.Store.R.CountDueSeasonGames(ctx, db.CountDueSeasonGamesParams{SeasonID: &season, ScheduledAt: ptr(formatTime(now))})
	if err != nil {
		return SeasonStatus{}, err
	}
	behind, err := a.Store.R.CountDueSeasonGames(ctx, db.CountDueSeasonGamesParams{
		SeasonID: &season, ScheduledAt: ptr(formatTime(now.Add(-a.Scheduler.threshold(cfg)))),
	})
	if err != nil {
		return SeasonStatus{}, err
	}
	live, fast := a.Scheduler.runningModes(season)
	return SeasonStatus{
		ID: season, Name: row.Name, Status: row.Status, StartsAt: cfg.StartsAt, EndsAt: cfg.EndsAt(),
		GameDays: cfg.GameDays(), TotalGames: cfg.TotalGames(), CurrentGameDay: int(p.CurrentGameDay),
		NextSlotAt: p.NextScheduledAt, Live: live, Fast: fast, Queued: int(queued), Behind: int(behind),
		Scheduled: int(p.Scheduled), Final: int(p.Final), Failed: int(p.Failed), PaceMultiplier: cfg.PaceMultiplier,
	}, nil
}

// FailedGames lists failed games, newest first: one season's, or every
// game's (exhibitions too) when season is "".
func (a *Admin) FailedGames(ctx context.Context, season SeasonID) ([]FailedGame, error) {
	var arg any
	if season != "" {
		if _, err := a.Store.R.GetSeason(ctx, season); err != nil {
			return nil, seasonNotFound(season, err)
		}
		arg = season
	}
	rows, err := a.Store.R.ListFailedGames(ctx, arg)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	out := make([]FailedGame, 0, len(rows))
	for _, r := range rows {
		g := FailedGame{ID: r.ID, SeasonID: deref(r.SeasonID), Away: r.AwayAbbrev, Home: r.HomeAbbrev, AwayID: r.AwayID, HomeID: r.HomeID,
			Reason: deref(r.FailureReason), EndedAt: deref(r.EndedAt)}
		if r.GameDay != nil {
			g.GameDay = int(*r.GameDay)
		}
		out = append(out, g)
	}
	return out, nil
}
