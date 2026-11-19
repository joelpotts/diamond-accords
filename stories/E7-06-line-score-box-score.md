# E7.6 — Line score & box score

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E7.10, E6.7, E6.3 |
| **Blocks** | E7.9 |
| **Plan refs** | §5.4 (`LineScore`), §7.1, §7.2, §12.1 (stat lines), §14, §15.1, §15.2 |
| **Area** | frontend |
| **Status** | Done |

## User story

As a viewer, I want a line score by inning and a full box score so that I can see how the game unfolded and how every player performed.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **`asOfSeq`** was added to E6.7's responses, so the merge is exact.
  - `useLineScore` folds the store's events after `asOfSeq` onto the REST seed, starting from the REST `state`.
  - When the store doesn't continue right after `asOfSeq` (it lags, or a snapshot skipped ahead), it reports a gap, and `refetchGameOnGap` refetches the game, at most every 5 s.
  - With no REST data yet, a store holding the whole game is enough on its own.
- **Model:** `LineScoreModel` is `{innings: {away, home}, totals: {away: {r, h, e}, home}}`.
  - Runs come from score changes by `simTime` inning. A half's cell appears (as 0) when any of its events arrives.
  - **Tested** against the recorded game: from all events, and REST-seeded at seq 300 plus the rest, both equal the server's line score and R/H/E.
- **Box score:**
  - **No AVG column** (no season stats until E12).
  - **Notes** read "2B: Rivera, Soto 2". Pitching shows PC-ST and the decision as "(W)".
  - **Refresh while live:** `refreshOnHalfEnd` invalidates `qk.boxscore` on `inning_end`, and the box score plus the game on `game_end`, at most every 10 s (a later one waits).
- **Refresh lives on the page:** the refresh and the queries live in `GameDetail`'s composables (`useGameQueries`, `useGameDetailData`), and `BoxScore` takes the data as a prop.

§15.1 Live Game: "line score, toggle to box score". §15.2 components: `LineScore`, `BoxScore`. (The toggle itself lives on the page, [E7.9](E7-09-live-game-page.md).)

**REST (§14), implemented by [E6.7](E6-07-game-read-endpoints.md) and mocked by [E7.0](E7-00-mock-sse-fixture-server.md):**
- `GET /api/v1/games/{id}`: game metadata, final state, **line score**.
- `GET /api/v1/games/{id}/boxscore`: box score.

The box score is computed from events by `stats.FromEvents` ([E6.3](E6-03-box-score-from-events.md)). Stat line columns come from §12.1:

```sql
batting_lines(game_id, player_id, team_id, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf, …)
pitching_lines(game_id, player_id, team_id, outs, h, r, er, bb, so, hr, pitches, strikes, decision)
fielding_lines(game_id, player_id, position, po, a, e, dp)
```

**Live updating.** The line score must update on every scoring event without refetching. Envelope `state.score` (§7.1) holds the score after each event, so runs per half-inning are the score delta within that half. Hits come from `hit` and `home_run` events and errors from `error` events (§7.2). Fetch the initial line score from `GET /games/{id}` (needed because a snapshot holds only the last 50 events), then apply deltas from new envelopes.

## Scope

- [x] `web/src/game/lineScore.ts`: pure `LineScoreModel = { innings: [awayRuns[], homeRuns[]], totals: { away: {R,H,E}, home: {R,H,E} } }`. Functions: `fromApi(dto)`, `applyEvent(model, env, prevState)` (score deltas go to the current inning/half; `hit`/`home_run` increment H for the batting side; `error` increments E for the fielding side), and `seedFromEvents(events)` for replay.
- [x] `web/src/components/game/LineScore.vue`: table with columns 1…max(9, current inning), then R, H, E. Rows are the away and home abbrevs. The current half-inning cell is highlighted. Unplayed cells are blank. The bottom of the final inning shows "X" when home leads and does not bat. Works for extras (10+ columns).
- [x] `web/src/components/game/BoxScore.vue`: TanStack Query on `qk.boxscore(id)`. Per team, a batting table (player, pos, AB, R, H, RBI, BB, SO, AVG when provided), batting notes (2B, 3B, HR, SB lists), a pitching line for the team's one pitcher (player, IP, H, R, ER, BB, SO, HR, PC-ST, decision W/L), and fielding notes (E, DP). Player names link to `/players/:id`.
- [x] Live refresh: while the game is live, invalidate `qk.boxscore(id)` on `inning_end` and `game_end` envelopes (the parent emits these, or the component watches the store's latest type), and never more often than every 10 s.
- [x] `useLineScore(gameId)` composable combining the API seed and the live store deltas, de-duplicated by seq so events already reflected in the API response are not double-counted. Use the response's `asOfSeq` if E6.7 provides one. Otherwise re-seed from the API on snapshot.

## Out of scope

- Line score / box score toggle and page layout: [E7.9](E7-09-live-game-page.md).
- Season stats and leaders: [E12.1](E12-01-standings-leaders-queries.md), [E12.3](E12-03-schedule-standings-leaders-views.md).
- Server-side box score computation: [E6.3](E6-03-box-score-from-events.md).

## Technical notes

- **Files:** `web/src/game/lineScore.ts`, `web/src/composables/useLineScore.ts`, `web/src/components/game/{LineScore,BoxScore}.vue`, DTO types in `web/src/types/api.ts` (match E6.7; generate via openapi-typescript if a spec exists).
- **`asOfSeq`:** ask E6.7 to include the last seq reflected in the line score and box score responses. This makes live merging exact. Without it, rely on re-seeding on snapshot and accept a short window of potential drift.
- **Tables:** semantic `<table>` with `<caption>`, `<th scope="col">` and `<th scope="row">`. Numeric columns right-aligned with tabular numerals. Use Tailwind. PrimeVue/Naive UI is optional (§3).
- **Mobile:** tables scroll horizontally inside their own container (`overflow-x-auto`) with a sticky first column. The page itself must not scroll horizontally.
- **Gotchas:** runs can score on non-PA events (wild pitch, steal of home), and the score-delta approach handles those for free. A walk-off ends mid-inning (no bottom-half cell when the home team doesn't bat), so render whatever innings exist.

## Acceptance criteria

- [x] For a fixture game, the final line score derived client-side from all events equals the `GET /games/{id}` line score (R/H/E and per-inning runs).
- [x] During a live game, a `run_scored` or score change updates the correct inning cell and the R total immediately, with no network request.
- [x] Extra innings render 10+ columns. A home team that does not bat in the last half shows "X".
- [x] The box score renders batting, pitching and notes for both teams from a mocked E6.7 response. IP shows `6.1` notation.
- [x] While live, the box score refetches after `inning_end` (fetch spy), and at most once per 10 s.
- [x] Tables have captions and scoped headers. At 375 px the tables scroll inside their container with the first column sticky, and there is no page-level horizontal scroll.

## Test plan

- Vitest: `lineScore.ts` unit tests (score deltas, H/E attribution, extras, X cell, re-seed). `BoxScore` with mocked query data. Refetch throttling with fake timers.
- Playwright (E7.9 suite) against E7.0: the line score updates as runs score, and the box score toggle shows tables.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
