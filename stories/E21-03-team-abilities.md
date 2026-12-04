# E21.3 — Team abilities

| Field | Value |
|---|---|
| **Epic** | E21 — Grievances and Team Abilities |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E16.3, E18.2, E16.4, E19.6 |
| **Blocks** | E21.2, E21.4, E21.5, E23.3, E23.4 |
| **Plan refs** | M5 plan §1 (Runner-up, Last place), §2, §5, §10, §12, §13 (Live game) |
| **Area** | backend / engine / content |
| **Status** | Done |

## User story

As a fan, I want some teams to carry a special ability for a whole season (a grudge, an underdog's spark), announced in the game when it matters, so that last season's results echo through the next one.

## Context

**Revised 2026-12-04 (implemented):** differences from the text below.
- **The Reveal awards, without a `TeamStep`:** `weekend.Revealer` calls `league.AwardTeamAbilities` after the Reveal's other saves (so the grants exist on Sunday), and `store.OffseasonReveal` reads the next season's `team_ability_grants` for each team. No ledger rows: the grants table is the record. `Steps.TeamAbility` stays free for an ability that changes something during the Reveal.
- **`reveal.teams[].teamAbility` is filled** (E23.1's API table says E21.3 does it, though this story listed the Reveal as out of scope): the team's first grant by ability that isn't a Settlement's, as a `TeamAbilityDTO`, or `null`.
- **Badge shape:** `{id, family, name, description}` as this story says, and arrays on standings rows and the team page (`teamAbilities`). E23.1 and E23.3 wrote `kind: 'grudge' | 'underdog'` and a singular `StandingsRowDTO.teamAbility`; notes added to both. `{opponent}` is filled from the grant's `against` param with the team's full name ("City Name"), "their rival" when unknown. Grants of abilities a binary doesn't know are left out of badges.
- **`Base` reads its Meta from the registry** (the normalized one, so `NarrationKey` and `Importance` defaults apply); an ability may leave `Base.Meta` empty. `Base.Start` reports whether it ran, so an ability with more phases can tell. `teamabilities.EffectOf` turns a modifier into the payload's effect (`target: "team"`).
- **Also exported:** `teamabilities.Spec`, `Lookup`, `IDs`, `Validate`, `SortGrants`, `HookID`, `Source`, `FactoryName`, `Award`; `league.TeamAbilityGrants` (and `store.TeamAbilityGrants` underneath). `league.SeasonConfig.Validate` checks known abilities, duplicates and sources; team membership is checked in `CreateNextSeasonTx` against the league's teams.
- **The next-season step** is `CreateNextSeasonTx` (E16.3), so `league.CreateNextSeason` and the cycle both award and copy. A closed season without `season_results`, or a random league (no `league_meta`: team abilities are the persistent league's), grants nothing.
- **Purity:** `internal/teamabilities` is in the engine purity test's roots and in golangci's engine-purity file list.
- **Narration:** `.Team` and `.Opponent` are pointers (nil on other events), set for any custom event with `teamId` and `side`. `team_ability.<id>.active` keys warn like `ability.` keys (the loader can't see which abilities a binary registers); malformed ones are rejected. Narration and engine goldens and the web game fixture are unchanged.
- **Tests:** `internal/teamabilities` (planning, validation, pregame and first-trigger announcements, awarders), `internal/games/teamabilities_test.go` (a test ability planned into its team's games only, the exact event order, `team_active` tags, the announcement narrated with the team's name, recovery to the same log, a replay that plans again from the snapshot), `internal/league/team_abilities_test.go` (idempotent awarding, grants in the next season's config), `internal/api/teamabilities_test.go` (badges with exact keys and no params, faction or origin), `dto.TestRevealTeamAbility`. Games without team abilities stay byte-identical (`TestGearlessGamesUnchanged`).

A **team ability** is attached to a **team for one season** and applies to its nine players. This story builds the mechanism: where the grants are stored, how a game gets them, the hook contract, the `team_ability_active` announcement, narration and the API badges. The abilities themselves are E21.4 (the Grudge), E21.5 (the Underdog pool) and E21.2 (the Injunction Settlement).

### Product decisions (already made)

- Team abilities **don't count toward the per-player cap**. They are **stored in the season config** and **written into each game's `hooks`** (E8.5), so replays stay exact (M5 plan §10).
- A team ability **reads only the game's own state and last season's results**. It never reads live standings or other games, so every game replays by itself (§10.3).
- The Grudge is announced **before first pitch** with a `team_ability_active` event; the Underdog is announced **when it first triggers** each game (§10.1, §10.2).
- Boons only (they never lower their own team). Narration is one neutral voice; reference the lore, never explain it; faction and origin never reach events, the API or the database.

### How it works today

- **Hook specs:** `hooks.Spec` (`internal/hooks/spec.go:26-38`); kinds `global`, `ability`, `debug` (`:16-20`), and `NewManifest` rejects any other kind (`:64-66`). Factories are registered with `hooks.Register(name, version, fn)` (`internal/hooks/factory.go:58-68`) and built by `BuildAll` (`:83-101`), which checks ID, priority and version against the spec.
- **Hooks and modifiers:** a hook asks for changes through `hooks.Context` (`internal/hooks/context.go`): `AddModifier`, `Emit`, `SetFlag`. A `mods.Modifier` (`internal/engine/mods/types.go:191-203`) can target a whole team (`mods.Side(side)`, `:162-163`), last `ThisGame`, and carry a `Condition` expr evaluated against `{state, actor}` each time it would apply; `state.ScoreDiff` is the actor's team minus the other (`internal/engine/mods/cond.go:29`, `:90`).
- **Phases and order at game start** (`internal/engine/game.go:581-621`): `GameStart` hooks run **before** `game_start`; then `game_start`, `lineups_announced`, the `weather_report` (when the wind hook set one; never under a dome); then the first half-inning: `InningStart` hooks, then `inning_start`. A custom event a hook emits is applied right after its `Handle` returns (`applyRequests`, `:459-503`), so an `InningStart` hook in the top of the 1st emits after the weather report and before `inning_start`.
- **Active tags:** `activeTag` (`internal/engine/game.go:275-286`) turns a modifier's source into an event tag: `ability:<id>` → `ability_active:<id>`, `wind`, `flavor:<id>`. Other sources get no tag.
- **Code abilities** are the closest pattern: `abilities.Register(id, Factory, Meta)` (`internal/abilities/registry.go:61-77`) wraps a `CodeHook` (`Phases`, `Handle`, optional `EventTypes`) with its ID `ability:<id>:<owner>`, source, version and priority (`:117-155`). `kit.Announce` (`internal/abilities/kit/kit.go:111-140`) emits `ability_triggered`.
- **Custom subtypes:** `events.CustomSubtypes` (`internal/engine/events/custom.go:18-23`); typed payloads like `events.AbilityTriggered` (`:142-187`) and the docs list `events.SubtypePayloads` (`:265-276`), turned into `docs/events.md` and `web/src/types/events*.ts` by `make generate`. The custom-event doc line is `internal/engine/events/catalog.go:156`.
- **Planning:** `games.HookPlanner` (`internal/games/setup.go:41-48`); `games.Planners` merges planners (`internal/games/abilities.go:25-44`); wired at `cmd/server/main.go:92`. Planner inputs that aren't stored use `json:"-"` (`Snapshot.Events`, `setup.go:191-194`), but **a replay of a failed game plans again from the stored snapshot** (`internal/games/service.go:205-212`), so an unstored input would be lost.
- **Season config:** `league.SeasonConfig` (`internal/league/config.go:121-142`), stored as JSON in `seasons.config`; season games are built by `league.BuilderSetups.PrepareSetup` (`internal/league/setup.go:21-24`) with `games.WithRules` and `games.WithEvents` (`internal/games/setup.go:123-131`). The public part of the config is `publicConfigKeys` (`internal/api/dto/league.go:265-266`).
- **Narration:** `TemplateData` (`internal/narration/data.go:88-107`) has `.Away`, `.Home`, `.BattingTeam`, `.FieldingTeam` (type `narration.Team`, `:22-28`), and `.Player` from a custom payload's `playerId` (`:191-194`). Key namespaces are fixed in `keyType` (`:439-460`) and `validKeyShape` (`internal/narration/library.go:271-285`).
- **Live Board:** a custom event with importance 2 or more is a big play on the ticker (`internal/realtime/summary.go:41-66`).
- **Last season's results:** E18.2's `season_results` (champion, runner-up and last place flags, final rank). E16.3 creates season N+1 from the league state with `seasons.number`; E16.4 runs it Monday 00:00.

### Decisions

- **Decision: grants live in a table until the next season exists.** The plan stores team abilities in the season config, but season N+1's config is created on Monday and some grants are decided on Sunday (an Injunction Settlement, E21.2). So grants are written to `team_ability_grants` keyed by the season number they apply to, and E16.3's next-season step copies them into `SeasonConfig.TeamAbilities`. From then on the config is the truth, and each game stores its own copy.
- **Decision: awarders run on the next-season step and are idempotent.** Grants that follow from final standings (Grudge, Underdog) are produced by registered **awarders**, pure functions of the closed season's results and season N+1's seed. `league.AwardTeamAbilities` runs them and inserts with `INSERT OR IGNORE`, so calling it from the Reveal (E19.6, to list them) and again from the next-season step gives the same rows. They work even before E19.6 lands.
- **Decision: the snapshot stores the game's grants** (`teamAbilities`, omitempty), so a replay that plans again plans the same team hooks. Games without team abilities are byte-identical.
- **Decision: pre-game announcements use `InningStart` of the top of the 1st,** not `GameStart` (which runs before `game_start`) and not `OnEvent(weather_report)` (absent under domes). The order is `game_start`, `lineups_announced`, `weather_report`, `team_ability_active`, `inning_start`.
- **Decision: this story depends on E18.2** (not only E16.3): the awarders need the champion, runner-up and last place.

## Scope

### 1. Grants and the season config

- [x] Package `internal/teamabilities` (imports `domain`, `hooks`, `engine/events`, `engine/mods`; nothing above them).

```go
// Grant attaches a team ability to a team for one season.
type Grant struct {
    AbilityID string         `json:"abilityId"`        // "grudge", "nothing_to_lose", "injunction"
    TeamID    domain.TeamID  `json:"teamId"`
    Params    map[string]any `json:"params,omitempty"` // JSON values, e.g. {"against": "omnidyne-ironclads"}
    Source    string         `json:"source"`           // "runner_up", "last_place", "settlement"
}
```

- [x] `league.SeasonConfig.TeamAbilities []teamabilities.Grant` (`json:"teamAbilities,omitempty"`), validated (known ability IDs, teams in the league, no duplicate `(abilityId, teamId)`), sorted by team ID then ability ID. It is not in `publicConfigKeys`.
- [x] Migration (`make migrate-new name=team_abilities`):

```sql
CREATE TABLE team_ability_grants (
    season_number INTEGER NOT NULL CHECK (season_number >= 1), -- the season it applies to
    team_id       TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    ability_id    TEXT NOT NULL,
    params        TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(params)),
    source        TEXT NOT NULL,
    PRIMARY KEY (season_number, team_id, ability_id)
) STRICT;
```

- [x] **Awarders:** `teamabilities.RegisterAwarder(name string, fn func(AwardInput) []Grant)`, called from `init`.

```go
type AwardInput struct {
    Closed   int           // the season just played
    Champion domain.TeamID // E18.2's flags; empty if unknown
    RunnerUp domain.TeamID
    Last     domain.TeamID
    RNG      *rand.Rand    // rng.New(seed of season Closed+1).Stream("team_abilities:" + name)
}
```

- [x] `league.AwardTeamAbilities(ctx, q, closedSeasonNumber)`: reads E18.2's `season_results` for the closed season, runs every awarder in name order, inserts the grants for `Closed+1` with `INSERT OR IGNORE`. `league.GrantTeamAbility(ctx, q, seasonNumber, grant)` is the same insert for one grant (E21.2's Injunction).
- [x] E16.3's next-season step calls `AwardTeamAbilities` for the closed season, then copies every `team_ability_grants` row for the new season number into `cfg.TeamAbilities` before `CreateSeason`. E19.6's team-abilities extension point calls `AwardTeamAbilities` too (to list them in the Reveal).

### 2. The hook contract

```go
// TeamHook is what a team ability implements: when it runs and what it does.
// The registry supplies the rest of hooks.Hook. Add EventTypes() []string
// (hooks.EventFilter) to use PhaseOnEvent.
type TeamHook interface {
    Phases() []hooks.Phase
    Handle(hc *hooks.Context) error
}

// Factory builds one team's ability for one game. side is the team's side
// (0 away, 1 home); params are the grant's. Deterministic, no package state.
type Factory func(team domain.TeamID, side int, params map[string]any) (TeamHook, error)

type Meta struct {
    Name, Description string // public; Description may contain {opponent}, filled with the opponent's full name
    Family            string // the badge: "Grudge", "Underdog", "Injunction"
    Faction, Origin   string // internal only
    Version           string // bump on any change to what it does
    Announce          string // "pregame" or "first_trigger"
    NarrationKey      string // team_ability.<id>.active
    Importance        int    // its announcement's; 0 means 1
    Priority          int    // 0 means 90 (before player abilities at 100)
    // AppliesTo says whether a game against opponent gets the hook; nil means every game.
    AppliesTo func(params map[string]any, opponent domain.TeamID) bool
}

func Register(id string, f Factory, m Meta) // panics on a duplicate or invalid Meta
```

- [x] `hooks.KindTeam = "team"`, accepted by `NewManifest`. Each grant becomes one spec: ID `team:<abilityID>:<teamID>`, kind `team`, factory `teamabilities.<abilityID>`, the Meta's version and priority, params `{"team": "<teamID>", "side": 0|1, "params": {...}}`. Source `team:<abilityID>` (the wrapper implements `hooks.SourceHook`).
- [x] `teamabilities.Plan(grants []Grant, away, home domain.TeamID) ([]hooks.Spec, error)`: a spec for each grant whose team plays in the game and whose `AppliesTo` passes for the opponent. `teamabilities.BuildHooks(grants, away, home)` builds them through specs, for `simcli` (like `abilities.Registry.BuildRoster`).
- [x] **Kit** (`internal/teamabilities/kit.go`):
  - `TeamModifier(id, source string, side int, attr string, amount float64, cond string) mods.Modifier`: `mods.Side(side)`, `OpAdd`, `ThisGame`, `Stacking: Replace`, the condition (may be empty).
  - `Announce(hc, Announcement)` emits the custom event below with tags `team_ability` and `team_ability:<id>`.
  - `Base`, an embeddable helper for the common shape: at `InningStart` of the top of the 1st it adds the ability's modifiers once (so they cover every roll of the game) and, for `pregame`, announces. For `first_trigger`, an ability adds `PhaseBeforePitch` and calls `Base.FirstTrigger(hc, holds bool)`, which announces the first time `holds` is true in the game. The announcement can come one roll late (a steal attempt rolled before the pitch); accepted.
- [x] `activeTag` (`internal/engine/game.go:275`) maps a `team:<id>` source to `team_active:<id>`. No other engine change; `engine.CodeVersion` doesn't change (nothing that exists today has that source).

### 3. The announcement event

- [x] Subtype `team_ability_active` in `events.CustomSubtypes`; payload `events.TeamAbilityActive` in `SubtypePayloads` (story E21.3), then `make generate`:

```go
type TeamAbilityActive struct {
    AbilityID      string          `json:"abilityId" doc:"the team ability, e.g. grudge"`
    AbilityName    string          `json:"abilityName" doc:"its display name"`
    AbilityVersion string          `json:"abilityVersion" doc:"its version"`
    Family         string          `json:"family" doc:"Grudge, Underdog or Injunction"`
    TeamID         domain.TeamID   `json:"teamId" doc:"the team it belongs to"`
    Side           string          `json:"side" doc:"away or home"`
    PlayerID       domain.PlayerID `json:"playerId,omitempty" doc:"the player it's about, when it's one player (the pitcher)"`
    Trigger        string          `json:"trigger" doc:"pregame or first_trigger"`
    Effects        []AbilityEffect `json:"effects" doc:"its modifiers, target team"`
}
```

- [x] **How a pre-game announcement is emitted, end to end:** the Grudge's spec is in `games.hooks`; at the top of the 1st the engine dispatches `InningStart`; the hook's `Handle` calls `AddModifier` three times and `teamabilities.Announce`; after `Handle` returns the engine applies the modifiers, then emits `custom` with `subtype: team_ability_active`, `source: team:grudge`, the state after the weather report, importance from the Meta; OnEvent hooks that want `custom:team_ability_active` run; then `inning_start` is emitted. A test asserts this exact order of event types for a seeded game.

### 4. Games, narration, API

- [x] `games.Snapshot.TeamAbilities []teamabilities.Grant` (`json:"teamAbilities,omitempty"`), set by a new `games.WithTeamAbilities(grants)` BuildOpt. `league.BuilderSetups.PrepareSetup` passes `cfg.TeamAbilities`. A new planner `games.TeamAbilities{}` (in `games.Planners` at `cmd/server/main.go:92`) plans from `snap.TeamAbilities`. Exhibitions get none.
- [x] Narration: `TemplateData.Team` and `.Opponent` (type `narration.Team`), set for a custom event whose payload has `teamId`/`side`; the fixture sets both. Namespace `team_ability.<id>.active` in `keyType`, `validKeyShape` and the warn rule. `content/narration/team_abilities.yaml` gets the generic fallback:

```yaml
- key: custom.team_ability_active
  text:
    - "The {{.Team.Name}} have something extra going today."
    - "Something is different about the {{.Team.City}} {{.Team.Name}} today."
    - "The {{.Team.Name}} take the field with a little extra."
```

  `TestCustomKeysResolve` covers the subtype and every registered team ability's key.
- [x] **API badges:** `dto.TeamAbilityDTO{ID, Family, Name, Description}` (description with `{opponent}` filled). `StandingsRow.teamAbilities` and `TeamDetail.teamAbilities` (always arrays) for the season's config. Never params, faction or origin. `docs/api.md`, exact-key tests and `web/src/types/api.ts` updated. UI badges are E23.3.
- [x] Docs: `docs/hooks.md` (the `team` kind, the contract, the announcement order), a "Team abilities" section in `docs/abilities.md`, `docs/events.md` via `make generate`, `docs/narration.md` (`.Team`, `.Opponent`, the namespace).

## Out of scope

- The Grudge (E21.4), the Underdog pool (E21.5), the Injunction (E21.2).
- Standings and team-page badges in the UI: E23.3. Reveal listing: E19.6 / E23.1.
- Crown and Hopper narration: E23.4.

## Technical notes

- **Packages / files:** `internal/teamabilities/` (new), `internal/hooks/spec.go`, `internal/engine/game.go` (`activeTag` only), `internal/engine/events/custom.go`, `internal/engine/events/catalog.go`, `internal/games/{setup,abilities}.go`, `internal/league/{config,setup}.go`, `internal/league/team_abilities.go`, `migrations/<n>_team_abilities.sql`, `queries/team_abilities.sql`, `internal/narration/{data,library}.go`, `content/narration/team_abilities.yaml`, `internal/api/league.go`, `internal/api/dto/league.go`, `cmd/server/main.go`.
- **Purity:** `internal/teamabilities` is pure like `hooks` (no I/O, clock or global rand); add it to the purity test's list. Awarders use only their `AwardInput`.
- **Determinism:** a team hook draws only from its own stream (`hook:team:<id>:<team>`), and the shipped ones draw nothing. Games without team abilities have no team specs, and their snapshot, hooks and events are byte-identical (`teamAbilities` omitted).
- **Calibration:** calibration plays no team abilities; `make calibrate-smoke` output must be identical to `main`'s.

## Acceptance criteria

- [x] A test team ability (registered in a `_test.go` file) granted in a season config is planned into exactly the games it applies to, stored in `games.hooks` with kind `team`, rebuilt identically on recovery and on a replay of a failed game.
- [x] Its pre-game announcement is a `custom` event with `subtype: team_ability_active` between `weather_report` (or `lineups_announced` under a dome) and the first `inning_start`; events its modifiers changed carry `team_active:<id>`.
- [x] `AwardTeamAbilities` is idempotent (twice gives the same rows) and E16.3's next-season step puts the grants in the new season's config.
- [x] `/seasons/{id}/standings` rows and `/teams/{id}` list the team's abilities with family, name and filled description, and no params, faction or origin.
- [x] Games and snapshots without team abilities are byte-identical to before; `make calibrate-smoke` is identical to `main`'s.
- [x] `make generate` documents `team_ability_active`; narration validation accepts `team_ability.<id>.active` and rejects malformed keys.

## Test plan

- `go test ./internal/teamabilities ./internal/hooks ./internal/games ./internal/league ./internal/narration ./internal/api -count=1`.
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1`; `go test ./internal/narration -run Golden` (no diff).
- `make generate`; `make sqlc` then `make sqlc-check`.
- `make calibrate-smoke` here and in a `main` worktree; `diff` the tables.
- The always-run set: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
