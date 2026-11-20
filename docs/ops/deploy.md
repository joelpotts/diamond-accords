# Deploying: one binary, one image (E14.3)

Production is one process: a Go binary that serves the Vue app, the REST API and the SSE streams, plus a persistent volume for the SQLite database. No Node, no database service, no proxy needed (a TLS-terminating proxy is still advised: [streaming.md](streaming.md)).

## Build

```sh
make build            # npm ci, npm run build-only, then bin/server with the app built in
bin/server            # needs DATABASE_PATH and ADMIN_TOKEN (APP_ENV=prod), nothing else
```

`make build` also builds every other command into `bin/`. The app is embedded with `-tags embedspa` (`web/embed.go`, `//go:embed all:dist`). Without the tag the FS is empty (`web/embed_stub.go`), so `go build ./...` and `go test ./...` need no frontend build, and `/` says where to get one.

The image:

```sh
docker build -f deploy/Dockerfile -t baseball-sim .       # --build-arg VERSION=$(git describe) to stamp it
docker run -p 8080:8080 -v baseball-data:/data -e ADMIN_TOKEN=... baseball-sim
```

Three stages: `node:22-alpine` builds `web/dist`; `golang:1.23` builds the static binary (`CGO_ENABLED=0`; the SQLite driver is pure Go); `distroless/static` runs it as `nonroot` with no shell. `/data` is the volume and is writable by that user. `deploy/Dockerfile.server` is the server alone, for the dev Compose stack behind Vite.

**`config/` and `content/` are copied into the image, not embedded.** The server reads them as directories at start (YAML validated on load, narration hot-reload in dev), and a content change is then a new image, with nothing else to rebuild. `CONTENT_DIR`, `SIM_CONFIG_PATH` and `RATINGS_CONFIG_PATH` can point elsewhere (a mounted volume). So the artifact is the image, not the bare binary: copy `config/` and `content/` next to `bin/server` if you run it without Docker.

## What the server does at `/`

| Request | Answer |
|---|---|
| a file in `dist` (`/favicon.ico`, `/assets/index-<hash>.js`) | the file; `/assets/*` with `Cache-Control: public, max-age=31536000, immutable`, others `public, max-age=3600` |
| `/`, `/games/abc`, `/schedule`, any path with no file and no extension | `index.html` (`Cache-Control: no-cache`): the app's own router takes over |
| a missing file (`/assets/nope.js`, `/x.png`, `/assets/`) | 404, never `index.html`, so a stale script URL fails loudly |
| `/api/...`, `/metrics`, `/debug/...` | the API's JSON 404 when no route matches; never the app |
| `/healthz`, `/readyz`, `/api/v1/...` | their handlers: the app is registered last and only answers `GET` |

Every app response carries `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin` and `Content-Security-Policy: default-src 'self'; connect-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'`. The app uses relative URLs (`/api/v1/...`), so one build works behind any host. Brotli or gzip are the proxy's job (and must skip `text/event-stream`).

## Trying a production build without rebuilding the binary

`SPA_DIR=web/dist bin/server` (or a plain `go run ./cmd/server`) serves `web/dist` from disk. The startup line says where the app came from (`web_app`: `embedded`, `dir ...` or `none`).

## Checking it

```sh
PROD_URL=http://localhost:8080 npm --prefix web run test:e2e:prod
```

A Playwright run against the real server: the app loads under its CSP with no console errors, a `snapshot` arrives on the live stream, deep links return the app and missing files and API paths are 404. CI builds the image, checks it is under 50 MB and non-root, runs it and runs this.

See also [shutdown.md](shutdown.md) for stopping it, and `backup-restore.md` (E14.4, in this directory once merged) for the volume.
