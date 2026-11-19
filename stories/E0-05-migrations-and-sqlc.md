# E0.5 — Migrations & sqlc setup

| Field | Value |
|---|---|
| **Epic** | E0 — Project Foundation |
| **Milestone** | M1 |
| **Points** | 2 |
| **Depends on** | E0.1, E0.4 |
| **Blocks** | E1.6, E6.1, E0.7 |
| **Plan refs** | §3 (Database driver, SQL access, Migrations), §12.1, §16, §18 (CI sqlc diff), §19.2 (E0.5), D8 |
| **Area** | backend / infra |
| **Status** | Done |

## User story

As a backend developer, I want versioned SQL migrations and type-safe generated query code wired into the Makefile so that schema changes are reviewable and repeatable, and DB access stays plain SQL with no ORM.

## Context

**Revised 2026-11-06:** storage moved from PostgreSQL to SQLite (D8 revised, README working assumption 10). The driver is `modernc.org/sqlite` (pure Go, no CGO) through `database/sql`, replacing pgx/pgxpool. The store opens two handles on one file: a single writer connection and a reader pool. Config is `DATABASE_PATH` instead of `DATABASE_URL`. goose uses the `sqlite3` dialect with migrations embedded via `embed.FS`, and sqlc uses `engine: "sqlite"`. Integration tests use a temp-file DB per test, so no Docker or running database is needed and this story no longer depends on E0.2.

- **SQLite is the single source of truth (D8 revised)**, with event payloads stored as JSON in `TEXT` columns.
- Tooling (§3, revised):
  - Driver: **`modernc.org/sqlite`** via `database/sql`. Bulk event inserts (E6.2) use batched multi-row `INSERT`s in one transaction on the writer.
  - SQL access: **`sqlc`** generates type-safe Go from `.sql` files, with `engine: "sqlite"`. No ORMs.
  - Migrations: **`pressly/goose`** with the `sqlite3` dialect, SQL migrations in `migrations/`, embedded with `embed.FS` + `goose.SetBaseFS` so the server binary migrates itself.
- Connections: SQLite allows one writer at a time. `store.Open(path)` opens:
  - a **writer** `*sql.DB` with `SetMaxOpenConns(1)`. All writes go through it.
  - a **reader** `*sql.DB` pool for queries.
  - Pragmas on every connection (set through the DSN, e.g. `file:data/baseball.db?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)`, so new pool connections get them too): `journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout=5000`, `synchronous=NORMAL`.
  - Keep write transactions short. The runners already buffer events and flush in batches (E6.2).
- Schema conventions for every later migration (E1.6, E6.1, E8.5, E11.x, E12.1): use `STRICT` tables. `jsonb` → `TEXT` with `CHECK (json_valid(col))`; `timestamptz` → `TEXT` in RFC3339 UTC; `boolean` → `INTEGER` 0/1; enums and `char(1)` → `TEXT` with a `CHECK`; `smallint`/`bigint` → `INTEGER`. `ON CONFLICT ... DO UPDATE` and `RETURNING` work (SQLite ≥ 3.35). There is no `SELECT ... FOR UPDATE`, no advisory locks and no LISTEN/NOTIFY; rely on the single writer or an in-process mutex instead.
- Layout (§16): `migrations/` holds goose SQL files, `queries/` holds `.sql` for sqlc, and `internal/store/` holds the generated code plus hand-written batch writers and transactions.
- CI (§18) includes a **sqlc diff check**: generated code must match the committed queries.
- The first real schema arrives in E1.6 (reference data) and E6.1 (games/events). This story ships the plumbing, a trivial first migration and the shared test helper.

**Implemented 2026-11-06.** Differences from the scope below:
- **`cmd/migrate` instead of the goose CLI.** `make migrate*` runs `go run ./cmd/migrate up|down|status|create <name>`. It uses the same `store.Open` (same pragmas), the same embedded migrations and `DATABASE_PATH` from `internal/config`. The goose CLI would add drivers for every database goose supports.
- **goose `Provider` API** (`goose.NewProvider(goose.DialectSQLite3, writer, migrations.FS)`) instead of `goose.SetBaseFS`, so there is no package-level state. `(*Store).Migrations()` returns the provider for down and status.
- **The reader pool is read-only** (`_pragma=query_only(ON)`), so an accidental write through `s.R` fails instead of competing with the writer. The writer uses `_txlock=immediate`, so `WriteTx` takes the write lock at `BEGIN`.
- **sqlc runs as `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1`** (pinned in the Makefile). sqlc needs Go 1.26, and adding it as a tool dependency would raise the `go` directive. The first run compiles it, which takes a minute or two.
- **Versions** keep go.mod at `go 1.23.0`: goose v3.26.0 and `modernc.org/sqlite` v1.39.0. Newer releases need Go 1.24 or later.
- **The server always migrates on start** (no flag): `openStore` in `cmd/server`.
- **The CI `sqlc-check` step moved to E0.3**, because there is no workflow yet. The target exists.
- **The lint rule** "`internal/engine` must not import `internal/store`" is E0.3's.
- Added `queries/schema_info.sql` (`GetSchemaInfo`, `SetSchemaInfo`) so the transaction tests write real rows.

