# E4b.1 — Pitch & count lines

| Field | Value |
|---|---|
| **Epic** | E4b — Narration Content |
| **Milestone** | M3 |
| **Points** | 3 |
| **Depends on** | E4.1, E4.2, E4.3, E4.4 |
| **Blocks** | E4b.2, E4b.3, E4b.4, E4b.5, E4b.6, E9.6, E10.6 (the style guide) |
| **Plan refs** | §9.2, §9.3, §9.4, §9.5, §10.2 |
| **Area** | content |
| **Status** | Done |

## User story

As a viewer, I want each pitch described with variety that reflects the count, the pitch type and the moment, so that the ~300 pitches of a game don't read like a log file.

## Context

**Revised 2026-11-11 (implemented):** differences from the text below.
- **Content:** `content/narration/pitches.yaml`, about 200 lines. It covers every key and filter in the scope table, plus `pa_end` variants (4 each for ball four, called strike three and swinging strike three).
  - Pool sizes follow measured frequencies over 100 games. Breaking balls are a third of all balls, so that tier has 10 lines. Two-strike fouls come in streaks, so that tier has 11.
  - The pitch that ends a plate appearance has no valid count. Its `pa_end` lines are pooled with the `pitch_kind` lines at the same specificity, so neither quotes `{{.Count}}`.
- **Baseline:** the pitch lines and the `pa_end` block in `baseline.yaml` moved into `pitches.yaml` (some reworded), so no key has duplicate lines across files.
- **Style guide** (`content/narration/README.md`): one neutral voice, light lore, Article IX, nothing that doesn't happen, no gendered pronouns. Every content file points to it in a header comment. About one line in ten carries the world: "72 degrees", "the Sprawl", the strike-zone "grid", "the game that won't end".
- **Tests** (`internal/narration/coverage_test.go`):
  - `TestContentCoverage`: a table of `{key, filter, min}` rows (E4b.2 to E4b.6 add theirs).
  - `TestContentStyle`: no gendered pronoun, nothing from the deny-list, at most 120 rendered characters, no rendered line starting in lowercase, no `a {{mph` ("a 87 mph"), no duplicate line within a key.
  - The last three checks were added after the sample inning showed "knuckleball misses low." (`.Pitch.Kind` is lowercase) and "a 87 mph changeup".
- **Measured** (`TestPitchNarrationVariety`, 100 games, 29,151 pitches):
  - the least-recently-used fallback was never needed (0%);
  - every one of 1,295 two-strike called strikes got a two-strike line (100%);
  - no pitch line repeated within 20 events.
  - To count fallbacks, narration results gained `Reused`, set when every candidate line was recent. A narrator test checks it.
- **Sample inning:** `simcli` has no `--innings` flag. The review sample is the first inning of `simcli game -seed 42 -narrate`, given with the story's completion report.
- **Pickoffs:** 5 neutral lines, with no safe or out split until E2b.5 adds the payload fields.
- **Other changes:**
  - the narration golden file and the web test fixture (`web/src/test/fixtures/game.ndjson`, which records narration) were regenerated;
  - `TestNoRepeatInASimulatedGame` now needs 10 of its injected lines per game instead of 20, because the new filtered ball lines take part of the balls;
  - the end-to-end smoke test `routes with an id render` now accepts the replay page's " Replay" heading. With no API server, the dev proxy's refused connection keeps the page off its "Game not found" state, so the test failed whenever no server was running.

**Revised 2026-11-11 (voice and lore):** the narration is **one neutral broadcaster voice** (README assumption 6, confirmed 2026-11-11), set in the world of [lore.md](../lore.md) with a light touch. This story owns the style guide all E4b stories follow, in `content/narration/README.md`:
- **Neutral voice.** No named broadcast characters: the lore's announcers and the COMMISSIONER are never quoted or named. No catchphrases, no sponsor reads.
- **Light lore is welcome:**
  - the Sprawl and the Accord League; teams' and parks' own names;
  - the Hopper (where new players come from);
  - "72 degrees" (always true), and the wind, Old Man Gust as a figure of speech;
  - hints at the factions behind a flavor event or ability, never an explanation: the lore is drip-fed, not told.
  - At most about one line in five should carry lore; most lines are plain baseball.
