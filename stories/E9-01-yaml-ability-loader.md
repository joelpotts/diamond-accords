# E9.1 — YAML ability loader + expr conditions

| Field | Value |
|---|---|
| **Epic** | E9 — Abilities |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E8.1, E8.2, E8.3, E1.1, E1.6 |
| **Blocks** | E9.2, E9.3, E9.4, E9.5, E9.6, E10.4 (shared loader parts) |
| **Plan refs** | §2 (D6), §3 (expr, YAML), §5.2, §6.6, §8.1–§8.4, §12.1, §16 |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** Data abilities gain `amount_from`, `limit_from`, `limit` and `arm` (E24.4).

## User story

As a game designer, I want to define player abilities in YAML with safe expression conditions so that I can add or tune most abilities without writing Go or recompiling, and so that broken definitions are caught at startup rather than mid-game.

## Context

**Revised 2026-11-11 (implemented):** differences from the text below.
- **The shared package is `internal/effects`** (not `internal/abilities/spec`): triggers (`ParseTrigger`, `Matches`), effects (`ModifierEffect`, `EmitEffect`, with validation and resolution to `mods.Modifier` and `hooks.CustomEvent`), and the condition environment. E10.4 reuses it.
- **Conditions:**
  - **One builder for both condition kinds.** The env's `state` and `actor` are the modifier-condition types (`mods.CondState`, `mods.CondActor`), extended with the new fields and filled by one builder, `mods.NewCondEnv`, which the engine uses too.
  - `state.Wind` and `state.Park` read calm and open until E10.1.
  - `actor.PAsVsPitcher` comes from the other pitcher's `BattersFaced` and the actor's lineup slot.
  - `event.Side` is the team at bat.
  - `event.LeadChanged` is set on `run_scored` when the run puts the batting team ahead from tied or behind.
  - Programs are compiled once per source string, process-wide, since hooks are rebuilt for every game.
- **Ball-in-play phases now see the ball:** `BallInPlay` gets the `ball_in_play` event about to be emitted, and `FieldingAttempt` the one just emitted. Human Vacuum-style conditions (`event.HitType`) need it.
- **The owner pre-filter:**
  - batter: at the plate;
  - pitcher: pitching;
  - runner: on base, or the event's runner;
  - fielder: their team is in the field and they're the play's fielder, if there is one;
  - any: any of those.
- **Versions:**
  - A spec's version is the factory's (`abilities.data` version `1`, which E8.5 checks).
  - An ability's own `version` lives in its stored, hashed definition and in the announcement payload.
  - The hook's `Version()` returns the factory version.
- **Loader:**
  - `Load(fs.FS, Options{Params})`, plus `LoadDir`.
  - Errors read `file:line id: …`, where the line is the ability's first line. An unknown key also names its own line.
  - `Catalog.Spec(id, owner, params)` gives a planner the hook spec and the definition.
  - **No roster planner yet:** E9.2 and E9.3 wire roster abilities into games, so abilities don't run in real games until then. The server keeps the loaded catalog for that.
- **Announcements** are emitted now, with a provisional payload: ability, owner, side, polarity, trigger, effects. Tags are `ability` and `ability:<id>`. E9.4 makes it official. Narration fills `.Player` and `.Ability` from it.
- **Database:** a new `UpsertAbility` query and `store.UpsertAbilities`. `cmd/seed` validates the catalog before touching the database, and upserts it after migrating. It now reads `SIM_CONFIG_PATH`, because the sim parameters are part of validation.
- **`make abilities-check`** runs `go test ./internal/abilities -run TestRepoContent`. `content/abilities` stays empty until E9.3.
- **Fixed on the way (E8.3):** custom events now carry the previous event's state. `enginetest.RunGame`'s fold check caught an announcement at a plate appearance's start showing the next batter before any event had.
- **Tests:**
  - Clutch Gene: checked through the debug payload (+12 Contact only for its owner batting, from the 7th) and its announcements.
  - Moonshot (proc forced to 1): a `crowd_frenzy` exactly on owners' home runs of 440 ft or more. Its +5 Clutch modifier isn't asserted separately.
  - Proc rate: 25% ± 1.5 over at least 10,000 triggers.
  - A never-true ability leaves the game byte-identical.
  - One test per invalid definition; the seed writes rows and is idempotent.
  - The `effects` package and `mods.NewCondEnv` have their own tests.

