package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"baseball-sim/internal/abilities"
	balance "baseball-sim/internal/calibration/abilities"
	"baseball-sim/internal/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

// cmdAbilitiesReport reports how much each ability matters (E13.4): how
// often it fires and what it changes. --mode ab plays the same games with
// and without each ability; --mode log reads a stored season.
func cmdAbilitiesReport(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("abilities-report", stderr)
	mode := fs.String("mode", "ab", "ab (a paired experiment) or log (a stored season)")
	games := fs.Int("games", 4000, "ab: games per ability, each played with and without it")
	seed := fs.Uint64("seed", 1, "ab: base seed; game i plays with rng.Hash64(seed, i) with and without the ability")
	workers := fs.Int("workers", 0, "games played in parallel; 0 = all CPUs (doesn't change the results)")
	teams := fs.Int("teams", 8, "ab: teams in the average league")
	only := fs.String("abilities", "", "ab: only these abilities, comma-separated IDs (default every ability)")
	simConfig := fs.String("sim-config", cfg.SimConfigPath, "simulation constants file")
	balancePath := fs.String("balance", "config/ability_balance.yaml", "flag thresholds")
	wePath := fs.String("we", "config/win_expectancy.json", "win expectancy table")
	buildWE := fs.Bool("build-we", false, "play --we-games average-league games and write the win expectancy table to --we, then stop")
	weGames := fs.Int("we-games", 20000, "games for --build-we")
	jsonPath := fs.String("json", "", "also write the report as JSON to this file")
	season := fs.String("season", "", "log: the season ID")
	dbPath := fs.String("db", "", "log: the SQLite database (default $DATABASE_PATH or "+config.DefaultDatabasePath+"); opened read-only")
	holderAttrs := holderAttrFlag{}
	fs.Var(&holderAttrs, "holder-attr", "ab: the holder's Leadership, Stamina or Durability in both games of every pair, as Key=Value (repeatable; default 50)")
	parquet := fs.String("parquet", "", "log: a Parquet export (cmd/export) instead of the database: its game_events.parquet, or the directory holding it")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *mode != balance.ModeAB && *mode != balance.ModeLog {
		return usageError{fmt.Sprintf("--mode %q: want ab or log", *mode)}
	}
	if *workers == 0 {
		*workers = runtime.GOMAXPROCS(0)
	}
	if *games < 1 || *workers < 1 || *teams < 2 || *weGames < 1 {
		return usageError{"want --games >= 1, --workers >= 0, --teams >= 2 and --we-games >= 1"}
	}
	e, err := loadEnv(cfg.ContentDir, *simConfig)
	if err != nil {
		return err
	}
	e.flavor = nil // the engine's own baseline, as calibrate plays it
	if *buildWE {
		return e.buildWinExpectancy(ctx, *wePath, *weGames, *workers, *teams, *seed, stdout)
	}
	bcfg, err := balance.LoadConfig(*balancePath)
	if err != nil {
		return err
	}
	we, err := balance.LoadWE(*wePath)
	if err != nil {
		return fmt.Errorf("%w (build it with simcli abilities-report --build-we)", err)
	}
	report := balance.Report{
		Mode: *mode, EngineVersion: e.version, Config: bcfg,
		WinExpectancy: balance.WEInfo{EngineVersion: we.EngineVersion, Games: we.Games, Stale: we.EngineVersion != e.version},
	}
	switch *mode {
	case balance.ModeAB:
		var ids []string
		if *only != "" {
			ids = strings.Split(*only, ",")
		}
		if err := e.abilityExperiments(ctx, &report, ids, *games, *seed, *workers, *teams, bcfg, we, holderAttrs); err != nil {
			return err
		}
	default:
		if *season == "" {
			return usageError{"--mode log needs --season"}
		}
		if err := e.abilityLogs(ctx, &report, *season, *dbPath, *parquet, bcfg, we); err != nil {
			return err
		}
	}
	fmt.Fprint(stdout, report.Text())
	if *jsonPath != "" {
		b, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(*jsonPath, append(b, '\n'), 0o644)
	}
	return nil
}

