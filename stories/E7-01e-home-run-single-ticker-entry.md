# E7.1e — Home runs: one ticker entry, with the new score

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M3 |
| **Points** | 1 |
| **Depends on** | E7.1c, E5.2, E4.2 |
| **Blocks** | — |
| **Plan refs** | §7.1, §11.4, §15.3 |
| **Area** | frontend / backend (narration, live summary) |
| **Status** | Done |

## User story

As a Live Board viewer, I want a home run to appear once in "Around the League", with the score after the home run, so that I don't see the old score first and a second entry for the run a moment later.

## Context

**Revised 2026-11-20 (implemented):** differences from the text below.
- **Narration:** `BuildData` adds a home run's `RBI` to the batting side and recomputes `Leader` through a new `setLeader` helper. `fallback.home_run` is unchanged and now correct. Only the fallback line prints a score; the `homeruns.yaml` lines do not, so the recorded web fixture did not change.
- **Summary:** `Summary.RBI` (`rbi`, omitted when 0) is set on `home_run` only. `SummaryVersion` stays 1: the field is additive and optional.
- **Reducer:** `TileState.hrRunsLeft` as proposed. A folded `run_scored` still updates `s`, lines, `lastSeq`, `lastImpAt` and `lastBigPlaySeq`; only the ticker entry is skipped. A snapshot sets it to 0. A game_start for a new tile starts with it unset.
- **Engine test:** `TestHomeRunRBIEqualsRunScoredEvents` (300 seeds, 60 with `-short`) was committed first, on the unchanged engine, and passes. The engine itself is untouched, so no calibration or golden run was needed.
- Not done, as out of scope: extra-base hits still give a `hit` entry and a `run_scored` entry.

**The bug (reported 2026-11-11).** A solo home run gives two ticker entries:

1. `home_run` (importance 3): "Rivera hits a home run! PAN 2, MEX 3." This is the score **before** the run, both in the text and in the entry's score line.
2. `run_scored` (importance 2): "Rivera scores. PAN 3, MEX 3." This has the new score.

A home run with runners on gives one extra entry per runner, so a grand slam gives five entries.

**Why it happens.** In `internal/engine/game.go`, `ballInPlay` emits `events.HomeRun` before calling `g.applyPlan(plan)`. `applyPlan` then emits a `runner_advance` for each move and a `run_scored` for each run, each carrying the state after it (`ScoreRun`). So:

- The `home_run` event's `State.Score` is the score before any of its runs.
- `fallback.home_run` in `content/narration/fallback.yaml` renders `{{.Score.Away}}`/`{{.Score.Home}}` from that state. It's the only home-run line; `baseline.yaml` has none.
- `realtime.Summarize` copies that state into the summary's `s.score`.
- The ticker's reducer (`addBigPlay` in `web/src/stores/liveBoardReducer.ts`) adds every event with `imp >= 2`, including `run_scored`, whose catalog importance is 2 (`internal/engine/events/catalog.go`).

**Don't change the engine's event order or state.** "Every event carries the state after it" is the event log's contract. Stats, determinism hashes, replays and the play-by-play feed all rely on it. The fix is in narration, the live summary and the ticker. `HomeRun.RBI` is already `plan.Runs`, which is exactly the number of `run_scored` events `applyPlan` emits for the play. (An `engine` test should assert this; see the test plan.)

## Scope

- [x] **Narration (`internal/narration/data.go`, `BuildData`):** for an `events.HomeRun`, `.Score` is the score after the play. Add `p.RBI` to the batting side (`Score.Batting`, and `Away` or `Home` by `st.Half`), then recompute `.Score.Leader`. Update the `ScoreInfo` comment ("the score after the event; for a home run, after its runs") and the `.Score` line in `docs/narration.md`. Leave `fallback.home_run`'s text as it is: it becomes correct.
- [x] **Live summary (`internal/realtime/summary.go`):** add `RBI int json:"rbi,omitempty"` to `Summary`, set from `events.HomeRun.RBI` on `home_run` only.
  - Leave `s` (the state) alone: tiles keep showing true state, and the `run_scored` events update them as now.
  - Add the `rbi` row to `docs/live-stream.md` (next to `sub` and `ab`) and `rbi?: number` to `web/src/types/liveSummary.ts`.
  - Regenerate the summary goldens: `go test ./internal/realtime/ -run Golden -update` rewrites `testdata/summary/home_run.json` and `web/src/types/liveSummary.sample.ts`.
