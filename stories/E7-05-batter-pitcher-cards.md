# E7.5 — Batter/pitcher cards

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E7.10, E6.7 (soft: E12.6 for season stats) |
| **Blocks** | E7.9, E12.4 |
| **Plan refs** | §5.2 (visible ratings, hidden-attribute rule), §7.1, §7.2, §14, §15.1, §15.2 |
| **Area** | frontend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5 (E17.3): the card's second box shows "Last season" instead of the running season, which is sealed until the Audit.

## User story

As a viewer, I want cards for the current batter and pitcher showing today's performance, season numbers and visible ratings so that I understand the matchup on every pitch.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **Roster and ratings come from `GET /games/{id}`.** E6.7 gained `lineups` for this, built from the game's `lineups_announced` event plus each player's current visible ratings. So the game roster needs no player endpoint. `useGamePlayers.ts` has `gamePlayers(game)` (a plain function over the query data) rather than a separate query.
- **Season line:** `usePlayerSeason(id)` queries `GET /players/{id}` (no retries, 5 min stale time) and expects `{season: {avg?, hr?, era?}}`. That endpoint is E12.6, so the request is switched off (`SEASON_STATS_ENABLED = false`, 2026-11-10) to avoid a 404 per player, and the season line is hidden. E12.6 has a note to switch it on and confirm the shape.
- **Tally** (`game/tally.ts`, `tallyGame` for every player at once):
  - it mirrors `internal/stats/rules.go`, and a test checks all 18 batters and both pitchers against the server's box score for a recorded full game;
  - pitcher outs are the rises in `state.outs`: following the count up and down, with no reset at `inning_end`, which double-counted when a game ended after a top half;
  - hits and home runs go to the pitcher of the current plate appearance;
  - no memoisation by seq: a full recount of up to 1,000 events is cheap.
- **Today's line source:** `useTodayLines` tallies from the events when the store holds the game from seq 1, else uses the REST box score (refreshed at half-inning ends, E7.6).
- **Pitch count** comes from `state.pitchCount`, the server's own count.
- **No cross-fade** when the batter changes: no animations (2026-11-10).
- **Loading:** a "Loading…" line, not a skeleton.
- **Pitcher card:** shows Pitching and Batting bars (the pitcher bats); no Stamina.
- **Layout:** cards stack on phones, sit side by side from `sm` up to `lg`, and stack in the left column from `lg`.

§15.1 Live Game: "current batter card (today's line, season AVG/HR, visible ratings), current pitcher card (pitch count, ERA)". §15.2 components: `PlayerCard`, `RatingBar`.

**Visible ratings only (§5.2):** visible ratings (1–100, 50 = league average) are derived from hidden attributes and are display-only. "The API never exposes hidden attributes to non-admin clients." The visible set is Batting, Power, Running, Fielding, Catching (C only), Pitching, Stamina and Overall. The UI must never request `/admin/players/{id}/attributes`.

**Who is current:** the envelope state carries `batterId` and `pitcherId` after each event (§7.1). Names and ratings come from:
1. `GET /api/v1/games/{id}` ([E6.7](E6-07-game-read-endpoints.md)): game metadata including the roster snapshot (names, positions, bats/throws, visible ratings). This is the M2 source of truth. [E7.0](E7-00-mock-sse-fixture-server.md) mocks it.
2. `GET /api/v1/players/{id}` ([E12.6](E12-06-league-read-endpoints.md), M4): season stats (AVG, HR, ERA). Until it exists the season section is hidden, and the card must degrade gracefully on 404.

**Today's line** is tallied client-side from this game's envelopes (outcome event types from §7.2: `hit`, `home_run`, `walk`, `strikeout`, `out`, `sacrifice`, `run_scored`; plus `pitch` for pitch counts). The box score endpoint ([E7.6](E7-06-line-score-box-score.md)) remains the authoritative full line.

**One pitcher per team (README assumption 4).** Each team's pitcher pitches the whole game and bats in his lineup slot, so the pitcher card never changes within a half-inning or across innings, and the pitcher also appears on the batter card when his turn comes. The pitch count is display only; there is no fatigue, so the card shows no "tiring" indicator.

**Pitch count:** the live summary carries `pc` (§11.4), but the §7.1 envelope `state` shown in the plan does not. This story assumes the envelope state (or the `pitch` payload) carries the pitcher's pitch count as E2.5 defines it. Otherwise, count `pitch` events for the current pitcher since the snapshot and seed the count from the snapshot's state.

