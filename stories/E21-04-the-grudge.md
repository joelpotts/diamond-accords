# E21.4 — The Grudge

| Field | Value |
|---|---|
| **Epic** | E21 — Grievances and Team Abilities |
| **Milestone** | M5 |
| **Points** | 2 |
| **Depends on** | E21.3, E18.2, E24.1, E24.2 |
| **Blocks** | E22.2 |
| **Plan refs** | M5 plan §1 (Runner-up), §10.1, §10.3, §13 (Live game), §14 |
| **Area** | backend / content |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** Reverses this story's "Clutch +6 becomes Gap +6" decision, because the product owner decided how the unread attributes will count (2026-11-26): **Clutch** is a batter attribute that counts in pressure plate appearances (E24.1); **Composure** is a pitcher attribute (E24.2); **Consistency** is everyone's per-game form spread (E24.3); **Leadership, Stamina and Durability** are never read by the engine, only by abilities that scale with them (E24.4). The Grudge is the plan's original **Contact +6 and Clutch +6 for every batter, Composure +6 for the pitcher**, for the whole game against the champion. Clutch counts only in pressure plate appearances, which fits a grudge match. Depends on E24.1; until it lands, the Clutch part does nothing.

## User story

As a fan, I want last season's runner-up to come out swinging whenever they meet the champion, with the broadcast saying so before first pitch, so that second place means something the next season.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **The effect is the 2026-11-26 revision's,** not the Decisions section's Gap swap: Contact +6 and Clutch +6 for every batter (`actor.IsBatter`), Composure +6 for the pitcher (`actor.IsPitcher`). The Meta's Description says so: "Contact and Clutch +6 for every batter and Composure +6 for the pitcher in games against the {opponent}." The announcement's effects are those three.
- **Built as specified otherwise:** `internal/teamabilities/grudge.go` (Meta, `Base` hook, `awardGrudge`, exported `GrudgeID` and amounts), the six narration lines, `simcli team-abilities`.
- **Tuning** (`simcli team-abilities --ability grudge --games 4000`, engine `0.10.0+0ecd84d060cb`): win% +9.2 ± 1.8 points, inside the +4 to +12 target, so the amounts stay +6. Runs per game +0.96 ± 0.10, AVG +.021, SLG +.057; the pitcher's RA/9 −0.06 ± 0.09 (not significant: Composure +6 is small next to the batting boost).
- **The A/B command** grants `{against: <opponent>}` with source `experiment`, reports runs per game, win%, AVG, SLG (per-game means) and the pitcher's RA/9 with paired 95% CIs, and prints no flags. Same output for any `--workers` (tested).
- **Tests:** the effective values are read through the engine's modifier table by wrapping the pitch model (`PitchView.Players.Eff` on every pitch: R's batters +6 Contact and Clutch, R's pitcher +6 Composure, nobody on C moved), in ten all-average games and again after C is Hoppered (a new roster under C's team ID). E21.3's `TestAward` now also sees the real Grudge grant, and the league test uses the real Grudge instead of its stand-in `test_vendetta`, adding the move to season 2's runner-up.
- `make calibrate-smoke` unchanged (no team abilities in calibration; no engine change).

> **Revised 2026-12-04 (note):** E24.2 replaced the runners-in-scoring-position Composure rule cited below with Rattled: the pitcher's Composure +6 now shrinks the Control/Movement drop from their rattle level (`pitch.rattle`, `internal/engine/rattle.go`) on every pitch, not only with runners in scoring position.

The first real team ability on E21.3's mechanism.

### Product decisions (already made)

- **Who:** last season's runner-up. It passes to the new runner-up each season (or stays if they're second again) (M5 plan §10.1).
- **When:** only in games against **last season's champion**.
- **Announcement:** a `team_ability_active` event **before first pitch**, with a narration line: *"The Helios Blackout haven't forgotten last season. They're out for revenge."*
- **Effect (decided: a fixed boost):** the whole team gets Contact +6, Composure +6 and Clutch +6 for the game, whatever the champion's crown count. The numbers get tuned with an A/B run like `simcli abilities`.
- **If the champion is Hoppered,** the team still exists, so the Grudge still applies ("it's about the jersey").
- Reads only in-game state and last season's results (§10.3).

### How it works today

- **E21.3:** `teamabilities.Register(id, Factory, Meta)` with `Meta.AppliesTo`, `Announce: "pregame"`, the kit's `Base` (adds modifiers and announces at `InningStart` of the top of the 1st), `TeamModifier`, `Announce`, awarders (`RegisterAwarder`, `AwardInput{Champion, RunnerUp, Last, RNG}`), `BuildHooks` for in-memory games, and the narration namespace `team_ability.<id>.active` with `.Team` and `.Opponent`.
- **E18.2:** `season_results` with champion and runner-up flags.
- **What the engine reads.** A grep of `internal/engine` shows Clutch, Stamina, Durability, Consistency and Leadership are **never read**, and Composure is read only for the **pitcher**, with runners in scoring position (`internal/engine/pitch/resolver.go:55`: Control and Movement move by `(Composure − 50) × ComposureK`). Contact, Power, Eye, AvoidK and Gap are read for batters (`internal/engine/resolver.go`).
- **A/B tooling:** `simcli abilities-report` (`cmd/simcli/abilities_report.go`, `internal/calibration/abilities`) runs paired games with and without one player's ability on the average league (`docs/abilities.md`, "The A/B experiment"). `abilities.PairedMean(x, y, z)` (`internal/calibration/abilities/stats.go:78`) gives a paired difference with a confidence interval. It knows only player abilities (a `Holder` is a player).

### Decisions

