# E4b.5 — Situational color & milestones

| Field | Value |
|---|---|
| **Epic** | E4b — Narration Content |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E4.1, E4.2, E4.3, E4.4, E4b.1 (style guide) |
| **Blocks** | — |
| **Plan refs** | §9.1, §9.2, §9.5, §7.2, README working assumption 6 |
| **Area** | content (plus small narration code) |
| **Status** | Done |

## User story

As a viewer, I want the broadcaster to notice the story of the game (a no-hitter brewing, an immaculate inning, the first hit of the night, a tense late-inning jam) and to call game-flow moments like lineups, pitching changes and the final out, so that the feed has a narrative, not just plays.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- **Detectors** are `milestones.go` (`tagStory`, remembered in `GameContext.story`), registered in `NewTagger`. Milestone values are capped at innings 6-9 (`no_hitter_through_6`..`9`, `perfect_game_through_6`..`9`) so the schema stays closed; `struck_out_the_side` is set with `third_k_of_inning`. A "baserunner" for the perfect game is a hit, walk, hit batter, or error on a ball in play. `no_hitter_broken_up` needs the batting side to have been hitless at the end of one of its half-innings in the 6th or later. `cycle_watch` is on the `plate_appearance_start` of a batter with three distinct hit kinds (single, double, triple, home run).
- **Dropped:** `shutdown_inning` and `comeback` (the story's proposal, "tune or drop in review"), and the `shutout` milestone is on `game_end`.
- **New tags:** `event` (the event's type; lets colour be tied to `plate_appearance_start` or `inning_start`), `half_runs` (`none`, `some`, `big`, on `inning_end`). `.Winner` and `.Loser` template fields for `game_end`. `Result.ColorID` tells which colour line was used.
- **Colour rate:** the story's "5-15% of events" can't hold: pitches and throws are most events, and colour must not crowd them. Colour lands on 0.8% of all events and about 7% of plate appearances (the test measures per plate appearance). I added a two-outs, runner-in-scoring-position colour line set to get there; late-and-close colour needs runners on, bases-loaded colour needs two outs.
- **Wind colour** stays in `weather.yaml` (E4b.6). The `margin: close_play` stolen-base lines (2) exist but the engine doesn't tag a steal with a margin, so they don't fire yet.
- Tagger unit tests are `milestones_test.go` (no-hitter, perfect game, immaculate inning, cycle, multi-homer, pitch counts, shutout, no look-ahead); `TestColourAndGameFlowInGames` plays 1,000 games.

**Revised 2026-11-11 (voice and lore):** lines follow the E4b.1 style guide: one neutral voice, light lore, no gendered pronouns. Changes:
- The `weather: [hot]` and `[cold]` colour rows are gone: it's always 72°F (lore §7.6). Wind colour is in E4b.6.
- Two Article IX milestones are new. One pitcher throws the whole game, so a climbing pitch count is part of the story: `pitch_count_100` and `pitch_count_125`, with colour such as "Pitch 100, and nobody's warming up. Nobody ever is."

§9.1: output is "one line of text (occasionally two: action + color commentary)". §9.5: "commentator 'color' lines on milestones (first hit of game, immaculate inning, no-hitter through 6)". README working assumption 6: a single English broadcaster voice; colour lines are optional second lines.

Colour mechanics are implemented by the selector ([E4.3](E4-03-selector.md)): after the main line, with probability `colorChance` (default 0.3), the selector considers entries with key `color` whose `when` filters match (specificity ≥ 1, so no generic colour), and appends the line after `"\n"`. Milestone tags come from the tagger's `GameContext` ([E4.1](E4-01-tagger.md)); E4.1 ships `first_hit_of_game`, `team_first_hit`, `player_first_hit`, `third_k_of_inning`, `k_count_<n>`. This story **adds the remaining milestone detectors** as tag functions (registered through the E4.1 `TagFunc` registry).

This story also owns the lines for game-flow and running events, which no other E4b story covers.

**Fields (E4.2):** everything in `TemplateData`, notably `.Batter`, `.Pitcher`, `.Runner`, `.Player`, `.Away`/`.Home`, `.BattingTeam`/`.FieldingTeam`, `.Score`, `.Inning`, `.Half`, `.Outs`. Helpers `ordinal`, `inningText`, `outsText`, `plural`, `possessive`.

## Scope

- [x] New milestone tag functions (`internal/narration/milestones.go`), added to `TagSchema()`:

  | Tag value | Rule |
  |---|---|
  | `no_hitter_through_<n>` | at `inning_end` of inning n ≥ 6, the fielding team has allowed 0 hits |
  | `perfect_game_through_<n>` | as above with 0 baserunners |
  | `no_hitter_broken_up` | first hit after a `no_hitter_through_6+` tag |
  | `immaculate_inning` | 3 strikeouts on exactly 9 pitches in one half-inning (on the third K) |
  | `cycle_watch` | batter has single, double and HR, or any three of the four hit types, and comes to bat |
  | `hit_for_cycle` | fourth distinct hit type completed |
  | `multi_hr_game` | batter's 2nd+ HR of the game |
  | `struck_out_the_side` | 3 Ks in a half-inning (alias of `third_k_of_inning` with no other outs) |
  | `shutdown_inning`, `comeback` | proposal: lead regained within an inning of losing it; tune or drop in review |
  | `pitch_count_100`, `pitch_count_125` | the pitcher's 100th or 125th pitch of the game (on that pitch) |

- [x] `content/narration/color.yaml` (key `color`), minimum lines:

  | Filter | Min |
  |---|---|
  | `milestone: [first_hit_of_game]` | 4 |
  | `milestone: [no_hitter_through_6]`, `[no_hitter_through_7]`, `[no_hitter_through_8]` | 3 each |
  | `milestone: [perfect_game_through_6]` … `_8` | 2 each |
  | `milestone: [no_hitter_broken_up]` | 3 |
  | `milestone: [immaculate_inning]` | 3 |
  | `milestone: [cycle_watch]`, `[hit_for_cycle]` | 3 each |
  | `milestone: [multi_hr_game]` | 3 |
  | `situation: [late_close]` with `runners_on`/`risp` | 5 |
  | `situation: [bases_loaded]` with `outs: ["2"]` | 3 |
  | `situation: [blowout]` | 3 |
  | `inning_phase: [extras]` | 3 |
  | `milestone: [pitch_count_100]`, `[pitch_count_125]` (Article IX: no bullpen) | 3 each |

- [x] `content/narration/gameflow.yaml`, minimum lines: `game_start` 5, `lineups_announced` 3, `inning_start` 6 (with `inning_phase` variants ≥ 2 each for `late`, `extras`), `inning_end` 6 (variants for a scoreless half, a big inning via `.Runs ≥ 3` wording through filter tag `situation: [blowout]` or a new `runs_in_half` tag if added), `game_end` 8 (with `end_reason` variants: `walk_off` 3, `extra_innings` 2, shutout via `milestone` tag `shutout` added here). There are no `pitching_change`, `defensive_change` or `pinch_hitter` lines: those events no longer exist (E2.5).
- [x] `content/narration/running.yaml` additions: `stolen_base` 6 (`margin: [close_play]` ≥ 2), `wild_pitch` 5, `passed_ball` 5.
- [x] Coverage-test rows for all minimums above, and tagger unit tests for each new detector.

## Out of scope

- Weather, crowd, animal and ability lines: [E4b.6](E4b-06-custom-event-lines.md).
- A second commentator personality or other languages (assumption 6).
- Milestones across games (career, season): needs season stats from E12; not in v1.

## Technical notes

- **Packages / files:** `internal/narration/milestones.go`, `internal/narration/milestones_test.go`, `content/narration/color.yaml`, `content/narration/gameflow.yaml`, `content/narration/running.yaml`.
- **Example lines:**
  ```yaml
  - key: color
    when: { milestone: [no_hitter_through_7] }
    text:
      - "Seven innings in the books, and {{.FieldingTeam.Name}} still haven't allowed a hit. Nobody in the dugout is saying a word."
  - key: color
    when: { milestone: [immaculate_inning] }
    text:
      - "Nine pitches, nine strikes, three strikeouts. An immaculate inning for {{.Pitcher.Last}}!"
  - key: game_end
    when: { end_reason: [walk_off] }
    text:
      - "Ballgame! {{.Home.Name}} walk it off, {{.Score.Home}}-{{.Score.Away}}!"
  ```
- **Gotchas:**
  - Milestone tags must fire on exactly one event (for example `no_hitter_through_7` on the `inning_end` of the 7th), otherwise colour repeats. Unit-test this.
  - Colour is a second line; it must make sense after any main line for that event, so don't repeat the play.
  - Detectors read only events already observed, never future ones (no lookahead), so live and replay narration match.

## Acceptance criteria

- [x] Content validates; coverage test passes with the minimums above.
- [x] Scripted scenarios: a game with no hits through 7 produces exactly one `no_hitter_through_6` and one `no_hitter_through_7` tag; an inning of 9 strikes / 3 Ks produces `immaculate_inning` on the third K only.
- [x] Over 1,000 headless games, colour lines appear on 5–15% of events (with `colorChance 0.3`) and never on importance-0 pitches without a matching specific filter.
- [x] Every game-flow and running event type has a non-fallback line.
- [x] Narration determinism unchanged (same seed ⇒ same text).

## Test plan

- Unit tests for each detector with scripted event sequences.
- `go test ./internal/narration -run 'Content|Coverage|Milestone'`.
- Sample game with a scripted no-hitter attached to the PR.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
