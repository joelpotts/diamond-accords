# Backup and restore (E14.4)

SQLite is the single source of truth: one database file (`DATABASE_PATH`, default `data/baseball.db`, `/data/baseball.db` in the image) in WAL mode, with `-wal` and `-shm` files beside it. This page is the runbook for backing that file up and putting it back.

| Target | |
|---|---|
| **RPO** | 24 hours with a nightly snapshot (seconds with Litestream, below) |
| **RTO** | 1 hour: a restore is a copy plus a start, and the drill below took seconds on a small database; a multi-GB season is bounded by the copy |

## What matters

The whole file. In priority order:

1. **`game_events`**: the append-only log. Box scores, stats and standings are all computed from it.
2. **`games`**, including `setup_snapshot`, `seed` and `engine_version`: with these any game can be played again exactly, by the same engine version.
3. Reference data (teams, players, attributes, abilities) and `seasons`.

The derived tables (`*_lines`, `standings`, `season_batting`, `season_pitching`) can be rebuilt from the log with `cmd/recompute-stats`, but they are in the snapshot too, so you rarely need to. A season is about 2–3 GB with indexes.

## Making a backup

```sh
deploy/scripts/backup.sh                       # ./backups/baseball-<UTC time>.db
DATABASE_PATH=/data/baseball.db BACKUP_DIR=/backups deploy/scripts/backup.sh
```

It runs `dbtool backup` (below), then prunes by the timestamp in each name: every snapshot of the last 7 days stays, and so do the **Sunday** snapshots of the last 4 weeks (`KEEP_DAILY`, `KEEP_WEEKLY`). Run it nightly (cron or a systemd timer), **between game-day slots**, and copy `BACKUP_DIR` off the host (any S3-compatible bucket: `rclone sync` or `aws s3 sync`; uploading is up to you and not part of the scripts). A backup that only exists on the disk it protects isn't one.

Also take one **before every production migration** (the server migrates on start).

### `dbtool`

`cmd/dbtool` is in the server image (`/app/dbtool`), which has no `sqlite3` and no shell.

```sh
dbtool backup [--db path] <dest>   # VACUUM INTO a new file; --db defaults to $DATABASE_PATH
dbtool check <path>                # PRAGMA integrity_check; exit 1 unless ok
```

- `backup` makes a consistent, compacted copy while the server keeps running: `VACUUM INTO` reads one snapshot of the database (including what is committed but still in the `-wal` file) and doesn't block the server's writer. It **refuses to overwrite** an existing file, writes to `<dest>.partial`, checks the result, and only then renames it, so a killed backup leaves no file that looks like a snapshot. The source is opened read-only.
- **Never copy the live `.db` file with `cp` or `rsync`.** Committed data still in the `-wal` file would be missing, or the copy torn.
- It adds read I/O and holds a read snapshot while it runs, so the WAL can't checkpoint past it: don't run it during a game-day slot on a large database. The destination needs room for a full copy.

In Docker (the volume is `dbdata`):

```sh
docker compose -f deploy/docker-compose.yml exec server /app/dbtool backup /data/backups/baseball-$(date -u +%Y%m%d-%H%M%S).db
docker compose -f deploy/docker-compose.yml cp server:/data/backups ./backups     # then off the host
```

(`backup.sh` and `restore.sh` are for a host with the database file on its disk, or a shell in the container; with Compose use the commands above and the restore recipe below.)

## Restoring

```sh
# 1. stop the server
deploy/scripts/restore.sh backups/baseball-20261120-030000.db
# 2. start the server
```

`restore.sh` refuses while the server answers on `HEALTH_URL` (default `http://localhost:8080/healthz`), checks the snapshot, asks you to type `restore` (`--yes` skips it), **moves the old `baseball.db`, `-wal` and `-shm` aside** to `baseball.db.replaced-<time>` (never deletes them, and never leaves a stale `-wal` to meet the snapshot), copies the snapshot in under another name, renames it, and checks the result.

