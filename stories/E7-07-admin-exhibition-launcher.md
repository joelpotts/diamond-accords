# E7.7 — Admin exhibition launcher

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E7.10, E3.5, E0.7 (soft: E12.6 for `GET /teams`) |
| **Blocks** | E14.5 |
| **Plan refs** | §14, §15.1, §19.1 (M2), working assumption 5 |
| **Area** | frontend |
| **Status** | Done |

## User story

As an admin, I want a page where I pick two teams and start an exhibition game so that I can demo and test live games without running a season.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **`GET /teams` was pulled forward** from E12.6 as a thin slice: `{teams: [{id, abbrev, city, name, colors, league, division}]}`, with no season record (`internal/api/teams.go`, `Store.Teams`). The form's pickers use it ("BCN · Barcelona Bison"). The typed-id fallback stays, for when it's unavailable.
- **The token is checked on Save** with `GET /admin/ping`, so a wrong token is refused at once ("Token rejected") rather than at the first exhibition. A 401/403 from any later admin call also clears it and brings the gate back.
  - The token state (`useAdminToken`) is shared, kept in sessionStorage only, and never logged.
  - The gate covers only the exhibition form; the live games list is public data.
- **Live games** come from `GET /games/live` (E6.7), not the admin `/admin/runners`, every 5 s, each with "Watch". Games left `in_progress` by a crash are listed too, and show as in progress, until E3.4 recovers them.
- **Feedback is inline, not a toast.** Success reads "Game started. Watch live · Live Board", with the id, seed and mode. Errors show the API's `message` verbatim.
- **Form:** the seed is validated as digits (the server checks the 2^64−1 range). There's no pace field: live games run at pace 1.
- **Files:** `src/api/admin.ts` (`startExhibition`, `checkAdminToken`, `isTokenRejected`), `src/composables/useAdminToken.ts`, `src/components/admin/{AdminTokenGate,ExhibitionForm,LiveRunnersList}.vue`, `src/views/AdminView.vue`.
- **Tests:** Vitest with mocked fetch, and Playwright (`e2e/admin.spec.ts`) at 375 px.
  - Also checked against a running server instead of `docker compose` (E0.2 isn't built): an exhibition started from `/admin` appeared as a tile on the Live Board.

M2 outcome (§19.1): "Admin starts several exhibition games; the Live Board shows all of them updating on one page, and the single-game view shows the detailed paced feed."

§15.1: route `/admin`, Admin view: "Season controls, exhibition game launcher, runner status." This story builds the exhibition launcher and a simple runner status list. Season controls are [E11.7](E11-07-admin-season-controls.md).

**REST (§14):**

| Method | Path | Use |
|---|---|---|
| POST | `/admin/exhibition` | Ad-hoc game between two teams ([E3.5](E3-05-exhibition-game-endpoint.md)) |
| GET | `/games/live` | Currently live games, for runner status ([E6.7](E6-07-game-read-endpoints.md)) |
| GET | `/teams` | Team list for the pickers ([E12.6](E12-06-league-read-endpoints.md)) |

Admin routes require `Authorization: Bearer <ADMIN_TOKEN>` (§14). M2 uses the simple token middleware from [E0.7](E0-07-http-server-skeleton.md). Working assumption 5: viewers are spectators only, and admin uses a single bearer token. Errors use `{ "error": { "code", "message" } }`.

The exact request/response body is owned by E3.5. The expected shape is roughly `POST {awayTeamId, homeTeamId, seed?, mode?: "live"|"fast"}` → `201 {gameId}`. Mirror whatever E3.5 documents.

**Dependency gap:** `GET /teams` is in E12.6 (M4 epic) but this M2 story needs it. Either pull the `/teams` list endpoint of E12.6 forward into M2 (recommended) or use the fallback in Scope.

## Scope

- [x] `web/src/views/AdminView.vue` at `/admin`, with sections "Exhibition" and "Live runners". Leave a placeholder section for season controls (E11.7).
- [x] Admin token gate: if no token is in `adminToken.ts` (sessionStorage), show a password field "Admin token" with Save. The token is never written to `localStorage` or logged. There is a "Forget token" button. A 401/403 from any admin call clears the token and shows "Token rejected".
- [x] `web/src/components/admin/ExhibitionForm.vue`: away and home team selects populated from `GET /teams` (TanStack Query), showing "BCN · Barcelona …". Optional seed (numeric, blank means server-chosen) and mode (live by default, fast). Validation: both teams are required and must differ. The submit button is disabled while pending.
- [x] Fallback when `GET /teams` returns 404 or is unavailable: free-text team ID inputs with a note "Team list unavailable".
- [x] On success: toast or inline message "Game started", a link "Watch live" to `/games/:gameId` and a link to the Live Board. Invalidate `qk.gamesLive()`.
- [x] On error: show the API `error.message` (e.g. concurrency limit reached from the E3.2 runner manager) next to the form.
- [x] `web/src/components/admin/LiveRunnersList.vue`: `GET /games/live` polled every 5 s, listing game id, matchup, inning and status, each with a "Watch" link.

## Out of scope

- Season create/start/pause/resume, speed and force-run: [E11.7](E11-07-admin-season-controls.md).
- Hardened authentication (login, sessions, rate limiting): [E14.5](E14-05-admin-auth.md).
- Exhibition backend: [E3.5](E3-05-exhibition-game-endpoint.md).
- Viewing hidden attributes in the admin UI (endpoint exists in [E12.6](E12-06-league-read-endpoints.md), and there is no UI story).

## Technical notes

- **Files:** `web/src/views/AdminView.vue`, `web/src/components/admin/{ExhibitionForm,LiveRunnersList,AdminTokenGate}.vue`, mutation via `useMutation` in `web/src/api/admin.ts` (`startExhibition(req)`).
- **Client:** use `apiPost(path, body, { admin: true })` from [E7.10](E7-10-app-shell-and-api-client.md), which injects the bearer header.
- **Mock:** E7.0 was cancelled (and never served admin endpoints). Test with mocked fetch (Vitest) and Playwright `page.route()` interception, or against the real server once E3.5 exists.
- **Gotchas:** do not put the admin route behind client-only security assumptions. The server enforces auth, and the UI only collects the token. The admin nav link may stay visible (it is harmless).

## Acceptance criteria

- [x] Without a token, the page shows the token gate. After saving, the forms appear.
- [x] Submitting two different teams sends `POST /api/v1/admin/exhibition` with `Authorization: Bearer <token>` and the E3.5 body. On 201 the page shows a working "Watch live" link to `/games/<gameId>`.
- [x] The same team selected twice blocks submission with an inline validation message.
- [x] A 401 clears the token and shows the gate again with "Token rejected".
- [x] A server error message (e.g. `{"error":{"code":"conflict","message":"max concurrent games reached"}}`) is displayed verbatim.
- [x] With `/teams` unavailable, free-text inputs appear and submission still works.
- [x] The live runners list refreshes every 5 s and links to each game.
- [x] Form controls have labels, errors are linked via `aria-describedby`, and the page is usable at 375 px.

## Test plan

- Vitest: form validation, mutation success and error handling, token gate behaviour (sessionStorage mocked), 401 handling, fallback inputs.
- Playwright with `page.route()` mocks for `/admin/exhibition`, `/teams` and `/games/live`. Once E3.5 is merged, add one E2E against the real server via `docker compose`: start an exhibition and see a tile on `/`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
