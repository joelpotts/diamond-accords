# E7.10 — App shell, navigation, API client & shared types *(added)*

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E0.1, E0.7, E2.5, E5.2 |
| **Blocks** | E7.1, E7.1a, E7.1b, E7.2, E7.3, E7.4, E7.5, E7.6, E7.7, E7.9, E12.2, E12.3, E12.4, E9.5, E11.7, E14.3, E14.5 |
| **Plan refs** | §3 (Frontend), §7.1, §11.4, §14, §15.1, §15.2, §16 |
| **Area** | frontend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: the nav gains Offseason and History links (E23.1, E23.2) and the footer shows the current sky colour as text (E23.3).

## User story

As a frontend developer, I want a working app shell with routes, layout, a typed REST client and shared event types so that every view story can plug into one consistent foundation.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below.
- **Types already existed:**
  - `src/types/events.ts` is generated from Go (`go generate ./internal/engine/events`, since E2.5), not hand-written. Its names win over the sketch below: `StateSnapshot` (not `GameStateSnapshot`, and it has `pitchCount`), `EngineEvent` (a union narrowed on `type`) and the generic envelope.
  - `src/types/liveSummary.ts` came with E5.2.
  - Both were already contract-tested against Go output: `docs/examples/events-sample.ndjson` and `internal/realtime/testdata/summary/*.json`.
- **No E7.0 fixture:** `web/fixtures/streams/three-games.ndjson` doesn't exist yet (E7.0 isn't built), so no new contract test or runtime guard was added. The existing tests check the Go-produced fixtures against the typed samples.
- **`src/types/api.ts`** is hand-written, with a TODO to switch to generation; there is no `api/openapi.yaml`. Besides the DTOs, it has `GameStreamSnapshot` (the E5.4 snapshot) and `ApiErrorBody`.
- **`ApiError` codes beyond `http_<status>`:**
  - `network_error`, status 0: fetch failed.
  - `invalid_response`: a 2xx whose body isn't JSON.
  - The caller's own `AbortError` is rethrown as is.
  - A 404 from `/api/v1/games/nope` is `not_found` today from the router's no-route 404; E6.7 will make it the game's own.
- **Tailwind CSS v4** (`@tailwindcss/vite` plugin, `@import 'tailwindcss'`), not v3 with a config file. The create-vue demo components, views, store and CSS were removed.
- **Router:**
  - The route names are `live-board`, `game`, `game-replay`, `schedule`, `standings`, `team`, `player`, `leaders`, `admin` and `not-found`.
  - `:id` routes pass the id as a prop.
  - Each route sets the page title ("Standings · Baseball Sim") from `meta.title`.
  - `createAppRouter(history)` lets tests use memory history.
- **Placeholder views** each use a shared `PagePlaceholder` component that names the story building the real view. Later stories replace the view file, keeping the route.
- **Formatting:** `inningLabel` also accepts the Live summary's `'T'`/`'B'` and says "Bottom" for the bottom half. `avg` of `NaN` (no at-bats) is `".---"`.
- **Query keys:** `qk` also has `player`, `gameEvents`, `schedule`, `leaders` and `runners`. Keys nest: `qk.boxscore(id)` starts with `qk.game(id)`.
- **Playwright** runs against the Vite dev server on port 5179 (Chromium only). CI installs the browser and runs `npm run test:e2e` in the `web` job, whose timeout went from 10 to 15 minutes. The phone-width test checks there's no horizontal scroll at 360 px.
- **Proxy:** the Vite proxy uses `changeOrigin`. It was checked against the Go server: REST, the JSON 404, an admin POST, and `curl -N` on `/api/v1/stream/live` through the Vite port.

[E0.1](E0-01-monorepo-scaffold.md) creates `web/` with `create-vue` (TS, Router, Pinia, Vitest). This story turns it into the app skeleton the other E7/E12 stories build on.

