# E4b.4 — HR & strikeout specials

| Field | Value |
|---|---|
| **Epic** | E4b — Narration Content |
| **Milestone** | M3 |
| **Points** | 3 |
| **Depends on** | E4.1, E4.2, E4.3, E4.4, E2b.2, E4b.1 (style guide) |
| **Blocks** | — |
| **Plan refs** | §7.1 (importance), §9.2, §9.3, §9.5, §10.2, §15.3 |
| **Area** | content |
| **Status** | Done |

## User story

As a viewer, I want home runs and strikeouts, the signature moments of a game, to get the most varied and dramatic calls (grand slams, walk-offs, moonshots, called third strikes on the black), so that they feel special every time.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- **Pools and weights:** each key's "generic" lines carry a one-key filter every event of the key matches (the coverage table shows them as `outs: [0,1,2]`), so the more specific lines share a pool with them instead of being the only candidates; see `docs/narration.md`.
- **Tagger fixes this needed** (`internal/narration`): `outs_after` and `situation: inning_over` are now right on an `out`, `sacrifice` or `caught_stealing` (their state is before the play; the tagger adds the outs the play made); a home run's `go_ahead`, `game_tying`, `lead_change` and `walk_off` count its own runs (it is emitted before they score); the strikeout, hit and home run get `pitch_kind` and `.Pitch.Kind` / `.Pitch.Mph` from the pitch before them; `margin: infield_fly` is set from the out's flag; an `error_kind` tag (`fielding`, `throwing`) was added.
- The story says walk-offs use the result tag on the home run itself; that only works because the tagger now counts the home run's runs (before, no home run could ever be tagged `walk_off`). `TestHomeRunTagsOver2000Games` checks `walk_off` is on exactly the home runs that end the game.
- A grand slam entry has a second filter (`outs`) so it always wins over the generic pool; the walk-off entry is `walk_off` plus `half: bottom`.
- Strikeout "either" groups are the same lines under both keys. "Escape" is `outs_after: ["3"]` plus `situation: bases_loaded` or `risp` (a list in one filter is any-of, so "inning over and risp" is two filters).
- `moonshot` lines use `{{.Distance}}`; the upper-deck entry (2 lines) is extra. The wall-scraper entry is `distance_band: deep` (330-400 ft in the tagger).