- **Article IX is the world:**
  - nine players, no bench, no bullpen, no managers;
  - the pitcher pitches the whole game and bats;
  - never mention a reliever, a pinch hitter, a mound visit, the dugout making a call, or "going to the pen". Pitch counts climbing late is a fine thing to notice.
- **No injuries, no rain, no heat** (assumptions 7, 11, 12). A hit-by-pitch is shaken off, never hurts. Nobody gets hurt in a flavor event either (lore: PG, nobody ever really dies).
- **No gendered pronouns:** generated players have no recorded gender, so lines use names (`{{.Batter.Last}}`) or "they". Never "he" or "she".
- **No real-world brands, people or teams** (lore §0.2).
- Present tense, at most 120 characters per line, and never a fact the event doesn't carry.

**Revised 2026-11-10 (note):** the tagger now sets `pa_end` (`walk` or `strikeout`) on the pitch that ends a plate appearance, where `count_after` is absent. `baseline.yaml` has three lines for it ("Ball four. The sinker misses.", "Called strike three on the sinker.", "… for strike three."), replacing lines that quoted impossible counts like "4-0" or "3-3". The new pitch and count lines here should keep a `pa_end` variant for each of ball, called strike and swinging strike, and never quote `{{.Count}}` on them.

Pitches are by far the most frequent events (game length ≈ 290–300 pitches, §17), each shown for ~1 s (§10.2). With the anti-repetition window of 20 events (E4.3) and pitches making up most of those 20, each common pitch key needs well over 5 lines, otherwise the selector falls back to least-recently-used repeats.

§9.5: "At least 5 variants for every common event (pitches, outs by type, each hit type), 10+ for home runs and strikeouts." Format and selection: §9.3/§9.4, implemented by [E4.2](E4-02-template-loader-validator.md) and [E4.3](E4-03-selector.md): an entry has `key`, optional `when` filters (tags from [E4.1](E4-01-tagger.md)), optional `weight`, and `text` lines; the most specific matching tier wins.

Plan example (§9.3):

```yaml
- key: pitch.called_strike
  when: { count_after: ["0-2", "1-2", "2-2", "3-2"] }  # count after pitch has 2 strikes
  text:
    - "{{.Pitch.Kind}} on the black, {{.Batter.Last}} freezes — {{.Count}}."
```

**Available filters (E4.1):** `count`, `count_after`, `pitch_kind` (`four_seam`, `sinker`, `cutter`, `slider`, `curve`, `changeup`, `splitter`, `knuckle`), `outs`, `runners_on`, `inning_phase`, `situation` (`two_strikes`, `full_count`, `bases_loaded`, `risp`, `late_close`, `walkoff_chance`, …).

**Available fields (E4.2 `TemplateData`):** `.Batter`, `.Pitcher`, `.Catcher` (`.Last`, `.First`, `.Full`, `.Nick`), `.Pitch.Kind`, `.Pitch.Mph`, `.Count`, `.CountBefore`, `.Outs`, `.Inning`, `.Half`, `.Score`, `.BattingTeam`/`.FieldingTeam`. Helpers: `mph`, `pitchName`, `ordinal`, `possessive`, `outsText`, `inningText`, `plural`.

## Scope

