# simcli

`simcli` plays baseball games in your terminal. It needs no database, server or browser (`simcli seasons` makes its own temporary database). It generates two teams, runs the real engine, and prints a narrated play-by-play, the raw event stream, or a summary of many games.

Use it to watch the engine play, to reproduce and debug a game from its seed, to record event fixtures for the frontend, and to sanity-check tuning changes.

- [Quick start](#quick-start)
- [How a game is set up](#how-a-game-is-set-up)
- [simcli game](#simcli-game)
- [simcli games](#simcli-games)
- [simcli abilities](#simcli-abilities)
- [simcli abilities-report](#simcli-abilities-report)
- [simcli team-abilities](#simcli-team-abilities)
- [simcli flavor](#simcli-flavor)
- [simcli calibrate](#simcli-calibrate)
- [simcli schedule](#simcli-schedule)
- [simcli items](#simcli-items)
- [simcli offseason](#simcli-offseason)
- [simcli seasons](#simcli-seasons)
- [simcli version](#simcli-version)
- [Reproducibility](#reproducibility)
- [Recipes](#recipes)
- [Exit codes and errors](#exit-codes-and-errors)
- [Configuration](#configuration)

## Quick start

Run these from the repository root:

```sh
make sim                                  # one narrated game with a box score (seed 42)
go run ./cmd/simcli game --seed 7 --box   # a different game
go run ./cmd/simcli games --n 1000        # 1,000 games and a summary
```

To skip compiling every time, build it once:

```sh
go build -o bin/simcli ./cmd/simcli
bin/simcli game --seed 7
```

## How a game is set up

Every game is fully determined by its flags:

1. **Teams.** `--league-seed` generates a small league of `--teams` teams with the player generator (random ratings, random lineups, one pitcher per team who also bats, and random abilities for about a quarter of the players, as a seeded league has). `--away` and `--home` pick two of them by index, counting from 0. `--abilities=false` leaves abilities out.
2. **The game.** `--seed` seeds the game itself: every pitch, swing and bounce comes from random streams derived from it.
3. **The engine.** The models and their constants (`config/sim.yaml`). Together they make the engine version printed in the header, e.g. `0.2.0+2b8d6a3774eb`.

So `--league-seed` decides *who* plays and `--seed` decides *what happens*. Keep the league seed and change the game seed to see the same two teams play many different games.

`--mode average` builds the calibration league instead: every player has average ratings and every park is neutral. Use it when you want results to reflect the model alone, not the particular players.

## simcli game

Plays one game and prints it.

```sh
simcli game [flags]
```

| Flag | Default | What it does |
|---|---|---|
| `--seed` | `42` | The game seed. |
| `--league-seed` | `1` | Seed for generating the teams. |
| `--teams` | `2` | How many teams to generate. Raise it to choose other matchups with `--away`/`--home`. |
| `--away`, `--home` | `0`, `1` | Which generated teams play, by index (`0`..`teams-1`). They must differ. |
| `--mode` | `normal` | `normal`, or `average` (all-average players, neutral parks). |
| `--abilities` | on | Give players random abilities (E9.3). All-average players never get any. |
| `--format` | `text` | `text`, `json` or `ndjson` (see below). |
| `--box` | off | Print a box score after the play-by-play (text format only). |
| `--form` | off | After the game (and the box score), print each player's hidden daily form (E24.3): a block headed `form (hidden; E24.3)`, one line per lineup player with side, slot, name, Consistency, sd and offset. Text format only; never in `json` or `ndjson`. |
| `--narrate` | on | Narrate events with the templates in `content/narration`. `--narrate=false` prints a plain one-line-per-event format instead. |
| `--events` | `default` | The global events (E10.5): `off` (no wind, no flavor events), `default` (`config/events.yaml`) or a YAML file in its shape, merged over the defaults. |
| `--sim-config` | `config/sim.yaml` | The simulation constants file. |

### Text output (default)

A header names the teams and the seed, engine version and narration version. After it come inning separators and one line per event:

```
Panama City Badgers at Prague Mariachis
seed 42, engine 0.2.0+2b8d6a3774eb, narration de7de1eb41253020
Welcome to Prague, where the Mariachis host the Badgers.
Here are tonight's lineups for the Badgers and the Mariachis.

--- Top of the 1st ---
We're in the top of the 1st. Badgers batting.
Gabriel Fujimoto steps in against Alvarado.
Ball. The curveball misses, 1-0.
Fujimoto swings at the changeup...
Fujimoto sends a topped ground ball toward third base.
Fujimoto singles to third base.
Fujimoto to first.
```

Every engine event gets a line, including bookkeeping such as runners moving. The narration is the M1 baseline: neutral, one line per kind of event, no variety yet (the full narrator, E4.3, adds that).

With `--box`, the game is followed by a box score:

```
       1  2  3  4  5  6  7  8  9   R   H  E
  PAN  0  0  1  0  0  0  0  4  2   7  12  0
  PRA  0  0  0  0  0  0  0  2  2   4   4  0

    PAN batting  POS  AB  R  H  2B  3B  HR  RBI  BB  SO  HBP
    G. Fujimoto   RF   5  0  2   1   0   0    0   0   0    0
    ...
           Pitching   IP   H  R  BB  SO  HR  HBP  Pitches
   J. Pereira (PAN)  9.0   4  4   4   9   2    0      125
```

An `X` in the line score marks a home half that wasn't played (the home team led after the top of the 9th). The box score is deliberately minimal: there are no earned runs, pitching decisions or fielding lines. The real stats module (E6.3) will replace it.

### Plain format (`--narrate=false`)

Better for debugging: every line shows the situation and the raw facts.

```
T1: inning start
T1 0-0, 0 out: Fujimoto up (slot 1) vs Alvarado
T1 1-0, 0 out: Curve 82.2 mph: ball
T1 1-0, 0 out: Changeup 86.3 mph: in_play
T1 1-0, 0 out: Fujimoto topped ground_ball to third_base (EV 82.2, LA -6.7)
T1 1-0, 0 out: Fujimoto single to third_base (Yamada)
T1 1-0, 0 out: Fujimoto batter -> 1st
```

The prefix is the half and inning (`T1` = top of the 1st), the count and the outs, all taken from the state *after* the event. It's also faster, because nothing is rendered.

### NDJSON and JSON

`--format ndjson` prints one event envelope per line, in exactly the format the server stores and streams (see [docs/events.md](../../docs/events.md)):

```json
{"gameId":"sim-42","seq":9,"type":"runner_advance","category":"running","importance":1,"simTime":{"inning":1,"half":"top","pitchOfPA":2},"payload":{"runnerId":"p_9","from":0,"to":1,"out":false},"state":{"inning":1,"half":"top","outs":0,"balls":1,"strikes":0,"bases":["p_9",null,null],"score":{"away":0,"home":0},"batterId":"p_9","pitcherId":"p_10","pitchCount":2},"narration":"Fujimoto to first.","source":"engine"}
```

`seq` starts at 1 and has no gaps, `state` is the game state after the event, and the last line is always `game_end`. With narration on (the default), each envelope also carries its `narration` text. `--format json` prints the same events as one indented JSON array.

## simcli games

Plays many games in parallel and prints league-wide averages.

```sh
simcli games [flags]
```

| Flag | Default | What it does |
|---|---|---|
| `--n` | `100` | Number of games. |
| `--seed` | `1` | Base seed. Game *i* plays with seed `rng.Hash64(seed, i)`. |
| `--workers` | `4` | Games played at once. Changes the speed, never the results. |
| `--league-seed` | `1` | Seed for generating the teams. |
| `--teams` | `6` | Teams in the league. Game *i* puts team `i mod teams` away against a different team at home, cycling through matchups. |
| `--mode` | `normal` | `normal` or `average`. |
| `--abilities` | on | Give players random abilities (E9.3). |
| `--events` | `default` | The global events (E10.5): `off` (no wind, no flavor events), `default` (`config/events.yaml`) or a YAML file in its shape, merged over the defaults. |
| `--sim-config` | `config/sim.yaml` | The simulation constants file. |

```
$ simcli games --n 1000 --workers 8
games: 1000 (seed 1, league seed 1, 6 teams, engine 0.2.0+2b8d6a3774eb)
runs/team/game: 4.57
pitches/game: 287.7
innings/game: 9.27
extra-inning games: 10.4%
events/game: 661.2
time: 0.53s wall, 1871 games/s
```

Games run without narration, so they're fast: about 2,000 games per second on a laptop. Results are gathered in game order, so everything except the last line is identical for any `--workers`. The `time:` line varies from run to run; leave it out when comparing outputs.

`games` is a quick health check, not the calibration report. That is [`simcli calibrate`](#simcli-calibrate), which measures BA, OBP, K%, BB% and so on against targets.


## simcli abilities

Plays many games with every ability on one player a side and reports how often each fires: the balance smoke test (E9.3).

```sh
simcli abilities [flags]
```

Flags: `--n` (default `1000`), `--seed`, `--workers`, `--league-seed`, `--teams` and `--sim-config`, as for `games`. The teams are generated without abilities; then, in each game, abilities that position players may roll go to different position players (rotating with the game number) and pitcher-only ones to the pitcher.

```
$ simcli abilities --n 1000 --workers 8
abilities: 1000 games (seed 1, league seed 1, 6 teams, engine 0.2.0+2b8d6a3774eb)
each ability on one player a side; rates are per owner per game
ability              owners announce    max   active  AVG active      AB
bases_loaded_calm      2000     0.41      1     7.16        .242    1448
...
league AVG: .237 (68948 AB)
```

Per ability: `owners` is owners × games; `announce`, the `ability_triggered` events per owner per game; `max`, the most by one owner in one game; `active`, the events per owner per game whose rolls the ability changed (tagged `ability_active:<id>`); and the batting average on those events, with their at-bats. [docs/abilities.md](../../docs/abilities.md#the-starters-e93) explains the numbers.
## simcli abilities-report

How much each ability matters (E13.4): how often it fires, what it changes for its holder and their team, and the win probability it adds. [docs/abilities.md](../../docs/abilities.md#balancing-e134) explains the method and how to read the table.

```sh
simcli abilities-report [flags]
```

| Flag | Default | What it does |
|---|---|---|
| `--mode` | `ab` | `ab`: every ability, played with and without it on the same seeds. `log`: a stored season. |
| `--games` | `4000` | `ab`: games per ability (each is played twice). |
| `--seed` | `1` | `ab`: base seed; game *i* uses `rng.Hash64(seed, i)` with and without the ability, for every ability. |
| `--abilities` | all | `ab`: only these ability IDs, comma-separated. |
| `--workers` | `0` (all CPUs) | Changes the speed, never the results. |
| `--teams` | `8` | `ab`: teams in the average league. |
| `--holder-attr` | none (50) | `ab`: the holder's `Leadership`, `Stamina` or `Durability` in both games of every pair, as `Key=Value` (repeatable; E24.4). For abilities that scale with them. |
| `--season` | none | `log`: the season ID (required). |
| `--db` | `$DATABASE_PATH` | `log`: the SQLite database, opened read-only. |
| `--parquet` | none | `log`: read a [cmd/export](../../docs/export.md) export instead (its `game_events.parquet`, or the directory holding it); the same report. |
| `--balance` | `config/ability_balance.yaml` | The flag thresholds. |
| `--we` | `config/win_expectancy.json` | The win expectancy table. |
| `--build-we`, `--we-games` | off, `20000` | Play average-league games, write the table to `--we`, stop. |
| `--json` | none | Also write the report as JSON: abilities, engine version, N, seed, thresholds and the win expectancy table's version. |
| `--sim-config` | `config/sim.yaml` | The simulation constants file. |

```
$ simcli abilities-report --abilities strikeout_artist,grudge_holder --games 1000
abilities-report: A/B, 1000 games per ability (each with and without it, same seeds), seed 1, engine 0.8.0+48a3884390ad
deltas are with the ability minus without it ± a 95% CI; procs/g are its announcements and active/g the plate appearances where it changed a roll; WPA is the holder team's win probability gained in plate appearances where the ability was active
ability              role     procs/g active/g  key rate                       win% delta           WPA/g  flag
strikeout_artist     pitcher     3.73   20.06  K% +0.6±0.2 pts                +3.7±2.6 pts        +0.127  strong
grudge_holder        pitcher     0.83    1.79  cursed OPS -.117±.070          +0.0±1.4 pts        +0.011  strong
flags:
  strikeout_artist: strong (win% +3.7 pts)
  grudge_holder: strong (cursed OPS -.117)
```

Exit codes: 0, 1 usage, 2 an engine error in an experiment (the message names the ability and the game). It never writes to the database.

## simcli team-abilities

How much a team ability matters (E21.4): the same A/B idea as `abilities-report`, for a team. On the average league (calibration's all-average teams, neutral parks, no flavor events), game *i* is played twice with the same seed and the same two teams, once with the ability granted to one of them against the other (the opponent is the grant's `against`) and once without. The holder is home in odd games and away in even ones. Deltas are paired per game with a 95% CI (`PairedMean`); AVG and SLG are per-game means.

```sh
simcli team-abilities --ability grudge [flags]
```

| Flag | Default | What it does |
|---|---|---|
| `--ability` | none | The team ability's ID (required). |
| `--games` | `4000` | Games, each played twice. |
| `--seed` | `1` | Base seed; game *i* uses `rng.Hash64(seed, i)` in both runs. |
| `--workers` | `0` (all CPUs) | Changes the speed, never the results. |
| `--teams` | `8` | Teams in the average league. |
| `--json` | none | Also write the report as JSON (ability, engine version, games, seed, teams, metrics, flags). |
| `--sim-config` | `config/sim.yaml` | The simulation constants file. |

```
$ simcli team-abilities --ability grudge --games 4000
team-abilities: A/B, grudge, 4000 games (each with and without it, same seeds), seed 1, 8-team average league, engine 0.10.0+0ecd84d060cb
the holder team's lines; delta is with minus without ± a 95% CI (paired per game; AVG and SLG are per-game means)
metric            without       with  delta
runs/game            4.51       5.47  +0.96 ± 0.10
win%                51.75      60.92  +9.18 ± 1.75
batters AVG         0.241      0.261  +0.021 ± 0.002
batters SLG         0.401      0.457  +0.057 ± 0.005
pitcher RA/9         4.46       4.41  -0.06 ± 0.09
```

A `flags:` line follows the table when there's something to flag: `unexpected_sign` when the win% delta is below zero by more than two standard errors (E21.5: a boon that loses games).

Exit codes: 0, 1 usage (an unknown or missing `--ability`), 2 an engine error. It never writes to the database.

## simcli flavor

Plays many games twice, with the flavor events in `content/flavor` and without, on the same seeds, and reports how often each event happens and whether they change the game: the balance smoke test (E10.6).

```sh
simcli flavor [flags]
```

Flags: `--n` (default `2000`), `--seed`, `--workers`, `--league-seed`, `--teams` and `--sim-config`, as for `abilities`. The teams are generated without abilities, so the flavor events are the only difference.

```
$ simcli flavor --n 2000 --workers 8
flavor: 2000 games (seed 1, league seed 1, 6 teams, engine 0.3.0+2b8d6a3774eb)
each game played with the flavor events and again without; rates are per game
event                kind      trigger                      fires   active
brownout             hindrance random                       0.129     1.03
...
lighter_vigil        boon      InningStart                  0.468     3.19
...
all: 1.66 a game, 2.9 s of pauses a game at 1x
                       with    without
runs a game            9.07       9.07
home win rate         0.498      0.497
```

Per event: `fires`, its `flavor_event`s a game (the starts; a pause's end line isn't counted); `active`, the events a game whose rolls one of its modifiers changed (tagged `flavor_active:<id>`). Then all of them together, the pauses' total length, and the runs and home win rate with and without. There are no pass or fail targets yet (E13.4). [docs/flavor.md](../../docs/flavor.md#the-starters-e106) explains the numbers.

## simcli calibrate

Simulates an average-rated league and compares its league-wide rates with the calibration targets (E13.1). [docs/testing.md](../../docs/testing.md#calibration-e131) explains the metrics and bands.

```sh
simcli calibrate [flags]
```

| Flag | Default | What it does |
|---|---|---|
| `--games` | `20000` | Number of games. |
| `--seed` | `1` | Base seed. Game *i* plays with seed `rng.Hash64(seed, i)`. |
| `--workers` | `0` (all CPUs) | Games played at once. Changes the speed, never the results. |
| `--league` | `avg` | `avg`: every player all-average, neutral parks. `generated`: a normal random league (no abilities), as a second check. |
| `--teams`, `--league-seed` | `8`, `1` | The league's size and generator seed. They only change the results with `--league generated` (an average league is the same whatever the seed). |
| `--targets` | `config/calibration.yaml` | The targets file. |
| `--sim-config` | `config/sim.yaml` | The simulation constants file. |
| `--json` | none | Also write the report as JSON to this file. |
| `--extremes` | on | Also play `max(2000, games/10)` games with a Contact-90 batter in each away lineup and a Contact-30 batter in each home lineup (the first non-pitcher in the order), and report each one's BA; then as many with Power 90 and Power 30 batters, and report how much harder (mean exit velocity) the Power-90 one hits the ball (E2b.1). |
| `--fail-on-tolerance` | off | Exit 1 if any metric fails. |
| `--set key=value` | none | Override a `sim.yaml` key in memory, repeatable (E13.2): `--set pitch.zoneRate.base=0.48`, `--set bip.outcomes[16].hr=0.3`, `--set bip.battedBall.quality.barrelLA=[25,31]`. The values go through the same parsing and checks as the file, so the reported engine version is what the edited file would give. The header and the JSON (`overrides`) list them. |
| `--sweep key=from:to:step` | none | One run per value (2,000 games each unless `--games` is given, no extremes), one row per value with every metric: `!` fails, `~` warns. Combine with `--set`. |
| `--format` | `text` | `text` or `markdown` (a table for CI summaries and docs). |
| `--from file.json` | none | With `--format markdown`, render a saved `--json` report instead of running games. |

```
$ simcli calibrate
calibrate: engine 0.6.0+b13071f02c79, sim config b13071f02c79, league avg, 20000 games (+4000 extremes), seed 1, workers 8, 12.4s, 115781 games/min
metric              value       target      tol   status
BA                   .247         .245    ±.010   PASS
OBP                  .317         .315    ±.010   PASS
...
pitches/game          299      290–300      ±15   PASS
mean EV (mph)       89.11  87.00–90.00    ±0.50   PASS
GB%                 43.1%  42.0%–46.0%     ±1.0   PASS
...
pull%               40.0%  38.0%–45.0%     ±1.0   PASS
extremes: Contact90 BA .370 (PASS)  Contact30 BA .203 (WARN)  Power90-30 EV 13.84 (PASS)
RESULT: PASS (1 warning)
```

Tuning (E13.2), see [docs/calibration.md](../../docs/calibration.md):

```
$ simcli calibrate --sweep pitch.foulShare.base=0.55:0.65:0.05
sweep pitch.foulShare.base, 2000 games per value, seed 1
value          BA    OBP    SLG     K%    BB%  HR/PA  BABIP    R/G   P/PA    E/G    P/G  fails
0.55        .247   .320   .414~ 22.2%   8.8%   3.2%   .293   4.50   3.71!  0.60    290       1
...
```

The header line's timing varies from run to run; everything else is the same for any `--workers`. **Exit codes differ from the other commands:** 0 = done (even with failing metrics, unless `--fail-on-tolerance`), 1 = a metric failed with `--fail-on-tolerance`, 2 = an engine error, a panic in a game, or a usage error. An engine error names the game (`calibrate-<seed>-<i>`) and its game seed.

## simcli schedule

Generates a season's schedule in memory (no database) and reports on it: the schedule hash, the soft constraints, the games per pair, and a table with each team's home and away games, longest road trip and longest home stand.

```sh
go run ./cmd/simcli schedule --seed 7                                   # the default 20-team season
go run ./cmd/simcli schedule --config config/season.dev.yaml --games   # the dev season, every game listed
```

`--config` is a season YAML that gives only what it changes from `config/season.default.yaml`. `--seed` overrides the season seed. `--games` lists every game. Teams are named `T01`, `T02`, ... and laid out as the config says. The same flags give the same output.

## simcli version

```
$ simcli version
engine version: 0.2.0+2b8d6a3774eb
sim config hash: 2b8d6a3774eb
```

The engine version is the code version plus a hash of the loaded constants. Two runs with the same engine version and the same flags produce the same game. `--sim-config` shows the version another constants file would give.

## Reproducibility

The same flags give byte-identical output. Only these things change a game:

| Change | Effect |
|---|---|
| `--seed`, `--league-seed`, `--teams`, `--away`/`--home`, `--mode` | A different game or different teams. |
| Any value in `config/sim.yaml` | A different engine version, so different games. (Comments, spacing and key order don't count.) |
| Engine code | Bumps `engine.CodeVersion` when behavior changes. |
| Files in `content/narration` | Only the narration text (its version is in the header). The events don't change. |
| Files in `content/names` | Only the generated names: teams, parks, leagues and players, and so the names in events and narration. Never ratings, rosters or park physics ([docs/generation.md](../../docs/generation.md)). |

Wall-clock time never affects a game. `--workers` never affects results.

## Recipes

**Watch a game.** `make sim`, or `simcli game --seed <any number> --box`.

**Debug a specific game.** Use the plain format with the same flags as the run that showed the problem, and search it:

```sh
simcli game --seed 1234 --narrate=false | grep -n "HOME RUN"
```

**Record a fixture for the frontend or the mock SSE server (E7.0):**

```sh
simcli game --seed 42 --format ndjson > docs/examples/game-42.ndjson
```

**Inspect events with jq:**

```sh
# every home run, with distance and the score after it
simcli game --seed 42 --format ndjson | jq -c 'select(.type=="home_run") | {batter: .payload.batterId, ft: .payload.distance, score: .state.score}'

# how many events of each type
simcli game --seed 42 --format ndjson | jq -r .type | sort | uniq -c | sort -rn
```

**Try a tuning change without editing the real config:** copy `config/sim.yaml`, change it, and compare:

```sh
cp config/sim.yaml /tmp/sim-test.yaml   # edit /tmp/sim-test.yaml
simcli games --n 2000 --mode average
simcli games --n 2000 --mode average --sim-config /tmp/sim-test.yaml
```

Use `--mode average` here so player randomness doesn't hide the effect. A bad value is rejected with its key path, e.g. `pitch.zoneRate.base: 1.2, want a probability in (0, 1)`.

**See the same teams in a different game:** keep `--league-seed`, change `--seed`.

**Pick other matchups:** `simcli game --teams 6 --away 3 --home 5`.

## Exit codes and errors

| Code | Meaning |
|---|---|
| `0` | Success (also `-h`). |
| `1` | Runtime error: bad config or content, or an engine error. |
| `2` | Usage error: unknown command, bad flag, `--away` equal to `--home`, and so on. |

`calibrate` and `seasons` have their own codes for CI: 1 means a metric failed with `--fail-on-tolerance` (or the gate failed with `--fail-on-gate`), and an engine error exits 2 ([simcli calibrate](#simcli-calibrate), [simcli seasons](#simcli-seasons)).

If the engine fails mid-game, simcli prints the seed to reproduce it and the last event before the failure:

```
simcli: engine error in game sim-42 (reproduce with --seed 42): engine: ball-in-play outcome has no batter move
last event: {"gameId":"sim-42","seq":5,...}
```

That is always a bug. The invariant suites (`go test ./internal/engine -run Invariants`) are the place to start; see [docs/testing.md](../../docs/testing.md).

Broken narration templates are reported with their file and line (`baseline.yaml:12 hit.single[0]: error: ...`) before any game starts.

## Configuration

simcli reads the same environment variables as the server (see the main [README](../../README.md#configuration)). Only these matter here:

| Variable | Default | Used for |
|---|---|---|
| `SIM_CONFIG_PATH` | `config/sim.yaml` | Default for `--sim-config`. |
| `CONTENT_DIR` | `content` | Player and team names (`content/names`) and narration (`content/narration`). |
| `LOG_LEVEL`, `LOG_FORMAT` | `info`, `text` | Logging (simcli logs very little). |

Both paths are relative, which is why simcli runs from the repository root. To run it from elsewhere, set them:

```sh
SIM_CONFIG_PATH=$HOME/go-project/config/sim.yaml CONTENT_DIR=$HOME/go-project/content bin/simcli game
```

simcli ignores `DATABASE_PATH`. Only `simcli seasons` opens a database, a new one of its own (also `RATINGS_CONFIG_PATH`, `LEAGUE_CONFIG_PATH` and `CYCLE_CONFIG_PATH` give its defaults).

## simcli items

Applies offseason items (E19.1) to the last-place team of a seeded fixture league (`offseasontest`, no database, with the repo's abilities from `content/abilities`) and prints what each would change: the targets the item picks with its Reveal stream, and the attribute deltas or the ability learned (and forgotten). Heirloom shows "no target": there's no Hopper reset in a fixture league. For writing and checking item content; `make items-check` runs every item through the harness's invariants.

```sh
simcli items [--item ID] [--seed 7] [--teams 6]
```

| Flag | Default | What it does |
|---|---|---|
| `--item` | every item | Only this item ID. |
| `--seed` | `7` | The fixture league's seed, also used as the season seed for streams and ties. |
| `--teams` | `6` | Teams in the fixture league. |

```
$ simcli items --item altitude_training --seed 7
items: 1 item on the last-place team of a 6-team fixture league (seed 7)

Altitude Training (altitude_training, data, upgrade): The pitcher: Velocity +4, Composure +2. If the pitcher has a Stamina ability: Stamina +5.
  attributes t06p9 (t06p9) Composure +2, Velocity +4
```

## simcli offseason

Runs one weekend in memory (E19.6) on a seeded fixture league (`offseasontest`, no database), with the repo's categories and items: the Audit (the week's awards with their winners, each team's known-for categories and its candidates) and then the Reveal, last place first: each team's drawn slot and item, the fallback when the drawn item couldn't apply, and every ledger row with its `seq` and attribute deltas. E22.2's multi-season run is built from the same pieces.

```sh
simcli offseason [--seed 7] [--teams 6]
```

| Flag | Default | What it does |
|---|---|---|
| `--seed` | `7` | The fixture league's seed, also the season seed for the draws and streams. |
| `--teams` | `6` | Teams in the fixture league (at least 2). |

```
$ simcli offseason --seed 7
...
The Reveal (last place first)

  1. T06 (rank 6) drew slot 1: Team-Building Retreat
     seq 1 attributes t06p1 (t06p1) Clutch +2
     ...
  3. T04 (rank 4) drew slot 2: The Glove Blessing
     seq 12 attributes t04p1 (t04p1) Hands +6, Reaction +2
```

## simcli seasons

Plays N back-to-back seasons of the persistent league with the full offseason and judges whether the league stays sane (E22.2): the multi-season version of `calibrate`, and the gate for tuning item sizes. [docs/calibration.md](../../docs/calibration.md#multi-season-balance-e222) explains the gate and how to tune against it.

```sh
simcli seasons [flags]
```

It seeds a new temporary SQLite database from the league file and runs the server's own code on it: the weekly cycle's close, Audit and Reveal steps on a fake clock, the scheduler's setup builder, and `store.FinishGame`. Only the playing differs: games run in memory, without narration or pacing. The database is removed afterwards unless `--keep-db` names a path; `DATABASE_PATH` is never opened.

| Flag | Default | What it does |
|---|---|---|
| `--n` | `20` | Seasons to play. |
| `--league` | `config/league.yaml` | The league file (`config/league.dev.yaml` is the 6-team one). |
| `--seed` | the file's | Overrides the league seed. |
| `--offseason` | `on` | `off` is the baseline: the closes (crowns, titles) and the Hopper only; no Audit categories, items, Settlements, gear moves or team abilities. |
| `--season-config` | none | YAML merged over `config/season.default.yaml` for every season, in place of the cycle file's `season:` overrides (e.g. `gamesPerTeam: 10` for quick runs). |
| `--cycle` | `config/cycle.default.yaml` | The week's offsets. An `anchor: now` file starts on 2026-01-05, so the wall clock never matters. |
| `--workers` | `0` (all CPUs) | Games of one game-day played at once. Changes the speed, never the results. |
| `--gate` | `config/multiseason.yaml` | The gate file. |
| `--targets` | `config/calibration.yaml` | Shown as a reference column only: a generated league isn't expected to hit the all-average targets. |
| `--json` | none | Also write the report as JSON. Same flags, same JSON, apart from `elapsedMs`. |
| `--format` | `text` | `text` or `markdown` (the CI summary). |
| `--from file.json` | none | With `--format markdown`, render a saved `--json` report without running. |
| `--fail-on-gate` | off | Exit 1 if the gate fails. |
| `--keep-db path` | none | Keep the run's database at `path` (it must not exist yet), to look at with `sqlite3`. |

The text report has a header line, a table of seasons (champion, offense, spread, the league's attributes as played, Hopper), then Offense drift, Crowns and the Hopper, Spread, Firing (items, categories, gear, team abilities, Settlements, the Lost & Found), Raises (E22.3: the ledger's attribute raise points by group, to position players and to pitchers, and how the as-played means moved), Caps and the gate's verdict with every warning and failure. Progress goes to stderr. About 7 seconds a season of the 20-team league on an M1.

```sh
make seasons          # 20 seasons, about 2.5 minutes
make seasons-smoke    # the CI gate: 10 seasons, seed 20260101
go run ./cmd/simcli seasons --n 3 --league config/league.dev.yaml --season-config <(echo 'gamesPerTeam: 10')
```

Exit codes as `calibrate`'s: 0 = done (even with a FAIL, unless `--fail-on-gate`), 1 = the gate failed with `--fail-on-gate`, 2 = an engine error (naming the game and its seed) or a usage error.
