# E14.5 — Admin auth hardening

| Field | Value |
|---|---|
| **Epic** | E14 — Ops & Hardening |
| **Milestone** | M4 |
| **Points** | 2 |
| **Depends on** | E0.7, E0.4, E7.7, E7.10, E14.1, E11.7 |
| **Blocks** | — |
| **Plan refs** | §1 (Out of scope: auth beyond admin token), §5.2 (hidden attributes admin-only), §14, §15.1 (`/admin`), §18 (pprof behind admin auth) |
| **Area** | backend + frontend |
| **Status** | To do |

## User story

As the operator, I want the admin bearer token checked safely and applied to every admin, hidden-attribute and profiling route, with the token never leaking into logs or URLs, so that the single-token admin model is safe to run on the public internet.

## Context

v1 has no user accounts: "authentication beyond a simple admin token" is out of scope (§1), and viewers are spectators (README working assumption #5). §14: "Admin routes require `Authorization: Bearer <ADMIN_TOKEN>`." §18: "`pprof` behind admin auth." Hidden attributes are admin-only (§5.2, README assumption #2), served by `GET /api/v1/admin/players/{id}/attributes`.

E0.7 added a simple `ADMIN_TOKEN` middleware so M2 admin endpoints work (exhibition launcher [E7.7](E7-07-admin-exhibition-launcher.md), [E3.5](E3-05-exhibition-game-endpoint.md)). This story hardens it.

Admin routes (§14):

| Method | Path |
|---|---|
| POST | `/api/v1/admin/seasons` |
| POST | `/api/v1/admin/seasons/{id}/start` · `/pause` · `/resume` |
| POST | `/api/v1/admin/games/{id}/run?mode=live\|fast` |
| POST | `/api/v1/admin/exhibition` |
| GET | `/api/v1/admin/players/{id}/attributes` |
| GET | `/debug/pprof/*` (§18, registered in [E14.1](E14-01-metrics-dashboards.md)) |

## Scope

- [ ] Backend middleware `internal/api/middleware_admin.go`:
  - Parse `Authorization: Bearer <token>` (case-insensitive scheme, single space, trimmed).
  - Compare with `crypto/subtle.ConstantTimeCompare` on **SHA-256 digests** of the presented and configured token (equal length, no length leak).
  - Missing/invalid token returns `401` with `WWW-Authenticate: Bearer realm="admin"` and E0.7 error JSON `{"error":{"code":"unauthorized","message":"admin token required"}}`. The response never says which part was wrong.
  - Accept the token only in the header, **never** from a query string or cookie.
- [ ] Config (E0.4): `ADMIN_TOKEN` (required for admin routes) and optional `ADMIN_TOKEN_NEXT` (accepted too, for zero-downtime rotation). On startup:
  - Empty `ADMIN_TOKEN`: admin routes respond `503 admin_disabled` (fail closed, never open).
  - Token shorter than 32 chars: refuse to start when `ENV=production`, warn otherwise.
- [ ] Route coverage: apply the middleware by **prefix** (`/api/v1/admin/` and `/debug/pprof/`), wrapping a sub-mux, so new admin routes are protected by default. Add a test that walks every registered pattern starting with those prefixes and asserts 401 without the token.
- [ ] Failed-attempt throttling: per-client-IP token bucket (e.g. 10 failures/min, then `429` for 1 min). Use `X-Forwarded-For` only when `TRUST_PROXY=true`.
- [ ] No token in logs: the access-log middleware redacts the `Authorization` header. The slog `ReplaceAttr` redacts any attribute named `authorization`/`token`/`admin_token`. Config dump at startup prints `ADMIN_TOKEN=<redacted len=N>`. Add a test capturing log output for an authenticated request and asserting the token string is absent.
- [ ] Audit log line per admin action: `slog.Info("admin_action", "route", pattern, "method", m, "remote", ip, "status", code)` (no token, no body secrets).
- [ ] Frontend `/admin` view (builds on [E7.7](E7-07-admin-exhibition-launcher.md) and the [E7.10](E7-10-app-shell-and-api-client.md) API client):
  - Token entry form (password input). The token is stored in `sessionStorage` by default, with an opt-in "remember on this device" option (`localStorage`). There is a "Sign out" action that clears it.
  - The API client attaches `Authorization: Bearer` **only** to `/api/v1/admin/*` requests, never to public or SSE requests, and never puts the token in URLs.
  - On `401`, clear the stored token and re-prompt. On `429`, show "too many attempts".
  - Admin nav entry visible only when a token is stored (cosmetic; the server enforces).

## Out of scope

- User accounts, OAuth/OIDC, roles, CSRF tokens (bearer header auth is not cookie-based, so CSRF does not apply).
- TLS (proxy, [E5.5](E5-05-streaming-server-config.md)). Note in docs that the token must only travel over HTTPS in production.
- Securing `/metrics` (handled via `METRICS_ADDR` internal listener in [E14.1](E14-01-metrics-dashboards.md)).

## Technical notes

- **Packages / files:** `internal/api/middleware_admin.go`, `internal/api/ratelimit.go`, `internal/config`, `internal/log` (redaction), `web/src/api/client.ts`, `web/src/stores/adminAuth.ts`, `web/src/views/AdminView.vue`.
- **Interfaces:**
  ```go
  func AdminAuth(cfg AdminConfig, limiter *FailLimiter, next http.Handler) http.Handler
  type AdminConfig struct{ TokenHash, NextTokenHash [32]byte; Enabled bool }
  ```
  Hash the tokens once at startup. Do not keep the raw token in long-lived structs beyond config parsing.
- **Gotcha:** `ConstantTimeCompare` returns 0 immediately for different-length inputs. Hashing first avoids leaking the token length.
- **Gotcha:** browser `EventSource` cannot set headers. That is fine because streams are public. Do not add admin-only SSE without a different mechanism.

## Acceptance criteria

- [ ] Every route under `/api/v1/admin/` and `/debug/pprof/` returns 401 without a token, 401 with a wrong token, and 2xx with the correct token (route-walk test).
- [ ] `ADMIN_TOKEN_NEXT` is also accepted. Removing it after rotation rejects it.
- [ ] With `ADMIN_TOKEN` unset, admin routes return 503 `admin_disabled`, and public routes still work.
- [ ] `?token=...` in the query string is ignored (still 401).
- [ ] 11 failed attempts from one IP within a minute produce 429. A correct token from another IP still succeeds.
- [ ] Log-capture test: the token value never appears in any log line, including startup config, access log and error logs.
- [ ] Hidden attributes: `GET /api/v1/admin/players/{id}/attributes` requires the token, and no public endpoint returns hidden attributes (existing DTO tests stay green).
- [ ] Frontend: Vitest tests show the client adds the header only for admin URLs, a 401 clears the stored token, and the token is never in `window.location`. A Playwright test enters the token on `/admin` and launches an exhibition game.

## Test plan

- Go handler tests for middleware, limiter, config validation, route walk and log redaction.
- Vitest for `client.ts` and `adminAuth` store. Playwright admin flow against the dev stack.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