// abilityExperiments runs the A/B experiment for each ability (all of
// them, or ids) into report.
func (e env) abilityExperiments(ctx context.Context, report *balance.Report, ids []string, games int, seed uint64, workers, teamCount int, bcfg balance.Config, we *balance.WinExpectancy, attrs holderAttrFlag) error {
	league, err := e.league(1, teamCount, "average", false)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		ids = e.abilities.IDs()
	}
	report.Games, report.Seed = games, seed
	for _, id := range ids {
		info, ok := e.abilities.Info(id)
		if !ok {
			return usageError{fmt.Sprintf("--abilities: unknown ability %q", id)}
		}
		ab := balance.Ability{ID: id, Name: info.Name, Role: balance.RoleOf(info.Owner), Polarity: info.Polarity}
		// A batting ability only pitchers are drawn (Two-Way Threat) goes
		// to the pitcher, who bats.
		pitcherOnly := slices.Equal(info.DrawFor, []string{abilities.DrawPitcher})
		p, err := e.abilityPlayer(league, ab, pitcherOnly, seed, bcfg, attrs)
		if err != nil {
			return err
		}
		res, err := balance.RunAB(ctx, balance.ABSpec{Ability: ab, N: games, Workers: workers, Play: p, WE: we, Config: bcfg})
		if err != nil {
			return exitCodeError{code: 2, err: err}
		}
		report.Abilities = append(report.Abilities, res)
	}
	return nil
}

// abilityPlayer plays game i of one ability's experiment. Both of a pair
// use the same seed, the same two teams and the same holder; the holder
// is on the home team in odd games and the away team in even ones, so a
// home-field edge can't pass for an effect.
func (e env) abilityPlayer(league []engine.TeamSnapshot, ab balance.Ability, pitcherOnly bool, seed uint64, bcfg balance.Config, attrs holderAttrFlag) (balance.Player, error) {
	pos := domain.PosRF
	if name, ok := bcfg.Placements[ab.ID]; ok {
		p, err := balance.ParsePosition(name)
		if err != nil {
			return nil, err
		}
		pos = p
	}
	return func(_ context.Context, i int, with bool) (balance.Game, error) {
		away, home := matchup(league, i)
		holderHome := i%2 == 1
		target := &away
		if holderHome {
			target = &home
		}
		holder := holderFor(*target, ab.Role, pos, pitcherOnly)
		if len(attrs) > 0 { // both games of the pair, so only the ability differs
			*target = withAttrs(*target, holder, attrs)
		}
		if with {
			*target = withAbility(*target, holder, ab.ID)
		}
		setup, err := e.setup(fmt.Sprintf("abreport-%d-%d", seed, i), rng.Hash64(seed, strconv.Itoa(i)), away, home)
		if err != nil {
			return balance.Game{}, err
		}
		var evs []events.Event
		if err := playGame(setup, func(ev events.Event) error { evs = append(evs, ev); return nil }); err != nil {
			return balance.Game{}, err
		}
		return balance.Game{Events: evs, Holder: balance.Holder{ID: holder, Home: holderHome}}, nil
	}, nil
}

// holderFor picks who carries an ability of a role: the pitcher; the
// fielder at pos; a batter bats third, a runner leads off (the pitcher
// bats too, so the first non-pitcher from that slot), unless only
// pitchers get the ability.
func holderFor(ts engine.TeamSnapshot, role string, pos domain.Position, pitcherOnly bool) domain.PlayerID {
	lineup := ts.Lineup()
	switch role {
	case balance.RolePitcher:
		return ts.Pitcher()
	case balance.RoleBatter:
		if pitcherOnly {
			return ts.Pitcher()
		}
	case balance.RoleFielder:
		for _, s := range lineup {
			if s.Position == pos {
				return s.PlayerID
			}
		}
	}
	start := 2
	if role == balance.RoleRunner {
		start = 0
	}
	for k := range lineup {
		if s := lineup[(start+k)%len(lineup)]; s.Position != domain.PosP {
			return s.PlayerID
		}
	}
	return lineup[start].PlayerID
}

// withAbility copies the team with the ability on one player.
func withAbility(ts engine.TeamSnapshot, owner domain.PlayerID, id string) engine.TeamSnapshot {
	players := make(map[domain.PlayerID]domain.Player, len(ts.Players))
	for pid, p := range ts.Players {
		players[pid] = p.Clone()
	}
	p := players[owner]
	p.Abilities = append(p.Abilities, domain.AbilityRef{ID: id})
	players[owner] = p
	ts.Players = players
	return ts
}

// holderAttrFlag is --holder-attr: the holder's ability-only attributes
// (E24.4), Key=Value, repeatable.
type holderAttrFlag map[domain.AttrID]int

func (f holderAttrFlag) String() string {
	var parts []string
	for _, id := range slices.Sorted(maps.Keys(f)) {
		parts = append(parts, fmt.Sprintf("%s=%d", id, f[id]))
	}
	return strings.Join(parts, ",")
}

