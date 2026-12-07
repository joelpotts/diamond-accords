.PHONY: dev demo demo-server demo-seed season season-server season-setup league-season league-season-setup cycle loadtest export abilities-check flavor-check gear-check categories-check items-check compose-up compose-down compose-seed build test lint fmt generate sim sqlc sqlc-check migrate migrate-up migrate-down migrate-status migrate-new db-shell seed seed-full seed-league calibrate calibrate-smoke seasons seasons-smoke abilities-report

# sqlc is a build tool, run at a pinned version with `go run pkg@version`
# so it never adds dependencies (or a newer go directive) to go.mod.
SQLC_VERSION := v1.31.1
# golangci-lint, pinned like sqlc; keep in step with .github/workflows/ci.yml.
GOLANGCI_VERSION := v2.15.0
GOLANGCI := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
SQLC := go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)

# Only for db-shell; cmd/migrate reads DATABASE_PATH itself (default data/baseball.db).
DATABASE_PATH ?= data/baseball.db

dev:
	@trap 'kill 0' INT TERM EXIT; \
	go run ./cmd/server & \
	npm --prefix web run dev & \
	wait

# Try the UI with games always streaming: the server with DEMO_GAMES live
# exhibitions between random teams (replaced as they finish) and the web
# dev server, at http://localhost:5173. Uses its own database, seeded with
# the full league on first run, so your dev data is untouched. Ctrl-C stops
# everything. Tune with e.g. `make demo DEMO_GAMES=5 DEMO_PACE=2`:
# DEMO_PACE multiplies every wait (2 = twice as slow, 0.5 = twice as fast;
# at 1 a game takes ~15 minutes). Per-event waits: RUNNER_PACING_* (README).
DEMO_DB ?= data/demo.db
DEMO_GAMES ?= 3
DEMO_PACE ?= 1
DEMO_ENV = DATABASE_PATH=$(DEMO_DB) ADMIN_TOKEN=dev DEMO_GAMES=$(DEMO_GAMES) DEMO_PACE=$(DEMO_PACE)

demo: demo-seed
	@trap 'kill 0' INT TERM EXIT; \
	$(DEMO_ENV) go run ./cmd/server & \
	npm --prefix web run dev & \
	wait

# The same without the web dev server (the API alone on :8080).
demo-server: demo-seed
	$(DEMO_ENV) go run ./cmd/server

demo-seed:
	@DATABASE_PATH=$(DEMO_DB) go run ./cmd/seed --seed 1 --teams 20 --leagues 2 --divisions 2 >/dev/null

# A random league playing a season, with the UI: `make season`, then open
# http://localhost:5173 (the Live Board, Schedule, Standings, Leaders) and
# /admin (token "dev") to pause, change the pace or fast-forward. Each run
# makes a new league and season in its own database (SEASON_DB) unless
# NEW=0, which carries on with the one there. Ctrl-C stops everything.
#
#   make season TEAMS=10 LEAGUES=2 DIVISIONS=1 GAMES=36 SLOT=10m PACE=0.5
#
# TEAMS, LEAGUES, DIVISIONS  league size (TEAMS must divide evenly)
# GAMES      games per team (with an odd number of teams, a multiple of TEAMS-1)
# SLOT       how often a game-day starts: every team plays once per game-day
# PACE       game speed: 1 is live (a game takes ~15 min), 0.25 ~4 min,
#            0 runs games in fast mode (finished at once, not shown live)
# REST_DAYS  UTC weekdays with no games, e.g. REST_DAYS=saturday,sunday
# START      now (the current slot: the first games start at once) or an
#            RFC 3339 time on a slot boundary
# CATCH_UP   CATCH_UP=1 starts the season at the beginning of this week
#            (Monday 00:00 UTC), so it is where it would be by now: the
#            game-days already due play at once, and the current one is
#            shown live, partway through. Don't combine it with START.
# SEED       league and season seed (default: random each run)
# PORT       API port (default 8080; change it if another server uses it)
SEASON_DB ?= data/season.db
TEAMS ?= 6
LEAGUES ?= 2
DIVISIONS ?= 1
GAMES ?= 20
SLOT ?= 5m
PACE ?= 0.25
REST_DAYS ?=
START ?= now
CATCH_UP ?=
PORT ?= 8080
NEW ?= 1
ifndef SEED
SEED := $(shell date +%s)
endif
SEASON_ENV = DATABASE_PATH=$(SEASON_DB) ADMIN_TOKEN=dev HTTP_ADDR=:$(PORT)

season: season-setup
	@trap 'kill 0' INT TERM EXIT; \
	$(SEASON_ENV) go run ./cmd/server & \
	VITE_API_TARGET=http://localhost:$(PORT) npm --prefix web run dev & \
	wait

