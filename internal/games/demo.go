package games

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"time"

	"baseball-sim/internal/logging"
	"baseball-sim/internal/runner"
)

// Demo keeps a few live exhibition games between random teams running, so
// the UI always has something to show (DEMO_GAMES, `make demo`). A dev aid:
// config refuses it in prod.
//
// Games start one per Interval (so they're staggered, not in lockstep),
// and a finished game is replaced Gap later (its Final tile shows
// meanwhile). It never starts more than Games of its own.
type Demo struct {
	Service  *Service
	Games    int
	Pace     float64       // live pace; 1.0 is about an event a second
	Interval time.Duration // default 3s
	Gap      time.Duration // default 15s
	Logger   *slog.Logger
	Rand     *rand.Rand // default: seeded from the clock
	Now      func() time.Time
	// Adopt are games this demo counts as its own from the start: the
	// exhibitions crash recovery resumed after a restart, so a restart
	// carries the demo's games on instead of starting more.
	Adopt []string
}

func (d *Demo) defaults() {
	if d.Interval <= 0 {
		d.Interval = 3 * time.Second
	}
	if d.Gap <= 0 {
		d.Gap = 15 * time.Second
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Rand == nil {
		n := uint64(d.Now().UnixNano())
		d.Rand = rand.New(rand.NewPCG(n, n>>32|1))
	}
}

// Run keeps the demo games going until ctx ends.
func (d *Demo) Run(ctx context.Context) {
	d.defaults()
	d.Logger.Info("demo: keeping live exhibitions running", "games", d.Games, "pace", d.Pace)
	mine := map[string]bool{} // demo games running
	for _, id := range d.Adopt {
		if len(mine) < d.Games {
			mine[id] = true
		}
	}
	var cooldowns []time.Time // when finished games' slots free up
	tick := time.NewTicker(d.Interval)
	defer tick.Stop()
	warnedNoTeams := false
	for {
		now := d.Now()
		for id := range mine {
			if _, running := d.Service.Manager.Get(id); !running {
				delete(mine, id)
				cooldowns = append(cooldowns, now.Add(d.Gap))
			}
		}
		live := cooldowns[:0]
		for _, t := range cooldowns {
			if now.Before(t) {
				live = append(live, t)
			}
		}
		cooldowns = live

		if len(mine)+len(cooldowns) < d.Games {
			id, err := d.start(ctx, mine)
			switch {
			case err == nil:
				mine[id] = true
			case errors.Is(err, errNoTeams):
				if !warnedNoTeams {
					d.Logger.Warn("demo: no teams to play; seed the database (make seed)")
					warnedNoTeams = true
				}
			case ctx.Err() != nil, errors.Is(err, runner.ErrShuttingDown):
				return
			default:
				d.Logger.Warn("demo: couldn't start a game; retrying", "err", err)
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

var errNoTeams = errors.New("games: demo: fewer than two teams")

// start begins one game between two random teams, preferring teams not
// already in a demo game.
func (d *Demo) start(ctx context.Context, mine map[string]bool) (string, error) {
	teams, err := d.Service.Store.R.ListTeams(ctx)
	if err != nil {
		return "", err
	}
	busy := map[string]bool{}
	for id := range mine {
		if g, err := d.Service.Store.R.GetGame(ctx, id); err == nil {
			busy[g.AwayTeamID], busy[g.HomeTeamID] = true, true
		}
	}
	var free, all []string
	for _, t := range teams {
		all = append(all, t.ID)
		if !busy[t.ID] {
			free = append(free, t.ID)
		}
	}
	pool := free
	if len(pool) < 2 {
		pool = all
	}
	if len(pool) < 2 {
		return "", errNoTeams
	}
	d.Rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	pace := d.Pace
	started, err := d.Service.CreateExhibition(ctx, ExhibitionRequest{
		AwayTeamID: pool[0], HomeTeamID: pool[1], Mode: runner.ModeLive, Pace: &pace,
	})
	if err != nil {
		return "", err
	}
	d.Logger.Info("demo: game started", logging.Game(started.GameID), "away", pool[0], "home", pool[1])
	return started.GameID, nil
}