Then:

1. **Start the server.** Migrations run on start and do nothing if the snapshot is at the current version (an older snapshot is migrated forward).
2. **Recovery resumes the games** that were `in_progress` in the snapshot, each from its last stored `seq`, and they finish. Each one's log is the one an uninterrupted run would have made.
3. Optional: `go run ./cmd/recompute-stats --all --dry-run` should say `0 would change`. Derived tables are in the same snapshot as the stat lines they come from, so they agree; recompute (without `--dry-run`) only if it reports a difference. A snapshot from before migration 00012 (E18.1, the Audit's counters and `team_lines`) always will: run `recompute-stats --all` once after it is migrated.

### The engine version

A game in the snapshot that was `in_progress` resumes by replaying its stored setup and seed to the last stored event, which only works with the engine version it was started with (`engine_version` on the game). **Restoring mid-season means deploying that version.** With another version, recovery marks the game `failed` with `engine_version_mismatch`. Finished games are unaffected.

### Restoring with Compose

The server image has no shell, so use a throwaway container on the same volume:

```sh
docker compose -f deploy/docker-compose.yml stop server
docker run --rm -v baseball-sim_dbdata:/data -v "$PWD/backups:/backups:ro" alpine sh -c '
  ts=$(date -u +%Y%m%d-%H%M%S)
  for s in "" -wal -shm; do [ -e /data/baseball.db$s ] && mv /data/baseball.db$s /data/baseball.db.replaced-$ts$s; done
  cp /backups/baseball-20261120-030000.db /data/baseball.db && chown 65532:65532 /data/baseball.db'
docker compose -f deploy/docker-compose.yml run --rm --entrypoint /app/dbtool server check /data/baseball.db
docker compose -f deploy/docker-compose.yml up -d server
```

(65532 is the image's `nonroot` user.) These Compose commands are written from the image's layout and weren't run in the drill, which used database files on the host: try them once on your stack.

## Later options

- **Litestream** streams the WAL to object storage for point-in-time recovery during a live season (RPO of seconds). It is a separate process next to the server, restoring is `litestream restore`, and then the same restart. Not set up here.
- **Cold archive:** a Parquet export per season (`make export SEASON=S1`, [export.md](../export.md)) is an analysis-friendly copy. It is **not** a restore source for the app.
- There is no replica or standby: a single SQLite file means a single server.

## Restore drill

Done on a local database, with the real scripts, a real server (`:18124`) and 2–3 live demo games (`DEMO_GAMES=3`).

| | |
|---|---|
| **Date** | 2026-11-20 |
| **Engine** | `0.8.0` (the same binary before and after) |
| **Steps** | seeded a 6-team league and started the server with 3 live games; `backup.sh` while they were playing (2 `in_progress`, 159 events stored); `kill -9` the server; deleted the database and its `-wal` and `-shm`; `restore.sh --yes <snapshot>`; started the server |
| **Backup** | under a second, 0.5 MB, `integrity ok` |
| **Restore** | under a second (the script's checks included) |
| **Recovery** | both games resumed at their last stored `seq` (117 and 42); restarted at a fast pace they both finished within 13 s, with 731 and 620 contiguous events |
| **Checks** | `recompute-stats --all --dry-run`: `2 final games checked, 0 would change`. `restore.sh` refused while the server was up, and without the typed confirmation |
| **Result** | passed |
| **Reviewed by** | not yet: a second pair of eyes should read this page and repeat the drill on the real deployment |

Repeat the drill after changing the hosting (Fly volume, Docker volume) or the database size.

## Tests

`cmd/dbtool/main_test.go`: a backup taken while a writer's transaction is open has the committed rows (some still in the `-wal`) and not the uncommitted one, passes its check, leaves no `.partial`, never overwrites a file, creates nothing when the source is missing, and `check` catches a broken page. CI runs `shellcheck` on `deploy/scripts/*.sh`.
