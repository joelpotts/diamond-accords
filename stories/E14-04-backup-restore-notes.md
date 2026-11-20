# E14.4 — Backup/restore notes

| Field | Value |
|---|---|
| **Epic** | E14 — Ops & Hardening |
| **Milestone** | M4 |
| **Points** | 1 |
| **Depends on** | E6.1, E6.4, E6.6, E3.4 |
| **Blocks** | — |
| **Plan refs** | §10.4, §12.1, §12.2, §12.3, §18, D3, D8, D10 |
| **Area** | infra / docs |
| **Status** | Done |

## User story

As an operator, I want a short, tested backup and restore runbook for the SQLite database file, so that a season's data (and in-flight games) survive a lost disk or a bad migration.

## Context

**Revised 2026-11-20 (implemented):** how the code differs from the text below. The runbook, with the drill record: [docs/ops/backup-restore.md](../docs/ops/backup-restore.md).
- **`dbtool backup`** writes to `<dest>.partial`, runs `integrity_check` on it and renames it, so a killed backup never leaves a file that looks like a snapshot; the source is opened read-only. `dbtool` is in the server image (`/app/dbtool`).
- **Scripts** prune by the timestamp in the file name (every snapshot of 7 days, plus Sunday ones for 4 weeks), not by mtime. `restore.sh` moves the old database and its `-wal` and `-shm` aside (`.replaced-<time>`) instead of leaving them where a stale `-wal` could meet the snapshot; it also refuses while `HEALTH_URL` answers. The Compose recipe in the doc is for the distroless image (a throwaway container on the volume) and was **not run**; the scripts are for a host with the file on disk.
- **CI** runs `shellcheck deploy/scripts/*.sh`. shellcheck isn't installed here, so I could only check syntax with `bash -n` and exercise the scripts (retention on fabricated files, both refusals, the drill).
- **Drill** done 2026-11-20 on a local database: backup mid-game, `kill -9`, delete the files, restore, restart: both in-progress games resumed and finished, `recompute-stats --dry-run` reported no changes.
- **Not done:** "reviewed by one other team member" (the AC stays unticked), and the Compose volume drill.

SQLite is the single source of truth (D8, revised): one database file (`DATABASE_PATH`) in WAL mode, with `-wal` and `-shm` side files next to it. The append-only `game_events` log is the most valuable data: stats are always recomputable from it (`cmd/recompute-stats`, §12.3, [E6.3](E6-03-box-score-from-events.md)). Games record `seed`, `engine_version` and `setup_snapshot` (D10), so any game can be re-simulated exactly with the same engine version. Volume: ~2–3 GB per season including indexes (§12.2). Hosting assumption: a single VPS/container with the DB file on a persistent volume (README working assumption #8).

**Revised 2026-11-06:** storage moved from PostgreSQL to SQLite (README working assumption 10). `pg_dump`/`pg_restore`, WAL archiving, pgBackRest and managed-Postgres PITR are replaced by `VACUUM INTO` snapshots of the DB file, with Litestream as an optional later step for continuous replication. Materialized views no longer exist; the season summary tables are rebuilt by `RecomputeSeasonTotals` ([E12.1](E12-01-standings-leaders-queries.md)). The story no longer depends on E0.2 (Docker Compose), since the drill can run on a plain local DB file.

Restore interplay with recovery (§10.4, [E3.4](E3-04-crash-recovery.md)): after a restore, any game in `in_progress` resumes from its last persisted `seq` via deterministic fast-forward. That works only if the running engine version equals the game's `engine_version`.

## Scope

- [x] `docs/ops/backup-restore.md` covering:
  - **What to back up:** the whole DB file. Priority: `game_events`, `games` (incl. `setup_snapshot`, `seed`, `engine_version`), reference data, `seasons`. Derived tables (`*_lines`, `standings`, `season_batting`, `season_pitching`) are rebuildable.
  - **How:** `VACUUM INTO '<dest>.db'` produces a consistent, compacted copy while the server keeps running (it reads a snapshot and does not block the writer for long). Nightly, with 7 daily + 4 weekly retention, copied off-host (e.g. S3-compatible bucket). Never copy the live `.db` file with `cp`/`rsync`: committed data still in the `-wal` file would be missing or torn.
  - **Optional later:** Litestream streaming the WAL to object storage for point-in-time recovery during a live season.
  - **Cold archive:** Parquet export per season ([E6.6](E6-06-parquet-export.md)) as an additional analysis-friendly archive (not a restore source for the app).
  - **Targets:** RPO ≤ 24 h with nightly snapshots (seconds with Litestream), RTO ≤ 1 h.
  - **Restore procedure:** stop server -> move the old `baseball.db`, `baseball.db-wal` and `baseball.db-shm` aside -> copy the snapshot to `DATABASE_PATH` -> `PRAGMA integrity_check` -> start server (migrations run on start, no-op if at head) -> optional `cmd/recompute-stats --season <id> --dry-run` to verify derived data -> recovery resumes `in_progress` games.
  - **Engine version caveat:** restoring mid-season requires deploying the same `engine_version` as in-progress games. Otherwise recovery (E3.4) marks them `failed` with `engine_version_mismatch`.
  - **Before migrations:** take an on-demand snapshot before every production migration.
- [x] A small Go command `cmd/dbtool` with `backup <dest>` (runs `VACUUM INTO`; refuses to overwrite an existing file) and `check <path>` (runs `PRAGMA integrity_check`). It works inside the distroless image, which has no `sqlite3` CLI.
- [x] `deploy/scripts/backup.sh` (calls `dbtool backup` with a timestamped filename + retention prune) and `deploy/scripts/restore.sh` (with a confirmation prompt; refuses to run while the server is up), both parameterized by `DATABASE_PATH`.
- [x] Perform one restore drill on a local DB file (or the Compose volume) and record the date, duration and result in the doc.

## Out of scope

- Automating off-host upload with a specific cloud provider (document only).
- Setting up Litestream (documented as an option only).
- High availability / replicas. A single SQLite file means a single instance; multi-instance hosting would need a DB change.
- Exports for analysis ([E6.6](E6-06-parquet-export.md)).

## Technical notes

- **Files:** `docs/ops/backup-restore.md`, `cmd/dbtool/`, `deploy/scripts/backup.sh`, `deploy/scripts/restore.sh`.
- **Gotcha:** `VACUUM INTO` of a multi-GB file while games run is consistent but adds I/O and briefly holds a read snapshot (the WAL cannot checkpoint past it). Schedule it between game-day slots (each slot leaves ~45 min of buffer, §13.1).
- **Gotcha:** the destination must be on a filesystem with enough free space for a full copy. `VACUUM INTO` fails if the destination file exists.
- **Gotcha:** after restore, the season summary tables match the restored stat lines because both were in the same snapshot. Run `RecomputeSeasonTotals` only if the dry-run reports a difference.

## Acceptance criteria

- [x] `backup.sh` produces a snapshot of the dev database that passes `dbtool check`. `restore.sh` puts it in place, and the server starts against it.
- [x] Drill: back up mid-game, delete the DB file (and its `-wal`/`-shm`), restore, restart. The in-progress game resumes via recovery and finishes. `recompute-stats --dry-run` reports no differences for final games.
- [ ] The runbook is reviewed by one other team member, and the drill result is recorded in the doc. (Recorded; not yet reviewed.)

## Test plan

- Integration test for `dbtool backup`: write rows to a temp DB, back it up while a writer transaction is active, open the snapshot and compare row counts.
- Manual drill as described (recorded in the doc). Shell scripts pass `shellcheck` in CI.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