- [x] `content/narration/pitches.yaml` with:

  | Key | Minimum lines | Required filtered variants |
  |---|---|---|
  | `pitch.ball` | 12 generic | `count_after: ["3-0"]` ≥ 3; `count_after: ["3-2"]` (full count) ≥ 3; `pitch_kind` breaking balls in the dirt (`curve`, `slider`, `splitter`) ≥ 3 |
  | `pitch.called_strike` | 12 generic | two-strike `count_after` ≥ 5 (plan example); `count: ["0-0"]` first-pitch strike ≥ 3 |
  | `pitch.swinging_strike` | 12 generic | `pitch_kind: [slider, curve, splitter, changeup]` chase ≥ 4; `pitch_kind: [four_seam]` blown-by fastball ≥ 3 (use `{{mph .Pitch.Mph}}`) |
  | `pitch.foul` | 12 generic | `situation: [two_strikes]` battling ≥ 5 |
  | `pitch.in_play` | 5 | short set-up lines only ("swung on…"); the result line follows |
  | `pitch.hbp` + `hit_by_pitch` | 5 each | — |
  | `walk` | 8 generic | `count: ["3-2"]` ≥ 3; `situation: [bases_loaded]` (walk forces in a run) ≥ 3 |
  | `plate_appearance_start` | 8 generic | `situation: [bases_loaded]` ≥ 2; `situation: [walkoff_chance]` ≥ 2; `inning_phase: [extras]` ≥ 2 |
  | `pickoff_attempt` | 5 | split safe/out by tag when E2b.5 payload fields exist |

- [x] Add rows for every key above to the content coverage test (`internal/narration/coverage_test.go`: a table of `{key, when-subset, minLines}` asserting minimum counts).
- [x] `content/narration/README.md`: the style guide above. Each content file points to it in a header comment. A test fails on `\bhe\b`, `\bshe\b`, `\bhim\b`, `\bhis\b`, `\bher\b` (and capitalized forms) in any line, and on a small deny-list (`bullpen`, `reliever`, `pinch hit`, `\brain\b`, `injur`). Existing lines in `baseline.yaml` and `fallback.yaml` are fixed to pass it.

## Out of scope

- Strikeout lines: [E4b.4](E4b-04-hr-and-strikeout-specials.md).
- Ball-in-play results: [E4b.2](E4b-02-outs-lines.md), [E4b.3](E4b-03-hits-lines.md).
- Colour lines on milestones: [E4b.5](E4b-05-situational-color-milestones.md).
- New tags (for example pitch location edge/chase): would need an E4.1 extension first; not in this story.

## Technical notes

- **Packages / files:** `content/narration/pitches.yaml`, `internal/narration/coverage_test.go`.
- **Example lines:**
  ```yaml
  - key: pitch.ball
    text:
      - "{{pitchName .Pitch.Kind}} misses low. {{.Count}}."
      - "{{.Batter.Last}} lays off — ball, {{.Count}}."
  - key: pitch.swinging_strike
    when: { pitch_kind: [four_seam] }
    text:
      - "{{mph .Pitch.Mph}} heat, and {{.Batter.Last}} is late. {{.Count}}."
  - key: pitch.foul
    when: { situation: [two_strikes] }
    text:
      - "{{.Batter.Last}} spoils another one. Still {{.Count}}."
  ```
- **Gotchas:** `{{.Count}}` is the count **after** the event; use `{{.CountBefore}}` for "on the 1-2 pitch". Do not reference `.Fielder` in pitch keys (validator rejects it).

## Acceptance criteria

- [x] All files validate (E4.2) and the coverage test passes with the minimums above.
- [x] Narrating 100 headless games: no pitch line repeats within 20 events in any game except through the LRU fallback, and the LRU fallback is used in < 1% of pitch selections (measured by a test counter).
- [x] Two-strike called strikes use a two-strike line ≥ 90% of the time (specificity tiering works with this content).
- [x] Reviewer sign-off: a printed sample inning (`simcli --seed 42 --innings 1`) attached to the PR reads naturally. *Sample: first inning of `simcli game -seed 42 -narrate`, in the completion report; the user signs off.*

## Test plan

- `go test ./internal/narration -run 'Content|Coverage'`.
- `simcli` sample output for review.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
