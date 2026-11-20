#!/usr/bin/env bash
# Snapshot the SQLite database and prune old snapshots (E14.4). Safe to run
# while the server is up: dbtool backup uses VACUUM INTO, which reads one
# consistent snapshot. Never copy the live .db file with cp or rsync: what
# is committed but still in the -wal file would be missing or torn.
#
#   deploy/scripts/backup.sh                 # a timestamped snapshot in ./backups
#   DATABASE_PATH=/data/baseball.db BACKUP_DIR=/backups deploy/scripts/backup.sh
#
# Environment:
#   DATABASE_PATH  the database (default data/baseball.db)
#   BACKUP_DIR     where snapshots go (default ./backups)
#   KEEP_DAILY     keep every snapshot of the last N days (default 7)
#   KEEP_WEEKLY    also keep the Sunday snapshots of the last N weeks (default 4)
#   DBTOOL         the dbtool command (default: dbtool if it is on the PATH,
#                  else go run ./cmd/dbtool from the repository)
#
# Copy BACKUP_DIR off the host afterwards (docs/ops/backup-restore.md).
set -euo pipefail

db=${DATABASE_PATH:-data/baseball.db}
dir=${BACKUP_DIR:-./backups}
keep_daily=${KEEP_DAILY:-7}
keep_weekly=${KEEP_WEEKLY:-4}

if [ -z "${DBTOOL:-}" ]; then
  if command -v dbtool >/dev/null 2>&1; then
    DBTOOL=dbtool
  else
    cd "$(dirname "$0")/../.."
    DBTOOL="go run ./cmd/dbtool"
  fi
fi

stamp=$(date -u +%Y%m%d-%H%M%S)
dest="$dir/baseball-$stamp.db"
mkdir -p "$dir"
# shellcheck disable=SC2086 # DBTOOL may be a command with arguments
$DBTOOL backup --db "$db" "$dest"

# Prune by the timestamp in the name, not the file's mtime (which a copy
# changes). A snapshot older than KEEP_DAILY days stays only if it was taken
# on a Sunday and is within KEEP_WEEKLY weeks.
day_ago() { # N -> the date N days ago, as YYYYMMDD
  date -u -d "$1 days ago" +%Y%m%d 2>/dev/null || date -u -v-"$1"d +%Y%m%d
}
daily_cutoff=$(day_ago "$keep_daily")
weekly_cutoff=$(day_ago $((keep_weekly * 7)))
for f in "$dir"/baseball-????????-??????.db; do
  [ -e "$f" ] || continue
  name=${f##*/}
  day=${name#baseball-}
  day=${day%%-*}
  [ "$day" \> "$daily_cutoff" ] && continue   # recent: keep
  # A Sunday is %u = 7. date -d and date -j differ, so try both.
  weekday=$(date -u -d "$day" +%u 2>/dev/null || date -j -u -f %Y%m%d "$day" +%u)
  if [ "$weekday" = 7 ] && ! [ "$day" \< "$weekly_cutoff" ]; then
    continue                                   # a recent Sunday: keep
  fi
  rm -f -- "$f"
  echo "pruned $name"
done
