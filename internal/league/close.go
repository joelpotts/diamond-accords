package league

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"baseball-sim/internal/league/standings"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// ErrTooFewTeams: a season needs at least three teams to have a champion,
// a runner-up and a last place.
var ErrTooFewTeams = errors.New("league: too few teams to close a season")

// Tiebreaks as season_results stores them.
const (
	TiebreakHeadToHead = "head_to_head"
	TiebreakCoinFlip   = "coin_flip"
)

// FinalPlace is one team's place at a season's close.
type FinalPlace struct {
	TeamID                        string
	Rank                          int // 1..n, league-wide
	W, L                          int
	Champion, RunnerUp, LastPlace bool
	Tiebreak                      string // "", TiebreakHeadToHead or TiebreakCoinFlip
}

// FinalOrder ranks a season's teams for its close (pure): win percentage,
// then head-to-head among tied teams, then the COMMISSIONER coin flip
// seeded by the season seed (standings.CoinFlip). Run differential is never
// a tiebreaker. Champion is rank 1, runner-up rank 2, last place rank n.
func FinalOrder(teams []standings.Team, h2h standings.HeadToHead, seasonSeed uint64) ([]FinalPlace, error) {
	if len(teams) < 3 {
		return nil, fmt.Errorf("%w: %d", ErrTooFewTeams, len(teams))
	}
	byID := make(map[string]standings.Team, len(teams))
	for _, t := range teams {
		byID[t.ID] = t
	}
	placed := standings.Order(teams, h2h, standings.CoinFlip(seasonSeed))
	out := make([]FinalPlace, len(placed))
	for i, p := range placed {
		t := byID[p.ID]
		out[i] = FinalPlace{TeamID: p.ID, Rank: i + 1, W: t.W, L: t.L}
		switch p.Tiebreak {
		case standings.ByHeadToHead:
			out[i].Tiebreak = TiebreakHeadToHead
		case standings.ByTie:
			out[i].Tiebreak = TiebreakCoinFlip
		}
	}
	out[0].Champion, out[1].RunnerUp, out[len(out)-1].LastPlace = true, true, true
	return out, nil
}

// CloseDeps are what closing a season needs.
type CloseDeps struct {
	Store *store.Store     // CloseSeason only: CloseSeasonTx uses the caller's queries
	Sky   []SkyColor       // content/sky/colors.yaml (LoadSkyColors)
	Now   func() time.Time // closed_at when the cycle hasn't set it yet; nil: time.Now
	Log   *slog.Logger     // nil: slog.Default
}

// closeFault, when set (tests), is called after the results are written;
// an error it returns aborts the transaction there.
var closeFault func() error

// CloseSeason locks a completed season's final standings (E18.2) in its
// own write transaction. Inside the weekly cycle's transaction use
// CloseSeasonTx (or Step): a second transaction would wait forever on
// SQLite's single writer.
func CloseSeason(ctx context.Context, d CloseDeps, season SeasonID) error {
	return d.Store.WriteTx(ctx, func(q *db.Queries) error { return CloseSeasonTx(ctx, q, d, season) })
}

// Step is CloseSeasonTx as the cycle's close step (CycleSteps.Close): it
// records the step's due time as closed_at, so a rerun writes the same row.
func (d CloseDeps) Step() StepFunc {
	return func(ctx context.Context, sc StepContext) error {
		d := d
		d.Now = func() time.Time { return sc.At }
		if sc.Log != nil {
			d.Log = sc.Log
		}
		return CloseSeasonTx(ctx, sc.Q, d, sc.Season.ID)
	}
}