**Revised 2026-11-11:** changes from the lore ([lore.md](../lore.md)) and [ability-catalog.md](../ability-catalog.md).
- **Faction and origin:** every ability has a `faction` that made it and an in-world `origin`, told with a straight face (lore §0, §8.3). Both are **behind-the-scenes design data** that keep the content consistent. They are internal only: never in event payloads, API responses or the UI. The lore is rarely told to viewers directly; narration may drop hints (E4b.1).
- **Boons only** (decided 2026-11-11): every drawn ability helps its owner. Some still penalize an opponent (Grudge Holder). `polarity: negative` stays in the schema for later, but the generator never draws a negative ability.
- **Who can roll it** (`draw_for`): pitchers bat and run (Article IX), so they draw from pitcher, batter and `any` abilities. Position players draw from batter, runner, fielder and `any`. An ability can narrow this, e.g. Two-Way Threat is `draw_for: [pitcher]`.
- **Env changes:**
  - the weather is the wind alone, so `state.Weather.TempF` is gone; the env has `state.Wind.Mph`, `state.Wind.Dir` and `state.Park.Dome`;
  - `actor.Side` (home or away) and `actor.IsHome` are in, for Home Cooking and Fan Favorite;
  - `actor.PAsVsPitcher` (this game) is in, for Patch Notes;
  - `event.LeadChanged` is in, for `PlayResolved` and the chant war (E10.6).
- **Shared with flavor events:** E10.4's flavor format reuses this story's trigger parsing, condition compiling and modifier-effect decoding. Put them in a small shared package (for example `internal/abilities/spec`) that both loaders import.

D6: "simple abilities are data-driven (YAML + expression conditions), complex ones are Go code registered by ID." Both styles go through **one registry** (§8.4). Each ability attached to a player (`Player.Abilities []AbilityRef`, §5.2) becomes one **hook instance** (E8.1) in that game. Its RNG stream is `hook:<hookID>` (§6.6), and its events carry `source: ability:<abilityId>` (§7.1).

### Plan examples (§8.4), the reference format

```yaml
- id: clutch_gene
  name: "Clutch Gene"
  description: "+12 Contact with runners in scoring position after the 6th inning."
  owner: batter
  trigger: PlateAppearanceStart
  condition: "state.Inning >= 7 && state.RunnersInScoringPosition && actor.IsBatter"
  effects:
    - modifier: { attr: Contact, op: add, amount: 12, duration: ThisPA }
  narration_key: ability.clutch_gene.trigger    # optional flavor line
  proc_chance: 1.0

- id: moonshot
  name: "Moonshot"
  owner: batter
  trigger: OnEvent(home_run)
  condition: "event.Distance >= 440"
  proc_chance: 0.25
  effects:
    - emit: { subtype: crowd_frenzy, narration_key: custom.crowd_frenzy }
    - modifier: { target: team, attr: Clutch, op: add, amount: 5, duration: ThisInning }
```

Library: `github.com/expr-lang/expr` (§3), a safe, sandboxed, fast condition language. YAML: `gopkg.in/yaml.v3`. Files live in `content/abilities/*.yaml` (§16). The DB table `abilities(id PK, name, description, kind 'data'|'code', definition, version)` and `player_abilities(player_id, ability_id, params)` (§12.1; `definition` and `params` are JSON in `TEXT` columns, E1.6) mirror the content for the API and the UI.

### Schema (plan fields plus proposed additions)

