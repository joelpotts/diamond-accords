# E1.1 — Attribute registry & Player/Team types

| Field | Value |
|---|---|
| **Epic** | E1 — Domain Model & Data Generation |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E0.1 |
| **Blocks** | E1.2, E1.3, E1.4, E1.6, E2.2, E2.3, E2.4, E8.2, E2.5, E2b.3, E9.1 |
| **Plan refs** | §5.1, §5.2, §5.3, §8.3 (modifier targets by attr name), §16 (`internal/domain`), §19.2 (E1.1), D10 |
| **Area** | backend / engine |
| **Status** | Done |

> **Revised 2026-11-05 (product decision): 9-player teams, fixed lineup, no manager, no fatigue.** This overrides anything below that conflicts with it (26-man roster, `Lineups` vs RHP/LHP, `Rotation`, `Bullpen`, `BullpenRole`, `Strategy`, universal DH, the 26-entry and rotation validation rules). As implemented in `internal/domain/team.go` and `validation.go`:
> - `Team` has `Roster []PlayerID` (exactly 9, `RosterSize`) and one `Lineup [9]LineupSlot` (`LineupSize`), a fixed batting order covering P, C, 1B, 2B, 3B, SS, LF, CF and RF once each. The pitcher bats; there is no DH.
> - `Team.Pitcher()` returns the lineup player at P, the team's only pitcher, who pitches every inning of every game.
> - `Strategy`, `Bullpen`, `Rotation`, `Lineups` (vs-hand) and the `BullpenRole` enum do not exist. There are no substitutions and no manager.
> - `Team.Validate()` checks: 9 distinct roster entries, every lineup slot on the roster, no player or position listed twice, and every one of the nine positions covered.
> - Still present but inert in v1: `PosDH` in the `Position` enum (never valid in a lineup), `Player.Condition` (never updated; nothing reads `Fatigue`), and the `Stamina` and `Durability` attributes (no engine effect, because there is no fatigue; hooks and abilities may read them). `VsLHP`/`VsRHP` remain batter platoon attributes, applied against the opposing pitcher's hand.
> - Rain removed 2026-11-06 (no rain in the game for now): `Climate` is only `TempMinF, TempMaxF`; `RainProb` is gone (README working assumption 11).

> **Revised 2026-11-26 (planned, M5/E24):** Clutch, Consistency, Composure, Leadership, Stamina and Durability get new roles and descriptions: Clutch counts in pressure plate appearances (E24.1), Composure through the pitcher's rattle level (E24.2), Consistency as daily form (E24.3), and Leadership/Stamina/Durability are ability-only (`AttrDef.AbilityOnly`, E24.4).

## User story

As an engine developer, I want every hidden attribute defined once in a registry, with typed Player and Team structs that round-trip through JSON, so that the generator, engine, modifiers, DB snapshots and API all share one vocabulary and new attributes can be added in one place.

## Context

**Rating scale (§5.1):** all hidden attributes are integers **1–100**, where 50 is league average. Keep the definitions in one registry, `internal/domain/attributes.go`, so new hidden stats are added in one place. The engine always reads hidden attributes, and visible ratings (E1.2) are display-only.

**Hidden attributes (initial set, §5.2):**

| Group | Attribute | Used for |
|---|---|---|
| Hitting | `Contact` | Probability of contact when swinging |
| | `Power` | Exit velocity mean |
| | `Eye` | Swing decisions on balls vs strikes |
| | `AvoidK` | Fouling off two-strike pitches |
| | `Gap` | Line-drive tendency and extra-base hit share |
| | `VsLHP`, `VsRHP` | Platoon split adjustment (**−15..+15**) |
| | `Bunting` | Sacrifice/bunt success |
| | `Clutch` | Small boost in high-leverage situations |
| Running | `Speed` | Home-to-first time, outfield coverage |
| | `BaseRunning` | Extra-base decisions, tag-ups |
| | `Stealing` | Jump and steal success |
| Fielding | `Range` | Fielder movement speed and coverage |
| | `Reaction` | Time before the fielder starts moving |
| | `Hands` | Converting reachable balls into outs; error rate |
| | `ArmStrength` | Throw velocity |
| | `ArmAccuracy` | Throwing error rate |
| | `Framing`, `Blocking` | Catchers: stolen strikes; PB/WP |
| Pitching | `Velocity` | Fastball speed band |
| | `Movement` | Weak contact, whiffs |
| | `Control` | Strike-zone rate, walk rate, HBP |
| | `Stamina` | Pitches before fatigue |
| | `Composure` | Performance with runners on or in high leverage |
| | `Holding` | Holding runners, pickoffs |
| General | `Durability` | Fatigue recovery |
| | `Consistency` | Day-to-day variance |
| | `Leadership` | Team morale (hook-driven) |

