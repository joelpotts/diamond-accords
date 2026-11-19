# E10.4 — Flavor event engine

| Field | Value |
|---|---|
| **Epic** | E10 — Wind & Flavor Events |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E8.1, E8.2, E8.3, E8.5, E9.1 (shared loader parts), E10.1 (wind shift) |
| **Blocks** | E10.5, E10.6, E4b.6, E9.6 (Sponsor Read, if picked) |
| **Plan refs** | §6.6, §7.1, §7.2, §8.2, §8.3, §8.5, §10.2; [lore.md](../lore.md) §0, §11 |
| **Area** | engine / content format |
| **Status** | Done |

## User story

As a viewer, I want odd things to happen during games (the lights dim, nacho cheese floods the basepaths, the crowd's chant war lifts everyone), each affecting both teams alike, so that every game has surprises in the spirit of the Sprawl.

## Context

**Revised 2026-11-12 (implemented):** how the code differs from the text below.
- **Package:** `internal/flavor` (`def.go`, `loader.go`, `hook.go`). The factory is `gameevents.flavor`, hook ID `flavor`, priority 50. The trigger, condition and modifier helpers were already shared in `internal/effects` (E9.1), so there's no new `abilities/spec` package. `effects.CompileFor`/`EvalAny` compile and run conditions against flavor's own env (`flavor.Env`: no `actor`, plus `state.Flavor.Active`).
- **Stored definitions:** in `setup_snapshot.definitions["flavor"]`, the E8.5 mechanism abilities use, not a separate `setup_snapshot.flavor`. The spec names it and carries its hash, so an edited definition is refused on rebuild.
- **New engine plumbing:**
  - `hooks.Context.ActiveModifiers()` lists the calling hook's modifiers still in force, so the hook knows when a hindrance or boon has expired, whatever its duration;
  - `hooks.Interruption.Tags`, so a paused start event carries the flavor tags.
  - A mid-game `weather_report` (a wind shift) now takes the state after the previous event plus the new wind, like custom events, instead of the engine's current state.
- **Random moments:** the count is also capped at the 18 regulation half-innings (no moments in extras). The half-innings come from a permutation, always drawn in full.
- **`wind_shift`:** a random moment that picks one waits for the end of that half-inning (`InningEnd`). A triggered one must use `InningStart` or `InningEnd` (checked at load).
- **Validation details:**
  - a hindrance means `add` below 0 or `multiply` below 1, and a boon the opposite; `set` is refused;
  - a delay is at most 30,000 ms, the runner's per-event cap;
  - a `clear` only qualifies while a hindrance or boon is running, and ends the most recent one.
- **Narration:**
  - `flavor.<id>` and `flavor.<id>.end` keys are accepted;
  - new tags `flavor_kind` and `flavor_phase`;
  - the fallback stays `custom.flavor_event` ("Something unusual is happening at the ballpark."), plus an end line for `flavor_phase: end`.
- **`content/flavor` is empty until E10.6**, so live games have no flavor hook yet (an empty catalog plans none). `simcli calibrate` leaves flavor events out (game texture, not the engine baseline). `make flavor-check` validates the directory.
- **Tests:** in `internal/flavor/flavor_test.go`, on the story's examples (`testdata/examples`).
  - The delay's `displayMs` is checked at 1× through `runner.DefaultPacing`; fast mode's 0 is the runner's own E8.3 test.
  - Recovery is checked by rebuilding from the stored manifest and definitions, and by an edited definition failing its hash.
  - Whether hindrances leave win rates alone is left to E10.6 and E13.4, once real events exist.
- **Not yet:** later fly balls carrying with a shifted wind needs E10.3.

**Revised 2026-11-11 (rewritten):** with no rain and no heat, "weather events" are generalized into **flavor events**: things that happen to a whole game. The story was "Flavor random events": four hand-coded hooks (crowd surge, animal on field, fan interference, power outage) with their own subtypes. Now:
- flavor events are **data**, defined in YAML like abilities, so new ones need no Go;
- one global hook, `flavor`, runs them all;
- every event emits the same custom subtype, `flavor_event`;
- crowd surge (home team only) becomes an all-players boon in the starter set (E10.6), and fan interference is dropped.

There are three kinds:

| Kind | What it does | Lore example (§11) |
|---|---|---|
| `hindrance` | A penalty for **every player in the game, on both teams**, for a limited time | Helios brownout: everyone's Hands and Reaction drop for the half-inning |
| `boon` | A bonus for every player, for a limited time | the Bleacher Battalions' chant war: everyone's Clutch rises |
| `action` | Something happens with no attribute change: a pause, a wind shift, or clearing the active hindrance or boon | an escaped Synthexa specimen stops play; an Aurelian wind experiment backfires; the Byte Knights restore a hacked scoreboard |

**Fair by construction:** hindrances and boons always target `all` (E8.2 `Who: All`). A flavor event never singles out one team or one player; abilities do that. The loader rejects any other target.

Flavor events are global hooks (§8.5): their RNG stream is `hook:flavor` (§6.6), and their source is `hook:flavor` (§7.1). The modifiers they add have source `flavor:<eventId>`.

### Definition format (`content/flavor/*.yaml`)

```yaml
- id: brownout
  name: "Brownout"
  faction: Helios                 # internal: who caused it (lore §0: every event comes from somebody)
  origin: "Helios Power & Light reroutes the stadium's power to a 'priority customer.'"  # internal: guidance for writers
  kind: hindrance                 # hindrance | boon | action
  trigger: random                 # random (a pre-rolled moment) | a phase | OnEvent(<type>)
  condition: ""                   # optional expr (E9.1 env without actor, plus state.Flavor)
  weight: 1.0                     # chance of being picked at a random moment, relative to the others
  chance: 1.0                     # for phase / OnEvent triggers: proc chance per qualifying trigger
  importance: 2                   # of the flavor_event (2 = big plays ticker)
  effects:
    - modifier: { attr: Hands, op: add, amount: -8, duration: ThisInning }   # target is always all
    - modifier: { attr: Reaction, op: add, amount: -8, duration: ThisInning }
  narration_key: flavor.brownout  # default flavor.<id>

- id: power_outage
  kind: action
  actions:
    - delay: { ms: 20000, end_key: flavor.power_outage.end }  # pause, then a second line
- id: wind_experiment
  kind: action
  condition: "!state.Park.Dome"
  actions:
    - wind_shift: {}              # re-roll the wind from the park's exposure (E10.1 SetWind)
- id: scoreboard_restored
  kind: action
  trigger: InningStart
  condition: "state.Flavor.Active != ''"   # only when a hindrance or boon is running
  chance: 0.3
  actions:
    - clear: {}                   # end the active hindrance or boon early
```

The loader reuses E9.1's pieces: trigger parsing, condition compiling, and modifier effect decoding. The differences from abilities:
- there's no `owner` and no `actor` in the env;
- `target` must be `all` (or omitted);
- `actions` is new.

Allowed modifier durations are `ThisPA`, `ThisInning` (the half-inning) and `NEvents(n)`, so effects stay short and readable. `ThisGame` isn't allowed.

### When flavor events happen

- **Random moments** (`trigger: random`): at `GameStart` the hook rolls how many happen this game (`count ~ Poisson(rate_per_game)`, capped at `max_per_game`, defaults 1.0 and 3). It then picks that many distinct half-innings, and a plate appearance within each (the 1st to 3rd PA of the half). At each moment it picks one event by `weight` among those whose `condition` holds then. If none qualifies, nothing happens. The rolls and picks are stored as hook flags (`flavor/plan`), so the timeline can be inspected.
- **Triggered** (a phase or `OnEvent`): checked each time the trigger fires, with probability `chance`. An example is the chant war after a late lead change.
- **One at a time:** at most `max_active` hindrances or boons are running (default 1). While one is active, any event with modifiers is skipped. Actions still happen.

### Event shape

Every flavor event is one `custom` event (E8.3):

```json
{ "type": "custom", "category": "custom", "importance": 2, "source": "hook:flavor",
  "payload": { "subtype": "flavor_event", "eventId": "brownout", "name": "Brownout",
               "kind": "hindrance", "phase": "start",
               "effects": [ { "attr": "Hands", "op": "add", "amount": -8, "duration": "ThisInning" } ] },
  "tags": ["flavor", "flavor:brownout", "flavor_kind:hindrance"] }
```

- A `delay` uses `Interrupt(Delay)` (E8.3). The start event carries `displayMs`, and the second line is another `flavor_event` with `phase: "end"`.
- A `wind_shift` is followed by the new wind in `state.wind` and a `payload.wind {mph, dir}`.
- A `clear` names the event it ended (`payload.cleared`).
- Events whose rolls read a flavor modifier get the tag `flavor_active:<eventId>` (E9.4 mechanism).

`faction` and `origin` are internal design data, as for abilities (E9.1). They never go into the payload or the API; the narration may hint at who's behind an event.

Abilities can react through `OnEvent(custom:flavor_event)`, with conditions on `event.EventId` and `event.Kind`. This settles the catalog's open question about stable subtypes for Sponsor Read.

## Scope

- [x] `internal/flavor` (or `internal/gameevents/flavor`): definition structs, strict YAML decoding, and `LoadDir("content/flavor")` with validation. Errors collected as `file:line id: message`:
  - unique `id`s;
  - `kind` matches the contents (hindrances and boons have modifiers, actions have actions);
  - modifier targets must be `all`, and only the allowed durations;
  - hindrances only lower attributes, boons only raise them;
  - `weight` ≥ 0, `chance` within 0..1, and conditions that compile against the flavor env: E9.1's `state` (including `state.Wind` and `state.Park`) and `event`, without `actor`, plus `state.Flavor.Active` (the active hindrance or boon's ID, or `""`).
