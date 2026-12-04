# E21.5 — The Underdog

| Field | Value |
|---|---|
| **Epic** | E21 — Grievances and Team Abilities |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E21.3, E18.2, E24.1, E24.2 |
| **Blocks** | E22.2 |
| **Plan refs** | M5 plan §1 (Last place), §10.2, §10.3, §13 (Live game), §14 |
| **Area** | backend / content |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** The product owner decided how the unread attributes will count (2026-11-26): **Clutch** is a batter attribute that counts in pressure plate appearances (E24.1); **Composure** is a pitcher attribute (E24.2); **Consistency** is everyone's per-game form spread (E24.3); **Leadership, Stamina and Durability** are never read by the engine, only by abilities that scale with them (E24.4). Nothing to Lose keeps **Eye +10** (Composure is a pitcher attribute) with Contact +5. Rally Caps becomes **Contact +6 and Clutch +10** for batters, trailing in the 7th inning or later: the Contact part always helps, and the Clutch part adds to the pressure moments (down by one, or two outs with a runner in scoring position). Chip on the Shoulder's Composure is fine (pitcher). Depends on E24.1.

## User story

As a fan of a last-place team, I want my team to get a spark that kicks in only when it's behind, announced the first time it happens each game, so that a bad season leads to fighting comebacks rather than a consolation prize.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **The effects follow the 2026-11-26 revision,** not the Decisions section: Nothing to Lose gives batters Eye and Contact; Rally Caps gives batters Contact +6 **and Clutch +10** (not Contact +10). Scrappy and Chip on the Shoulder as written.
- **Tuned amounts** (`simcli team-abilities --ability <id> --games 4000`, engine `0.10.0+0ecd84d060cb`; target win% +1 to +6). As planned: Nothing to Lose (Eye 10, Contact 5) +0.75 ± 0.65; Rally Caps (Contact 6, Clutch 10) +2.75 ± 0.75; Scrappy (Speed 6, Stealing 8) +0.70 ± 0.75; Chip (Control 6, Movement 6) +0.70 ± 1.07. Rally Caps ships as planned. Shipped: **Nothing to Lose Eye +12, Contact +8** (+1.65 ± 0.73), **Scrappy Speed +12, Stealing +12** (+1.43 ± 0.92; at the +12 ceiling), **Chip on the Shoulder Control +10, Movement +10** (+1.43 ± 1.24; RA/9 −0.31 ± 0.07). One trial, more than one step at a time, aiming clear of the +1 floor given the ±0.7-1.2 intervals. Public descriptions carry the shipped amounts. No `unexpected_sign`.
- **`unexpected_sign` added to `simcli team-abilities`** (`Flags` in the JSON, a `flags:` line in the text): the win% delta below zero by more than two standard errors.
- **Chip on the Shoulder's `playerId`:** the kit's `Base` gained a `Player` field that `announce` passes on; the hook sets it to `hc.State.PitcherID()` (the team is fielding when it holds).
- **Tests:** scripted states read the effective values through `mods.Table` with `mods.NewCondEnv` (`TestUnderdogConditions`); the once-only announcement, including the worked example (`TestUnderdogAnnouncesOnce`); 60 real games per ability: at most one announcement, right before a pitch or pickoff, while trailing, and every game where the team never trailed is event-for-event identical to the game without the grant (`TestUnderdogInGames`). E21.3's `TestAward` and the league test now also see the Underdog grant (the league test checks exactly one, moving to the next last place).