## Scope

- [x] `web/src/components/player/RatingBar.vue`: props `label`, `value` (1–100), `compact?`. Horizontal bar with a 50 marker (league average) and color bands (below 40, 40–60, above 60). The numeric value is always shown as text.
- [x] `web/src/components/player/PlayerCard.vue`: props `role: 'batter'|'pitcher'`, `player: PlayerMeta` (id, name, number?, position, bats/throws, visible ratings), `today: BatterToday | PitcherToday`, `season?: SeasonLine`. The name links to `/players/:id`.
  - Batter: "Rivera, CF · Bats L", today "1-for-2, 2B, BB", season "AVG .287 · HR 14" when available, rating bars Batting, Power, Running.
  - Pitcher: "Okafor, P · Throws R", "Pitches 78", today "5.1 IP, 4 H, 2 R, 1 BB, 6 K", season "ERA 3.41" when available, rating bars Pitching and Batting (he bats too). No Stamina bar: there is no fatigue.
- [x] `web/src/game/tally.ts`: pure `tallyToday(events, playerId, role)` covering AB, H, 2B, 3B, HR, RBI, BB, K, HBP for batters and outs (IP), H, R, BB, K, HR, pitches for pitchers. Runs incrementally (memoised by last seq).
- [x] `web/src/composables/useGamePlayers.ts`: a TanStack Query on `qk.game(id)` building a `Map<playerId, PlayerMeta>`. A `usePlayerSeason(id)` query on `/players/{id}` with `retry: false`, which returns `undefined` on 404 or error.
- [x] Skeleton state while metadata loads. Unknown player id shows "Unknown player" without breaking the page.
- [ ] ~~Card transitions: when `batterId` changes, cross-fade the batter card (reduced-motion aware).~~ Dropped 2026-11-10: no animations.

## Out of scope

- Ability badges on cards: [E9.5](E9-05-abilities-in-player-ui.md).
- Full player page with radar chart: [E12.4](E12-04-team-player-pages.md).
- Box score tables: [E7.6](E7-06-line-score-box-score.md).
- Earned runs today (needs full scoring rules). Show R only. ER comes from the box score.

## Technical notes

- **Files:** `web/src/components/player/{PlayerCard,RatingBar}.vue`, `web/src/game/tally.ts`, `web/src/composables/useGamePlayers.ts`, types in `web/src/types/api.ts` (`PlayerMeta`, `VisibleRatings`).
- **Tally rules:** AB excludes BB, HBP, sacrifice and catcher interference. IP is shown as `outs/3` with `.1`/`.2` notation (`format.ip`). RBI is attributed from `run_scored` payload (`rbiBatterId` or similar, per E2.5). If a run event has no RBI attribution, skip it rather than guess.
- **Snapshot limitation:** the store only has the last 50 events after a snapshot, so the client tally is incomplete for late joiners. When the snapshot does not reach back to `game_start`, show today's line from `GET /games/{id}/boxscore` ([E6.7](E6-07-game-read-endpoints.md)) instead and refetch it on `inning_end`. Document which source is used in a code comment.
- **Hidden attributes:** add a unit test asserting `PlayerMeta` types and the query mapping contain only visible rating keys.
- **Gotchas:** `RatingBar` must not rely on color alone, so the number is always visible.

## Acceptance criteria

- [x] Given a fixture game, after a batter's double and walk, the card shows "1-for-1, 2B, BB". After a strikeout it shows "1-for-2, 2B, BB, K".
- [ ] The pitcher card's pitch count matches the summary `pc` for the same seq (cross-checked against E7.0 fixture data).
- [x] The season section is hidden when `/players/{id}` returns 404. It shows AVG/HR or ERA when available (mocked).
- [x] Changing `batterId` swaps the card. The new batter's name, position and ratings come from the game roster.
- [x] `RatingBar` renders the value text, the 50 marker and the correct band for 35, 50 and 75.
- [x] No request is made to any `/admin/` path (asserted in a test with a fetch spy).
- [x] Cards stack vertically on mobile (375 px) and sit side by side at 768 px and above.

## Test plan

- Vitest: `tally.ts` table tests (sequences of outcome envelopes), `RatingBar` and `PlayerCard` component tests (batter, pitcher, loading, unknown, no season), query mapping with mocked fetch.
- Playwright (E7.9 suite) against E7.0: cards update as batters change.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