> **Range exception:** the plan gives `VsLHP` and `VsRHP` a −15..+15 range, which differs from 1–100. The registry must carry per-attribute `Min`, `Max` and `Default` (0 for the platoon attributes, 50 for the rest). Modifier clamping (§8.3: "Set (clamped 1..100)") must clamp to the registry's range, not a hard-coded 1..100.

**Types (§5.2, §5.3), to be implemented in `internal/domain`:**

```go
type Player struct {
    ID         PlayerID
    FirstName  string
    LastName   string
    Nickname   string            // used in narration occasionally
    Bats       Hand              // L, R, S (switch)
    Throws     Hand              // L, R
    Positions  []PositionRating  // eligible positions + proficiency 1-100
    Attrs      Attributes        // hidden attributes
    Pitches    []PitchType       // repertoire for pitchers
    Abilities  []AbilityRef      // IDs + params
    Traits     Traits            // tendencies, e.g. pull%, groundball%, aggressiveness
    Condition  Condition         // fatigue, morale; mutable across a season
}

type PitchType struct {
    Kind    PitchKind // FourSeam, Sinker, Cutter, Slider, Curve, Changeup, Splitter, Knuckle
    Grade   int       // 1-100 quality
    Usage   float64   // base selection weight
    VeloOff float64   // mph relative to fastball (e.g. -8 for changeup)
}

type Team struct {
    ID           TeamID
    City, Name   string
    Abbrev       string        // "BCN"
    Colors       [2]string
    LeagueID     LeagueID
    DivisionID   DivisionID
    Park         Park
    Roster       []PlayerID    // 26 active
    Lineups      Lineups       // VsRHP, VsLHP: 9 slots {PlayerID, Position}
    Rotation     []PlayerID    // 5 starters, rotation pointer persisted
    Bullpen      Bullpen       // Closer, Setup, Middle, Long
    Strategy     Strategy      // manager tendencies
}

type Park struct {
    Name                string
    Dimensions          FenceProfile // distance & wall height by spray angle
    HRFactor, HitFactor float64
    Climate             Climate      // base rain probability, temperature range
    Dome                bool         // disables weather events
}

type Strategy struct {
    StealAggression  int // 1-100
    BuntTendency     int
    HookQuickness    int // how fast starter is pulled
    IntentionalWalks bool
    DefensiveShift   int
}
```

The engine works on immutable roster **snapshots** taken at game start (D10). Snapshot types belong to the engine (`engine.TeamSnapshot`, E2.2) but are built from these domain types, so the domain types must deep-copy cleanly. Avoid shared slices or maps between copies.

## Scope

- [ ] `internal/domain/attributes.go`:
  - `type AttrID uint8` with one constant per attribute in the table above, plus `NumAttrs`.
  - `type AttrDef struct { ID AttrID; Key string /* "Contact" */; Group Group; Min, Max, Default int; Description string }`.
  - A registry `var Registry = [...]AttrDef{...}` with lookup helpers `AttrByKey(string) (AttrDef, bool)`, `AllAttrs() []AttrDef` and `AttrsInGroup(Group) []AttrDef`.
  - `type Attributes [NumAttrs]int16` (or `int`) with `Get(AttrID)`, `Set(AttrID, v)` (clamped to the registry range), `Clamp()` and `Validate() error`.
  - JSON: `Attributes` marshals to an object keyed by `Key` (`{"Contact":55,...}`), with keys sorted for stable output. Unmarshal rejects unknown keys and fills missing keys with `Default`, so old snapshots keep working when an attribute is added.
