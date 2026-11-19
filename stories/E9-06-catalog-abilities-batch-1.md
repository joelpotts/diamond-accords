# E9.6 — Catalog abilities, batch 1 *(added)*

| Field | Value |
|---|---|
| **Epic** | E9 — Abilities |
| **Milestone** | M3 |
| **Points** | 3 |
| **Depends on** | E9.1, E9.3 (draw rules, narration file), E9.4, E8.2, E4b.1 (style guide) |
| **Blocks** | E13.4 |
| **Plan refs** | §8.4, §9.5; [lore.md](../lore.md) §0, §4–§5, §8.3; [ability-catalog.md](../ability-catalog.md) |
| **Area** | content |
| **Status** | Done |

## User story

As a fan, I want many more players to have a lore-flavored special ability (Hydraulic Swing, Sewer Rat, Sugar Rush, Seventh Heaven), so that rosters feel varied and every faction of the Sprawl shows up on the field.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- **Seventh Heaven** announces about 5 times a game for a pitcher who holds it (both roles count in the 7th), under the 6 a game limit but not quiet. If that is too much, change it to `once_per_game`.
- **Two-Way Threat's** condition is `actor.IsBatter && actor.Position == 'P'` (the owner is the team's pitcher, batting): `actor.IsPitcher` means "pitching now" and is never true at the plate. `draw_for: [pitcher]` keeps it off position players, and the test also checks a position player holding it gets nothing.
- **Balance smoke:** the existing `simcli abilities` command (E9.3) already covers every loaded ability, so it ran on the batch unchanged; the numbers are in `docs/abilities.md`. `TestCatalog1InGames` (1,000 games, skipped under `-short`) is the acceptance check.
- **Engine fix found on the way:** a plate appearance cut short by the third out (caught stealing, pickoff) never reached `endPA`, so its `ThisPA` modifiers followed the batter into the next inning (Seventh Heaven's 7th-inning Contact showed up in the 8th; the starters could do the same). `halfEnd` now expires `ThisPA` modifiers. Games without such modifiers are unchanged (goldens identical); the engine version string is not bumped.
- The 12 catalog entries in `ability-catalog.md` are marked **shipped (E9.6)**.

**Added 2026-11-11.** [ability-catalog.md](../ability-catalog.md) holds about 45 ability ideas in the spirit of the nine starters (E9.3), all boons. This story ships the first batch:
- **data abilities only** (no Go), so it's mostly YAML and narration;
- **only abilities whose engine dependencies already exist**, so each one fires as soon as it ships;
- **one per faction where possible.**

Abilities that need E2b.3–E2b.5 or the wind (E10.3), and the code abilities (Patch Notes, Highlight Reel, Firewall, …), are later batches.

The numbers come from the catalog and are starting points, tuned in E13.4.

### The batch (12)

| Ability | Faction · owner | Trigger and condition | Effect |
|---|---|---|---|
| Hydraulic Swing | OmniDyne · batter | `BeforePitch`, count 0-0 | Power +12, this pitch |
| Third Eye | Synthexa · batter | `BeforePitch`, more balls than strikes | Eye +12, this pitch |
| Sewer Rat | Runoffs · batter | `BeforePitch`, two strikes | AvoidK +12 and Contact +5, this pitch |
| Showboat | NovaCast · batter | `PlateAppearanceStart`, any runner on | Power +8, this PA |
| Pack Mentality | Chrome Mongrels · batter | `PlateAppearanceStart`, two or more runners on | Contact +8 and Power +8, this PA |
| Code of Honor | Byte Knights · batter | `PlateAppearanceStart`, owner's team trails by 3 or more | Contact +8 and Eye +5, this PA |
| Two-Way Threat | Accord League · batter | `PlateAppearanceStart`, owner is the pitcher | Contact +10 and Power +10, this PA. `draw_for: [pitcher]` |
| Home Cooking | Bleacher Battalions · batter | `PlateAppearanceStart`, `actor.IsHome` | Contact +5, this PA |
| Sugar Rush | Gulp · batter | `PlateAppearanceStart`, innings 1–3 | Contact +10 and Speed +5, this PA |
| High Voltage | Helios · pitcher | `BeforePitch`, two outs | Velocity +10, this pitch |
| Overclocked | OmniDyne · pitcher | `BeforePitch`, innings 1–3 | Velocity +10 and Movement +5, this pitch |
| Seventh Heaven | Church of the Infinite Inning · any | `PlateAppearanceStart`, 7th inning | batting: Contact +8; pitching: Control +8, this PA (per-effect conditions on `actor.IsBatter` / `actor.IsPitcher`) |

Each has the catalog's faction and in-world origin as `faction` and `origin` (internal design data, never shown). Announcements:
- abilities that apply on every qualifying pitch announce `once_per_game`: Hydraulic Swing, Third Eye, Sewer Rat, High Voltage, Overclocked;
- Two-Way Threat and Home Cooking announce `none`, because they apply so often that a line each time would be noise;
- the rest announce `always`, at importance 1.

### Later batches (not in this story)

The catalog marks each idea's dependency. The next candidates:
- **once E2b.3–E2b.5 land:** Gecko Grip, Floodlight, Rivet Gun, Feral Instincts, Burnout, Evil Eye and Magnetic Mitt;
- **once E10.3 lands:** High Altitude and Sky Catch;
- **code abilities:** Patch Notes, Highlight Reel, Lag Spike, Mutation Flare and Firewall.

## Scope

- [x] `content/abilities/catalog-1.yaml` with the 12 abilities: `id`, `name`, `description`, `faction`, `origin`, `version: 1`, `owner`, `draw_for` where it differs from the default, `trigger`, `condition`, `effects`, `proc_chance`, `narration_key`, `announce` and `importance`.
- [x] Narration: at least 3 lines per `ability.<id>.trigger` key that announces, in `content/narration/abilities.yaml`. Use the neutral voice (README assumption 6, the E4b.1 style guide), and lines that name the ability and hint at its origin.
- [x] Generator: the batch joins the draw pool (E9.3 rules) with no change to the overall shares (about 20% of players get one ability). With 21 abilities in the pool, each one is rarer.
- [x] Mark the 12 as **shipped (E9.6)** in `ability-catalog.md`.
- [x] `docs/abilities.md`: add the batch to the ability table.
- [x] Balance smoke test (E13.1 harness): trigger rate per game and the headline effect for each ability. No hard targets.

## Out of scope

- Code abilities and abilities that need E2b.3–E2b.5 or E10.3: later batches.
- Drawbacks: parked (boons only, 2026-11-11).
- UI: the E9.5 components show any ability from the API, so nothing new is needed.

## Technical notes

- **Packages / files:** `content/abilities/catalog-1.yaml`, `content/narration/abilities.yaml`, `ability-catalog.md`, `docs/abilities.md`.
- **Gotchas:**
  - Seventh Heaven has owner `any`. Its pre-filter passes when the owner is the PA's batter or pitcher, and each effect's own condition picks the attribute.
  - Code of Honor and Home Cooking need `state.ScoreDiff` from the owner's side and `actor.IsHome` (E9.1 env).
  - Two-Way Threat must never be drawn for a position player (`draw_for`), and is the only pitcher-only batter ability.

## Acceptance criteria

- [x] All 12 load with no validation errors, and `cmd/seed` writes their `abilities` rows (21 in total with the starters).
- [x] Per ability, a scripted-scenario test shows it applying under its condition and not otherwise, for exactly its duration, with the announcement per its policy.
- [x] Over 1,000 games, every ability in the batch triggers, and none announces more than 6 times a game on average.
- [x] Two-Way Threat is held only by pitchers in a generated league, and fires only in their own plate appearances.
- [x] Every announcing ability's `narration_key` resolves to at least 3 variants, and the narration validator passes.
- [x] Determinism: a game with all 21 abilities present is byte-identical across runs (100 seeds).

## Test plan

- Scenario tests in `internal/abilities` with a fake game state and a recording `hooks.Context` (as in E9.3).
- Rate checks over many seeds, skipped under `-short`.
- Narration validation (E4.2).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194). `docs/abilities.md` updated.
