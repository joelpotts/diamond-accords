# E21.2 — Verdicts and Settlements

| Field | Value |
|---|---|
| **Epic** | E21 — Grievances and Team Abilities |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E21.1, E19.1, E20.2, E18.4, E19.6, E21.3 |
| **Blocks** | E23.1 |
| **Plan refs** | M5 plan §1 (Grievances), §2 (Audit, Reveal), §6.1, §8 (intro), §8.1, §8.6, §9, §11.2 |
| **Area** | backend / content |
| **Status** | Done |

> **Revised 2026-11-26 (planned):** From E19.6: the Reveal itself skips a Hoppered team's Settlement step, so the skip lives in one place (still write the `settlement_skipped` ledger row from `ApplySettlements` when called for such a team).

> **Revised 2026-12-03 (planned):** From E19.5 (implemented): a change to another team's player (a theft's victim, a defendant) sets its own `TeamID` (the Reveal keeps it) and `OtherTeamID`; `store.OffseasonReveal` groups ledger rows by block (reveal order), so it shows in the receiver's entry. Pick victims with `Context.Above(team)` (teams that finished above, best first) and reuse `items.source`-style best-OPS picks with `Context.ByStat`.

> **Revised 2026-12-04 (planned):** From E20.2 (implemented): there's no `gear.Receive`. Seized Property uses `c.GiveGear(piece, player, gear.EventSeized, "seized_property")` (the full-slot rule) and `c.WeakestHolder(team, slot, ok)` with `c.CanHand` as `ok`; the defendant's pieces are `c.GearOf(team)` (by serial). Gear is on `c.League.Gear` (nil without a catalog: then the item must be ineligible, `c.HasGear()`). `dto.GearChanges` already maps `seized` to the public kind `seized`.