| Field | Req | Meaning |
|---|---|---|
| `id` | yes | `^[a-z][a-z0-9_]*$`, unique across data and code abilities |
| `name`, `description` | yes | Display text (UI, E9.5). Description is user-facing. |
| `version` | proposal, default 1 | Bump on any behaviour change. Stored in `games.hooks` (E8.5). |
| `owner` | yes | `batter` \| `pitcher` \| `fielder` \| `runner` \| `any`. The role the owning player must hold in the current `Actors` for the ability to be evaluated (pre-filter before `condition`). |
| `trigger` | yes | One §8.1 phase name or `OnEvent(<type>)` / `OnEvent(custom:<subtype>)` |
| `condition` | no | expr returning bool. Missing means `true`. |
| `proc_chance` | no, default 1.0 | 0..1. Rolled on the hook's own stream only when `0 < p < 1` and the condition is true. |
| `effects` | yes (≥1) | List of `modifier:` or `emit:` |
| `narration_key` | no | Key for the `ability_triggered` line (E9.4) |
| `announce` | proposal | When to emit `ability_triggered`: `always` (default if `narration_key` is set), `none`, `once_per_game`, or `{ on: <event type>, when: <expr> }` (announce later, when a follow-up event involving the owner happens, e.g. a stolen base) |
| `importance` | proposal, default 1 | Importance of the `ability_triggered` event (2 puts it in the big-plays ticker, §15.3) |
| `polarity` | proposal, default `positive` | `positive` \| `negative`. Boons only for now: the generator skips `negative`. Used by the UI and by tags. |
| `faction` | yes | Who made it, from the lore (`OmniDyne`, `Synthexa`, `NovaCast`, `Aurelian`, `Gulp`, `Helios`, `Byte Knights`, `Order of the Horsehide`, `Null Pointers`, `Runoffs`, `Chrome Mongrels`, `Church of the Infinite Inning`, `Phreak Show`, `Bleacher Battalions`, `Accord League`, or `unaffiliated`). Validated against that list. Internal only. |
| `origin` | yes | One straight-faced, in-world sentence ("Leased Kragg Prosthetics hip pistons…"). Internal only: guidance for writers, never shown. |
| `draw_for` | no | `[position]`, `[pitcher]` or both. The default comes from `owner`: `pitcher` → pitchers; `fielder`, `runner` → position players; `batter`, `any` → both. |
| `priority` | proposal, default 100 | Hook priority (E8.1) |

Modifier effect fields map to the E8.2 `Modifier`:

- `target`: `self` (default) \| `team` (owner's side) \| `opponent` \| `all`. These are resolved to `Who` at trigger time.
- `attr`: attribute or param key.
- `op`: `add` \| `multiply` \| `set`.
- `amount`.
- `duration`: `ThisPitch`, `ThisPA`, `ThisInning`, `ThisGame`, `UntilRemoved`, `NEvents(n)`.
- `stacking`: default `replace`, so the same ability proc doesn't pile up.
- `condition`.

The modifier `ID` is `<abilityId>:<ownerId>:<effectIndex>`, and `Source` is `ability:<abilityId>`.

Emit effect fields: `subtype`, `narration_key`, `importance`, `payload` (static map).

### Expression environment (typed, compiled with `expr.Env(...)`, `expr.AsBool()`)

- `state`: `Inning`, `Half` ("top"/"bottom"), `Outs`, `Balls`, `Strikes`, `ScoreDiff` (owner's side minus opponent), `RunnersOn`, `RunnersInScoringPosition`, `BasesLoaded`, `IsLateAndClose` (inning ≥ 7 and |diff| ≤ 1), `Wind.Mph`, `Wind.Dir`, `Park.Dome`.
- `actor` (the owning player): `ID`, `Side` ("home"/"away"), `IsHome`, `Position`, `IsBatter`, `IsPitcher`, `IsFielder`, `IsRunner`, `Base` (0–3), `IsInfielder`, `IsOutfielder`, `PitchCount`, `PAsVsPitcher`.
- `event`: a typed view of the triggering event payload for `OnEvent` triggers and BIP phases. For example: `Type`, `Subtype`, `EventId` and `Kind` (flavor events, E10.4), `HitType`, `Quality`, `Zone`, `Distance`, `ExitVelo`, `FielderId`, `RunnerId`, `BatterId`, `PitcherId`, `Side`, `LeadChanged`. Missing fields read as zero values.
- `params`: the per-player `player_abilities.params` map.

Typed envs mean **unknown fields and type errors fail at compile time**, which satisfies the plan's AC.

## Scope

- [x] `internal/abilities/def.go`: Go structs for the schema plus strict YAML decoding (`KnownFields(true)`). Trigger, condition and effect decoding go in a shared package that E10.4 also uses.
- [x] Loader: `LoadDir("content/abilities") (*Catalog, error)` validates every rule in the schema table: unique IDs, a known trigger, owner and duration, attr in the E1.1 registry or E8.2 params, amounts finite, `proc_chance` within 0..1, and conditions that compile against the env for that trigger. All errors are collected and reported with `file:line id: message`.
- [x] Compile all `condition`, effect `condition` and `announce.when` expressions once at load time and cache the programs.
- [x] `dataAbilityHook` implementing `hooks.Hook` (plus `Versioned` and `SourceHook`):
  - `ID()` = `ability:<abilityId>:<ownerId>`.
  - `Phases()` from `trigger`.
  - On each phase: owner pre-filter, then condition, then the proc roll, then effects. Modifiers are added via `AddModifier`, emits via `Emit`, and `ability_triggered` is emitted per `announce` (payload shape in E9.4).
- [x] Register the factory `abilities.data` with E8.5. The definition comes from `setup_snapshot.abilities` on replay. *`setup_snapshot.definitions["ability:<id>"]` (E8.5's generic definitions).*
- [x] Startup wiring: `cmd/server`, `cmd/simcli` and `cmd/seed` load the catalog and **fail to start** on any invalid definition.
- [x] `cmd/seed` (E1.5) upserts the catalog into the `abilities` table (`kind: data`, `definition` = canonical JSON, `version`).
- [x] `docs/abilities.md`: schema, expression env reference, examples, the announce semantics, and how to write an ability that fits the lore (faction, origin, boons only; see [ability-catalog.md](../ability-catalog.md)).
- [x] Dev mode (proposal): `abilities validate` subcommand or `make abilities-check` for CI.

## Out of scope

- Code abilities: E9.2.
- Content for the nine starter abilities: E9.3.
- The `ability_triggered` payload, tags and analytics: E9.4.
- UI: E9.5.
- Hot-reload of abilities (narration has dev hot-reload, §9.5; abilities don't in v1).
- Fully scripted abilities via `gopher-lua` (§3, future, no story).

## Technical notes

- **Packages / files:** `internal/abilities/{def.go,loader.go,env.go,datahook.go}`, `content/abilities/*.yaml`, `docs/abilities.md`.
- **Interfaces / types:**
  ```go
  type Catalog struct { byID map[string]*Def }
  func LoadDir(dir string) (*Catalog, error)
  func (c *Catalog) Get(id string) (*Def, bool)
  type Env struct { State StateView; Actor ActorView; Event EventView; Params map[string]any }
  ```
- **Gotchas:**
  - `expr` performance: run the compiled `*vm.Program` with a reused `vm.VM` per hook. Never `expr.Eval` strings at runtime.
  - Determinism: the proc roll uses `hc.RNG` only, and only when the condition is true and `0 < p < 1`, so a definition with `proc_chance: 1.0` consumes no rolls. Expressions must not see maps with random iteration order in ways that affect results.
  - `event.Distance` only exists once E2b.2 lands. Under the MVP BIP table it reads 0, so Moonshot never procs. That's acceptable and should be documented.
  - The owner pre-filter is evaluated before `expr` for speed: most abilities don't apply on most pitches.

## Acceptance criteria

- [x] Both plan examples (clutch_gene, moonshot) load with only `faction` and `origin` added, and behave as written.
- [x] A definition without `faction` or `origin`, or with a faction not in the lore list, fails validation. `draw_for` defaults from `owner` as in the schema table.
- [x] `faction` and `origin` never appear in an event payload or in the `abilities` data the API serves (the API reads `name`, `description`, `owner` and `polarity` only).
- [x] Invalid definitions fail at startup with a file and ID in the message: an unknown field in `condition` (`state.Inningz`), a non-bool condition, an unknown attr, `proc_chance: 1.5`, a duplicate ID, an unknown trigger and an unknown YAML key. One test per case.
- [x] Clutch Gene fires only for its owner when batting, in inning ≥ 7 with RISP, and adds +12 Contact for that PA only (verified via the E8.2 debug payload).
- [x] With `proc_chance: 0.25` over 10,000 qualifying triggers, the proc rate is 25% ± 1.5%.
- [x] A game with an ability whose condition is never true is byte-identical to the same game without the ability (no RNG drawn, no events).
- [x] Ability events carry `source: "ability:<abilityId>"`.
- [x] `cmd/seed` writes every catalog entry to `abilities` with `kind = 'data'` and is idempotent.

## Test plan

- Unit: decoding, validation errors (golden error messages), env compile per trigger, owner pre-filter, proc statistics.
- Engine integration: a scripted game with Clutch Gene and Moonshot (forced via a test definition with `proc_chance: 1`).
- CI: `make abilities-check` loads `content/abilities`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194). `docs/abilities.md` updated.