# The same without the web dev server (the API alone on PORT).
season-server: season-setup
	$(SEASON_ENV) go run ./cmd/server

season-setup:
ifeq ($(NEW),1)
	@rm -f $(SEASON_DB) $(SEASON_DB)-wal $(SEASON_DB)-shm
	@DATABASE_PATH=$(SEASON_DB) go run ./cmd/seed --seed $(SEED) --teams $(TEAMS) --leagues $(LEAGUES) --divisions $(DIVISIONS) >/dev/null
	@DATABASE_PATH=$(SEASON_DB) go run ./cmd/season --seed $(SEED) --teams $(TEAMS) --leagues $(LEAGUES) --divisions $(DIVISIONS) \
		--games $(GAMES) --slot $(SLOT) --pace $(PACE) --rest-days '$(REST_DAYS)' $(if $(CATCH_UP),--catch-up,--start $(START))
endif

# The persistent league (config/league.yaml, E16.2) on the weekly cycle
# (E16.4), with the UI: `make league-season`, then http://localhost:5173.
# The server seeds the league into its own database and the cycle creates
# season 1 itself: with the default cycle, this week's season (Monday to
# Friday, hourly, live pace), its past game-days caught up in fast mode;
# on a Saturday or Sunday, next Monday's. Season 2 follows the Monday after.
# NEW=0 carries on with the database there.
#
#   make league-season PORT=8081
#
# LEAGUE_DB     its own database (default data/league.db)
# LEAGUE_FILE   the league file, e.g. LEAGUE_FILE=config/league.dev.yaml
# LEAGUE_CYCLE  the cycle config (default config/cycle.default.yaml);
#               `make cycle` is the 30-minute dev cycle (E16.5)
LEAGUE_DB ?= data/league.db
LEAGUE_FILE ?= config/league.yaml
LEAGUE_CYCLE ?= config/cycle.default.yaml
LEAGUE_ENV = DATABASE_PATH=$(LEAGUE_DB) LEAGUE_CONFIG_PATH=$(LEAGUE_FILE) CYCLE_CONFIG_PATH=$(LEAGUE_CYCLE) ADMIN_TOKEN=dev HTTP_ADDR=:$(PORT)

league-season: league-season-setup
	@trap 'kill 0' INT TERM EXIT; \
	$(LEAGUE_ENV) go run ./cmd/server & \
	VITE_API_TARGET=http://localhost:$(PORT) npm --prefix web run dev & \
	wait

league-season-setup:
ifeq ($(NEW),1)
	@rm -f $(LEAGUE_DB) $(LEAGUE_DB)-wal $(LEAGUE_DB)-shm
	@DATABASE_PATH=$(LEAGUE_DB) go run ./cmd/seed --league $(LEAGUE_FILE) >/dev/null
endif

# The persistent league's weekly cycle in half an hour (E16.5): the 6-team dev
# league, a new database each run (NEW=0 keeps it), the server and the UI.
# 10 game-days of 2 minutes, the Audit at 24 minutes, the Reveal at 27, the
# next season at 30 (config/cycle.dev.yaml). /admin (token "dev") shows the
# cycle and can advance it.
#
#   make cycle PORT=8081
CYCLE_DB ?= data/cycle.db
CYCLE_ENV = DATABASE_PATH=$(CYCLE_DB) ADMIN_TOKEN=dev HTTP_ADDR=:$(PORT) APP_ENV=dev \
	LEAGUE_CONFIG_PATH=config/league.dev.yaml CYCLE_CONFIG_PATH=config/cycle.dev.yaml

cycle:
ifeq ($(NEW),1)
	@rm -f $(CYCLE_DB) $(CYCLE_DB)-wal $(CYCLE_DB)-shm
endif
	@trap 'kill 0' INT TERM EXIT; \
	$(CYCLE_ENV) go run ./cmd/server & \
	VITE_API_TARGET=http://localhost:$(PORT) npm --prefix web run dev & \
	wait

# Validate content/abilities (E9.1); the server, simcli and seed refuse to
# start on an invalid definition too.
abilities-check:
	go test ./internal/abilities -run TestRepoContent -count=1

# Validate content/gear (E20.1); the server and seed refuse to start on an
# invalid catalog too.
gear-check:
	go test ./internal/gear -run 'TestRepoContent|TestDefinitionHasNoFactionOrOrigin' -count=1

# Offseason items (E19.1): content/items, and every item through the
# harness's invariants.
items-check:
	go test ./internal/offseason/... -run 'TestRepoItems|TestEveryItem' -count=1

# The Audit's stat categories (E18.3): content/categories against the spec.
categories-check:
	go test ./internal/offseason -run TestRepoCategories -count=1

# Validate content/flavor (E10.4); the server and simcli refuse to start
# on an invalid definition too.
flavor-check:
	go test ./internal/flavor -run TestRepoContent -count=1