**Stack (§3):** Vue 3 Composition API + `<script setup>`, TypeScript, Vite, Vue Router 4, Pinia (live game stores), TanStack Query for Vue (REST caching), Tailwind CSS (PrimeVue or Naive UI optional for tables/tabs), Apache ECharts via `vue-echarts`, hand-built SVG for field graphics, Vitest + Vue Test Utils, Playwright for E2E.

**Routes (§15.1):**

| Route | View | Built in |
|---|---|---|
| `/` | Live Board | [E7.1b](E7-01b-live-board-page.md) |
| `/games/:id` | Live Game | [E7.9](E7-09-live-game-page.md) |
| `/games/:id/replay` | Replay | [E7.8](E7-08-replay-mode.md) |
| `/schedule` | Schedule | [E12.3](E12-03-schedule-standings-leaders-views.md) |
| `/standings` | Standings | E12.3 |
| `/teams/:id` | Team | [E12.4](E12-04-team-player-pages.md) |
| `/players/:id` | Player | E12.4 |
| `/leaders` | Leaders | E12.3 |
| `/admin` | Admin | [E7.7](E7-07-admin-exhibition-launcher.md) |

**REST (§14):** base path `/api/v1`, JSON, admin routes require `Authorization: Bearer <ADMIN_TOKEN>`. Error format: `{ "error": { "code": "not_found", "message": "…" } }` ([E0.7](E0-07-http-server-skeleton.md)). Pagination is cursor-based on `seq` for events and `limit/offset` elsewhere.

**Shared types (§15.2):** "Types generated from OpenAPI (`openapi-typescript`) and hand-written `events.ts` (full envelope) and `liveSummary.ts` (Live stream summary) mirroring the Go types." The Go sources of truth are the E2.5 envelope and the E5.2 `Summary`.

## Scope

- [ ] Add Tailwind CSS, `@tanstack/vue-query` and Playwright (config + one smoke test) if E0.1 did not.
- [ ] `web/src/router/index.ts` with every route above. Views lazy-loaded (`() => import(...)`), with placeholder views for routes owned by later stories, plus a catch-all `NotFoundView`.
- [ ] `web/src/layouts/AppLayout.vue`: header with app name and nav links (Live, Schedule, Standings, Leaders, Admin), `<RouterView>` main area, and a slot in the header for a connection-status indicator. Responsive: the nav collapses to a menu button below the `md` breakpoint. There is a skip-to-content link, and the active link has `aria-current="page"`.
- [ ] `web/src/api/client.ts`: `apiGet<T>(path, params?)`, `apiPost<T>(path, body?, {admin?})` using `fetch`, base URL `/api/v1`, query-string building that skips empty params, and JSON parsing. Non-2xx responses throw `ApiError { status, code, message }` parsed from the E0.7 error body (falling back to `code: "http_<status>"`). It injects the admin bearer token from `web/src/api/adminToken.ts` (sessionStorage, wrapped in try/catch).
- [ ] `web/src/api/queryClient.ts`: `VueQueryPlugin` setup (`staleTime` 30 s, `retry` 1 except on 4xx, `refetchOnWindowFocus` false) and a query-key factory `qk.teams()`, `qk.team(id)`, `qk.game(id)`, `qk.boxscore(id)`, `qk.standings(seasonId)` and so on.
- [ ] `web/src/types/events.ts`: `Envelope<P>`, `GameStateSnapshot`, `Half`, `EventType` union (catalog §7.2), `Importance = 0|1|2|3`, and the payload interfaces needed by E7 (pitch, ball_in_play, hit, home_run, out, strikeout, walk, run_scored, inning_start/end, game_start/end, custom).
- [ ] `web/src/types/liveSummary.ts`: `LiveSummary` and the live `snapshot`/`game_start`/`game_end`/`slot` data types documented by [E7.0](E7-00-mock-sse-fixture-server.md) / [E5.3](E5-03-live-stream-endpoint.md).
- [ ] `web/src/types/api.ts`: if an OpenAPI spec exists (`api/openapi.yaml`), generate it with `npm run gen:api` (`openapi-typescript`) and commit the output. Otherwise hand-write the DTOs needed so far and add a TODO to switch to generation.
- [ ] `vite.config.ts` dev proxy: `/api` → `process.env.VITE_API_TARGET ?? 'http://localhost:8080'`, so the same app runs against the Go server or the mock (`:8090`).
- [ ] Shared formatting helpers in `web/src/utils/format.ts`: `ordinal(6) → "6th"`, `inningLabel(6,'top') → "Top 6th"`, `avg(.2456) → ".246"`, `ip(outs) → "6.1"`.

