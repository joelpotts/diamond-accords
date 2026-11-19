# E1.4 — Team generator

| Field | Value |
|---|---|
| **Epic** | E1 — Domain Model & Data Generation |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E1.1, E1.3 |
| **Blocks** | E1.5, E2.8, E2.9, E11.1, E13.1, E2b.2, E10.1 |
| **Plan refs** | §5.3, §6.5, §13.1, §17 (calibration league), §19.2 (E1.4), README working assumptions 1, 4 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-05 (product decision): 9-player teams, fixed lineup, fully random.** This overrides anything below that conflicts with it (26-man rosters, two lineups, rotation, bullpen, `Strategy`, best-at-position selection, batting-order heuristic). As implemented in `internal/domain` and `internal/domain/gen`:
> - A team is 9 players: one generated for each of P, C, 1B, 2B, 3B, SS, LF, CF and RF. `domain.Team` has `Roster` (the 9) and one `Lineup [9]LineupSlot`, a shuffled batting order that includes the pitcher (no DH). `Team.Pitcher()` returns the player at P, who pitches every inning of every game.
> - There is no rotation, no bullpen, no vs-LHP/RHP lineups and no `Strategy` (no manager).
> - Parks, identity (city, nickname, abbreviation, colours) and leagues are as specified below. `NewTeamGenerator(seed, cfg)` and `GenerateLeague(opts, cfg)` take no rating weights.
> - Added AC (guard test `TestNothingIsOptimised`): over many teams, the best on-base hitter leads off no more often than chance, every position (pitcher included) sometimes leads off, and the pitcher is no better than the team average.
> - Rain removed 2026-11-06 (no rain in the game for now): parks get no rain probability; `Climate` is only the temperature range, and a dome just means climate-controlled (README working assumption 11).

> **Revised 2026-11-19 (planned): lore-aligned identity, [E1.7](E1-07-lore-aligned-generation.md).** E1.7 replaces `cities.txt` and `teams.txt` with `content/names/teams.yaml`: each team gets a sponsor (a megacorp or licensed independent faction, behind the scenes only), a `<prefix> <mascot>` name (the prefix stays in `City`), an abbreviation from the name, the sponsor's colours, and a park name that fits its wind profile. League and division names come from the same file. Park physics, rosters and batting orders for a seed don't change.

## User story

As a league creator, I want a seeded generator that builds complete teams (a 26-man roster with position coverage, lineups vs LHP and RHP, a 5-man rotation, bullpen roles and a park) so that any two generated teams can play a legal game straight away.

## Context

The `Team` type (§5.3, implemented in E1.1):

```go
type Team struct {
    ID; City, Name; Abbrev string; Colors [2]string; LeagueID; DivisionID
    Park     Park        // Dimensions FenceProfile, HRFactor, HitFactor, Climate, Dome
    Roster   []PlayerID  // 26 active
    Lineups  Lineups     // VsRHP, VsLHP: 9 slots {PlayerID, Position}
    Rotation []PlayerID  // 5 starters, rotation pointer persisted
    Bullpen  Bullpen     // Closer, Setup, Middle, Long
    Strategy Strategy    // StealAggression, BuntTendency, HookQuickness (1-100), IntentionalWalks bool, DefensiveShift
}
```

- **Universal DH** (README assumption 4): lineups contain 9 hitters, a DH included, and the pitcher does not bat.
- The bullpen roles feed the basic manager AI (E2.6: "bullpen by role/leverage", §6.5).
- Parks: `Dimensions` is a fence profile (distance and wall height by spray angle), used later for HR detection (E2b.2). `Climate` gives the base rain probability (default **5%**, **0% if dome**, §8.5) and the temperature range used by E10.1. `HRFactor` and `HitFactor` are park factors.
- League size is configurable. The default is 30 teams (2 leagues × 3 divisions, §13.1). Dev and test use smaller leagues, e.g. 6 teams (README assumption 1).
- Calibration needs an **average-rated league** (§17): a mode where every player is all-50 and every park is neutral.

## Scope

- [ ] `internal/domain/gen/team.go`:
  ```go
  type TeamOptions struct { Seed uint64; Mode Mode /* Normal | AllAverage */; NeutralPark bool }
  func (g *TeamGenerator) Team(opts TeamOptions) (domain.Team, []domain.Player)
  type LeagueOptions struct { Seed uint64; Teams, Leagues, DivisionsPerLeague int; Mode Mode }
  func GenerateLeague(opts LeagueOptions) (GeneratedLeague, error) // teams + players + league/division IDs
  ```