# Parquet export of a season (E6.6): make export SEASON=S1 [OUT=out].
# Other scopes and options: go run ./cmd/export --help, docs/export.md.
OUT ?= out
export:
	@test -n "$(SEASON)" || (echo "usage: make export SEASON=<season id> [OUT=out]"; exit 1)
	go run ./cmd/export --season $(SEASON) --out $(OUT)

# Docker Compose stack (E0.2, optional): server on :8080, Vite on :5173,
# the database in the dbdata volume. deploy/.env (from deploy/.env.example)
# overrides settings. The server seeds the persistent league
# (config/league.yaml) into an empty database on its first start (E16.2);
# compose-seed runs the same seed-and-check by hand. compose-down keeps the
# data (docker compose ... down -v wipes it).
COMPOSE := docker compose -f deploy/docker-compose.yml
compose-up:
	$(COMPOSE) up --build

compose-down:
	$(COMPOSE) down

compose-seed:
	$(COMPOSE) run --rm --no-deps server /app/seed --league config/league.yaml

# SSE load test (E5.6): 500 Live + 100 game viewers (+10 slow) against a
# server with 15 live games, for 10 minutes. LOADTEST_DURATION=1m etc. to
# tune (see deploy/loadtest.sh). Results: docs/perf/sse-load.md.
loadtest:
	./deploy/loadtest.sh

# Every command into bin/, and bin/server with the web app built into it
# (E14.3): run it with DATABASE_PATH and ADMIN_TOKEN and nothing else.
build:
	npm --prefix web ci
	npm --prefix web run build-only
	go build -o bin/ ./cmd/...
	go build -tags embedspa -trimpath -ldflags "-s -w -X main.version=$$(git describe --always --dirty 2>/dev/null || echo dev)" -o bin/server ./cmd/server

test:
	go test ./...
	npm --prefix web run test:unit -- --run

# Same checks as CI (.github/workflows/ci.yml), without autofixing.
lint:
	$(GOLANGCI) run ./...
	npm --prefix web run check:lint
	npm --prefix web run check:format

fmt:
	gofmt -w cmd internal
	npm --prefix web run format

# Regenerate docs/events.md, web/src/types/events*.ts and the event sample
# from internal/engine/events. A Go test fails when they are stale.
generate:
	go generate ./...

sqlc:
	$(SQLC) generate

# Fails when internal/store/db is out of date with queries/ or migrations/.
sqlc-check:
	$(SQLC) diff

migrate migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

migrate-status:
	go run ./cmd/migrate status

# make migrate-new name=add_teams
migrate-new:
	@test -n "$(name)" || (echo "usage: make migrate-new name=<name>"; exit 1)
	go run ./cmd/migrate create $(name)

db-shell:
	sqlite3 $(DATABASE_PATH)

# Dev league: 6 teams. Re-running is a no-op; a different league needs
# `go run ./cmd/seed ... --reset`.
seed:
	go run ./cmd/seed --seed 1 --teams 6 --leagues 2 --divisions 1

# Full league: 20 teams, 2 leagues x 2 divisions (the default season, E11.1).
seed-full:
	go run ./cmd/seed --seed 1 --teams 20 --leagues 2 --divisions 2

# The persistent league (E16.2): the 20 teams of config/league.yaml. On an
# empty database it seeds them; on the same league it applies cosmetic edits
# and refuses structural ones. The server does the same on every start.
seed-league:
	go run ./cmd/seed --league config/league.yaml

# One narrated game with a box score (no database needed).
sim:
	go run ./cmd/simcli game --seed 42 --box

# Calibration (E13.1): an average league against config/calibration.yaml.
# Prints the report; add --json/--fail-on-tolerance by hand (simcli README).
# calibrate-smoke is exactly the CI gate (E13.3): reproduce a failing
# calibration-smoke check with it. Tuning: docs/calibration.md.
calibrate:
	go run ./cmd/simcli calibrate --games 20000

calibrate-smoke:
	go run ./cmd/simcli calibrate --games 2000 --seed 20260101 --fail-on-tolerance

# Multi-season balance (E22.2): 20 seasons of the persistent league with the
# full offseason in a temporary database, judged by config/multiseason.yaml
# (about 2.5 minutes). seasons-smoke is exactly the CI gate. Tuning:
# docs/calibration.md "Multi-season balance".
seasons:
	go run ./cmd/simcli seasons --n 20

seasons-smoke:
	go run ./cmd/simcli seasons --n 10 --seed 20260101 --workers 0 --json multiseason.json --fail-on-gate

# Ability balance (E13.4): an A/B experiment for every ability, about 70 s.
# A report, not a gate. See docs/abilities.md.
abilities-report:
	go run ./cmd/simcli abilities-report
