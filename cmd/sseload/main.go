// Command sseload is the SSE load generator (E5.6): many Live and game
// stream viewers against a running server, checking that every viewer gets
// every event exactly once, and sampling the server's own numbers.
//
//	sseload --base-url http://localhost:8080 --live 500 --game 100 --slow 10 \
//	  --duration 10m --admin-token "$ADMIN_TOKEN" --min-games 15
//
// `make loadtest` starts a server with 15 live games and runs it. Each
// viewer holds its own connection (HTTP/1.1), so raise the open-file limit
// first for big runs (ulimit -n 4096).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"
)

func main() {
	var cfg Config
	flag.StringVar(&cfg.BaseURL, "base-url", "http://localhost:8080", "server to load")
	flag.IntVar(&cfg.Live, "live", 500, "Live stream viewers")
	flag.IntVar(&cfg.Game, "game", 100, "game stream viewers, spread over the live games")
	flag.IntVar(&cfg.Slow, "slow", 0, "viewers that stop reading after the first snapshot")
	flag.DurationVar(&cfg.Duration, "duration", 10*time.Minute, "how long viewers stay connected")
	flag.DurationVar(&cfg.Ramp, "ramp", 30*time.Second, "viewers start evenly over this")
	flag.StringVar(&cfg.GamesFrom, "games-from", "/api/v1/games/live", "where to find games for game viewers")
	flag.StringVar(&cfg.AdminToken, "admin-token", os.Getenv("ADMIN_TOKEN"), "admin token, for server stats (/admin/stats)")
	flag.DurationVar(&cfg.StatsEvery, "stats-every", 5*time.Second, "how often to sample server stats")
	flag.IntVar(&cfg.MinGames, "min-games", 0, "wait until this many games are live")
	flag.DurationVar(&cfg.Wait, "wait", 2*time.Minute, "how long to wait for them")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Printf("sseload: %d live, %d game, %d slow viewers against %s for %v (ramp %v)\n",
		cfg.Live, cfg.Game, cfg.Slow, cfg.BaseURL, cfg.Duration, cfg.Ramp)
	rep, err := Run(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sseload:", err)
		os.Exit(1)
	}
	rep.Print(os.Stdout)
	if rep.Live.Gaps+rep.Live.Duplicates+rep.Game.Gaps+rep.Game.Duplicates > 0 {
		os.Exit(2) // healthy viewers lost or repeated events
	}
}