- [x] **Ticker reducer (`web/src/stores/liveBoardReducer.ts`):**
  - On a `home_run` big play, set the entry's `score` to `ev.s.score` plus `ev.rbi` on the batting side. Index 0 is away and is batting when `ev.s.half === 'T'`.
  - Remember on the tile how many of its runs are still to come: a new `TileState` field, e.g. `hrRunsLeft = ev.rbi ?? 0`.
  - While `hrRunsLeft > 0`, a `run_scored` for that game decrements it and is **not** added to `bigPlays`. Everything else `applySummary` does for it still happens: `s`, `lines`, `lastSeq`, and `lastImpAt`/`lastBigPlaySeq` for the tile highlight.
  - Reset `hrRunsLeft` to 0 on any event for that game other than `runner_advance`, `run_scored` or `custom`, and on a snapshot. A hook may emit a custom event during `PhaseRunScored`, so `custom` must not reset it.
- [x] **Screen reader:** `BigPlaysTicker.vue` builds its announcement from the newest entry's `txt` and `score`, so it is right once the two items above are done. Check it in the component test.

## Out of scope

- Extra-base hits with runs have the same two-entry pattern (`hit` at importance 2 with the old score, then `run_scored`). That's a follow-up if wanted: their summary would need the runs on the play, which the `Hit` payload doesn't carry.
- The tile's narration lines and the play-by-play feed still show the `run_scored` lines ("Rivera scores. PAN 3, MEX 3."). That's correct play-by-play; only the ticker merges.
- No change to event importance, order, state or stored payloads.

## Technical notes

- **Files:**
  - `internal/narration/data.go`
  - `internal/realtime/summary.go`, `summary_test.go`, `testdata/summary/home_run.json`
  - `web/src/types/liveSummary.ts`, `liveSummary.sample.ts`
  - `web/src/stores/liveBoardReducer.ts` and its spec
  - `web/src/components/live/__tests__/BigPlaysTicker.spec.ts`
  - `docs/narration.md`, `docs/live-stream.md`
- **Order on the wire for a two-run homer:** `ball_in_play`, `home_run` (rbi 2), `runner_advance`, `run_scored`, `runner_advance`, `run_scored`, then the next plate appearance's events. Ability `custom` events can come in between.
- **The narration change affects every place the line is shown:** the ticker, the tile, the play-by-play feed and stored narration in new games. Already-stored games keep their old text; that's fine.
- **The narration test player IDs must be in the test directory:** `internal/narration` tests use fixtures such as `"rhb"`.
- **A walk-off home run:** `applyPlan` calls `FinishWalkOff` after the runs, and then `game_end` arrives. The reset rule handles it.

## Acceptance criteria

- [x] A solo home run in a game tied 2–2 (away batting) gives exactly **one** ticker entry. Its text and score line both say 3–2, and no `run_scored` entry follows it.
- [x] A grand slam gives one entry with the score plus 4; none of its four `run_scored` events add entries.
- [x] A `run_scored` that isn't from a home run (e.g. on a double, or a wild pitch) still adds a ticker entry as before.
- [x] The tile's state, lines and highlight are unchanged for every event of the play.
- [x] `fallback.home_run` narration shows the score after the home run (narration unit test with RBI 1 and 3, both halves).
- [x] The live summary of a `home_run` has `rbi`; other events don't (golden and unit test).
- [x] The screen-reader announcement for the home run has the new score.

## Test plan

- **Go, narration:** `BuildData` for a `HomeRun` with `RBI: 2` in the top and the bottom of an inning gives the after-play `Score` and `Leader`. A `Hit` keeps the event's score.
- **Go, engine:** over random seeds, after each `home_run`, the number of `run_scored` events before the next `plate_appearance_start` (or `game_end`) equals its `RBI`.
- **Go, summary:** add an `rbi` assertion next to `TestAbilityTriggeredSummary` in `internal/realtime/summary_test.go`, and regenerate the goldens.
- **Vitest, reducer:**
  - `home_run` (rbi 2), `runner_advance`, `run_scored`, `runner_advance`, `run_scored` gives one big play with the new score;
  - a later unrelated `run_scored` adds one;
  - a `custom` between the runs doesn't break the merge;
  - a snapshot resets the counter.
- **Vitest, ticker:** the rendered entry and the `announcer` text show the new score.
- **e2e:** `e2e/live-board.spec.ts` "big plays fill the ticker" still passes. Update its fixture if it counts entries after a home run.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194). `docs/narration.md` and `docs/live-stream.md` updated.
