# web

The Vue 3 frontend: Vite, TypeScript, Vue Router, Pinia (live game state), TanStack Query (REST caching) and Tailwind CSS.

## Running

```sh
npm install
npm run dev                                         # http://localhost:5173, /api proxied to the Go server on :8080
VITE_API_TARGET=http://localhost:8090 npm run dev   # against the mock SSE server (E7.0) instead
```

The proxy passes SSE streams through unbuffered, so `curl -N localhost:5173/api/v1/stream/live` works through the dev server.

## Checks (all run in CI)

```sh
npm run check:lint      # oxlint + eslint, no autofix (npm run lint fixes)
npm run check:format    # prettier (npm run format fixes)
npm run type-check      # vue-tsc
npm run test:unit       # vitest (add --run for a single pass)
npm run build-only
npx playwright install chromium   # once
npm run test:e2e        # Playwright smoke tests against the dev server
```

## Layout

| Path | |
|---|---|
| `src/router/index.ts` | every route (plan §15.1), lazy-loaded; `createAppRouter(history)` for tests |
| `src/layouts/AppLayout.vue` | the redesigned shell: header (brand, nav, Theme picker, `status` slot for the connection indicator), hazard band, grid backdrop, skip link, and the footer with the theme's corpo and slogan. On phones the nav scrolls sideways. Routes with `meta.redesigned` sit on the themed ground; the others render in a plain panel with their earlier look until their redesign |
| `src/assets/theme/` | the Diamond Accords design system (docs/design/): `tokens.css` (the seven corpo themes as CSS variables, by `data-theme` on `<html>`) and `utilities.css` (cut corners, hard shadows, hazard band, grid backdrop as Tailwind utilities). `main.css` maps the tokens to Tailwind classes: `bg-surface`, `text-muted`, `border-line`, `font-display`, ... |
| `src/composables/useTheme.ts` | the viewer's theme (`THEMES`, `useTheme()`), remembered in localStorage and applied before mount |
| `src/components/ds/` | shared design-system components: `Frame` (shadow, ink frame, cut fill), `Tag`, `PageTitle`, `SectionTitle`, `TeamBadge` (md, row, sm), `ToggleGroup` (aria-pressed tabs), `OutsPips`, `BasesDiamond`, `EmptyState`. `SeasonPicker` takes `themed` on redesigned pages. Pages not yet redesigned keep `TeamChip`, `MiniDiamond` and `CountIndicator` |
| `src/views/` | one view per route; placeholders (`PagePlaceholder`) until their story builds them |
| `src/api/client.ts` | `apiGet` / `apiPost`: base `/api/v1`, JSON, errors as `ApiError {status, code, message}`; `{admin: true}` adds the bearer token |
| `src/api/adminToken.ts` | the admin token, in sessionStorage for this tab |
| `src/api/queryClient.ts` | TanStack Query defaults and the query-key factory `qk` |
| `src/types/events.ts` | envelope and payload types, **generated** from Go (`make generate`) |
| `src/types/liveSummary.ts` | Live stream types, mirroring `internal/realtime/summary.go` |
| `src/types/api.ts` | REST DTOs, hand-written until there is an OpenAPI spec |
| `src/realtime/sse.ts` | `createSseConnection`: EventSource with typed handlers, JSON parsing, a status (`connecting`/`open`/`reconnecting`/`closed`) and retries with backoff |
| `src/realtime/useGameStream.ts` | one game's stream into its store, in order; resumes with `?lastEventId=` on a gap |
| `src/realtime/useLiveStream.ts` | the one Live stream per tab (shared, reference-counted) into the Live Board store |
| `src/stores/game.ts` | `useGameStore(id)`: one game's events and state (live and replay) |
| `src/stores/liveBoard.ts`, `liveBoardReducer.ts` | the Live Board: tiles, order, big plays, next slot; `useTile(id)` reads one tile |
| `src/views/LiveBoardView.vue`, `src/components/live/` | the Live page (redesigned): `LiveBoard` (the card grid), `GameTile` (a game card), `BigPlaysTicker` (Around the League), `NextSlotCountdown` (the next-up banner), `tileSort.ts` (schedule order, closest games, latest inning); full team names from `useTeamNames` (GET /teams) |
| `src/composables/` | `useHighlight` (a few seconds after a change), `useNow` (one shared 1 s clock), `useAnnouncer`, the game page's queries and wiring (`useGameQueries`, `useGamePlayers`, `useLineScore`, `useGameDetailData`) |
| `src/views/LiveGameView.vue`, `src/components/game/` | the Live Game page: `GameDetail` (takes a game store, for live and replay), `ScoreBug`, `PlayByPlayFeed`, `LineScore`, `BoxScore`; `src/components/player/` has `PlayerCard` and `RatingBar` |
| `src/game/` | pure game logic: `stateAdapters`, `feedModel`, `tally` (today's lines), `lineScore` |
| `src/replay/`, `src/views/ReplayView.vue`, `src/components/replay/` | replay (E7.8): `loadEvents` (pages the event log), `createPacer` (plays it back at each event's `displayMs` / speed), `ReplayControls` |
| `src/test/fixtures/` | a recorded game and its server box score (`go test ./internal/games -run TestWebFixture -update`) |
| `src/components/game/CountIndicator.vue` | balls/strikes/outs lights (shared with the scorebug, E7.2) |
| `src/components/common/` | `ConnectionStatus` (header), `TeamChip`, `PagePlaceholder` |
| `src/test/` | `FakeEventSource` and envelope helpers for tests |
| `src/utils/format.ts` | `ordinal`, `inningLabel`, `avg`, `ip` |
| `e2e/` | Playwright tests |

`src/api/client.ts` and `adminToken.ts` import nothing from Vue, so they test without a component.