## Out of scope

- SSE wrapper and stores: [E7.1](E7-01-sse-wrapper-and-use-game-stream.md), [E7.1a](E7-01a-use-live-stream-and-live-board-store.md).
- Embedding `dist/` in the Go binary: [E14.3](E14-03-embedded-spa-binary.md).
- Real admin authentication: [E14.5](E14-05-admin-auth.md).

## Technical notes

- **Types to mirror (keep in sync with Go; add a comment pointing at the Go file):**
  ```ts
  export type Half = 'top' | 'bottom';
  export interface GameStateSnapshot {
    inning: number; half: Half; outs: number; balls: number; strikes: number;
    bases: [string | null, string | null, string | null];
    score: { away: number; home: number }; batterId: string; pitcherId: string;
  }
  export interface Envelope<P = Record<string, unknown>> {
    gameId: string; seq: number; type: EventType; category: string; importance: Importance;
    simTime: { inning: number; half: Half; pitchOfPA: number };
    payload: P; state: GameStateSnapshot; narration: string; displayMs: number;
    source: string; /* 'engine' | `hook:${string}` | `ability:${string}` */ tags: string[];
  }
  export interface LiveSummary {
    g: string; seq: number; t: EventType; imp: Importance; txt: string;
    s: { inn: number; half: 'T' | 'B'; b: number; st: number; o: number;
         bases: [0|1, 0|1, 0|1]; score: [number, number]; bat: string; pit: string; pc: number };
  }
  ```
- **Contract test:** add a Vitest test that loads `web/fixtures/streams/three-games.ndjson` (E7.0) and type-checks or validates (e.g. with a tiny runtime guard) that every envelope matches `Envelope`. This catches drift between Go and TS.
- **SSE through the Vite proxy:** http-proxy passes `text/event-stream` through. Do not enable compression on `/api/v1/stream/*`.
- **Gotchas:** `localStorage`/`sessionStorage` access must be wrapped in try/catch (private mode). Keep `api/` framework-free (no Vue imports) so it is unit-testable.

## Acceptance criteria

- [ ] `npm run dev` serves the shell. Every §15.1 route renders its view or placeholder, and an unknown path renders the 404 view.
- [ ] With `VITE_API_TARGET` pointing at the mock (E7.0) or the Go server, `/api/v1/...` requests are proxied correctly, including a streaming `curl` through the Vite port.
- [ ] `ApiError` exposes `code` and `message` from a `{ "error": {...} }` body. A 404 from `/api/v1/games/nope` surfaces `code === "not_found"`.
- [ ] Admin requests carry `Authorization: Bearer <token>` only when `{admin: true}` is passed.
- [ ] `events.ts` and `liveSummary.ts` compile under `vue-tsc --noEmit` and validate against the fixture file.
- [ ] Layout works at 360 px width with no horizontal page scroll. Nav is keyboard-operable and has visible focus styles.
- [ ] Lint, type-check, Vitest and the Playwright smoke test pass in CI ([E0.3](E0-03-ci-pipeline.md)).

## Test plan

- Vitest: `client.ts` (success, error body parsing, non-JSON error, query building, token injection) with mocked `fetch`. `format.ts` helpers. Router resolves every route name.
- Vitest contract test over the E7.0 fixture.
- Playwright smoke: load `/`, navigate via the nav to each route, check the 404 page.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