func (f holderAttrFlag) Set(v string) error {
	key, val, ok := strings.Cut(v, "=")
	def, known := domain.AttrByKey(key)
	n, err := strconv.Atoi(val)
	switch {
	case !ok || err != nil:
		return fmt.Errorf("%q: want Key=Value", v)
	case !known || !def.AbilityOnly:
		return fmt.Errorf("%q: only Leadership, Stamina or Durability", key)
	case n < def.Min || n > def.Max:
		return fmt.Errorf("%s=%d: want %d to %d", key, n, def.Min, def.Max)
	}
	f[def.ID] = n
	return nil
}

// withAttrs sets some of a player's attributes in a copy of a team.
func withAttrs(ts engine.TeamSnapshot, owner domain.PlayerID, attrs holderAttrFlag) engine.TeamSnapshot {
	players := make(map[domain.PlayerID]domain.Player, len(ts.Players))
	for pid, p := range ts.Players {
		players[pid] = p.Clone()
	}
	p := players[owner]
	for id, v := range attrs {
		p.Attrs.Set(id, v)
	}
	players[owner] = p
	ts.Players = players
	return ts
}

// buildWinExpectancy plays games in an average league and writes the win
// expectancy table.
func (e env) buildWinExpectancy(ctx context.Context, path string, games, workers, teamCount int, seed uint64, stdout io.Writer) error {
	league, err := e.league(1, teamCount, "average", false)
	if err != nil {
		return err
	}
	builders := make([]*balance.WEBuilder, workers)
	for w := range builders {
		builders[w] = &balance.WEBuilder{}
	}
	// Games play in parallel but each worker only adds integer counts, so
	// the table doesn't depend on --workers.
	var next int
	var mu sync.Mutex
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				i := next
				next++
				mu.Unlock()
				if i >= games || ctx.Err() != nil {
					return
				}
				away, home := matchup(league, i)
				setup, err := e.setup(fmt.Sprintf("we-%d-%d", seed, i), rng.Hash64(seed, "we:"+strconv.Itoa(i)), away, home)
				if err != nil {
					errs[w] = err
					return
				}
				var evs []events.Event
				if err := playGame(setup, func(ev events.Event) error { evs = append(evs, ev); return nil }); err != nil {
					errs[w] = err
					return
				}
				builders[w].AddGame(evs)
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := firstError(errs); err != nil {
		return exitCodeError{code: 2, err: err}
	}
	total := &balance.WEBuilder{}
	for _, b := range builders {
		total.Merge(b)
	}
	we := total.Table(e.version, seed)
	if err := we.Save(path); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "win expectancy: %d games, engine %s, seed %d, home win rate %.4f -> %s\n", we.Games, we.EngineVersion, we.Seed, we.HomeWinRate, path)
	fmt.Fprintf(stdout, "  tied, top 1st, nobody on: %.3f   home +3, bottom 9th, 2 out: %.3f   home -1, bottom 9th, 2 out, bases empty: %.3f\n",
		we.At(1, false, 0, 0, 0), we.At(9, true, 2, 0, 3), we.At(9, true, 2, 0, -1))
	return nil
}

func firstError(errs []error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// abilityLogs is log mode: it reads a stored season, from the database
// (opened read-only) or a Parquet export, into report.
func (e env) abilityLogs(ctx context.Context, report *balance.Report, season, dbPath, parquet string, bcfg balance.Config, we *balance.WinExpectancy) error {
	var src balance.EventSource
	if parquet != "" {
		src = balance.ParquetSource{Path: parquet}
	} else {
		if dbPath == "" {
			if dbPath = os.Getenv("DATABASE_PATH"); dbPath == "" {
				dbPath = config.DefaultDatabasePath
			}
		}
		db, err := balance.OpenReadOnly(dbPath)
		if err != nil {
			return err
		}
		defer db.Close()
		src = balance.SQLiteSource{DB: db}
	}
	lookup := func(id string) (balance.Ability, bool) {
		info, ok := e.abilities.Info(id)
		if !ok {
			return balance.Ability{}, false
		}
		return balance.Ability{ID: id, Name: info.Name, Role: balance.RoleOf(info.Owner), Polarity: info.Polarity}, true
	}
	res, games, err := balance.FromLogs(ctx, src, season, lookup, bcfg, we)
	if err != nil {
		return err
	}
	report.Season, report.Games, report.Abilities = season, games, res
	report.Note = balance.ObservationalNote
	return nil
}