> **Revised 2026-12-07 (implemented):** What differs from the text below:
> - **Verdicts** are one SQL update (`DecideGrievances` in `queries/grievances.sql`, called by `league.DecideGrievances` from the Audit's transaction before the Audit rows are written), counting final season games between the pair, as `store.HeadToHead` does; not a `HeadToHead` call per pair.
> - **The Audit's `verdicts`** reuse the `GET /seasons/{id}/grievances` entry (`dto.Grievance`), so `series` also has `remaining` (0 once the season is closed). Only decided Grievances are listed.
> - **No `league.ApplySettlements`:** `offseason` is pure, so the step is `offseason.SettlementStep` (built by `weekend` from `ListUpheldGrievances` when `Revealer.Steps` leaves `Settlement` nil) in the Reveal's existing extension point. The context field is `Context.Defendant` (not `Opponent`), plus `Context.Items` (the registry, for Out-of-Court), both set only while it applies.
> - **The stream** is the Reveal's existing `offseason.settlement:<plaintiff>` (as for every Reveal step), not `settlement:<plaintiff>`. If the drawn item changes nothing, the others are tried in ID order, like a Reveal item.
> - **Ledger rows** have source `settlement` and the real change kinds (`attributes`, `ability`, `gear`, `team_ability`, `settlement_skipped`), not kind `settlement`; the Grievance's `stakes` and `defendant` are in `targets.params`.
> - **The Hoppered skip** is in `offseason.Reveal`: a Settlement step that implements `offseason.Skipper` writes the `settlement_skipped` row (`params.reason = "hopper"`) for a Hoppered upheld plaintiff.
> - **The Injunction item** writes no grant itself (items are pure): it returns one `team_ability` change, and the Revealer turns it into the grant for the next season number (`league.GrantTeamAbility`, source `settlement`, params `{against}` only), after E21.3's awards. It is ineligible in a season without a number (no next season to grant for), so "always eligible" holds for every numbered season.
> - **Intellectual Property** uses the player's `Receivable` list (the abilities their group may receive) for "may hold". **Seized Property** reuses the Heist's take helpers (E20.2's `GiveGear` full-slot rule), gear event `seized`. **Out-of-Court** draws among the eligible candidate-pool `upgrade` items and records the one applied in `params.settlementUpgrade`.
> - **The Reveal's `settlement`** is a new `SettlementDTO` (`{stakes, defendant, itemId, name, description, changes, teamAbility?}`, or `{stakes, defendant, skipped: "hopper", changes: []}`), not `RevealChangeDTO`; seized gear is in the team's `gear` list.
> - **Item tags:** damages `contact`, injunction `composure`, punitive `underdog`, IP `oddity`, Out-of-Court `team`, seized `gear`. Documented in `docs/offseason.md` (Settlements), with pointers from `docs/league.md` and `docs/abilities.md`.

## User story

As a fan, I want each Grievance decided on Saturday by the head-to-head series, and every winning plaintiff paid a Settlement on Sunday at the defendant's expense, so that a season-long grudge ends with something changing hands.

## Context

E21.1 files the Grievances and tracks the series. This story decides them in the Audit and pays the winners in the Reveal.

### Product decisions (already made)

- **Verdict (Saturday, the Audit):** the plaintiff wins if it won the head-to-head series. Ties go to the defendant ("dismissed") (M5 plan §9). Verdicts are published with the Audit (§6.1).
- **Plaintiff wins** → **one Settlement item** on Sunday, on top of its candidate draw. The defendant gets nothing either way (§9, §8.6).
- **Settlements always involve the defendant** (§8.6):

| Item | Effect |
|---|---|
| Damages Awarded | The plaintiff's worst batter copies the defendant's best batter's best attribute (copy, no loss) |
| Injunction | For the next season, the plaintiff's pitcher gets Composure +6 in games against the defendant |
| Punitive Damages ⚖ | One attribute point transfer: up to 4 points of one attribute from the defendant's best player to the plaintiff's worst |
| Intellectual Property | The plaintiff copies one ability held by a defendant player (to a random eligible player, under the cap) |
| Out-of-Court Settlement | A plain random upgrade from §8.1 |
| Seized Property ⚖ | The plaintiff takes one piece of the defendant's gear (§8.7) |

- Items are boons for the receiver; taking from another team is allowed (§1, §8). Caps: +15 growth over generated, never above the attribute's max; 3 abilities per player with the oldest forgotten (§11.2).
- Selection terms: "by stats" uses the season just audited; random uses a seeded stream; ties are seeded (§8).
- A Hoppered team skips its candidate item that Sunday (§11.1); the same applies to its Settlement (see Decisions).

### How it works today

- **E21.1:** table `grievances` (`season_id`, `plaintiff_id`, `defendant_id`, `stakes`, `verdict` NULL / `upheld` / `dismissed`, `decided_at`), `store.SeasonGrievances`, `GET /seasons/{id}/grievances`, the standings column and the team-page block (which already show a verdict when there is one).
- **E17.2:** `store.HeadToHead`, the W-L between every pair of teams in a season from final games.
- **E18.4:** the Saturday Audit step (one transaction) and `GET /seasons/{id}/offseason` (audit part).
- **E19.1:** the item registry (code items with metadata, eligibility, target helpers such as worst/best batter by OPS, the caps, a new `player_attributes` version per change, the `offseason_changes` ledger, `player_abilities.acquired_season` and `source`).
- **E19.2:** the §8.1 upgrade items as content.
- **E19.6:** the Sunday Reveal, last place to champion, in one transaction, with a Settlements extension point (a no-op until this story).
- **E20.1 / E20.2:** `gear.Stronger`, `gear.Receive` (the full-slot rule), `gear.WeakestHolder`, `gear_events` (kind `seized`).
- **E21.3:** `league.GrantTeamAbility(ctx, q, seasonNumber, grant)`, `teamabilities.Register`, the kit's `Base` (modifiers and a `pregame` announcement at the top of the 1st), `Meta.AppliesTo`, narration `team_ability.<id>.active` with `.Team`, `.Opponent` and `.Player`.
- **E22.1:** a team that wins its third crown is Hoppered at the end of the Reveal and skips its item.
- **What the engine reads:** Composure only for the pitcher, with runners in scoring position (`internal/engine/pitch/resolver.go:55`); Clutch, Stamina, Durability, Consistency and Leadership never (E20.1's `gear.InertAttrs`).

### Decisions

- **Decision: this story depends on E18.4, E19.6 and E21.3** as well as the listed ones: the verdict runs inside the Audit step, the Settlement inside the Reveal, and the Injunction is a team ability.
- **Decision: verdict values** are `upheld` (the plaintiff won more head-to-head games) and `dismissed` (fewer or equal). Only final games count (a failed game counts for neither side).
- **Decision: a Hoppered plaintiff gets no Settlement.** E22.1 decides the Hopper at the end of the Reveal, but whether a team is about to be Hoppered (its third crown) is known from E18.2's results before the Reveal starts; the Settlement step skips such a plaintiff and writes a ledger row `settlement_skipped` with reason `hopper` so the Offseason page can say so. Its verdict still stands.
- **Decision: a Settlement is drawn uniformly among the eligible ones.** Injunction is always eligible, so a winning plaintiff always gets one.
- **Decision: "best attribute" means the highest standard attribute the engine reads** (not platoon, not `gear.InertAttrs`), ties by key; "best player" and "worst player" are by visible Overall (`player_attributes.visible`), ties by lineup slot; "best batter" / "worst batter" by season OPS (E19.1's helper), ties seeded.
- **Decision: Punitive Damages may lower the defendant's attribute** (taking from another team is allowed), never below the attribute's minimum, and never below the defendant's generated value minus 15 (a floor mirroring the growth cap, so a team can't be drained over many seasons).
- **Decision: the Injunction announces before first pitch,** like the Grudge: *"An injunction is in effect for the Litigrate Gavels today."* It states a fact and explains nothing.

## Scope

### 1. Verdicts (Saturday)

- [x] `league.DecideGrievances(ctx, q, seasonID, now)`: for each Grievance without a verdict, `store.HeadToHead` for the pair → `upheld` if plaintiff wins > defendant wins, else `dismissed`; sets `decided_at`. Idempotent (decided rows are left alone). E18.4's Audit step calls it in its transaction.
- [x] Verdicts in E18.4's `GET /seasons/{id}/offseason` audit part: `verdicts: [{plaintiff, defendant, stakes, series: {plaintiffWins, defendantWins}, verdict}]`, and in `GET /seasons/{id}/grievances` (`verdict` is no longer null). Docs and exact-key tests updated.

### 2. The Settlement pool (code items in E19.1's registry, kind `settlement`)

Settlement items are never candidates (E18.4 skips kind `settlement`); they're applied only by the Settlement step. Each gets the plaintiff as the receiver and the defendant as the opponent in its context (add an `Opponent` field to E19.1's item context if it doesn't have one). Each has an eligibility check, a public description and an internal faction (Litigrate for all six, E20.1's faction list) and origin.

| id | Name | Eligible when | Public description |
|---|---|---|---|
| `damages_awarded` | Damages Awarded | the plaintiff's worst batter can gain in the defendant's best batter's best attribute (or the next best) under the caps | "A plaintiff's batter is awarded a defendant's best trait." |
| `injunction` | Injunction | always | "Next season, the plaintiff's pitcher is calmer against the defendant." |
| `punitive_damages` | Punitive Damages ⚖ | some attribute can move at least 1 point under both caps | "Up to 4 points of one attribute change hands." |
| `intellectual_property` | Intellectual Property | a defendant player holds an ability that some plaintiff player may hold and doesn't | "The plaintiff copies one of the defendant's abilities." |
| `out_of_court_settlement` | Out-of-Court Settlement | at least one E19.2 §8.1 item is eligible for the plaintiff | "A quiet upgrade, no questions asked." |
| `seized_property` | Seized Property ⚖ | the defendant holds any gear | "The plaintiff takes a piece of the defendant's gear." |

- [x] **Damages Awarded.** Source = the defendant's best batter by OPS; their attributes sorted by value (high first, ties by key), engine-read standard attributes only. Target = the plaintiff's worst batter by OPS. Take the first attribute where `min(source value, generated + 15, max) > target value` and set the target's value to that (a new `player_attributes` version through E19.1).
  - Worked example: the defendant's best batter has Power 88, Contact 80; the plaintiff's worst batter has Power 61 (generated 58) and Contact 70 (generated 70). Power: min(88, 73, 100) = 73 > 61 → Power becomes 73. The ledger row's before/after shows Power 61 → 73.
- [x] **Injunction.** Register team ability `injunction` (E21.3): Family "Injunction", Name "Injunction", Description "Composure +6 for the pitcher in games against the {opponent}.", Version "1", Announce `pregame`, Importance 1, `AppliesTo`: the opponent is `params.against`; one `TeamModifier` Composure +6 with condition `actor.IsPitcher`; the announcement carries the pitcher's `playerId`. The item calls `league.GrantTeamAbility` for the next season number: `{abilityId: "injunction", teamId: plaintiff, params: {"against": defendant}, source: "settlement"}`. Narration `team_ability.injunction.active` (3 lines):

```yaml
- key: team_ability.injunction.active
  text:
    - "An injunction is in effect for the {{.Team.City}} {{.Team.Name}} today."
    - "{{.Player.Last}} takes the mound against the {{.Opponent.Name}} with an injunction in hand."
    - "The paperwork is in order. The {{.Team.Name}} have an injunction against the {{.Opponent.Name}}."
```

- [x] **Punitive Damages ⚖.** Donor = the defendant's best player by Overall, receiver = the plaintiff's worst by Overall. Candidates: engine-read standard attributes where `n = min(4, donor value − max(attr min, donor generated − 15), min(receiver generated + 15, max) − receiver value) ≥ 1`, sorted by key; pick one uniformly from the item's stream; move `n` points (a new attribute version for both players, two ledger rows).
- [x] **Intellectual Property.** Candidates: (defendant ability, plaintiff player) pairs where the plaintiff player may hold it (`Registry.Drawable` for their group) and doesn't, abilities from `player_abilities` only (never gear abilities), sorted by ability ID then lineup slot; pick one uniformly; add it through E19.1's ability helper (the 3-ability cap forgets the oldest; the ledger shows "…forgets X"). The defendant keeps theirs.
- [x] **Out-of-Court Settlement.** The eligible §8.1 items (E19.2's ids), sorted by id; pick one uniformly and apply it to the plaintiff as a normal item.
- [x] **Seized Property ⚖.** The defendant's pieces sorted by serial; pick one uniformly; `gear.Receive` it to the plaintiff's weakest holder in that slot, with `gear_events.kind = 'seized'` (E20.3 reads `source = seized_property` as stolen).

### 3. The Settlement step (Sunday)

- [x] `league.ApplySettlements` runs in E19.6's Settlements extension point, inside the Reveal transaction, for each `upheld` Grievance in the Reveal's order, in the plaintiff's turn after its drawn item: skip a plaintiff about to be Hoppered (Decision), otherwise draw one eligible Settlement uniformly from `rng.New(seasonSeed).Stream("settlement:" + plaintiffID)` (the closed season's seed) over the sorted eligible ids, and apply it. One ledger row per change, kind `settlement`, with the Grievance's stakes in the row's JSON for the Offseason page.
- [x] Docs: `docs/league.md` (or E19.1's items doc) gets Grievance verdicts and Settlements; `docs/abilities.md` lists the Injunction under team abilities.

## Out of scope

- Filing and the series score: E21.1. The Offseason page's verdict and Settlement lines: E23.1. The Hopper itself: E22.1.
- Anything for the defendant or for a dismissed plaintiff: decided against.

## Technical notes

- **Packages / files:** `internal/league/grievances.go` (verdicts, Settlement step), E19.1's code-item package for the six Settlements, `internal/teamabilities/injunction.go`, `content/narration/team_abilities.yaml`, `queries/grievances.sql`.
- **Determinism:** each plaintiff has its own stream; candidates are sorted before every draw; no map order reaches a choice. The same league state, results and seed give the same Settlements.
- **Replays:** the Injunction's `against` lives in the grant params and each game's stored hooks; nothing in a game reads Grievances or standings.
- **Boons only:** the plaintiff never loses anything; only the defendant may (Punitive Damages, Seized Property), within the floors above.

## Acceptance criteria

- [x] After the Audit, every Grievance of the season has a verdict: `upheld` exactly when the plaintiff's head-to-head wins exceed the defendant's (a 6-6 series is `dismissed`); running the step twice changes nothing.
- [x] Each Settlement has a test on a fixture league (E19.1's harness): Damages Awarded's worked example exactly; Punitive Damages respects both floors and caps; Intellectual Property respects draw groups and the 3-ability cap; Seized Property follows the full-slot rule; Injunction writes a grant for the next season that the next season's config contains.
- [x] In the next season, the plaintiff's games against the defendant announce the Injunction before the first `inning_start` and the pitcher reads Composure +6; other games don't.
- [x] Every upheld, non-Hoppered plaintiff gets exactly one Settlement; dismissed plaintiffs and defendants get none; a plaintiff about to be Hoppered gets a `settlement_skipped` row instead.
- [x] No faction or origin appears in the ledger, API or events.

## Test plan

- `go test ./internal/league ./internal/teamabilities ./internal/narration ./internal/api -count=1` and E19.1's item packages, with `storetest.New(t)`.
- `make sqlc` then `make sqlc-check`.
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`.
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
