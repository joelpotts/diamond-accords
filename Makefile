.PHONY: dev demo demo-server demo-seed loadtest export abilities-check flavor-check compose-up compose-down compose-seed build test lint fmt generate sim sqlc sqlc-check migrate migrate-up migrate-down migrate-status migrate-new db-shell seed seed-full calibrate calibrate-smoke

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

# Validate content/abilities (E9.1); the server, simcli and seed refuse to
# start on an invalid definition too.
abilities-check:
	go test ./internal/abilities -run TestRepoContent -count=1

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
# overrides settings. compose-seed adds the 30-team league (a no-op once
# seeded); compose-down keeps the data (docker compose ... down -v wipes it).
COMPOSE := docker compose -f deploy/docker-compose.yml
compose-up:
	$(COMPOSE) up --build

compose-down:
	$(COMPOSE) down

compose-seed:
	$(COMPOSE) run --rm --no-deps server /app/seed --seed 1 --teams 20 --leagues 2 --divisions 2

# SSE load test (E5.6): 500 Live + 100 game viewers (+10 slow) against a
# server with 15 live games, for 10 minutes. LOADTEST_DURATION=1m etc. to
# tune (see deploy/loadtest.sh). Results: docs/perf/sse-load.md.
loadtest:
	./deploy/loadtest.sh

build:
	go build -o bin/ ./cmd/...
	npm --prefix web run build-only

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