- [ ] Roster composition (26 = 13 position players + 13 pitchers; configurable constants):
  - 2 C, at least one natural player at each of 1B, 2B, 3B, SS, LF, CF and RF, 2–3 utility or bench players (IF and OF coverage), plus a DH-type bat.
  - 5 starting pitchers (archetypes Ace SP / Rotation SP) and 8 relievers (Power reliever / Control reliever / long man).
- [ ] Lineups `VsRHP` and `VsLHP`:
  - Pick the best fielder at each of the 8 positions by a simple value: the hitter's Batting visible rating (E1.2) plus their fielding at that position. The best remaining hitter is the DH.
  - Platoon preference: the VsLHP lineup favors high `VsLHP` hitters and the VsRHP lineup favors high `VsRHP` hitters (the platoon attribute adjusts the value).
  - Batting order heuristic: high OBP-ish (Contact + Eye) at 1–2, best Power at 3–4, and descending from there. Keep it simple and deterministic.
  - The 9 slots are distinct players covering C, 1B, 2B, 3B, SS, LF, CF, RF and DH exactly once.
- [ ] Rotation: the 5 starters ordered by Pitching visible rating, descending.
- [ ] Bullpen: Closer = best reliever by Pitching. Setup = the next 2. Long = the 1–2 relievers with the highest Stamina. Middle = the rest. Every reliever is in exactly one role.
- [ ] Park:
  - Name: "<City> Park/Field/Stadium" from the word lists.
  - Fence profile: points at spray −45, −30, −15, 0, 15, 30, 45 degrees, with distances LF line 310–345 ft, gaps 360–390, CF 395–420, RF line 310–345, and wall height 8–16 ft mostly, plus a 5% chance of one tall wall section (up to 37 ft).
  - `HRFactor`, `HitFactor ~ N(1.0, 0.05)` clamped to 0.85–1.15.
  - `Climate.RainProb` around 0.05 ± 0.03, temperature range by a random "region".
  - `Dome` in about 10% of parks, which sets `RainProb` to 0.
  - With `NeutralPark`, use a symmetric 330/375/400 profile, factors 1.0 and no dome.
- [ ] Identity: city, nickname, unique 3-letter `Abbrev` within the league, and two hex `Colors`, from `content/names/{cities,teams}.txt`. Team IDs are deterministic (`t_<n>`).
- [ ] `Strategy`: each 1–100 field `~ N(50, 15)` clamped. `IntentionalWalks` is true with 60% probability.
- [ ] `GenerateLeague`: assigns teams round-robin to `Leagues × DivisionsPerLeague` divisions and errors if `Teams` is not divisible. It returns stable league and division IDs and names.

## Out of scope

- Writing to the DB and idempotency: E1.5.
- Season config, schedule and formal league settings: E11.1, E11.2.
- Rotation-pointer persistence and between-game rest: E11.5.
- Detailed park physics usage: E2b.2.
- Weather generation from climate: E10.1.

## Technical notes

- **Packages / files:** `internal/domain/gen/{team,league,park}.go`, `content/names/{cities,teams}.txt`.
- **Gotchas:** keep determinism by giving each team its own sub-stream (`hash(seed, teamIndex)`) and building the players for that team from it. All selections (best-at-position, sorting) need total ordering with tie-breaks by PlayerID, because `sort.Slice` is not stable. Use `slices.SortStableFunc`.

## Acceptance criteria

- [ ] Every generated team passes `domain.Team.Validate()` (E1.1): 26 roster entries, 13 pitchers, 2 C, and lineups `VsRHP`/`VsLHP` each with 9 distinct players covering the 8 fielding positions plus DH exactly once, with every lineup player being a roster player.
- [ ] Every lineup player is eligible at their assigned position (it is in their `Positions`). DH can be anyone who is not a pitcher.
- [ ] The rotation has 5 distinct starting pitchers. Every reliever has exactly one bullpen role, and there is exactly one Closer.
- [ ] Park fence profile points are sorted by spray angle, with distances in the stated ranges and symmetric for a neutral park. Domes have `RainProb == 0`.
- [ ] `GenerateLeague(Teams: 30, Leagues: 2, DivisionsPerLeague: 3)` produces 30 teams, 6 divisions of 5 and unique abbreviations. `Teams: 6, Leagues: 2, DivisionsPerLeague: 1` works for dev. A non-divisible configuration returns an error.
- [ ] Same seed ⇒ identical league JSON. Generating a 30-team league takes under 1 second.
- [ ] `Mode: AllAverage` plus `NeutralPark` produces a calibration league with all attributes 50 and identical parks.

## Test plan

- Unit tests for each AC, plus a property test over 200 random seeds that every team validates.
- Golden JSON for one team (seed 7) with `-update`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
