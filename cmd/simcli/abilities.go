package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

// abilityStats is one ability's numbers over a run of games.
type abilityStats struct {
	ownerGames int // owners × games
	announced  int // ability_triggered events
	maxGame    int // most announcements by one owner in one game
	active     int // events tagged ability_active:<id>
	activeAB   outcomes
}

// outcomes counts at-bats and hits (a home run is a hit).
type outcomes struct{ ab, hits int }

func (o *outcomes) add(ev events.Event) {
	switch ev.Payload.(type) {
	case events.Hit, events.HomeRun:
		o.ab++
		o.hits++
	case events.Out, events.Strikeout:
		o.ab++
	}
}

func (o outcomes) avg() string {
	if o.ab == 0 {
		return "-"
	}
	return strings.TrimPrefix(fmt.Sprintf("%.3f", float64(o.hits)/float64(o.ab)), "0")
}

// abilityGame is what one game of the abilities command keeps.
type abilityGame struct {
	stats map[string]*abilityStats
	all   outcomes
	err   error
}

// cmdAbilities is the abilities balance smoke test (E9.3): every ability
// on one player a side in every game, and how often each fires.
func cmdAbilities(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("abilities", stderr)
	n := fs.Int("n", 1000, "number of games")
	seed := fs.Uint64("seed", 1, "base seed; game i plays with rng.Hash64(seed, i)")
	workers := fs.Int("workers", 4, "games played in parallel (doesn't change the results)")
	leagueSeed := fs.Uint64("league-seed", 1, "seed for generating the teams")
	teams := fs.Int("teams", 6, "teams to generate")
	simConfig := fs.String("sim-config", cfg.SimConfigPath, "simulation constants file")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *n < 1 || *workers < 1 || *teams < 2 {
		return usageError{"want --n >= 1, --workers >= 1 and --teams >= 2"}
	}
	e, err := loadEnv(cfg.ContentDir, *simConfig)
	if err != nil {
		return err
	}
	league, err := e.league(*leagueSeed, *teams, "normal", false)
	if err != nil {
		return err
	}
	ids := e.abilities.IDs()

	results := make([]abilityGame, *n)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range *workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = playAbilityGame(e, league, ids, *seed, i)
			}
		}()
	}
	for i := range *n {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	// In game order, so the output doesn't depend on --workers.
	total := map[string]*abilityStats{}
	for _, id := range ids {
		total[id] = &abilityStats{}
	}
	var all outcomes
	for _, r := range results {
		if r.err != nil {
			return r.err
		}
		all.ab += r.all.ab
		all.hits += r.all.hits
		for id, s := range r.stats {
			t := total[id]
			t.ownerGames += s.ownerGames
			t.announced += s.announced
			t.maxGame = max(t.maxGame, s.maxGame)
			t.active += s.active
			t.activeAB.ab += s.activeAB.ab
			t.activeAB.hits += s.activeAB.hits
		}
	}
	fmt.Fprintf(stdout, "abilities: %d games (seed %d, league seed %d, %d teams, engine %s)\n", *n, *seed, *leagueSeed, *teams, e.version)
	fmt.Fprintln(stdout, "each ability on one player a side; rates are per owner per game")
	fmt.Fprintf(stdout, "%-18s %8s %8s %6s %8s %11s %7s\n", "ability", "owners", "announce", "max", "active", "AVG active", "AB")
	for _, id := range ids {
		s := total[id]
		og := float64(max(s.ownerGames, 1))
		fmt.Fprintf(stdout, "%-18s %8d %8.2f %6d %8.2f %11s %7d\n", id, s.ownerGames,
			float64(s.announced)/og, s.maxGame, float64(s.active)/og, s.activeAB.avg(), s.activeAB.ab)
	}
	fmt.Fprintf(stdout, "league AVG: %s (%d AB)\n", all.avg(), all.ab)
	return nil
}

// playAbilityGame plays game i with every ability on one player a side.
func playAbilityGame(e env, league []engine.TeamSnapshot, ids []string, seed uint64, i int) abilityGame {
	t := len(league)
	awayIdx := i % t
	homeIdx := (awayIdx + 1 + (i/t)%(t-1)) % t
	r := abilityGame{stats: map[string]*abilityStats{}}
	away := withAbilities(league[awayIdx], e.abilities, ids, i)
	home := withAbilities(league[homeIdx], e.abilities, ids, i)
	owners := map[domain.PlayerID][]string{} // player -> abilities
	for _, ts := range []engine.TeamSnapshot{away, home} {
		for id, p := range ts.Players {
			for _, a := range p.Abilities {
				owners[id] = append(owners[id], a.ID)
			}
		}
	}
	for _, id := range ids {
		r.stats[id] = &abilityStats{}
	}
	for _, as := range owners {
		for _, a := range as {
			r.stats[a].ownerGames++
		}
	}

	setup, err := e.setup(fmt.Sprintf("abilities-%d-%d", seed, i), rng.Hash64(seed, strconv.Itoa(i)), away, home)
	if err != nil {
		r.err = err
		return r
	}
	perOwner := map[string]int{} // ability:player -> announcements
	r.err = playGame(setup, func(ev events.Event) error {
		r.all.add(ev)
		if c, ok := ev.Payload.(events.Custom); ok && c.Subtype == "ability_triggered" {
			id, _ := c.Fields["abilityId"].(string)
			owner, _ := c.Fields["playerId"].(string)
			if s, ok := r.stats[id]; ok {
				s.announced++
				perOwner[id+":"+owner]++
				s.maxGame = max(s.maxGame, perOwner[id+":"+owner])
			}
		}
		for _, tag := range ev.Tags {
			if id, ok := strings.CutPrefix(tag, "ability_active:"); ok {
				if s, ok := r.stats[id]; ok {
					s.active++
					s.activeAB.add(ev)
				}
			}
		}
		return nil
	})
	return r
}

// withAbilities gives each ability to one player of the team: abilities
// position players may roll go to different position players, rotating
// with the game number so each player gets each in turn; pitcher-only
// abilities go to the pitcher.
func withAbilities(ts engine.TeamSnapshot, reg *abilities.Registry, ids []string, game int) engine.TeamSnapshot {
	var fielders []domain.PlayerID
	for _, slot := range ts.Lineup() {
		if slot.Position != domain.PosP {
			fielders = append(fielders, slot.PlayerID)
		}
	}
	position := reg.Drawable(abilities.DrawPosition)
	players := make(map[domain.PlayerID]domain.Player, len(ts.Players))
	for id, p := range ts.Players {
		players[id] = p.Clone()
	}
	k := 0
	for _, id := range ids {
		owner := ts.Pitcher()
		if slices.Contains(position, id) {
			owner = fielders[(game+k)%len(fielders)]
			k++
		}
		p := players[owner]
		p.Abilities = append(p.Abilities, domain.AbilityRef{ID: id})
		players[owner] = p
	}
	ts.Players = players
	return ts
}
