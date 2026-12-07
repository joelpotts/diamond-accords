# E22.2 — Multi-season balance report

| Field | Value |
|---|---|
| **Epic** | E22 — Crowns and the Hopper |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E19.6, E21.4, E21.5, E22.1 (and E16.4, E18.4, E20.2, E21.2 through them) |
| **Blocks** | — |
| **Plan refs** | M5 plan §3.2 (determinism), §3.3, §6, §8, §10, §11.1, §11.2, §11.3 |
| **Area** | backend / infra |
| **Status** | Done |

> **Revised 2026-12-07 (implemented):** Built as planned, with these differences:
> - **API.** `multiseason.Run(ctx, env, opts) (*multiseason.Report, error)`: the league file and every content file are in `Env` (`LoadEnv(Paths)`, the server's loaders); `Options` has no `LeagueFile` or `Observe` (the driver feeds the calibration accumulators and team-ability counters itself, per game, merged in game order) and gains `Progress` and `Logger`. simcli also takes `--cycle`, `--targets` and `--sim-config`; `--seed 0` means the file's.
> - **Determinism.** The report (JSON minus `elapsedMs`; `workers` is left out of it) is identical for any `--workers`, and a 10-season run equals the first 10 seasons of a 20-season one. The database isn't byte-identical: column defaults like `players.created_at` record the wall clock.
> - **The baseline.** Its Audit records an empty audit; its Reveal is the real Revealer with a new `HopperOnly` switch (`offseason.RevealHopperOnly`: the Hopper with the same stream and reveal order, no items, Settlements, team abilities or draws; `offseason.Reveal` was refactored around it with no change in behaviour); no Grievances are filed; and a new-season hook drops the team abilities the next-season step copied into the config.
> - **Firing.** The Items table lists candidate-pool items only; Settlement items (never Saturday candidates) are counted under Settlements. "No effect" is per draw: the drawn item didn't apply (a fallback or nothing did) or every ledger row it wrote left its target unchanged; the share is over draws, for items drawn at least `firing.noEffectShare.minDrawn` (10) times. A team ability's triggers are events tagged `team_active:<id>` (both teams count when both hold it); a grant is silent only if it had games, and a grant with no game (a Grudge whose target the schedule never paired it with, common in short dev seasons) is listed as inactive. Gear moves come from `gear_events`, the Hopper's lost pieces marked `(hopper)`.
> - **The gate.** `window` is at most half the run; drift and spread are skipped for a one-season run. Three proposed thresholds were under the 2× baseline margin and were raised: runs/team/game drift 0.56/0.35, SLG drift fail 0.032, Hopper resets 10/7 per 20 seasons (the baseline alone has 3 to 5). Numbers and reasons in docs/calibration.md.
> - **Finding.** The offseason inflates offense at every seed (+0.22 to +0.36 runs/team/game over 15 seasons against the baseline); the 20-season run at seed 20260101 fails on runs and SLG drift. The 10-season CI run is WARN, so `multiseason-smoke` passes; the nightly 40-season job is expected to fail and open a `balance` issue until the hitting items are tuned (left for a follow-up, step 3 of Tuning).
> - **Speed.** About 7 s a season of the 20-team league on an M1 (the serial `FinishGame` writes dominate; simcli raises GOGC to 400, about 10% faster): `--n 20` about 2.5 minutes, the CI run 80 s. `BenchmarkSeason`: 0.26 s for one 10-game dev season.
> - **Not tested end to end:** the exit 2 on an engine error (no injection point in the server's builder); `GameError` carries the game and seed and simcli maps it to 2.

> **Revised 2026-12-04 (planned):** From E22.1 (implemented): an in-memory run can reuse the pure Hopper: `hopper.Step{Crowns, Pool, ReturnChance, Gen}` as `offseason.Steps.Hopper` (`weekend.Generator(genCfg)` makes new players), with the pool carried from season to season as `[]hopper.PoolEntry`. Its ledger rows are `hopper_reset`, `hopper_out`, `gear` (lost) and `hopper_in` (`after.source`: `generated` or `pool`).

## User story

As the developer tuning the offseason, I want `simcli seasons --n 20` to play twenty back-to-back seasons with the full offseason in fast mode and tell me whether the league stays sane, so that item sizes, gear and team abilities can be tuned against a gate instead of a feeling.

## Context

**Product decisions (already made):**
- M5 plan §11.3: a simcli/calibration mode plays **N seasons back to back** in fast mode with the full offseason and reports league offense per season against the calibration targets, how often teams reach 3 crowns and get Hoppered, the spread of team quality (is the gap between best and worst growing?), and how often each item, category and team ability fires. It is **the gate for tuning item sizes**: the multi-season version of E13.
- Every offseason is a pure function of (league state, season results, season seed) (§3.2), so the same flags give the same report.
- Items are boons only and small (§1, §8); caps: +15 per attribute over generated, 3 abilities, 5 pitches (§11.2). Thefts only target teams that finished above (§8). The Grudge is a fixed boost (§10.1); the Underdog fires only while trailing (§10.2).
- The Vercel/Turso plan is not going ahead: this runs against SQLite, like the server.

**How it works today:**
- **simcli** (`cmd/simcli/main.go`): subcommands are dispatched in `run` (lines 64-88); each is `func(ctx, config.Config, args, stdout, stderr) error` with flags from `newFlags`/`parse` (lines 111-129). It never touches a database (line 58). `exitCodeError` (`cmd/simcli/calibrate.go` lines 30-42) sets the exit code (1 = gate failure, 2 = engine error).
- **`simcli calibrate`** (`cmd/simcli/calibrate.go` lines 53-162) is the model: a targets file (`calibration.LoadTargets`), `--json`, `--format markdown`, `--from` (render a JSON report without running), `--fail-on-tolerance`, a fixed CI seed. Games run in parallel with `calibrateBatch` (lines 297-351) and per-game accumulators merged afterwards, so `--workers` doesn't change the result. `playCalibrationGame` (lines 355-370) plays one game into an observer.
- **League metrics:** `calibration.Accumulator` (`internal/calibration/accumulator.go` lines 57-198) observes events and `Counts.Metrics()` (`metrics.go` line 62) gives BA, OBP, SLG, K%, BB%, HR/PA, BABIP, runs per team-game and the rest. `calibration.Compare` and the report (`report.go` lines 49-195) turn metrics plus targets into PASS/WARN/FAIL rows; `Markdown` (`markdown.go`) renders the CI summary.
- **Targets:** `config/calibration.yaml` is for an **all-average** league. `docs/calibration.md` ("The generated league", lines 99-103) explains that a normal random league does **not** pass them and isn't expected to: 8-30 random teams score anywhere from about 4.1 to 5.6 runs per team-game depending on the seed.
- **`simcli abilities` and `abilities-report`** (`cmd/simcli/abilities.go`, `abilities_report.go`; thresholds in `config/ability_balance.yaml`) are the A/B model for "how much does X matter": E21.4 tunes the Grudge that way.
- **Speed:** `calibrate` plays about 115,000 games a minute on 8 workers (`cmd/simcli/README.md` line 287). A 20-team, 114-game season is 1,140 games.
- **CI:** `.github/workflows/ci.yml` lines 155-197 (`calibration-smoke`: build simcli, run with `--json --fail-on-tolerance`, write the Markdown to the job summary, upload the JSON, `jq -e '.pass'`), required by the aggregate `ci` job (lines 203-209). `.github/workflows/calibration-nightly.yml` runs the full size nightly and opens an issue on failure. `Makefile` lines 203-216 (`calibrate`, `calibrate-smoke`).
- **The season machinery:** `league.CreateSeason` (`internal/league/season.go` lines 56-114) creates a season and its schedule in one transaction. A season game's setup is built by `league.BuilderSetups.PrepareSetup` (`internal/league/setup.go` lines 16-24) → `games.Builder.Build` (`internal/games/setup.go` lines 144-158), which loads the rosters, plans the hooks and gives the same `setup_snapshot` for the same database state. The scheduler stores it (`SetGameSetup`, `internal/league/scheduler.go` lines 327-344) and a runner plays it. `store.MarkInProgress` and `store.FinishGame` (`internal/store/finish.go` lines 87-156) score the log, write the stat lines, standings and season totals in one transaction; `FinishGameInput.Events` can be passed in directly, so no `game_events` rows are needed. `engine.Envelope` is `engine.Event` (`internal/engine/events/event.go` line 164). The scheduler marks a season `completed` after its last game (`SeasonScheduler.complete`, `scheduler.go` line 499).
- **Planned by the stories this depends on** (use their code as built): **E16.1** `config/league.yaml` (20 teams) and `config/league.dev.yaml` (6); **E16.2** seeds a league from it; **E16.3** creates season N+1 from the current league state with seed `hash(leagueSeed, N)`; **E16.4** the crash-safe cycle (`season_running → season_closed → audited → revealing → revealed → next season`) with injected step functions: close (E18.2), audit (E18.4), reveal (E19.6), next season (E16.3); **E18.3/E18.4** `offseason_categories` and `offseason_candidates`; **E19.1** the `offseason_changes` ledger and the caps; **E20.1/E20.2** `gear` and gear moves; **E21.3** the `team_ability_active` event; **E21.4** the Grudge; **E21.5** the Underdog pool; **E22.1** the Hopper (`hopper_reset`/`hopper_in` ledger rows, `hopper_pool`).

**Decisions:**
- **Decision: a temporary SQLite database, games played in memory.** The offseason steps are database code (E16.4's steps, the ledger), so the run seeds a fresh database in a temp directory and runs the **same step functions** the server runs. Games are not run through the runner: each one's setup is built and stored exactly as the scheduler does it, played in memory with the engine (no narration, no pacing), and finished with `store.FinishGame{Events: evs}`. So `game_events` stays empty and the run is quick, but standings, lines, season totals and everything the Audit reads are the server's.
- **Decision: offense is gated on drift, not on the calibration targets.** A generated league doesn't hit the all-average targets (docs/calibration.md), so the report **shows** each season against `config/calibration.yaml` for reference, and the gate compares the run with itself: the mean of the last `window` seasons against the first `window`. That isolates what the offseason does from what the random league is.
- **Decision: the baseline is the same run with the offseason off.** `--offseason off` runs every season, the close (crowns, titles) and the Hopper, but no Audit categories, items, Settlements, gear moves or team abilities. The thresholds below must pass the baseline with a margin; that is how they are checked (see "Tuning").
- **Decision: team quality is the mean visible `overall` of a team's nine as the game sees them** (gear bonuses included, E20.1), read from each team's first game setup of the season, plus the spread of season win percentages.

## Scope

- [x] **The driver** `internal/league/multiseason` (impure: it uses `store`):
  ```go
  type Options struct {
      LeagueFile   string        // config/league.yaml (E16.1)
      Seed         *uint64       // overrides the file's league seed
      Seasons      int           // N
      Offseason    bool          // false: the baseline
      SeasonConfig []byte        // optional YAML merged over config/season.default.yaml
      Workers      int           // games of one game-day in parallel; never changes the result
      DBPath       string        // "" = a temp file, removed afterwards
      Observe      func(season int, ev events.Event) // per-event hook for the report's counters
  }
  func Run(ctx context.Context, env Env, opts Options) (Result, error)
  ```
  For each season 1..N:
  1. Season 1: seed the league from the file with E16.2's seeding function. Season N+1: created by the cycle (step 4).
  2. Play every game of the season in game-day order. Within a game-day, games run on `Workers` goroutines: build the setup with `BuilderSetups.PrepareSetup` (the server's planner: global events, roster abilities, E21.3's team abilities), store it with `SetGameSetup`, play it with the engine, then `MarkInProgress` and `FinishGame{GameID, Events}` **in game ID order** after the game-day's games are played (one writer; the order keeps the database byte-identical whatever `Workers` is). Events also go to `Observe` (calibration accumulators, team-ability counters).
  3. Mark the season `completed` as the scheduler does.
  4. Drive E16.4's cycle with a fake clock: set the clock to each step's time (close, Audit, Reveal, next season) and run the cycle's step until the state is `season_running` for season N+1. With `Offseason: false`, the audit and reveal step functions are replaced by ones that only do the close's bookkeeping and the Hopper (E22.1).
  5. After each Reveal, check the caps from the database (E19.1's rules): no attribute more than +15 over the player's version-1 value or above its max, no player with more than 3 abilities, no repertoire over 5 pitches, no player with two pieces in one slot. A violation is a gate failure naming the player and the season.
- [x] **The report** `internal/calibration/multiseason` (pure: no `store`): types, the gate and the text/Markdown/JSON renderers. Per season it holds:
  - offense: the `calibration.Metrics` of the season's games (runs/team/game, BA, OBP, SLG, HR/PA, K%, BB%, BABIP);
  - the champion, its W-L, every team's crowns after the close, the Hopper reset (team or none), Hopper returns;
  - spread: the SD of the 20 teams' win percentages, the SD of team quality, and the best-minus-worst team quality gap;
  - firing: per item ID the times it was a candidate, drawn and applied, and applied with no effect (every change capped away); per category the times drawn; per gear type pieces created by rarity, and gear moves by kind; per team ability the seasons held, games active, triggers (from `team_ability_active` and its trigger events); Settlements per item; the Lost & Found's size.
  All counts come from the database tables the stories built (`offseason_candidates`, `offseason_categories`, `offseason_changes`, `gear`, `hopper_pool`) and the observed events; nothing is estimated.
- [x] **`simcli seasons`** (`cmd/simcli/seasons.go`, added to `run` and `usage` in `main.go`):
  ```
  simcli seasons [--n 20] [--league config/league.yaml] [--seed N] [--offseason on|off]
                 [--season-config file] [--workers 0] [--gate config/multiseason.yaml]
                 [--json out.json] [--format text|markdown] [--from report.json]
                 [--fail-on-gate] [--keep-db path]
  ```
  Text output: a header line (engine version, league file hash, seed, N, workers, elapsed), the per-season table, then sections for Offense drift (with the calibration targets shown as a reference column), Crowns and the Hopper, Spread, Firing (items, categories, gear, team abilities, Settlements), Caps, and the gate verdict. `--format markdown --from` renders a JSON report for the CI summary, as `calibrate` does. Same flags, same output, byte for byte, apart from the elapsed time.
- [x] **The gate** `config/multiseason.yaml` (loaded and validated like `config/calibration.yaml`; not an engine constant, so editing it doesn't change the engine version):
  ```yaml
  # Multi-season balance gate (E22.2). The run is compared with itself:
  # the mean of the last `window` seasons against the first `window`.
  window: 5
  drift:            # |last - first|, on the metric's own scale
    runs_per_team_game: { fail: 0.40,  warn: 0.25 }
    ba:                 { fail: 0.015, warn: 0.010 }
    obp:                { fail: 0.015, warn: 0.010 }
    slg:                { fail: 0.030, warn: 0.020 }
    hr_per_pa:          { fail: 0.006, warn: 0.004 }
    k_pct:              { fail: 0.025, warn: 0.015 }
    bb_pct:             { fail: 0.020, warn: 0.012 }
  bounds:           # every single season, absolute
    runs_per_team_game: { min: 3.5, max: 6.5 }
  spread:
    win_pct_sd:   { failRatio: 1.35, warnRatio: 1.15 } # last window's mean / first window's
    quality_sd:   { failRatio: 1.50, warnRatio: 1.25 }
    quality_gap:  { failIncrease: 10, warnIncrease: 6 } # rating points, last window over first
  hopper:           # per 20 seasons, scaled to --n
    maxResets:  { fail: 5, warn: 4 }
    minResets:  { warn: 1 }          # only when --n >= 20
  firing:
    noEffectShare: { fail: 0.50, warn: 0.25 } # of an item's applications, with >= 10 applications
    neverDrawn: warn                 # an item or category never drawn in the run
    teamAbilitySilent: fail          # a team ability held for a season that never triggered once
  caps: fail                         # any cap violation (always fails, not configurable)
  ```
  The verdict is FAIL if any fail rule trips (exit 1 with `--fail-on-gate`), WARN if only warnings, PASS otherwise. An engine error is exit 2 and names the game and its seed. Every failing or warning row names the metric, the values and the threshold.
- [x] **Make and CI:**
  - `Makefile`: `seasons` (`go run ./cmd/simcli seasons --n 20`) and `seasons-smoke` (exactly the CI command).
  - `.github/workflows/ci.yml`: a `multiseason-smoke` job like `calibration-smoke`: `bin/simcli seasons --n 10 --seed 20260101 --workers 0 --json multiseason.json --fail-on-gate`, the Markdown to the job summary, the JSON as an artifact, `jq -e '.pass' multiseason.json`, and add it to the aggregate `ci` job's `needs`.
  - `.github/workflows/calibration-nightly.yml`: a second job with `--n 40` at the same seed, opening or commenting on an issue labelled `balance` on failure (the same script as the calibration issue).
- [x] **Docs:** `docs/calibration.md` gets a "Multi-season balance (E22.2)" section: what the gate checks and why it is relative, the commands, the tuning procedure below, the first report (baseline and offseason, at the CI seed) and a changelog entry for each later tuning. `cmd/simcli/README.md` gets the command's flags. `docs/testing.md` lists the new CI job.

### Tuning (what the implementer does once, and what docs/calibration.md tells the next person)

1. **Measure the noise floor.** Run the baseline, `--offseason off --n 20`, at the CI seed 20260101 and at two other league seeds (2 and 3). Record each drift and spread value. The baseline still has Hopper resets, so it moves a little by itself.
2. **Check the thresholds against it.** Every fail threshold must be at least **2× the largest baseline value** of the three runs, and every warn threshold at least 1.25×. Where a proposed number above is lower than that, raise it, and write the baseline numbers and the reason in docs/calibration.md. Rough expectation, for a sanity check: one season is 2,280 team-games, so runs per team-game has a standard error of about 0.065 a season and about 0.04 for the difference of two 5-season means; 0.40 is about ten of those, loose on purpose, to catch item inflation rather than noise. Win% has binomial noise of about 0.047 at 114 games.
3. **Run with the offseason** at the same seeds. If it fails:
   - offense drifts up (or down): the item pool is lopsided. Shrink the hitting items' numbers (E19.2's item content), add or enlarge pitching and defence items, or change which tags the goofy categories map to (E18.3) so weaknesses get fixed instead of strengths;
   - spread grows: the catch-up isn't catching up. Check how often thefts and Settlements fire (Firing), and whether the best teams draw the biggest items;
   - too many resets: dynasties are too easy (the same strong team keeps winning); too few with `--n 40`: titles are spread so evenly nobody reaches three (only a warning);
   - an item has a high no-effect share: its targets are always capped; change its targeting or size.
   Gear bonuses (E20.1's catalog) and `hopper.returnChance` are knobs too. The Grudge's numbers are tuned by E21.4's A/B run, not here.
4. **Never change the seed to make it pass.** A threshold change needs a reason written in docs/calibration.md, as for `config/calibration.yaml`.

## Out of scope

- Single-season calibration of the engine: E13 (`simcli calibrate`). This story doesn't change `config/sim.yaml` or the engine.
- The Grudge's A/B tuning: E21.4. Ability balance: E13.4.
- Narration and live streaming: not played (no runner, no SSE).
- Exchange Program and Mid-Season Draws: not in M5.

## Technical notes

- **Packages / files:** `internal/league/multiseason` (driver), `internal/calibration/multiseason` (report and gate, pure), `cmd/simcli/seasons.go`, `cmd/simcli/main.go`, `config/multiseason.yaml`, `config/embed.go` if defaults are embedded, `Makefile`, `.github/workflows/ci.yml`, `.github/workflows/calibration-nightly.yml`, `docs/calibration.md`, `docs/testing.md`, `cmd/simcli/README.md`.
- **simcli and the database:** `simcli` never opened a database before (`main.go` line 58). `seasons` opens only its own temporary one (`store.Open` on a file in `os.MkdirTemp`), never `DATABASE_PATH`, and removes it unless `--keep-db` is given. It must never write to the user's `data/baseball.db`.
- **Determinism:** the league seed, season seeds and every offseason stream come from the stories that own them. The driver adds no randomness. Games in a game-day finish in game ID order, so the database (and the report) don't depend on `--workers`. A test runs `--n 3` on the dev league with 1 and 4 workers and compares the JSON (minus `elapsedMs`).
- **Performance budget:** engine time for 20 seasons (22,800 games) is about 12 s on 8 workers; the database writes are serial (one writer). Budget: `--n 20` on the 20-team league under 3 minutes on a laptop, the CI run (`--n 10`) under 2 minutes. Print the elapsed time; add a benchmark for one season on the dev league.
- **What must not change:** the engine, `config/sim.yaml`, `simcli calibrate`'s output (compare `make calibrate-smoke` with `main`'s), and the server's own code paths (the driver calls them, it doesn't copy them).
- **Hidden data:** the report may print item and ability IDs and attribute names (it is a developer tool, like `abilities-report`), but never factions or origins.

## Acceptance criteria

- [x] `simcli seasons --n 20` plays 20 seasons of the 20-team league with the full offseason in one temporary database and prints the per-season table and every section listed above.
- [x] Each season's offense comes from that season's games only; the season table shows the calibration targets as a reference column.
- [x] The report counts, for the run: Hopper resets and returns, crowns at each close, distinct champions; each item's candidate, drawn, applied and no-effect counts; each category's draws; gear pieces created by rarity and moves by kind; each team ability's seasons held, games active and triggers.
- [x] `--offseason off` runs the closes and the Hopper only: no categories, items, Settlements, gear moves or team abilities appear in its report.
- [x] The gate reads `config/multiseason.yaml`, validates it (unknown keys and bad values rejected, every problem named), and its verdict follows the rules above; `--fail-on-gate` exits 1 on FAIL, 0 on PASS or WARN; an engine error exits 2 with the game's seed.
- [x] A cap violation (a fixture database with a player at +16) fails the gate and names the player and season.
- [x] Same flags, same JSON (minus `elapsedMs`), for 1 and 4 workers.
- [x] `--format markdown --from report.json` prints the summary without running games.
- [x] The `multiseason-smoke` CI job runs the CI command, writes the summary, uploads the JSON and is required by `ci`; the nightly runs `--n 40`.
- [x] docs/calibration.md has the section, the tuning procedure, the baseline numbers and the first report; the thresholds pass the baseline with at least 2× margin.
- [x] `simcli calibrate` output is unchanged.

## Test plan

- `go test ./internal/calibration/multiseason -count=1`: gate rules table-driven (each threshold just inside and just outside), config validation, drift and spread computed from fixture per-season numbers, renderers (golden text and Markdown with `-update`).
- `go test ./internal/league/multiseason -count=1`: a 3-season run on `config/league.dev.yaml` (short in `-short`), the worker-independence test, the cap check on a doctored fixture.
- `go test ./cmd/simcli -run Seasons -count=1`: flags, exit codes, `--from`.
- `go run ./cmd/simcli seasons --n 20` and `--offseason off`, at seeds 20260101, 2 and 3 for the tuning record.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.
- `make calibrate-smoke` identical to `main`'s (git worktree comparison, as in the skill).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