// CloseSeasonTx closes a season on the caller's transaction: it ranks every
// team of the season (FinalOrder), writes season_results once, adds a crown
// to the champion, and records next season's sky (PickSky) and closed_at.
// It is idempotent: a season that already has results returns nil and
// changes nothing. A season with a game still scheduled or in progress
// returns ErrSeasonNotOver and writes nothing. Failed and aborted games
// don't count (and E16.4's lock means they're never replayed once closed).
func CloseSeasonTx(ctx context.Context, q *db.Queries, d CloseDeps, season SeasonID) error {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	now := d.Now
	if now == nil {
		now = time.Now
	}
	if len(d.Sky) == 0 {
		return fmt.Errorf("league: close %s: no sky colours", season)
	}
	done, err := q.CountSeasonResults(ctx, season)
	if err != nil {
		return fmt.Errorf("league: close %s: %w", season, err)
	}
	if done > 0 {
		return nil
	}
	open, err := q.CountOpenGames(ctx, db.CountOpenGamesParams{SeasonID: &season})
	if err != nil {
		return fmt.Errorf("league: close %s: %w", season, err)
	}
	if open > 0 {
		return fmt.Errorf("%w: %s has %d games to play", ErrSeasonNotOver, season, open)
	}

	row, err := q.GetSeason(ctx, season)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("league: close %s: %w", season, store.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("league: close %s: %w", season, err)
	}
	var cfg struct {
		Seed Seed `json:"seed"`
	} // only the seed: the close reads nothing else of the config
	if err := json.Unmarshal([]byte(row.Config), &cfg); err != nil {
		return fmt.Errorf("league: close %s: config: %w", season, err)
	}
	seed := uint64(cfg.Seed)

	rows, err := q.CloseSeasonTeams(ctx, season)
	if err != nil {
		return fmt.Errorf("league: close %s: teams: %w", season, err)
	}
	teams := make([]standings.Team, len(rows))
	colors := map[string][]string{}
	crowns := map[string]int{}
	for i, r := range rows {
		teams[i] = standings.Team{ID: r.ID, W: int(r.W), L: int(r.L)}
		var cs []string
		if err := json.Unmarshal([]byte(r.Colors), &cs); err != nil {
			return fmt.Errorf("league: close %s: team %s colors: %w", season, r.ID, err)
		}
		colors[r.ID], crowns[r.ID] = cs, int(r.Crowns)
	}
	pairs, err := q.CloseHeadToHead(ctx, &season)
	if err != nil {
		return fmt.Errorf("league: close %s: head-to-head: %w", season, err)
	}
	h2h := standings.HeadToHead{}
	for _, p := range pairs {
		a, h := [2]string{p.AwayTeamID, p.HomeTeamID}, [2]string{p.HomeTeamID, p.AwayTeamID}
		h2h[a] = standings.WL{W: h2h[a].W + int(p.AwayW), L: h2h[a].L + int(p.HomeW)}
		h2h[h] = standings.WL{W: h2h[h].W + int(p.HomeW), L: h2h[h].L + int(p.AwayW)}
	}

	places, err := FinalOrder(teams, h2h, seed)
	if err != nil {
		return fmt.Errorf("league: close %s: %w", season, err)
	}
	champion := places[0].TeamID
	crowns[champion]++
	for _, p := range places {
		var tb *string
		if p.Tiebreak != "" {
			tb = &p.Tiebreak
		}
		if err := q.InsertSeasonResult(ctx, db.InsertSeasonResultParams{
			SeasonID: season, TeamID: p.TeamID, FinalRank: int64(p.Rank), W: int64(p.W), L: int64(p.L),
			Champion: b2i(p.Champion), RunnerUp: b2i(p.RunnerUp), LastPlace: b2i(p.LastPlace), Tiebreak: tb,
			Crowns: int64(crowns[p.TeamID]),
		}); err != nil {
			return fmt.Errorf("league: close %s: result of %s: %w", season, p.TeamID, err)
		}
	}
	if n, err := q.IncrementCrowns(ctx, champion); err != nil || n != 1 {
		return fmt.Errorf("league: close %s: crown for %s: %d rows, %v", season, champion, n, err)
	}
	if closeFault != nil {
		if err := closeFault(); err != nil {
			return err
		}
	}
	sky := PickSky(seed, champion, colors[champion], d.Sky)
	closedAt := now().UTC().Format(time.RFC3339)
	if n, err := q.CloseSeasonRow(ctx, db.CloseSeasonRowParams{ClosedAt: &closedAt, SkyName: &sky.Name, SkyHex: &sky.Hex, ID: season}); err != nil || n != 1 {
		return fmt.Errorf("league: close %s: season row: %d rows, %v", season, n, err)
	}

	uncounted, err := q.CountUncountedGames(ctx, &season)
	if err != nil {
		return fmt.Errorf("league: close %s: %w", season, err)
	}
	var ties []string
	for _, p := range places {
		if p.Tiebreak != "" {
			ties = append(ties, fmt.Sprintf("%d %s %s", p.Rank, p.TeamID, p.Tiebreak))
		}
	}
	log.Info("season closed", "season", season, "champion", champion, "runner_up", places[1].TeamID,
		"last_place", places[len(places)-1].TeamID, "tiebreaks", ties, "failed_or_aborted_games", uncounted,
		"crowns", crowns[champion], "sky", sky.Name)
	return nil
}

func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