**Revised 2026-11-11 (voice and lore):** lines follow the E4b.1 style guide (`content/narration/README.md`): one neutral voice, light lore, Article IX (no bench, bullpen or managers; the pitcher bats), no injuries, and no gendered pronouns. The examples below were updated to match. A home run line may note where the ball lands in the Sprawl (it's a big city), and a moonshot may joke about the moon (the Aurelian Moonshot ability is named after "the walk-off that won the moon").

§9.5: "10+ [variants] for home runs and strikeouts". Home runs have importance 3 and get 3,000 ms of display time (§10.2); they are highlighted on the Live Board and in the big-plays ticker (§15.3). Strikeouts are about 22% of PAs (§17 K% target), so they repeat often within a game.

**Keys (E4.2):** `home_run`, `strikeout.swinging`, `strikeout.looking`.

**Filters (E4.1):**
- HR: `distance_band` (`deep`, `very_deep`, `moonshot` ≥ 440 ft), `zone` (`left_line` … `right_line`, `upper_deck`), `direction`, `runners_on` (`"0"` solo … `"3"` grand slam), `situation` (`bases_loaded`, `go_ahead`, `game_tying`, `lead_change`, `late_close`, `walkoff_chance`), `inning_phase` (`extras`), `count`, `pitch_kind`, `margin` (`off_wall` never applies to HRs; wall-scrapers use `distance_band: [deep]`). Walk-offs: use the result tag `situation: [walk_off]` on the HR itself.
- K: `count` (pre-pitch count, e.g. `"3-2"`, `"0-2"`), `pitch_kind`, `situation` (`inning_over`, `bases_loaded`, `risp`, `late_close`, `full_count`), `outs_after`, `milestone` (`third_k_of_inning`, `k_count_5`, `k_count_10`, `k_count_15`).

**Fields (E4.2):** `.Batter`, `.Pitcher`, `.Pitch.Kind`, `.Pitch.Mph`, `.CountBefore`, `.Distance` (ft), `.ZoneText`, `.Runs`/`.RBI`, `.Score`, `.Inning`, `.Half`. Helpers `mph`, `pitchName`, `ordinal`, `plural`, `possessive`, `inningText`.

## Scope

- [x] `content/narration/homeruns.yaml`:

  | Variant | Minimum lines |
  |---|---|
  | `home_run` generic | 12 |
  | solo (`runners_on: ["0"]`) | 3 |
  | two-run / three-run (`runners_on: ["1"]`, `["2"]`) | 3 each |
  | grand slam (`runners_on: ["3"]`) | 4 |
  | `distance_band: [moonshot]` or `zone: [upper_deck]` | 4 (use `{{.Distance}}` ft in ≥ 2) |
  | wall-scraper (`distance_band: [deep]`) | 3 |
  | `situation: [walk_off]` (walk-off) | 4 |
  | `situation: [go_ahead]` late (`inning_phase: [late, extras]`) | 3 |
  | `situation: [game_tying]` | 3 |

- [x] `content/narration/strikeouts.yaml`:

  | Variant | Minimum lines |
  |---|---|
  | `strikeout.swinging` generic | 12 |
  | `strikeout.looking` generic | 10 |
  | swinging, `pitch_kind` breaking/offspeed (chase) | 4 |
  | swinging, `pitch_kind: [four_seam]` (blown away, `{{mph .Pitch.Mph}}`) | 3 |
  | either, `count: ["3-2"]` full count | 3 each |
  | either, `situation: [inning_over]` with `risp` or `bases_loaded` (escape) | 3 each |
  | `milestone: [k_count_10]` (double-digit Ks) | 3 |
  | `milestone: [third_k_of_inning]` (struck out the side) | 3 |

- [x] Coverage-test rows for all minimums above.

## Out of scope

- Colour second lines (no-hitter, immaculate inning): [E4b.5](E4b-05-situational-color-milestones.md).
- Ability lines for Moonshot / Strikeout Artist: [E4b.6](E4b-06-custom-event-lines.md) and E9.3.
- `distance_band` depends on payload `distance` (filled by the MVP table as an estimate, then by E2b.2).

## Technical notes

- **Packages / files:** `content/narration/homeruns.yaml`, `content/narration/strikeouts.yaml`, `internal/narration/coverage_test.go`.
- **Example lines:**
  ```yaml
  - key: home_run
    when: { runners_on: ["3"] }
    text:
      - "{{.Batter.Last}} unloads… GRAND SLAM! Four runs come home and the place is shaking!"
  - key: home_run
    when: { distance_band: [moonshot] }
    text:
      - "Oh, {{.Batter.Last}} crushed that one! {{printf \"%.0f\" .Distance}} feet, deep into the Sprawl."
  - key: strikeout.looking
    when: { count: ["3-2"] }
    text:
      - "Full count… {{pitchName .Pitch.Kind}} on the black! {{.Batter.Last}} is frozen. Strike three."
  ```
- **Gotchas:** `walkoff_chance` is computed from the **pre-event** state, so it also matches a home run that only ties the game. Walk-off lines must filter on the result tag `situation: [walk_off]` (E4.1: the home team takes the lead in the bottom of the 9th or later), never on `walkoff_chance`.

## Acceptance criteria

- [x] Content validates and the coverage test passes (≥ 12 generic HR lines, ≥ 22 generic K lines across swinging and looking, plus all variants above).
- [x] Over 100 headless games: every grand slam uses a grand-slam line; no HR line repeats within the same game; no K line repeats within 20 events.
- [x] Walk-off lines appear only on HRs that end the game (assertion over 2,000 headless games).
- [x] Sample game output reviewed in the PR.

## Test plan

- `go test ./internal/narration -run 'Content|Coverage'`.
- Scripted-scenario narration tests: bases-loaded HR, walk-off HR in the 10th, 3-2 looking K to end the inning.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