- [ ] Enums with `String()`, `MarshalText` and `UnmarshalText`: `Hand` (L/R/S), `Position` (P, C, 1B, 2B, 3B, SS, LF, CF, RF, DH), `PitchKind` (8 kinds), `BullpenRole` (Closer, Setup, Middle, Long), `Group`.
- [ ] Structs as above, plus supporting types:
  - `PositionRating{Position; Proficiency int}`
  - `AbilityRef{ID string; Params map[string]any}`
  - `Traits{PullPct, GroundBallPct, Aggressiveness float64 /* or int 1-100; document */}`
  - `Condition{Fatigue, Morale int}`
  - `Lineups{VsRHP, VsLHP [9]LineupSlot}` with `LineupSlot{PlayerID; Position}`
  - `Bullpen{Closer PlayerID; Setup, Middle, Long []PlayerID}`
  - `FenceProfile{Points []FencePoint}` with `FencePoint{SprayDeg, DistanceFt, WallHeightFt float64}` (sorted by spray, −45..+45)
  - `Climate{RainProb float64; TempMinF, TempMaxF float64}`
  - ID types `PlayerID`, `TeamID`, `LeagueID` and `DivisionID` as `string` newtypes (the plan uses IDs like `"p_1042"`)
- [ ] `(Player).Clone()` and `(Team).Clone()` deep-copy helpers.
- [ ] `Validate()` methods: attribute ranges, the player has at least one position, pitchers have at least one pitch with Grade 1–100 and Usage > 0, a team has 26 roster entries, lineups have 9 distinct players and cover the defensive positions plus the DH (universal DH; README assumption 4), the rotation has 5 entries, and every roster, lineup, rotation or bullpen reference is on the roster.
- [ ] Doc comment on the registry: "to add an attribute: add constant + Registry entry; update ratings.yaml if visible ratings use it".

## Out of scope

- Visible rating derivation: E1.2.
- Generation: E1.3, E1.4.
- DB tables: E1.6.
- Engine snapshot types and `GameState`: E2.2.
- Modifier application to attributes: E8.2. This story only provides the registry range used for clamping.
- Admin-only exposure of hidden attributes over the API: E12.6. DTOs live in `internal/api`, not here.

## Technical notes

- **Packages / files:** `internal/domain/{attributes,player,team,park,enums,validate}.go`.
- **Gotchas:**
  - Engine hot paths read attributes millions of times during calibration, so use the fixed array, not a `map[string]int`.
  - Modifiers (§8.3) target attributes by name (`Attr: "Contact"`), so `AttrByKey` must be exact and case-sensitive. Document the canonical spelling.
  - `domain` must not import `engine`. The engine imports `domain`.
  - JSON output must be byte-stable for the same value, because snapshots are stored in `setup_snapshot` and hashed for determinism tests. Sort map keys, and emit `Params` maps with sorted keys (the stdlib does this for maps).

## Acceptance criteria

- [ ] Every attribute from the §5.2 table exists exactly once in `Registry`. A test asserts the count, unique keys, unique IDs, and `Min < Max` with `Default` inside the range.
- [ ] Adding a hypothetical attribute only requires the constant plus the registry entry. Code elsewhere iterates `AllAttrs()` and does not list attributes by hand (verified by review and by a test that `Attributes` JSON contains every registry key).
- [ ] JSON round-trip: `Player` → JSON → `Player` and `Team` → JSON → `Team` are deep-equal for randomized values (property test over 1,000 generated values). Marshalling the same value twice produces identical bytes.
- [ ] Unmarshal of `Attributes` with an unknown key returns an error. A missing key gets its default.
- [ ] `Set` clamps to the registry range (`VsLHP` to −15..+15, others to 1..100).
- [ ] `Clone()` results share no slices or maps with the original (mutation test).
- [ ] `Validate()` catches each listed violation with a descriptive error (table test, one case per rule).

## Test plan

- Unit tests in `internal/domain` for the registry invariants, JSON round-trips and golden JSON for a fixed sample player (`testdata/player.golden.json`), clamping, clone and validation.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