> **Revised 2026-12-04 (note):** E21.4 built `simcli team-abilities` (`cmd/simcli/team_abilities.go`). It grants the ability with `params: {against: <opponent>}` (abilities that don't read it ignore it) and reports runs per game, win%, AVG, SLG and the pitcher's RA/9 with paired 95% CIs, but prints **no flags**: the `unexpected_sign` check below needs adding (or reading off the win% CI by hand).

> **Revised 2026-12-04 (note):** E24.2 replaced the runners-in-scoring-position Composure rule cited below with Rattled: a pitcher's Composure (Chip on the Shoulder) now shrinks the Control/Movement drop from their rattle level (`pitch.rattle`, `internal/engine/rattle.go`) on every pitch.

The second family of team abilities on E21.3's mechanism. Last place gets no consolation item (M5 plan §1); it gets one of four Underdog abilities for the next season.

### Product decisions (already made)

- **Who:** last season's last-place team (worst record; ties as in M5 plan §2, decided by E18.2) (§10.2).
- **When:** **only while trailing** in the game. Pure in-game state.
- **Pool** (one drawn each season so it varies):
  - *Nothing to Lose:* trailing by 3+, the batting team gets Composure +10 and Contact +5.
  - *Rally Caps:* trailing in the 7th inning or later, Clutch +10.
  - *Scrappy:* while trailing, Speed +6 and Stealing +8.
  - *Chip on the Shoulder:* while trailing, the pitcher gets Control +6 and Movement +6.
- **Announced when it first triggers each game:** *"Nothing to lose for the Sanitron Scrubbers."*
- Reads only in-game state and last season's results (§10.3). Boons only.

### How it works today

- **E21.3:** `teamabilities.Register` with `Announce: "first_trigger"`; the kit's `Base` adds the ability's `ThisGame` modifiers at `InningStart` of the top of the 1st, and `Base.FirstTrigger(hc, holds)` announces the first time `holds` is true; `TeamModifier` takes a condition; awarders get `AwardInput{Last, RNG}` with `RNG = rng.New(seed of the next season).Stream("team_abilities:<name>")`.
- **Conditions:** a modifier's `Condition` is evaluated for each actor each time it would apply; `state.ScoreDiff` is the actor's team minus the other (`internal/engine/mods/cond.go:29`, `:90`), `state.Inning`, `actor.IsBatter`, `actor.IsPitcher`, `actor.IsRunner` (`:46-61`). Code of Honor already uses `state.ScoreDiff <= -3` (`content/abilities/catalog-1.yaml:95`).
- **What the engine reads.** A grep of `internal/engine` shows Clutch, Stamina, Durability, Consistency and Leadership are **never read**, and Composure is read only for the pitcher with runners in scoring position (`internal/engine/pitch/resolver.go:55`). Batters' Contact, Power, Eye, AvoidK and Gap are read (`internal/engine/resolver.go`); Speed and Stealing by running and steals (`internal/engine/chaos.go`, `runners.go`); the pitcher's Control and Movement by every pitch (`internal/engine/pitch/resolver.go`).
- **A/B tooling:** `simcli team-abilities` (E21.4) toggles one team grant over paired games on the average league.

### Decisions

- **Decision: Nothing to Lose uses Eye instead of Composure.** A batter's Composure is never read, so the plan's "Composure +10" would do nothing. The idea is a team that relaxes when the game looks lost; for batters that's patience at the plate. Batters get **Eye +10 and Contact +5** (same sizes as the plan).
- **Decision: Rally Caps uses Contact instead of Clutch.** Clutch is never read, so "Clutch +10" would do nothing. Rally Caps gives batters **Contact +10** (same size), 7th inning or later while trailing.
- **Decision: Scrappy and Chip on the Shoulder stay as written:** Speed, Stealing, Control and Movement are all read.
- **Decision: the draw is uniform over the four**, from the awarder's stream, independent of last season's draw. A team that finishes last twice may get the same one again.

## Scope

- [ ] Register four team abilities in `internal/teamabilities/underdog.go`, each Family "Underdog", Version "1", Announce `first_trigger`, Importance 1, Faction "Accord League" (internal) and an origin in the lore's voice (internal), `AppliesTo` nil (every game of the team), source `team:<id>`:

| id | Name | Modifiers (`ThisGame`, on the team's side) | Holds (for the announcement, at `BeforePitch`) | Public description |
|---|---|---|---|---|
| `nothing_to_lose` | Nothing to Lose | Eye +10, Contact +5, condition `actor.IsBatter && state.ScoreDiff <= -3` | the team is batting and trails by 3 or more | "When the team trails by 3 or more, its batters get Eye +10 and Contact +5." |
| `rally_caps` | Rally Caps | Contact +10, condition `actor.IsBatter && state.Inning >= 7 && state.ScoreDiff < 0` | the team is batting, 7th inning or later, trailing | "From the 7th inning on, while trailing, its batters get Contact +10." |
| `scrappy` | Scrappy | Speed +6, Stealing +8, condition `state.ScoreDiff < 0` | the team is batting, trailing, with a runner on | "While trailing, the whole team gets Speed +6 and Stealing +8." |
| `chip_on_the_shoulder` | Chip on the Shoulder | Control +6, Movement +6, condition `actor.IsPitcher && state.ScoreDiff < 0` | the team is fielding and trailing | "While trailing, its pitcher gets Control +6 and Movement +6." |

  The announcement (`team_ability_active`, trigger `first_trigger`) lists the effects; Chip on the Shoulder sets `playerId` to the team's pitcher, so narration has `.Player`.
- [ ] Awarder `underdog`: if `Last` is set, one grant for it: `ids := []string{"chip_on_the_shoulder", "nothing_to_lose", "rally_caps", "scrappy"}` (sorted), `ids[RNG.IntN(4)]`, params none, source `last_place`.
- [ ] **Worked example.** The Sanitron Scrubbers finished last in Season 3 and drew Nothing to Lose for Season 4. Down 1-5 in the top of the 4th, they come to bat: at the first pitch, `ScoreDiff` is -4 for their batter, so the modifiers apply to that pitch and the hook announces *"Nothing to lose for the Sanitron Scrubbers."* They score three to make it 4-5; from the next pitch on the condition is false and nothing applies. If they fall behind by 3 again later, the boost comes back without another announcement.
- [ ] Narration in `content/narration/team_abilities.yaml`, 5 lines each:

```yaml
- key: team_ability.nothing_to_lose.active
  text:
    - "Nothing to lose for the {{.Team.City}} {{.Team.Name}}."
    - "Way down, and the {{.Team.Name}} look loose. Nothing to lose."
    - "The {{.Team.Name}} are swinging free now. What's the worst that happens?"
    - "Way behind, and the {{.Team.Name}} have stopped worrying about it."
    - "The {{.Team.Name}} dugout has gone very calm. Nothing to lose."
- key: team_ability.rally_caps.active
  text:
    - "Rally caps on in the {{.Team.Name}} dugout."
    - "Late, behind, and the {{.Team.Name}} have turned their caps inside out."
    - "The {{.Team.Name}} reach for the rally caps."
    - "Rally caps! The {{.Team.City}} {{.Team.Name}} aren't done yet."
    - "Every cap in the {{.Team.Name}} dugout is on backwards now."
- key: team_ability.scrappy.active
  text:
    - "The {{.Team.Name}} are getting scrappy."
    - "Behind, and the {{.Team.Name}} start running on everything."
    - "The {{.Team.City}} {{.Team.Name}} will take any base they can get."
    - "Scrappy baseball from the {{.Team.Name}}: dirt on every uniform."
    - "The {{.Team.Name}} are running like there's a prize for extra bases."
- key: team_ability.chip_on_the_shoulder.active
  text:
    - "{{.Player.Last}} takes the mound with a chip on the shoulder."
    - "Behind, and {{.Player.Last}} is pitching angry."
    - "The {{.Team.Name}} are down, and {{.Player.Last}} has taken it personally."
    - "{{.Player.Last}} bears down. The {{.Team.Name}} aren't going quietly."
    - "There's a chip on the shoulder of {{.Player.Last}} now, and the pitches show it."
```

- [ ] **The A/B run:** `simcli team-abilities --ability <id> --games 4000` for each of the four (E21.4's command). **Tuning target:** each one's win% delta between +1 and +6 points (it only applies while trailing, so it should help comebacks, not flip a last-place team into a contender), and no `unexpected_sign` (a negative delta beyond 2 standard errors). Out of range: change that ability's amounts in steps of 1 (between +3 and +12) and record the measured numbers and final amounts in the story's Revised note and `docs/abilities.md`.
- [ ] Docs: the Underdog pool in `docs/abilities.md`'s team abilities section, with the decisions and the measured numbers.

## Out of scope

- The mechanism (E21.3), the Grudge (E21.4), UI badges (E23.3), the Reveal listing (E19.6, E23.1).
- A consolation item for last place: decided against.

## Technical notes

- **Packages / files:** `internal/teamabilities/underdog.go`, `content/narration/team_abilities.yaml`, `docs/abilities.md`.
- **Determinism:** the hooks draw nothing; the draw of which Underdog is the awarder's own stream. Modifiers are conditional, so a game where the team never trails plays exactly as without the ability (only the hook's presence in `games.hooks` differs); a test checks that a game where the team never trails has exactly the same events with and without the grant (and no `team_ability_active`).
- **Announcement timing:** `holds` is checked at `BeforePitch`; a steal rolled before the first pitch while trailing can use Scrappy's modifiers one beat before the announcement. Accepted (E21.3).

## Acceptance criteria

- [ ] With `season_results` naming a last-place team L, the next season's config has exactly one Underdog grant for L, chosen by the awarder's stream (the same seed gives the same choice; over 1,000 seeds each of the four appears 20-30% of the time).
- [ ] Each of the four applies its modifiers only while its condition holds (a test with a scripted game state reads the effective values), and announces exactly once per game, at the first pitch where it holds, narrated from its key; a game where L never trails has no announcement.
- [ ] Chip on the Shoulder's announcement carries the pitcher's `playerId`.
- [ ] `simcli team-abilities` runs for all four and the shipped amounts meet the tuning target (numbers recorded).

## Test plan

- `go test ./internal/teamabilities ./internal/narration ./internal/league ./cmd/simcli -count=1`.
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`.
- `go run ./cmd/simcli team-abilities --ability nothing_to_lose --games 4000` (and the other three).
- `make calibrate-smoke` (unchanged).
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