## Scope

- [x] Add goose (as a Go dependency, so `go run github.com/pressly/goose/v3/cmd/goose` works, or pin a tool version via `go tool` / `tools.go`), `modernc.org/sqlite`, and sqlc (pinned version, through `go run` or the official binary in CI).
- [x] `migrations/00001_init.sql` with goose `-- +goose Up` / `-- +goose Down` sections. For example, create a `schema_info` table. Keep it trivial and reversible.
- [x] `migrations/embed.go`: `//go:embed *.sql` into an exported `embed.FS`.
- [x] `sqlc.yaml` at the repo root: `engine: "sqlite"`, schema `migrations/`, queries `queries/`, output `internal/store/db` (package `db`), `emit_json_tags: true`, `emit_pointers_for_null_types: true`.
- [x] `queries/health.sql` with one query (`-- name: Ping :one SELECT 1;`) so generation produces code.
- [x] `internal/store`: `store.Open(ctx, path) (*Store, error)` that creates the parent directory if missing, opens the writer and reader handles with the pragmas above, and returns a `*Store` exposing generated `db.Queries` for both (e.g. `s.R` for reads, `s.W` for writes) and a `(*Store).WriteTx(ctx, func(*db.Queries) error) error` helper. Also `(*Store).Ping(ctx)`, `(*Store).Close()` and `(*Store).Migrate(ctx)` (goose up from the embedded FS).
- [x] `internal/store/storetest`: `storetest.New(t) *store.Store` that opens a DB file under `t.TempDir()`, applies all migrations, and closes it in `t.Cleanup`.
- [x] Makefile targets:
  - `migrate` / `migrate-up`, `migrate-down`, `migrate-status`, and `migrate-new name=<x>` (goose `sqlite3` against `DATABASE_PATH`, default `data/baseball.db`).
  - `sqlc` (`sqlc generate`).
  - `sqlc-check` (`sqlc diff`, or generate followed by `git diff --exit-code internal/store/db`).
  - Optional: `db-shell` (`sqlite3 $(DATABASE_PATH)`, if the CLI is installed).
- [ ] CI (E0.3 workflow): add the `sqlc-check` step to the `go` job. (Moved to E0.3: no workflow exists yet.)
- [x] `cmd/server` runs `Migrate` on start (or behind a `--migrate` flag; document the choice). This is useful for E14.3.
- [x] Add `data/` to `.gitignore`.

## Out of scope

- Reference data tables: E1.6.
- `games` and `game_events` tables: E6.1.
- Batched event writer: E6.2.

## Technical notes

- **Packages / files:** `migrations/`, `queries/`, `sqlc.yaml`, `internal/store/store.go`, `internal/store/storetest/`, `internal/store/db/` (generated; commit it).
- **Config:** `DATABASE_PATH` (E0.4). Default `data/baseball.db` in dev/test, required when `APP_ENV=prod`.
- **Gotchas:**
  - Number goose files sequentially (`00001_...`), not by timestamp, to avoid merge-order surprises across parallel branches.
  - sqlc reads the schema from the migration files. Keep `-- +goose` annotations valid SQL comments.
  - The `modernc.org/sqlite` driver registers as `"sqlite"` (not `"sqlite3"`) in `database/sql`; goose's dialect name is `sqlite3`. Do not mix them up.
  - `PRAGMA foreign_keys` is per connection and off by default, so it must be in the DSN, not run once after open.
  - Seeds are `uint64`, but SQLite `INTEGER` is a signed 64-bit value. Store `int64(seed)` (a bit-cast) and convert back with `uint64(v)` on read. Never store seeds as `REAL` or `TEXT`.
  - `internal/store` must never be imported by `internal/engine` (lint rule from E0.3).

## Acceptance criteria

- [x] With no services running, `make migrate` creates `data/baseball.db` and applies `00001_init`, `make migrate-status` shows it applied, and `make migrate-down` reverts it cleanly.
- [x] `make sqlc` generates `internal/store/db` with a `Ping` method. The generated code compiles and is committed.
- [x] Changing a `.sql` query without regenerating makes `make sqlc-check` (and CI) fail.
- [x] `store.Open` + `Ping` succeed, and `store.Open` returns a wrapped error (not a panic) when the path is not writable.
- [x] Every connection from both handles reports `journal_mode=wal` and `foreign_keys=1`. The writer handle has at most one open connection.
- [x] Migrations run idempotently: running `make migrate` twice is a no-op the second time.
- [x] `go test ./...` runs the integration test with no env vars and no Docker.

## Test plan

- Unit: none beyond compile.
- Integration (plain `go test`, no build tag or env var needed): `storetest.New(t)` opens a temp DB and migrates it; check pragmas on both handles, call `Ping`, migrate down and up again.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
