# Streaming in production

The Live Board and game pages use Server-Sent Events (`/api/v1/stream/live`, `/api/v1/stream/games/{id}`, see [live-stream.md](../live-stream.md)). A stream is one long response, and default server and proxy settings break those in several ways. This is what the server does, and what a proxy in front of it must do (E5.5).

## The server

`api.NewHTTPServer` sets the timeouts:

| Setting | Value | Effect on streams |
|---|---|---|
| `ReadHeaderTimeout` | 10 s | none |
| `ReadTimeout` | 30 s | none: net/http clears the read deadline before it starts watching for the client to go away |
| `WriteTimeout` | 30 s | none: the stream route lifts it, and every write to a stream sets its own deadline of `SSE_WRITE_TIMEOUT` instead |
| `IdleTimeout` | 120 s | between requests on a kept-alive connection |

- **Normal requests:** they keep the 30 s write deadline.
- **Clients that stop reading:** once the socket buffers fill, the next stream write blocks and is cut off after `SSE_WRITE_TIMEOUT` (10 s), and the handler returns.
- **Viewers that fall behind:** a viewer whose hub queue fills (`HUB_SUBSCRIBER_BUFFER` frames) is dropped by the hub. Either way the browser reconnects 3 s later (`retry: 3000`).

**Shutdown:** `http.Server.Shutdown` waits for requests to finish, and streams never do, so `cmd/server` registers `hub.Close` to run when shutdown starts. Every stream gets a `: shutdown` comment and ends, and shutdown takes well under a second with open streams.

**Compression:** there's none in the server. Don't add any middleware that compresses `text/event-stream`: it would buffer the frames.

Settings: `SSE_KEEPALIVE` (20s), `SSE_WRITE_TIMEOUT` (10s), `SSE_REPLAY_LIMIT` (1000), `HUB_SUBSCRIBER_BUFFER` (256), `HUB_RING_SIZE` (500), `TLS_CERT_FILE` / `TLS_KEY_FILE` (see the README's table).

## HTTP/2

Over HTTP/1.1 a browser allows about six connections per host, shared by all its tabs, and each open stream holds one. **Production must serve HTTP/2**, where all of a browser's streams share one connection. Either:
- **A reverse proxy terminates TLS** (Caddy or nginx, below) and talks HTTP/1.1 to the server.
- **The server serves TLS itself:** set `TLS_CERT_FILE` and `TLS_KEY_FILE`, and Go enables HTTP/2 automatically.

## Reverse proxy

The proxy must:
- not buffer responses;
- not compress event streams;
- keep long-lived responses open;
- speak HTTP/2 to browsers.

Samples:
- **[deploy/Caddyfile](../../deploy/Caddyfile):** `reverse_proxy server:8080 { flush_interval -1 }`, with automatic TLS and HTTP/2.
- **[deploy/nginx.conf.example](../../deploy/nginx.conf.example):** `http2 on`, `proxy_buffering off`, `proxy_cache off`, `proxy_read_timeout 1h`, `proxy_http_version 1.1`, `proxy_set_header Connection ""`, `gzip off`.

The server also sends `X-Accel-Buffering: no` on streams, which turns nginx buffering off for them even if a config forgets.

Locally, the Compose `proxy` profile runs the Caddyfile in front of the server container on https://localhost, with Caddy's local certificate (`curl -k`, or trust it with `caddy trust`):

```sh
docker compose -f deploy/docker-compose.yml --profile proxy up -d
curl -skN --http2 -w '\n%{http_version} %{time_starttransfer}s\n' -m 5 https://localhost/api/v1/stream/live
```

Checked 2026-11-10: HTTP/2, the `snapshot` after 8 ms, then events as they happen.

## Checking a deployment

```sh
# Events arrive as they happen (the snapshot within a moment), over HTTP/2:
curl -N --http2 -v https://example.com/api/v1/stream/live 2>&1 | grep -E '^< HTTP/|^event:'

# A game's stream resumes from a seq:
curl -N -H 'Last-Event-ID: 120' https://example.com/api/v1/stream/games/<id>
```

`< HTTP/2 200` shows HTTP/2. If the `snapshot` takes seconds, or events arrive in bursts, something is buffering. For load numbers, see [perf/sse-load.md](../perf/sse-load.md).
