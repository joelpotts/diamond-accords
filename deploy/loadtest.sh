#!/usr/bin/env bash
# make loadtest (E5.6): a server with 15 live games (demo mode) on its own
# port and temporary database, then sseload against it. Prints sseload's
# summary; exits non-zero if healthy viewers lost or repeated events.
#
# Tune with LOADTEST_DURATION (10m), LOADTEST_LIVE (500), LOADTEST_GAME
# (100), LOADTEST_SLOW (10), LOADTEST_GAMES (15), LOADTEST_PORT (18300).
set -euo pipefail
cd "$(dirname "$0")/.."

duration=${LOADTEST_DURATION:-10m}
live=${LOADTEST_LIVE:-500}
game=${LOADTEST_GAME:-100}
slow=${LOADTEST_SLOW:-10}
games=${LOADTEST_GAMES:-15}
port=${LOADTEST_PORT:-18300}

dir=$(mktemp -d)
pid=
cleanup() {
	if [ -n "$pid" ]; then kill -INT "$pid" 2>/dev/null && wait "$pid" 2>/dev/null || true; fi
	rm -rf "$dir"
}
trap cleanup EXIT

# One connection per viewer: raise the open-file limit.
ulimit -n 8192 2>/dev/null || echo "loadtest: couldn't raise ulimit -n (now $(ulimit -n)); big runs may fail to connect" >&2

echo "loadtest: building"
go build -o "$dir/server" ./cmd/server
go build -o "$dir/seed" ./cmd/seed
go build -o "$dir/sseload" ./cmd/sseload
DATABASE_PATH="$dir/load.db" "$dir/seed" --seed 1 --teams 30 --leagues 2 --divisions 3 >/dev/null 2>&1

echo "loadtest: starting a server with $games live games on :$port"
DATABASE_PATH="$dir/load.db" ADMIN_TOKEN=loadtest HTTP_ADDR=":$port" DEMO_GAMES="$games" DEMO_PACE=1 \
	MAX_CONCURRENT_GAMES=$((games + 10)) LOG_LEVEL=warn "$dir/server" >"$dir/server.log" 2>&1 &
pid=$!
for _ in $(seq 1 100); do
	curl -sf "localhost:$port/healthz" >/dev/null && break
	sleep 0.2
done

"$dir/sseload" --base-url "http://localhost:$port" --live "$live" --game "$game" --slow "$slow" \
	--duration "$duration" --admin-token loadtest --min-games "$games" --wait 3m
