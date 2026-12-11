# Diamond Accords

Real-time baseball simulation: Go backend (engine, runner, SSE), Vue 3 frontend, SQLite.
See `baseball-sim-architecture-plan.md` for the architecture and `stories/` for the backlog.

## Motives & Goals

> **TL;DR:** I built this project to test what an LLM (Claude) can do when I leave most of the development to it, and to develop my own workflow with AI tools. The game is my own take on Blaseball, which I've missed since it shut down. Below I go through my approach, what came out of it and what I would do differently next time.

Software development has changed a lot in the last few years, and it is still changing quickly. My day-to-day work as a developer is not the same as it was five years ago. I have been bringing LLMs and agentic practices into my workflow at work, but I haven't had the opportunity to fully develop a workflow or to test the many tips and tricks I read about.

This project is where I do that. It has two goals:

- **Test the capabilities of an LLM** (in this case Claude) on a project of real scale, where I leave most of the development to it.
- **Experiment with and develop a workflow** for working with LLMs, skills and other AI tools.

### Inspiration

This project is inspired by [Blaseball](https://en.wikipedia.org/wiki/Blaseball), created by The Game Band: a baseball league simulation with a touch of cosmic horror and bizarre twists. Ever since the game shut down, I have wanted something like it. Diamond Accords is my own take on that idea, not a clone. The world, lore, teams and rules are all original, but the spirit of a strange, ever-running baseball league comes straight from Blaseball, and the credit for that belongs to its creators.

Building it myself would have been possible, but given time constraints and other limitations it never seemed feasible. As LLMs have grown more capable, starting and finishing a project of this scale has started to feel realistic.

### Approach

1. I gave Claude the idea and the main goals of the project and had it come up with an implementation plan.
2. Claude divided the work in the plan into epics and stories.
3. I worked through the stories with Claude, developing skills for it to use along the way.

### Outcome

Together with Claude, I have completed more than 140 stories across 26 epics. The result is a working game: a Go engine that simulates games pitch by pitch and streams them live to a Vue frontend, with generated play-by-play narration, procedurally generated players and teams, abilities, wind and other flavor events. On top of that sits a persistent league that plays a game every hour on weekdays, with seasons, standings, stat leaders and an offseason where teams earn perks. It also comes with the less visible parts of a real project: deterministic tests, balance tooling, crash recovery, Docker deployment and backups.

### What I would do differently

**Plan collaboratively.** My initial description of the project was not detailed enough, so Claude invented many features I didn't want, and others needed tweaking. I could have taken a much more collaborative approach while it made the plan: having it ask me questions about features so that I made the decisions, and having it challenge my thinking on implementation strategies.

**Plan one milestone at a time.** Because I generated all of the stories up front, making adjustments halfway through the project was quite disruptive. A better approach would be to generate the stories for one milestone, complete and test it, adjust the plan based on those tests, and only then generate the next batch.

**Match the model to the task.** I used Opus 5.5 for most of the work, but some tasks didn't need it and could have been done with Sonnet or even Haiku. An approach I'd like to test is having Claude estimate the complexity of each story it writes and recommend the model best suited to implement it.

**Create skills early.** I created a few skills along the way, but mainly relied on a single `feature-development` skill. After a large batch of work I had Claude update that skill, so future agents wouldn't have to re-learn what it had learned. Still, I often found I would have benefited from a skill I never made. Next time I would create the skills I might need at the start of the project. They can keep evolving as they are used, and the ones that turn out to be unnecessary can simply be discarded. It is better to have a skill you never use than to miss one that would have helped, and Claude is perfectly capable of predicting which skills it will need from the stories it is going to implement.

**Explore specialized agents.** I never really made use of agents in this project. I have discussed with others using dedicated agents for different pipelines (development, code review, 3D modeling, audio creation), but the scale of this project never warranted it. On a larger project I would like to explore agents for different types of tasks.

### Closing thoughts

People have very different opinions about LLMs: when, or whether, they should be used, and the ethics behind them. I have mixed feelings myself, from how training data is acquired to the environmental impact of the data centers that run these models. But whether we like it or not, Pandora's box has been opened. My profession is changing and will continue to change. The goal of this project was to grow as a developer and to adapt to the tools now available to us as well as I can, and I think it has been a good step in testing and experimenting with what they can do.

<sub>This project isn't about the ethics of LLMs, but if you would like a book recommendation, I recommend <a href="https://ifanyonebuildsit.com/"><i>If Anyone Builds It, Everyone Dies</i></a> by Eliezer Yudkowsky and Nate Soares.</sub>

## Prerequisites

- Go 1.23+
- Node 22.18+ (see `web/package.json` engines)

## Getting started

```sh
npm --prefix web install
make dev     # Go server on :8080, Vite on :5173 (proxies /api to :8080)
make demo    # the same, with 3 live games always streaming (own database, seeded on first run)
make season  # a random league playing a whole season (own database, new each run)
make league-season  # the persistent league's 20 teams on the weekly cycle (config/league.yaml, data/league.db)
make cycle   # the weekly cycle in half an hour: the 6-team dev league, /admin shows it and can advance it (data/cycle.db)
make test    # Go + Vitest
make sim     # play one narrated game in the terminal, with a box score
make generate  # after changing internal/engine/events: regenerates docs/events.md and web/src/types/events.ts
make lint    # lint and format checks
make loadtest  # 500 Live + 100 game stream viewers against 15 live games for 10 minutes (E5.6)
```

**Trying the UI:** `make demo` needs no setup beyond `npm install`. It uses `data/demo.db`, seeding it with the full 30-team league on the first run, so your dev data is untouched. The server keeps `DEMO_GAMES` live exhibitions between random teams running (default 3, started 3 s apart). About 15 s after a game finishes, a new one starts in its place; the finished game stays on the board as Final for 2 minutes. Open http://localhost:5173. Ctrl-C stops everything, and the next run picks the games it left behind up where they stopped (crash recovery replays and checks them first). Options: `make demo DEMO_GAMES=5 DEMO_PACE=2`. `DEMO_PACE` multiplies every wait between events: 2 is twice as slow, 0.5 twice as fast, and the default 1 takes roughly 15 minutes a game. The individual waits are the `RUNNER_PACING_*` variables below, e.g. `RUNNER_PACING_MINOR_MS=1000 make demo`. `make demo-server` runs the API alone, on :8080. The admin token is `dev`.

**Running a season:** `make season` creates a random league, schedules a season for it and starts it, then runs the server and the UI: open http://localhost:5173 to watch the Live Board, Schedule, Standings and Leaders, and `/admin` (token `dev`) to pause it, change the pace or fast-forward. The first game-day starts at once. Every run makes a new league and season in `data/season.db` (`NEW=0` carries on with the one there); Ctrl-C stops everything. The options, all `make season NAME=value`:

| Option | Default | |
|---|---|---|
| `TEAMS`, `LEAGUES`, `DIVISIONS` | 6, 2, 1 | league size: `TEAMS` must divide evenly into `LEAGUES × DIVISIONS` |
| `GAMES` | 20 | games per team. With an odd number of teams, a multiple of `TEAMS − 1`; an even number is safest (an odd one can fail to balance home and away) |
| `SLOT` | `5m` | how often a game-day starts (every team plays once per game-day): `30s`, `5m`, `1h` |
| `PACE` | `0.25` | game speed: 1 is live (a game takes about 15 minutes), 0.25 about 4, 0 plays games in fast mode (finished at once, not shown live). Keep a game shorter than `SLOT` |
| `REST_DAYS` | none | UTC weekdays with no games, e.g. `REST_DAYS=saturday,sunday` |
| `START` | `now` | the first game-day: `now` (the current slot) or an RFC 3339 time on a slot boundary |
| `CATCH_UP` | off | `CATCH_UP=1` starts the season at the beginning of this week (Monday 00:00 UTC), so it is where it would be by now: the game-days already due are played at once, in fast mode, and the game-day in progress is shown live, partway through. Don't combine it with `START` |
| `SEED` | random | league and season seed: the same seed and options give the same league and schedule |
| `PORT` | 8080 | the API's port (the UI proxies to it): change it if something else uses 8080 |

For example `make season TEAMS=10 GAMES=36 SLOT=10m PACE=0.5`, or a 20-team week like the real one: `make season TEAMS=20 LEAGUES=2 DIVISIONS=2 GAMES=114 SLOT=1h PACE=1 REST_DAYS=saturday,sunday`. `make season-server` runs the API alone. Under the hood it is `cmd/seed`, then `cmd/season` (creates and starts the season; `go run ./cmd/season -h`), then the server, whose scheduler plays it.

`make league-season` runs the persistent league instead of a random one: the 20 teams of `config/league.yaml` (`cmd/seed --league`) in their own database, `data/league.db`, on the weekly cycle (E16.4). The server creates season 1 itself: with the default cycle, this week's season (Monday to Friday, hourly, live pace), its past game-days caught up in fast mode, or next Monday's on a weekend; season 2 starts the Monday after. `LEAGUE_FILE=config/league.dev.yaml` uses the 6-team dev league and `LEAGUE_CYCLE` another cycle config; `cmd/season` refuses a persistent league. `make cycle` is the fast one: the 6-team dev league with a 30-minute week (`config/cycle.dev.yaml`); `/admin` (token `dev`) shows the cycle, retries a failed step and can advance it.

The event envelope (`internal/engine/events`) is the back end/front end contract: see [docs/events.md](docs/events.md).

More documentation:

- [cmd/simcli/README.md](cmd/simcli/README.md): playing games from the command line (flags, output formats, recipes).
- [internal/engine/README.md](internal/engine/README.md): how the simulation engine works (game loop, rules, pitch and ball-in-play models, randomness, events, testing).
- [docs/testing.md](docs/testing.md): the test suites, golden files, and reproducing failures.
- [docs/api.md](docs/api.md): the HTTP API, including the admin endpoints that start games.
- [docs/live-stream.md](docs/live-stream.md): the SSE streams (Live Board and single game), their formats, resume rules and the realtime hub.
- [docs/ops/streaming.md](docs/ops/streaming.md): running the streams in production: server timeouts, HTTP/2, reverse proxy samples (`deploy/`).
- [docs/ops/deploy.md](docs/ops/deploy.md): the production build, one binary and one image with the web app built in.
- [docs/ops/backup-restore.md](docs/ops/backup-restore.md): backing up and restoring the SQLite database (`deploy/scripts/backup.sh`, `restore.sh`, `dbtool`).
- [docs/export.md](docs/export.md): exporting a season to Parquet for DuckDB or pandas (`make export SEASON=<id>`).
- [docs/perf/sse-load.md](docs/perf/sse-load.md): the SSE load test (`make loadtest`) and its results.
- [docs/abilities.md](docs/abilities.md): modifiers (targets, durations, stacking, conditions) and, from E9, abilities.
- [docs/hooks.md](docs/hooks.md): hooks, the way abilities, the wind and flavor events plug into a game (phases, ordering, rules).
- [docs/adr/](docs/adr/README.md): architecture decision records, why the system is built this way (D1–D10 and the v1 product assumptions), and how to add one.
- [docs/schema.md](docs/schema.md) and [docs/stats.md](docs/stats.md): the database tables and how box scores are scored.

## Run with Docker

Optional: `make dev` needs no Docker. The Compose stack (`deploy/docker-compose.yml`) runs the Go server and the Vite dev server in containers, so neither Go nor Node is needed locally:

```sh
cp deploy/.env.example deploy/.env   # optional: every setting has a default
make compose-seed   # once: the 30-team league, into the stack's database volume
make compose-up     # build and start: the app on http://localhost:5173, the API on :8080
make compose-down   # stop; the data stays in the dbdata volume
docker compose -f deploy/docker-compose.yml down -v   # stop and wipe the database
```

- `deploy/.env` sets `ADMIN_TOKEN` (the example uses `dev`), `LOG_LEVEL`, and `DEMO_GAMES`/`DEMO_PACE` for live demo games, like `make demo`.
- Vite in the container proxies `/api` to the server container (`VITE_API_TARGET=http://server:8080`).
- The database lives in a named volume, never a host file: SQLite's WAL locking isn't reliable over Docker Desktop's file sharing. To copy it out: `docker compose -f deploy/docker-compose.yml stop server`, then `docker compose -f deploy/docker-compose.yml cp server:/data/baseball.db .`.
- `--profile proxy` adds Caddy on https://localhost (HTTP/2, a local certificate) in front of the server: `docker compose -f deploy/docker-compose.yml --profile proxy up`. See [docs/ops/streaming.md](docs/ops/streaming.md).
- The server image (`deploy/Dockerfile.server`) is a static binary on distroless, running as a non-root user: about 22 MB, with no Go toolchain.

## Database

SQLite, one file at `DATABASE_PATH` (default `data/baseball.db`, git-ignored). No database server or Docker is needed: the server creates the file and applies migrations on start, and tests use throwaway files.

```sh
make migrate          # apply pending migrations (also: migrate-down, migrate-status)
make migrate-new name=add_teams   # new migrations/NNNNN_add_teams.sql
make sqlc             # regenerate internal/store/db from queries/ and migrations/
make sqlc-check       # fail if the generated code is stale
make db-shell         # sqlite3 shell (needs the sqlite3 CLI)
make seed             # generate a 6-team league into the database (re-running is a no-op)
make seed-full        # 20 teams; replacing an existing league needs `go run ./cmd/seed ... --reset`
make seed-league      # the persistent league from config/league.yaml (the server also does this on an empty database)
go run ./cmd/seed --league config/league.yaml --dry-run   # print the persistent league: teams, parks, wind
go run ./cmd/seed --dry-run --teams 6 --leagues 2 --divisions 1   # print the attribute report only
```

The first `make sqlc` compiles sqlc (pinned in the Makefile), which takes a minute or two.

## Configuration

Process settings come from environment variables (`internal/config`). Every variable has a dev default, so `make dev` needs none. Simulation constants and rating weights live in the YAML files these point at.

| Variable | Default | Notes |
|---|---|---|
| `APP_ENV` | `dev` | `dev`, `test` or `prod` |
| `HTTP_ADDR` | `:8080` | server listen address |
| `DATABASE_PATH` | `data/baseball.db` (none in prod) | SQLite file; required in prod for `server` and `seed` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `LOG_FORMAT` | `text` in dev, `json` otherwise | `text` or `json` |
| `ADMIN_TOKEN` | none | bearer token for `/admin`; required in prod; never logged |
| `SIM_CONFIG_PATH` | `config/sim.yaml` | simulation constants |
| `RATINGS_CONFIG_PATH` | `config/ratings.yaml` | visible rating weights |
| `CONTENT_DIR` | `content` | names, narration and ability YAML |
| `LEAGUE_CONFIG_PATH` | `config/league.yaml` | the persistent league: seeded into an empty database at start, checked against a seeded one ([docs/league.md](docs/league.md#the-persistent-league-e162)) |
| `CYCLE_CONFIG_PATH` | `config/cycle.default.yaml` | the persistent league's weekly cycle: when each season starts and when the close, Audit, Reveal and next season run ([docs/league.md](docs/league.md#the-weekly-cycle-e164)) |
| `MAX_CONCURRENT_GAMES` | `50` | maximum live games at once |
| `SHUTDOWN_TIMEOUT` | `25s` | how long the shutdown after SIGTERM may take in total ([docs/ops/shutdown.md](docs/ops/shutdown.md)); keep it under the orchestrator's grace period |
| `SPA_DIR` | none | serve the web app from this directory (a built `web/dist`) instead of the one embedded in the binary ([docs/ops/deploy.md](docs/ops/deploy.md)) |
| `SCHEDULER_POLL_INTERVAL` | `10s` | how often the season scheduler looks for due games (it also wakes at the next game's start) |
| `SCHEDULER_CATCHUP_THRESHOLD` | `0s` | how late a season game may start and still play live; later it catches up in fast mode. `0s`: the season's `slotLength` |
| `NARRATION_HOT_RELOAD` | `false` | reload `content/narration` on change (dev only; refused in prod) |
| `NARRATION_REPEAT_WINDOW` | `20` | recent lines a game avoids repeating (0 disables) |
| `NARRATION_REPEAT_PENALTY` | `0` | weight multiplier for a recent line, 0 to 1 (0 excludes it) |
| `NARRATION_COLOR_CHANCE` | `0.3` | chance of a colour line when a specific one matches, 0 to 1 |
| `RUNNER_PACING_PITCH_MS` | `1000` | how long a pitch is shown at pace 1.0 |
| `RUNNER_PACING_BIP_MS` | `1500` | a ball in play |
| `RUNNER_PACING_BIP_IMPORTANT_BONUS_MS` | `1000` | added to a ball in play or play result with importance ≥ 2 (doubles, double plays, errors) |
| `RUNNER_PACING_HOME_RUN_MS` | `3000` | a home run |
| `RUNNER_PACING_GAME_END_MS` | `3000` | the end of the game |
| `RUNNER_PACING_INNING_END_MS` | `2500` | the end of a half-inning |
| `RUNNER_PACING_DEFAULT_MS` | `1000` | any other event |
| `RUNNER_PACING_MINOR_MS` | `500` | bookkeeping events: fielded, throw, catch, runner advance, plate appearance start |
| `RUNNER_PACING_CUSTOM_DEFAULT_MS` | `2000` | a custom (hook) event without its own display time |
| `RUNNER_PACING_MAX_DELAY_MS` | `30000` | the longest one custom event (a pause) is shown |
| `RUNNER_PACING_MAX_TOTAL_DELAY_MS` | `120000` | a game's custom events in all; past it, each gets the default at most |
| `DEMO_GAMES` | `0` | dev only (refused in prod): keep this many live exhibitions between random teams running (`make demo`) |
| `DEMO_PACE` | `1` | the demo games' pace |
| `SSE_KEEPALIVE` | `20s` | interval of the `: keepalive` comment on idle streams |
| `SSE_REPLAY_LIMIT` | `1000` | most events a resuming game stream replays; a bigger gap gets a snapshot instead |
| `SSE_WRITE_TIMEOUT` | `10s` | deadline for each write to a stream; a client that stops reading is cut off after it |
| `HUB_SUBSCRIBER_BUFFER` | `256` | frames queued per stream viewer before a viewer that's fallen behind is dropped (it reconnects) |
| `HUB_RING_SIZE` | `500` | frames kept per game for viewers resuming with `Last-Event-ID` (older ones come from the database) |
| `TLS_CERT_FILE`, `TLS_KEY_FILE` | none | set both to serve HTTPS (and HTTP/2) directly; leave both empty behind a TLS-terminating proxy (see docs/ops/streaming.md) |

An invalid configuration stops the process with one error listing every problem.

## Layout

- `cmd/` — binaries: `server`, `simcli`, `seed`, `export`, `migrate`
- `internal/` — Go packages (engine, hooks, narration, runner, realtime, league, store, api, ...)
- `content/`, `config/` — narration/ability/name data and tuning constants
- `migrations/`, `queries/` — goose migrations and sqlc queries
- `web/` — Vue 3 + Vite + TypeScript app (see [web/README.md](web/README.md))
- `docs/`, `deploy/` — documentation and [ADRs](docs/adr/README.md); Dockerfile, Compose stack, proxy samples

## Checks

There is no hosted CI. Run the checks locally before merging:

- `make lint`: golangci-lint (`.golangci.yml`, including the `engine-purity` rules: nothing in `internal/engine` may do I/O, read the clock, use global randomness or import server-side packages), web lint and the format check (no autofix).
- `make test`: the Go and web unit tests. `go test -race -short ./...` adds the race detector; `npm --prefix web run test:e2e` runs the Playwright smoke tests.
- `make sqlc-check`: the generated `internal/store/db` matches `queries/` and `migrations/`.
- `make calibrate-smoke` (E13.3): `simcli calibrate` over 2,000 games on a fixed seed must pass `config/calibration.yaml`. `make calibrate` runs the full 20,000. See [docs/calibration.md](docs/calibration.md).
- `make seasons-smoke` (E22.2): ten seasons with the full offseason must pass `config/multiseason.yaml`. `make seasons` runs twenty.

See [docs/testing.md](docs/testing.md) for the engine suites and golden files.
