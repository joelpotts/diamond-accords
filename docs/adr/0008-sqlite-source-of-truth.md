# 0008. SQLite as the source of truth

- **Status:** Accepted (revised 2026-11-06: was PostgreSQL)
- **Date:** recorded 2026-11-10 (decided in the plan; revised 2026-11-06)
- **Plan refs:** §2 (D8), §3, §12.1–12.3; stories README working assumption 10

## Context

The game log (ADR [0003](0003-event-sourced-games.md)) plus reference data is about 1.2–1.7M events a season (§12.2). The plan first chose PostgreSQL. For a hobby project run as one instance, a database server adds setup, Docker for tests and something more to operate, for capacity this app doesn't need.

## Decision

**SQLite** is the single source of truth: one file at `DATABASE_PATH`, opened with the pure-Go `modernc.org/sqlite` driver (no CGO) through `database/sql`, in WAL mode with foreign keys on. The store (`internal/store`) has a **single writer** connection and a reader pool. JSON payloads are `TEXT` with `CHECK (json_valid(...))`. Queries are generated with sqlc, and goose migrations are embedded and applied on start. Heavy analysis uses the **Parquet export** (`cmd/export`, E6.6) with DuckDB or pandas.

## Consequences

- No database server: `make dev` and `go test ./...` need nothing running, and tests use throwaway files (`storetest.New(t)`). Docker is optional (E0.2).
- **One instance only.** One process owns the file; scaling out would need a different database (and the NATS path in ADR [0007](0007-sse-for-live-updates.md)). Accepted for v1 (assumption 12).
- All writes are serialized through one connection, so bulk event writes are batched multi-row `INSERT`s, and long reads are kept short so WAL checkpoints can run.
- No `jsonb`, partitioning or materialized views: summary tables are rebuilt from the log (E12.1).
- Backups are file snapshots (`VACUUM INTO`, E14.4). The file lives on a persistent volume, never a Docker Desktop bind mount (WAL locking).
- A static, CGO-free binary (ADR [0009](0009-modular-monolith.md)).

## Alternatives considered

- **PostgreSQL** (the original choice): concurrent writers, `jsonb`, partitions, multiple instances. Revisit if more than one server instance is ever needed.
- **SQLite via CGO (`mattn/go-sqlite3`):** faster in places, but needs a C toolchain and breaks the static build.
- **Files of events per game:** no queries, no transactions.
