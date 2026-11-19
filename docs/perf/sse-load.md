# SSE load test

`make loadtest` (E5.6) builds the server and starts it on its own port and temporary database, with 15 live demo games (`DEMO_GAMES=15`, pace 1, about an event a second each). It waits until all 15 are live, then runs [`cmd/sseload`](../../cmd/sseload) against it. Each viewer holds its own HTTP/1.1 connection:
- **Live viewers** watch `/stream/live` and check every game's seq.
- **Game viewers** are spread over the games. They watch `/stream/games/{id}` and resume with `Last-Event-ID` when they reconnect.
- **Slow viewers** read the first snapshot, then nothing.

`sseload` samples `GET /admin/stats` every 5 s for the server's CPU time, peak RSS, goroutines and hub counters. It exits non-zero if a healthy viewer saw a gap or a duplicate.

```sh
make loadtest                                          # 500 Live + 100 game + 10 slow, 10 minutes
LOADTEST_DURATION=2m LOADTEST_LIVE=100 make loadtest   # a quicker run
go test ./cmd/sseload -run TestLoadSmoke               # the in-process smoke test (skipped under -short)
```

Each viewer is a connection: big runs need `ulimit -n` of a few thousand (the script raises it to 8192).

## Results

### 2026-11-10: 500 Live + 100 game + 10 slow viewers, 15 live games, 10 minutes

The environment: Apple M1 (8 cores), 16 GB, macOS, Go 1.27.3, client and server on the same machine over localhost, HTTP/1.1. There's no git commit to cite; this is the E5.6 working tree, the day E5.5 and E5.6 were built.

| Healthy viewers | Live | Game |
|---|---|---|
| connected | 500 | 100 |
| events received | 4,758,537 | 58,512 |
| **gaps / duplicates** | **0 / 0** | **0 / 0** |
| reconnects | 0 | 21 (see below) |
| keepalives | 15,204 | 2,983 |
| received | 1,172 MB (1.86 MB/s) | 40 MB (63 KB/s) |

| | |
|---|---|
| fewest games any Live viewer saw | 21: every viewer saw all 15 games, plus the games the demo started as others finished |
| time to first snapshot, p50 / p95 | 3 ms / 5 ms |
| inter-arrival per game, p50 / p95 / p99 | 0.999 s / 1.52 s / 2.51 s: the live pace itself (each event shows for its `displayMs`) |
| server CPU | 36% of one core |
| server peak RSS / heap | 95 MB / 53 MB |
| server goroutines, max / at the end | 1,244 / 234 |
| hub: events published / encodes per event | 9,711 / **2.00** (encode-once holds: one envelope and one summary per event, whatever the number of viewers) |
| hub: slow-subscriber drops / peak subscribers | 0 / 610 |
| outbound bandwidth (all viewers) | about 1.9 MB/s |

The server stayed well inside the limits (1 core, 512 MB), so no follow-up is needed.

- **Game viewers' 21 reconnects:** their games ended, and a finished game's topic is swept 2 minutes after `game_end`. Each viewer reconnected with its `Last-Event-ID` and got nothing new and nothing twice: still 0 gaps and 0 duplicates.
- **Slow viewers:** only 1 of 10 was cut off in 10 minutes. On macOS localhost the socket buffers grow to megabytes, and a Live stream sends a few KB/s, so a stalled viewer's buffers barely fill in 10 minutes.

### 2026-11-10: slow viewers with a 2 KB receive buffer, 3 minutes

`sseload`'s slow viewers now ask for a 2 KB receive buffer, so their side fills at once. This run had 100 Live, 20 game and 10 slow viewers and 15 games.

- **Healthy viewers:** 0 gaps and 0 duplicates again (312,268 Live and 3,855 game events). Every Live viewer saw all 15 games, and encodes stayed at 2.00 per event.
- **Slow viewers:** 4 of 10 were cut off within the 3 minutes. Each time it was the per-write deadline (`SSE_WRITE_TIMEOUT`, 10 s) that ended the stream, not the hub's queue: a blocked write stops the handler draining its queue before the queue (256 frames) can fill. The other 6 were still connected, because the server's send buffer, which the OS sizes, hadn't filled yet.
- **Server:** 10% of a core and 49 MB.

So a stalled viewer is cut off about 10 s after its buffers are full; how soon they fill depends on the OS. `TestStalledClientIsCutOff` (E5.5) shows the cut-off directly, with large frames.

## Re-running

Run `make loadtest` after changes to the hub, the stream handlers or the runner, and compare with the table above. A healthy viewer's gaps or duplicates fail the run outright (exit status 2). Otherwise watch for:
- CPU above 1 core;
- RSS above 512 MB;
- encodes per event other than 2.00;
- p95 time to first snapshot above 500 ms.

For a quick check, the in-process smoke test runs 50 Live and 10 game viewers against 3 synthetic games for 15 s.

Not measured yet: HTTP/2 through a proxy, where all of a browser's streams share one connection. The Compose `proxy` profile (E0.2) now provides one; a single stream through it is checked in [docs/ops/streaming.md](../ops/streaming.md), but the load test hasn't been run through it.
