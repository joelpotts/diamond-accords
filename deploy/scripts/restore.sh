#!/usr/bin/env bash
# Put a snapshot in place as the database (E14.4). Run it with the server
# stopped: it refuses to run while the server answers, and asks you to type
# "restore" first (--yes skips the question, for scripts).
#
#   deploy/scripts/restore.sh backups/baseball-20261120-030000.db
#
# The current database is moved aside, never deleted: to
# <DATABASE_PATH>.replaced-<time> (with its -wal and -shm files, which
# belong to it and must not meet the snapshot).
#
# Environment:
#   DATABASE_PATH  the database to replace (default data/baseball.db)
#   HEALTH_URL     what to ask whether the server is up (default
#                  http://localhost:8080/healthz)
#   DBTOOL         as for backup.sh
set -euo pipefail

yes=false
if [ "${1:-}" = "--yes" ]; then yes=true; shift; fi
if [ $# -ne 1 ]; then
  echo "usage: $0 [--yes] <snapshot.db>" >&2
  exit 2
fi
snap=$1
db=${DATABASE_PATH:-data/baseball.db}
health=${HEALTH_URL:-http://localhost:8080/healthz}

if [ -z "${DBTOOL:-}" ]; then
  if command -v dbtool >/dev/null 2>&1; then
    DBTOOL=dbtool
  else
    snap=$(cd "$(dirname "$snap")" && pwd)/$(basename "$snap")
    case $db in /*) ;; *) db=$PWD/$db ;; esac
    cd "$(dirname "$0")/../.."
    DBTOOL="go run ./cmd/dbtool"
  fi
fi

if [ ! -f "$snap" ]; then
  echo "restore: $snap isn't a file" >&2
  exit 1
fi
if command -v curl >/dev/null 2>&1 && curl -fsS -m 2 -o /dev/null "$health" 2>/dev/null; then
  echo "restore: the server is answering at $health. Stop it first." >&2
  exit 1
fi

echo "snapshot: $snap"
echo "database: $db (will be moved aside)"
# shellcheck disable=SC2086 # DBTOOL may be a command with arguments
$DBTOOL check "$snap"

if [ "$yes" != true ]; then
  printf 'Type "restore" to replace the database: '
  read -r answer
  if [ "$answer" != restore ]; then
    echo "restore: not confirmed; nothing changed" >&2
    exit 1
  fi
fi

mkdir -p "$(dirname "$db")"
aside="$db.replaced-$(date -u +%Y%m%d-%H%M%S)"
for suffix in "" -wal -shm; do
  if [ -e "$db$suffix" ]; then
    mv -- "$db$suffix" "$aside$suffix"
  fi
done
[ -e "$aside" ] && echo "moved the old database to $aside"

# Copied under another name and renamed, so a failed copy leaves no database.
cp -- "$snap" "$db.restoring"
mv -- "$db.restoring" "$db"
# shellcheck disable=SC2086
$DBTOOL check "$db"
echo "restored. Start the server: games left in progress resume by recovery."
