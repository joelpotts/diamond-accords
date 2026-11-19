# E4.3 — Selector (specificity, weights, anti-repetition)

| Field | Value |
|---|---|
| **Epic** | E4 — Narration Engine |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E4.1, E4.2, E2.1 |
| **Blocks** | E3.1, E4b.1, E4b.2, E4b.3, E4b.4, E4b.5, E4b.6 |
| **Plan refs** | §6.6, §9.1, §9.4, §9.5, §17 (Narration tests), D4, D5 |
| **Area** | backend |
| **Status** | Done |

## User story

As a viewer, I want the play-by-play line for each event to be the most fitting one available, varied, and never the same sentence twice in a short span, so that the broadcast reads like a real announcer.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/narration`:
- **The repeat window counts events, not selections:** a line used in the last `repeatWindow` events (main or colour) is penalised. Counting selections would let colour lines shrink the window below 20 events.
- **`NarrateAll` takes `Options`** (`NarrateAll(lib, seed, dir, opts, evs)`), so a replay uses the game's settings.
- **Weighted choice** calls `prob.WeightedIndex` directly (what `WeightedChoice` wraps) to reuse the weights slice.
- **`Options` has a `Logger`.** `*Library` and `*Reloader` both implement `LibrarySource` (`Current()`).
- The M1 `narration.Basic` narrator was removed; simcli uses `narration.New` and writes the merged tags into events.
- Config: `NARRATION_REPEAT_WINDOW`, `NARRATION_REPEAT_PENALTY`, `NARRATION_COLOR_CHANCE` env vars. No `directory.go` (the directory lives in `data.go`).

§9.4 selection algorithm:

1. Find all templates for the event key whose `when` filters match the tags.
2. Score by specificity (more matched filters = more specific); prefer the most specific tier.
3. Weighted random choice within the tier, **penalizing lines used in the last N (e.g. 20) events** of this game to avoid repetition.
4. Render with `text/template` and helper functions (`ordinal`, `mph`, `pitchName`, `possessive`).
5. Fallback generic template per event type (guaranteed coverage; a test asserts every event type has a fallback).

§9.1: output is "one line of text (occasionally two: action + color commentary)". "**Deterministic:** uses the `narration` RNG stream; re-rendering a stored game with the same template version reproduces the text." The stream is derived from the game seed like every engine stream but owned by the narrator (E2.1: `rng.New(seed).Stream("narration")`, never shared with the engine), so narration never changes game outcomes.

Building blocks: tags from the tagger ([E4.1](E4-01-tagger.md)); library, key derivation table, `TemplateData` and helpers from the loader ([E4.2](E4-02-template-loader-validator.md)); `fallback.<type>` lines from [E4.4](E4-04-fallback-templates.md). The runner ([E3.1](E3-01-runner-loop-and-pacing.md)) calls the narrator once per event, in order, and writes `narration` and `tags` into the envelope. `simcli` (E2.8) uses the same narrator.

## Scope

- [x] `narration.Narrator` per game: `New(lib LibrarySource, r *rand.Rand, dir Directory, opts Options) *Narrator` and `Narrate(env events.Envelope, prev events.StateSnapshot) Result`.
- [x] Per call: build tags (E4.1), build `TemplateData` with the E4.2 `BuildData` (names from the `Directory` built from the setup's team snapshots), resolve candidate keys (E4.2 table), select, render, then `GameContext.Observe(env)`.
- [x] Matching: an entry matches if, **for every** `when` key, the event's tag values intersect the listed values. Entries with an unmatched filter are excluded. Specificity = number of `when` keys. Keep only the highest specificity tier among matching entries of the **first** candidate key that has any match; fall through to the next key otherwise, and finally to `fallback.<type>`, then a hard-coded last resort (`"{type}."`, logged as an error).
- [x] Candidates are individual lines: each line in a tier entry gets the entry's `weight`.
- [x] Anti-repetition: keep a ring of the last `repeatWindow` (default 20) line IDs for this game. Lines in the window get `weight × repeatPenalty` (default 0 = excluded). If every line in the tier is excluded, choose the **least recently used** one (deterministic, no RNG draw).
- [x] Weighted choice with the `prob.WeightedChoice` helper (E2.10) on the `narration` stream. Draw exactly one value per selection that has two or more candidates, none otherwise.
- [x] Colour line (optional second line): after the main line, with probability `colorChance` (default 0.3) consider `color` entries; only entries with specificity ≥ 1 that match are eligible (no generic colour). Same tiering and anti-repetition. Join with `"\n"` in `Result.Text`. One RNG draw for the chance roll on every event that has at least one eligible colour entry.
- [x] Render errors at runtime (should be impossible after validation): log with key and line ID, use the fallback.
- [x] `Result{Text, Color string, Tags []string /* flattened, merged with env.Tags */, LineID, Key string}`.
- [x] Re-narration helper `NarrateAll(lib, seed, dir, []events.Envelope) []Result` for replays/tests.

## Out of scope

- Template content: E4b.1–E4b.6. Fallback content: [E4.4](E4-04-fallback-templates.md).
- Multiple voices or languages (single English voice, README working assumption 6).
- Per-ability announcement rate limiting beyond anti-repetition (E9.3 proposes "no line" variants for that).

## Technical notes

- **Packages / files:** `internal/narration/narrator.go`, `internal/narration/select.go`, `internal/narration/keys.go`, `internal/narration/render.go`, `internal/narration/directory.go`.
- **Interfaces / types:**
  ```go
  type LibrarySource interface { Current() *Library }   // static, or atomic pointer with hot reload (E4.2)
  // Directory and BuildData come from E4.2.
  type Options struct { RepeatWindow int; RepeatPenalty float64; ColorChance float64 }
  type Result struct { Text, Color, LineID, Key string; Tags []string }
  ```
- **Config:** `narration.repeatWindow` (20), `narration.repeatPenalty` (0), `narration.colorChance` (0.3), via E0.4 config.
- **Gotchas:**
  - Determinism depends on calling `Narrate` for **every** event in order (including during E3.4 fast-forward), because both the RNG and the repeat ring are stateful.
  - Weighted choice must iterate candidates in a stable order (file, entry index, line index), never map order.
  - Performance: pre-index entries by key and pre-compute specificity; target < 20 µs per event and no per-call template parsing.
  - Template execution writes into a reused `bytes.Buffer` / `strings.Builder` per narrator.

## Acceptance criteria

- [x] Given entries with 0, 1 and 2 matching filters for the same key, only lines from the 2-filter entry are ever chosen (1,000 seeded trials).
- [x] An entry with one non-matching filter is never chosen even if it has more filters.
- [x] Weights: with entries of weight 3 and 1 in the same tier and the repeat window disabled, the observed share over 10,000 picks is 75% ± 2%.
- [x] **No repeats within N:** for a key with ≥ 21 equally weighted lines, 21 consecutive selections contain no duplicate line; with only 5 lines, picks cycle through least recently used and never repeat within 5.
- [x] A key with no matching template falls back to `fallback.<type>`; with no fallback either, the last-resort text is returned and an error is logged.
- [x] Same seed, same library version, same events ⇒ identical `Result` sequence (two runs over a full simulated game compared).
- [x] Changing an engine RNG stream has no effect on narration RNG and vice versa (stream isolation test).
- [x] Colour lines appear only when a specific `color` entry matches, joined by `"\n"`; with `colorChance 0` none appear.
- [x] **Plan AC (§17):** in a sample simulated game, no line ID repeats within 20 events for keys that have ≥ 20 lines.

## Test plan

- Unit tests with a small in-memory library (`fstest.MapFS`) and a seeded `rand.Rand`.
- Statistical tests with fixed seeds (deterministic).
- Full-game golden test: narrate a headless game for a fixed seed and compare with `testdata/narration_golden.txt` (`-update` to refresh).
- Benchmark `BenchmarkNarrate`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