- [x] Load at startup in `cmd/server` and `cmd/simcli`, which fail on an invalid definition. Add a `make flavor-check` (or extend `make abilities-check`) for CI.
- [x] One global hook `flavor` (priority 50). It plans random moments at `GameStart`, dispatches triggered events, enforces `max_active`, and applies effects:
  - modifiers through `AddModifier`, with source `flavor:<id>` and target `All`;
  - `delay` through `Interrupt(Delay)`;
  - `wind_shift` through `SetWind`, using E10.1's generator on this hook's stream; only allowed at `InningStart`/`InningEnd`, so random moments that pick a wind shift move to the next inning boundary;
  - `clear` through `RemoveModifier` on the active event's modifiers.
- [x] Factory `gameevents.flavor` (E8.5), with params `{ratePerGame, maxPerGame, maxActive, events: {<id>: {enabled, weight, chance}}}`. The definitions used are copied into `setup_snapshot.flavor` with a hash, like ability definitions, so editing the YAML never changes a replay.
- [x] The `flavor_event` payload struct in the event catalog (E2.5 generator) and `docs/events.md`. Reserve the subtype in E8.3's list.
- [x] Narration: a fallback line for `flavor_event` (E4.4) that works for any event ("Something strange is happening at the ballpark…"). Each starter event's own lines come with E10.6, and the richer variants with E4b.6. Keys: `flavor.<id>` and `flavor.<id>.end`.
- [x] Delays count toward the per-game delay cap (E8.3).
- [x] `docs/flavor.md`: the format, kinds, triggers, the "fair by construction" rule, and how to add an event (ask lore §12's question: who caused it, and how would the broadcast explain it?).

## Out of scope

- The starter events themselves: E10.6.
- Per-season enable, disable and tuning: E10.5.
- Events that target one team or one player: those are abilities (E9).
- Events that end or stop a game: never (README assumption 11). The Static (lore §7.7) is the `failed` state, never a flavor event.
- Injuries: none (assumption 7).

## Technical notes

- **Packages / files:** `internal/flavor/{def.go,loader.go,hook.go}`, `content/flavor/`, `docs/flavor.md`. Shared helpers come from `internal/abilities` (E9.1): move the trigger, condition and effect decoding into a small shared package, such as `internal/abilities/spec`, rather than copying it.
- **Gotchas:**
  - The plan's draws happen once at `GameStart`, in a fixed order (count, then the half-innings, then the PA index for each). The pick at each moment is one more draw. Keep the draw count independent of which events are enabled where possible, so that disabling one event doesn't reshuffle the rest of the plan. For example, always draw the moments, then pick among the enabled events.
  - A random moment chosen for a half-inning that never happens (the bottom of the 9th when the home team leads) simply doesn't fire.
  - Actions with no modifiers must not change engine outcomes. Test it: strip the `flavor_event` events from the stream, and the remaining engine events match a run without them (delays only change `displayMs`).
  - Hindrances lower attributes for both teams, so they shouldn't change win rates; check it in E13.4 or a balance smoke test.

## Acceptance criteria

- [x] Invalid definitions fail at startup with file and ID: a modifier with `target: team`, a hindrance that raises an attribute, `duration: ThisGame`, an unknown attr, an unknown action, a condition referencing `actor`, and a duplicate ID. One test per case.
- [x] Over 10,000 games at `rate_per_game: 1.0`, random flavor events average 1.0 ± 0.05 a game and never exceed `max_per_game`.
- [x] A hindrance's modifiers apply to every player on both teams, and only for their duration (debug payloads in a scripted game).
- [x] With a hindrance active, no second hindrance or boon starts. Actions still do.
- [x] `delay` produces a start and an end `flavor_event`, with the start's `displayMs` equal to the delay at 1× and 0 in fast mode.
- [x] `wind_shift` changes `state.wind` at an inning boundary, and later fly balls carry with the new wind (with E10.3: the wind hook reads the current wind on every ball; `gameevents.TestWindShiftCarries`).
- [x] `clear` removes the active hindrance's modifiers at once, and the event names what it cleared.
- [x] Every flavor event is `type: custom`, `subtype: flavor_event`, `source: hook:flavor`, with the tags above.
- [x] **Actions are flavor-only:** with only action events enabled, the engine events (without the `flavor_event` events and `displayMs`) are identical to a run without the hook, over 100 seeds.
- [x] Recovery replays a game with flavor events identically. Editing `content/flavor` after the game started changes nothing (definitions come from `setup_snapshot.flavor`).
- [x] Determinism stays green.

## Test plan

- Unit: decoding and validation, the planner (count, moments, picks) with a seeded RNG, `max_active`, and each action.
- Engine integration: scripted games with a forced event of each kind, and the actions-only equivalence test.
- Statistical rate tests, skipped under `-short`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194). `docs/events.md` and `docs/flavor.md` updated.