- **Decision: Clutch +6 becomes Gap +6.** As specified, the Grudge's Clutch +6 would change nothing (the engine never reads Clutch), and Composure +6 would help only the pitcher. To keep the plan's intent (a whole team that comes out swinging, three +6 boosts) with an effect on the field: **batters get Contact +6 and Gap +6, the pitcher gets Composure +6** (it applies with runners in scoring position). Gap is the closest batting attribute to a clutch boost without the size of Power. The A/B run below decides whether the numbers stay; the shape (two batting boosts, one pitching) is fixed by this story.
- **Decision: the runner-up gets no Grudge if there's no distinct champion** (impossible with E18.2's tiebreakers, but the awarder checks).
- **Decision: a team A/B mode.** `abilities-report` holds one player; the Grudge holds a team. Add `simcli team-abilities`, which shares the average league, seeds and `PairedMean` but toggles a team grant.

## Scope

- [ ] Register `grudge` in `internal/teamabilities/grudge.go`:
  - Meta: Name "The Grudge", Family "Grudge", Description "Contact and Gap +6 for every batter and Composure +6 for the pitcher in games against the {opponent}.", Faction "Accord League" (internal), an origin in the lore's voice (internal), Version "1", Announce `pregame`, NarrationKey `team_ability.grudge.active`, Importance 2 (it reaches the Live Board ticker), `AppliesTo`: the opponent is `params.against`.
  - Hook: `Base` with three `TeamModifier`s on the team's side, `ThisGame`: `Contact +6` and `Gap +6` with condition `actor.IsBatter`, and `Composure +6` with condition `actor.IsPitcher`. Source `team:grudge`.
  - Announcement: `team_ability_active`, trigger `pregame`, effects `[{Contact, add, 6, ThisGame, team}, {Gap, add, 6, ThisGame, team}, {Composure, add, 6, ThisGame, team}]`.
- [ ] Awarder `grudge`: if `RunnerUp` and `Champion` are set and differ, one grant `{abilityId: "grudge", teamId: RunnerUp, params: {"against": Champion}, source: "runner_up"}`. Draws nothing.
- [ ] Narration `team_ability.grudge.active` in `content/narration/team_abilities.yaml` (6 lines):

```yaml
- key: team_ability.grudge.active
  text:
    - "The {{.Team.City}} {{.Team.Name}} haven't forgotten last season. They're out for revenge."
    - "The {{.Opponent.Name}} on the schedule, and the {{.Team.Name}} remember every inning of last season."
    - "Last season ended one way. The {{.Team.Name}} would like a word with the {{.Opponent.Name}} about it."
    - "This one is personal for the {{.Team.City}} {{.Team.Name}}."
    - "The {{.Team.Name}} finished second last season. They know exactly who finished first."
    - "Same jersey across the field as last season. The {{.Team.Name}} are out for revenge."
```

- [ ] **The A/B run:** `simcli team-abilities --ability grudge --games 4000 [--seed 1] [--workers N] [--json]`. On the average league (calibration's teams and neutral park), game `i` is played twice with the same seed and teams, with and without the grant (the holder home in odd games, away in even, the opponent as `against`). It reports, with 95% CIs from `PairedMean`: the holder team's runs per game, its win%, its batters' AVG and SLG, and its pitcher's runs allowed per 9. Document it in `cmd/simcli/README.md` and `docs/abilities.md`.
- [ ] **Tuning target:** the Grudge's win% delta between +4 and +12 points (a real edge in one matchup a season, about 12 games, not a sure thing). If the measured delta is outside it, change the amounts (all three together, in steps of 1, between +3 and +10) and record the numbers and the final amounts in the story's Revised note and `docs/abilities.md`.
- [ ] Docs: the Grudge in `docs/abilities.md`'s team abilities section, with the decision above and the measured numbers.

## Out of scope

- The mechanism (E21.3), the Underdog (E21.5), badges in the UI (E23.3), the Reveal listing (E19.6, E23.1).
- A crown-scaled Grudge: decided against (a fixed boost).

## Technical notes

- **Packages / files:** `internal/teamabilities/grudge.go`, `content/narration/team_abilities.yaml`, `cmd/simcli/team_abilities.go`, `cmd/simcli/README.md`, `docs/abilities.md`.
- **Determinism:** the Grudge draws nothing; its only effect is three modifiers and one event. Games that aren't runner-up vs champion are unchanged.
- **Replays:** `against` is in the grant's params, stored in the game's `hooks` and `setup_snapshot.teamAbilities`, so a game never reads standings.

## Acceptance criteria

- [ ] With `season_results` naming a champion C and runner-up R, the next season's config has exactly one `grudge` grant for R against C; a season later it moves to the new runner-up.
- [ ] R's games against C (home and away) get the `team:grudge:R` hook, and announce it before the first `inning_start`, narrated from `team_ability.grudge.active`; R's other games, and C's games against anyone else, don't.
- [ ] In those games R's batters read Contact and Gap +6 and R's pitcher reads Composure +6 (a test reads effective values through the engine's modifier table), and events they changed carry `team_active:grudge`.
- [ ] After C is Hoppered (fixture: new players, same team ID) the Grudge still applies.
- [ ] `simcli team-abilities --ability grudge --games 4000` runs, gives the same output for any `--workers`, and the shipped amounts meet the tuning target (numbers recorded).

## Test plan

- `go test ./internal/teamabilities ./internal/narration ./internal/league ./cmd/simcli -count=1`.
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`.
- `go run ./cmd/simcli team-abilities --ability grudge --games 4000`.
- `make calibrate-smoke` (unchanged: calibration has no team abilities).
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
