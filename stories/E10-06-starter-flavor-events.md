# E10.6 — Starter flavor events *(added)*

| Field | Value |
|---|---|
| **Epic** | E10 — Wind & Flavor Events |
| **Milestone** | M3 |
| **Points** | 3 |
| **Depends on** | E10.4, E10.1, E10.3 (wind shift matters only with it), E4.2, E4b.1 (style guide) |
| **Blocks** | E10.5 (default event list), E4b.6 |
| **Plan refs** | §8.5, §9.5; [lore.md](../lore.md) §0, §4–§5, §7.6, §9, §11 |
| **Area** | content / engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** Chant War's and Lighter Vigil's Clutch +5 start to count (E24.1); update `docs/flavor.md`.

## User story

As a viewer, I want a set of lore-flavored surprises (brownouts, cheese floods, chant wars, escaped specimens, wind experiments) that can happen in any game, so that each game feels like it's played in the Sprawl.

## Context

**Revised 2026-11-12 (implemented):**
- **Chant War** triggers on `OnEvent(run_scored)` with `event.LeadChanged` (7th or later, chance 0.5), not `PlayResolved`. `PlayResolved` runs before the play's runs are applied, so it can't see the lead change. E10.4's event view already had `LeadChanged` on `run_scored`, and only one run per play can change the lead, so it's the same rule. It also covers lead changes on walks and hit batters.
- **Scoreboard Restored** is checked at `PlateAppearanceEnd` (chance 0.1, outs remaining), not `InningStart` (0.3). Every starter hindrance lasts the half-inning, so none is still running at the next `InningStart`: the clear could never fire. It only clears a hindrance: `state.Flavor.Kind` was added, as the scope asks.
- **`state.Tied` and `state.Margin`** were added to flavor conditions for the Lighter Vigil (abilities' `ScoreDiff` needs an actor).
- **Variants:** the format got an optional `variants` map (field → list). The hook picks one value per field when the event fires (its own stream, only for events that have them), and the payload carries it as a top-level string field, on the end event too. Escaped Specimen picks `specimen` from six; narration reads `{{.Payload.specimen}}`.
- **Engine test checker:** it required `inning_start` to come right after `inning_end`. A hook's custom event at `InningStart` (the Lighter Vigil) legitimately sits between them, so the checker now skips custom events when it checks what came before.
- **Smoke test:** `simcli flavor` plays each game with and without the flavor events on the same seed and reports each event's rate, the pauses, runs and the home win rate.
- **Narration:** every delay's `.end` key has lines, not just the power outage's (the default end key is `flavor.<id>.end`).

**Added 2026-11-11** with the move from weather events to flavor events (E10.4). It ships the first catalog in `content/flavor/starter.yaml`, the way E9.3 ships the starter abilities. It also absorbs the old E10.4 events:
- **crowd surge** became the **Chant War** boon, for everyone, not just the home team;
- **animal on field** became **Escaped Specimen**;
- **power outage** is kept;
- **fan interference** is dropped.

Every event follows the lore's rules (§0): a faction made it happen, the world explains it with a straight face, and it'd fit in a toy commercial. The faction and origin are internal design data (E10.4): viewers see the event's name and its narration, which at most hints at who's behind it. Nobody gets hurt (PG, no injuries). Hindrances and boons hit **both teams alike** (E10.4).

The numbers are starting points, on the same scale as abilities (5 to 10 on the 1–100 attributes, deliberately smaller than an ability's because they hit 18 players). They're tuned in E13.2 and E13.4.

## The starter events

### Hindrances (every player, both teams)

| ID | Name · faction | In-world origin | Trigger | Effect |
|---|---|---|---|---|
| `brownout` | Brownout · Helios | Helios reroutes the stadium's power to a "priority customer." The lights flicker to half. | random | Hands −8, Reaction −8, this half-inning |
| `cheese_flood` | Cheese Flood · Gulp | A Gulp nacho main bursts under the infield. It's a proud piece of civic engineering. | random | Speed −10, BaseRunning −5, this half-inning |
| `kazoo_anthem` | Kazoo Anthem · Null Pointers | The Null Pointers hijack the Jumbotron and play the anthem on kazoo. lol. | random | Control −8, Composure −5, this half-inning (pitching attributes, so in effect both pitchers) |
| `hexed_equipment` | Hexed Equipment · Phreak Show | A Phreak Show fortune teller was seen near the bat rack. | random, weight 0.5 | Contact −6, Power −6, this half-inning |

### Boons (every player, both teams)

| ID | Name · faction | In-world origin | Trigger | Effect |
|---|---|---|---|---|
| `chant_war` | Chant War · Bleacher Battalions | "SECTION! SECTION! SECTION!" Both sides' bleachers answer each other. | `PlayResolved` when the lead changed on this play in the 7th or later, chance 0.5 | Clutch +5, this half-inning |
| `vitality_mist` | Vitality Mist · Synthexa | The sprinklers mist a free sample of a "wellness formula." Side effects are listed in very small print. | random | Contact +5, Speed +5, this half-inning |
| `lighter_vigil` | Lighter Vigil · Church of the Infinite Inning | Tied late, the faithful raise their lighters: the Eternal Game is near. | `InningStart` in the 7th or later with the score tied, chance 0.4 | Composure +5, Clutch +5, this half-inning |

### Actions

| ID | Name · faction | In-world origin | Trigger | Action |
|---|---|---|---|---|
| `escaped_specimen` | Escaped Specimen · Synthexa | Something has escaped from a Synthexa lab. It is, legally, a squirrel. | random, open parks only | delay 8 s; payload `specimen` from a list (a two-headed squirrel, a glowing raccoon, a very polite goose, …) |
| `power_outage` | Power Outage · Helios | A Helios "load-balancing event." | random, weight 0.5 | delay 20 s, then an end line ("power restored") |
| `hot_dog_cannon` | Hot-Dog Cannon Misfire · Gulp | The roof cannon fires a whole pallet into the outfield. Everyone stops to eat one. | random | delay 6 s |
| `wind_experiment` | Wind Experiment · Aurelian | Aurelian weather engineers try to tame the wind. Again. It doesn't work. Again. | random, open parks only | wind shift at the next inning boundary (E10.1 `SetWind`) |
| `scoreboard_restored` | Scoreboard Restored · Byte Knights | The Byte Knights patch the hacked scoreboard, and whatever was wrong is undone. | `InningStart` while a hindrance is active, chance 0.3 | clears the active hindrance |

The lore's COMMISSIONER ruling and the Static (§11) aren't flavor events: the narration stays one neutral voice with no named characters (README assumption 6), and the Static is the `failed` state.

## Scope

- [x] `content/flavor/starter.yaml` with the 12 events above: `id`, `name`, `faction`, `origin`, `kind`, `trigger`, `condition`, `weight` or `chance`, `importance`, effects or actions, and `narration_key`.
  - Importance: 2 for hindrances, boons and the 20 s outage; 1 for the rest.
  - The `scoreboard_restored` clear should only clear a **hindrance**: add `kind` to `state.Flavor` (E10.4) and use it in the condition.
- [x] Narration in `content/narration/flavor.yaml`: at least 3 lines per `flavor.<id>` key, and per `flavor.<id>.end` key where there is one. Use the neutral voice (README assumption 6, E4b.1 style guide). Lines say what happens, in the world's own straight-faced terms. They may hint at who's behind it (the lights dimming "for a priority customer"), never explain the lore outright. E4b.6 extends these to 5.
- [x] Defaults for E10.5: all 12 on, `rate_per_game` 1.0, `max_per_game` 3, `max_active` 1.
- [x] `docs/flavor.md`: a table of the 12 events with their effects and tuning knobs.
- [x] Balance smoke test with `simcli` (the E13.1 harness): rate per game for each event, and runs a game with and without flavor events. No hard targets; E13.4 formalizes them.

## Out of scope

- The engine and format: E10.4. Season tuning: E10.5.
- Park-specific events: none. Stadium features were scrapped on 2026-11-11, so flavor events can check only whether the park is a dome, never which park it is.
- Events that target one team, such as a home-crowd boost: abilities cover those (catalog: Home Cooking, Fan Favorite).

## Technical notes

- **Packages / files:** `content/flavor/starter.yaml`, `content/narration/flavor.yaml`, `docs/flavor.md`.
- **Gotchas:**
  - The chant war needs a "lead changed on this play" value in the condition env. Add `event.LeadChanged` (comparing the score before and after the play) to the E9.1 event view for `PlayResolved`.
  - Hindrances that lower fielding (Brownout) or running (Cheese Flood) barely matter before E2b.3 and E2b.4. That's acceptable: like abilities, they load and fire, and grow teeth when the engine does.

## Acceptance criteria

- [x] All 12 events load and validate. `make flavor-check` passes.
- [x] Over 10,000 games with the defaults: random events average about 1 a game, each random event's share matches its weight (± 2 points), and the triggered ones fire only under their conditions (no chant war before the 7th, no lighter vigil unless tied, no escaped specimen or wind experiment in a dome).
- [x] `scoreboard_restored` only fires while a hindrance is active, and ends it.
- [x] Across 10,000 games, home and away win rates with flavor events match those without them (within noise), since every effect hits both teams.
- [x] Every `flavor.<id>` key, and every `.end` key used, resolves to at least 3 non-fallback lines, and the narration validator passes.
- [x] Determinism stays green with all 12 events on (100 seeds).

## Test plan

- Scenario tests for each event: forced through a test config with `rate_per_game` high or `chance` 1, asserting the effect, its duration and the narration.
- Rate tests, skipped under `-short`.
- Narration validation (E4.2) over `flavor.yaml`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194). `docs/flavor.md` updated.
