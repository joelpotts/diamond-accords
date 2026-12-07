# E23.4 — Persistent league narration

| Field | Value |
|---|---|
| **Epic** | E23 — Persistent League UI and Lore |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E21.3, E22.1, E18.2 (and E16.3's season numbers and previous-season link) |
| **Blocks** | E23.1, E23.3 (they import the offseason copy module) |
| **Plan refs** | M5 plan §5 ("THE LEDGER IS SEALED."), §6.1, §8.7, §10.3, §11.1, §11.2, §14 (Narration) |
| **Area** | content / backend / frontend |
| **Status** | Done |

> **Revised 2026-12-07 (implemented):**
> - **Weights:** the legacy `game_start` entries ship at weight 1, not 2. Weight is per line, so a two-time defending champion matches both entries: 12 of 17 at weight 2 (70%, outside the 35-65% criterion), 6 of 11 at weight 1 (55%); one tag alone is 3 of 8 (38%). `TestLegacyNarration` narrates 400 seeds (40 with `-short`, 20-80%) and checks the same games without a legacy never get a `league.yaml` line.
> - **Store and wiring:** the queries are in `queries/legacy.sql` (`GetTeamLegacy`, `ListHopperReturns`: `hopper_in` rows whose `after.extra.source` is `pool`). `store.NewFacesDays = 3`. `league.BuilderSetups` gains a `Legacy LegacyReader` field (the store, wired in `cmd/server`); nil gives no legacy, so other callers and exhibitions are unchanged. `domain.TeamLegacy` has nil-safe `IsZero` and `Returns`; `games.WithLegacy` sets only non-zero legacies. Tests: `internal/league/legacy_test.go` (`TestTeamLegacy`, `TestSetupFreezesLegacy`: blanking the legacy gives byte-identical snapshot JSON). `docs/events.md` doesn't document the snapshot's team shape, so it isn't touched; `docs/league.md` mentions the legacy under "Starting a game".
> - **Copy module:** `SEALED_UNTIL_AUDIT` keeps E17.3's shipped text "Sealed until the Audit." (the tile and card form), and `sealedLine(what, opens, singular)` moved in with it; `sealedCopy.ts` is deleted. Gear lines name a player without their nickname and the other team by its name alone ("steals … from the Blackout"), and a Settlement reads "seizes … from the Gavels" (the API kind is `seized`), so a line naming two teams, a player and a piece stays within 120 characters; `rarePieceLine` is "A CUSTOM PIECE: the …" with gearLine's sentence uncapitalised. `changeLine` follows the real `ChangeDTO` kinds: `attrLabel` splits keys ("ArmStrength" → "Arm Strength"), a pitch with a `delta` reads "Rex Calloway: Slider +8 (grade 60)", position and lineup add their `detail`. `ChangeDTO`, `GearChangeDTO` and `ChangeSrcDTO` were added to `web/src/types/api.ts` with the shapes the API already serves (E20/E21), not E23.1's draft table.

> **Revised 2026-12-02 (planned):** E17.3 shipped the sealed strings in `web/src/components/league/sealedCopy.ts` (`SEALED_LABEL`, `SEALED_SHORT`, `sealedLine`), used by `SealedNotice.vue`, `PitcherCard.vue` and the Player page. Move them into `copy.ts` (`LEDGER_SEALED`, `SEALED_UNTIL_AUDIT`) and delete `sealedCopy.ts`; note that `SealedNotice` needs "is" for a singular subject (`singular`).

## User story

As a fan, I want the broadcast to know who the champions are, notice when a team comes back from the Hopper with nine new faces or when an old face returns, and I want the offseason pages to speak in the same voice, so that the league's history is heard in the games and read on the site.

## Context

**Product decisions (already made):**
- M5 plan §14, narration in **one neutral voice, reference but never explain**:
  - crown references: *"the two-time champion Ironclads"*;
  - Hopper resets: *"nine brand-new faces in Ironclads grey today"*;
  - returns: *"back from the Hopper, now in Snoozers lavender"*;
  - offseason copy for the Audit and the Reveal: *"THE LEDGER IS SEALED."* / *"THE ACCORDS ARE OBSERVED."*
- Gear lines are E20.3's; Grudge and Underdog lines are E21.4's and E21.5's. Not here.
- A team keeps its name and colours through a Hopper reset; its crowns go to 0 (§11.1). A season is one week (§2). During a season a team has 0, 1 or 2 crowns (3 sends it into the Hopper at the Reveal before the next season starts).
- **A game must replay by itself from its stored `setup_snapshot` and `hooks`**: nothing in a game may read live standings or other games. So everything a narration line knows about a team's history is frozen into the game's setup when the game is built.
- Lore rules (`lore.md` §0.3): no reasons or backstory ("…because they won three titles"), no lore character names, no glossary. They/them for players. "THE ACCORDS ARE OBSERVED." is the COMMISSIONER's catchphrase (`lore.md` §3.2): quoted as a line, never attributed or explained.

**How it works today:**
- **Templates** live in `content/narration/*.yaml`, every file loaded and validated at startup (`docs/narration.md`, "Templates"). An entry is `{key, when, weight, text}`. The most specific tier wins (number of tags in `when`), then a weighted pick, with anti-repetition (docs/narration.md "Selection", steps 1-6). Colour lines are second lines on an event whose filtered `color` entry matches, at `NARRATION_COLOR_CHANCE` (0.3).
- **Game flow lines** (`content/narration/gameflow.yaml` lines 9-23): `game_start` and `lineups_announced` each have one plain entry with the one-tag filter `when: { inning_phase: [early, middle, late, extras] }`, five and three lines.
- **Teams in narration:** `narration.Team` (`internal/narration/data.go` lines 22-28) is `{City, Name, Abbrev, Park}`. `narration.NewDirectory` (lines 126-140) builds it from the game's `engine.TeamSnapshot`s; `NewPerson` (line 143) builds each player. The runner builds the directory from `setup.Away`/`setup.Home` (`internal/runner/runner.go` lines 237-239), and so does `simcli game` (`cmd/simcli/game.go` line 111). Sample data for template validation is `fixtureDirectory.Team` (`data.go` lines 338-343) (`OmniDyne Ironclads`, `Gulp City Snackhawks`).
- **Tags:** `narration.Tags` (`internal/narration/tags.go` lines 13-24); the tagger runs `TagFunc`s (`internal/narration/tagger.go` line 24 `NewTagger`, line 31 `Tag`) with a per-game `GameContext` (`internal/narration/gamecontext.go` lines 41-92) that already tracks per-player firsts. The tag schema (`internal/narration/tagschema.go`, `narration.TagSchema()`) is the source of truth; templates using an unknown tag value fail to load. Only `situation`, `milestone` and `margin` are written into the event's `tags` field.
- **Style checks:** `internal/narration/coverage_test.go` (`TestContentStyle` line 368: no gendered pronouns, the deny-list at line 362, at most 120 characters; `TestContentCoverage` line 345: minimum lines per key). The style guide is `content/narration/README.md`.
- **Setups:** `domain.Team` (`internal/domain/team.go` lines 19-31) is part of `engine.TeamSnapshot` (`internal/engine/setup.go` lines 61-64), which is stored in `games.setup_snapshot` through `games.Snapshot` (`internal/games/setup.go` lines 178-195). `games.Builder.Build` (lines 144-158) loads both teams for the season and applies `BuildOpt`s (`WithEvents`, `WithRules`, lines 122-131). A season game's setup is built by `league.BuilderSetups.PrepareSetup` (`internal/league/setup.go` lines 21-24), which knows the game's `GameDay`. `domain.Team.Clone` (`team.go` lines 50-56) deep-copies a team.
- **Offseason copy on the site:** there is none yet. E17.3 (sealed blocks: *"This season: sealed until the Audit."*, plan §5), E23.1 (the Offseason page) and E23.3 (history on team and player pages) all need the same phrases.
- **Planned by the stories this depends on:** **E18.2** a team's current crowns and each season's champion (`season_results`); **E16.3** season numbers and the previous-season link; **E22.1** the `hopper_reset` and `hopper_in` (`source: "pool"`) ledger rows of a Reveal; **E21.3** team abilities in the game's hooks and the `team_ability_active` event (its lines are E21.4's and E21.5's).

**Decisions:**
- **Decision: a team's legacy is frozen into the setup as `domain.Team.Legacy`**, an optional struct (`json:"legacy,omitempty"`), filled only for season games. The engine never reads it, so play and every existing golden file are unchanged (zero value, omitted from JSON).
- **Decision: "nine brand-new faces" is said on game-days 1-3 of the first season after the team's reset**, not all season: on a 20-team league every team plays every game-day, so that is the team's first three games. A returned player is marked for their whole first season back (one week).
- **Decision: team colour words come from a fixed nearest-colour table in Go** (`internal/narration/colours.go`), from `Team.Colors[0]`. Team colours are generated, so there is no name stored anywhere; the nearest of 24 plain words is enough for "Ironclads grey". (The sky's lore-flavoured names, such as "Warning-Light Red", are E18.2's and separate.)
- **Decision: the offseason copy is a TypeScript module** (`web/src/offseason/copy.ts`), not narration templates: it is page copy built from API data (names, numbers), there is no event and no randomness. Its spec applies the same style checks as `TestContentStyle`. E23.1 and E23.3 import it; E17.3's sealed block uses its constants.

## Scope

- [x] **`domain.TeamLegacy`** (`internal/domain/team.go`):
  ```go
  // TeamLegacy is what narration knows about a team's history, frozen into a
  // season game's setup (E23.4). The engine never reads it.
  type TeamLegacy struct {
      Crowns    int        `json:"crowns,omitempty"`    // 0-2 during a season (E18.2)
      Defending bool       `json:"defending,omitempty"` // champion of the previous season
      NewFaces  bool       `json:"newFaces,omitempty"`  // Hoppered at the last Reveal; game-days 1-3 only
      Returned  []PlayerID `json:"returned,omitempty"`  // back from the Hopper at the last Reveal, sorted
  }
  ```
  `Team` gains `Legacy *TeamLegacy \`json:"legacy,omitempty"\``; `Team.Clone` deep-copies it (update the clone test that checks nothing is shared).
- [x] **Filling it:** `store.TeamLegacy(ctx, teamID, seasonID string, gameDay int) (*domain.TeamLegacy, error)` reads E18.2's crowns, the previous season's champion, and E22.1's ledger rows of the previous season's Reveal; it returns `nil` when everything is zero. `games.WithLegacy(away, home *domain.TeamLegacy) BuildOpt` sets them on the snapshot's teams. `league.BuilderSetups.PrepareSetup` calls both for every season game. Exhibitions get none. Crowns change only at the close and the Reveal, when no season game is being built, so reading them at build time is stable; the stored snapshot is the truth afterwards.
- [x] **Narration data:** `narration.Team` gains `Crowns int`, `Defending bool`, `NewFaces bool`, `Color string` (the colour word); `narration.Person` gains `Returned bool`. `NewDirectory` fills them from `Team.Legacy` and `colourWord(Team.Colors[0])`. The sample teams (`fixtureDirectory.Team`, `data.go` lines 338-343) get `Color: "grey"` and `"orange"` so templates validate.
- [x] **`internal/narration/colours.go`:** `colourWord(hex string) string`, the nearest (squared RGB distance; ties: earlier in the list) of this table, `""` for an unparsable value (a template that needs it then falls back to its plain tier because the tag isn't set, see below):

  | Word | Hex | Word | Hex | Word | Hex |
  |---|---|---|---|---|---|
  | white | #F5F5F5 | silver | #C0C0C0 | grey | #808080 |
  | black | #1A1A1A | red | #D03030 | crimson | #9B1B30 |
  | orange | #F08020 | gold | #D4AF37 | yellow | #F2D024 |
  | lime | #9ACD32 | green | #2E8B57 | teal | #138086 |
  | cyan | #30C0D0 | sky blue | #87CEEB | blue | #2050C0 |
  | navy | #1F2A5A | purple | #6A3D9A | lavender | #B8A6E0 |
  | pink | #F080B0 | magenta | #C02090 | brown | #7A4A2A |
  | tan | #D2B48C | cream | #F3E9C6 | chrome | #A8B0B8 |

- [x] **Tag `legacy`** (`tagschema.go`, a `tagLegacy` `TagFunc` in `tagger.go`), not copied into the envelope's tags:
  - on `game_start`: `home_defending`, `away_defending` (`Defending`), `home_crowned`, `away_crowned` (`Crowns == 2`);
  - on `lineups_announced`: `home_new_faces`, `away_new_faces` (`NewFaces` and a non-empty `Color`);
  - on `plate_appearance_start`: `batter_returned`, on a returned batter's **first** plate appearance of the game (the `GameContext` remembers who has batted), when the batting team has a `Color`.
- [x] **Content** `content/narration/league.yaml` (full content to ship; style guide header comment as in the other files):
  ```yaml
  # Style guide: README.md in this directory.
  #
  # The persistent league (E23.4): champions, crowns and the Hopper. The facts
  # come from the game's setup (domain.Team.Legacy), frozen when the game was
  # built. State, never explain: no reasons, no backstory.

  - key: game_start
    when: { legacy: [home_defending] }
    weight: 2
    text:
      - "Welcome to {{.Home.Park}}, home of the defending champion {{.Home.Name}}. The {{.Away.Name}} are in town."
      - "The defending champion {{.Home.Name}} are at home to the {{.Away.Name}} tonight."
      - "{{.Home.Park}} hosts the champs: the {{.Home.Name}} against the {{.Away.Name}}."

  - key: game_start
    when: { legacy: [away_defending] }
    weight: 2
    text:
      - "The defending champion {{.Away.Name}} visit {{.Home.Park}} to take on the {{.Home.Name}}."
      - "The champs are in town: the {{.Away.Name}} at {{.Home.Park}} against the {{.Home.Name}}."
      - "The {{.Home.Name}} get their shot at the defending champion {{.Away.Name}} tonight."

  - key: game_start
    when: { legacy: [home_crowned] }
    weight: 2
    text:
      - "Welcome to {{.Home.Park}}, where the two-time champion {{.Home.Name}} host the {{.Away.Name}}."
      - "Two crowns and counting for the {{.Home.Name}}, at home tonight against the {{.Away.Name}}."
      - "The two-time champion {{.Home.Name}} take the field at {{.Home.Park}}. The {{.Away.Name}} are the visitors."

  - key: game_start
    when: { legacy: [away_crowned] }
    weight: 2
    text:
      - "The two-time champion {{.Away.Name}} are at {{.Home.Park}} to face the {{.Home.Name}}."
      - "Two crowns in the visitors' dugout tonight: the {{.Away.Name}} take on the {{.Home.Name}}."
      - "The {{.Home.Name}} welcome the two-time champion {{.Away.Name}} to {{.Home.Park}}."

  - key: lineups_announced
    when: { legacy: [home_new_faces], inning_phase: [early] }
    text:
      - "Nine brand-new faces in {{.Home.Name}} {{.Home.Color}} today."
      - "The {{.Home.Name}} lineup is all new: nine fresh faces in {{.Home.Color}} at {{.Home.Park}}."
      - "New capsules, new {{.Home.Name}}. Nine players in {{.Home.Color}} take on the {{.Away.Name}}."

  - key: lineups_announced
    when: { legacy: [away_new_faces], inning_phase: [early] }
    text:
      - "Nine brand-new faces in {{.Away.Name}} {{.Away.Color}} today."
      - "The {{.Away.Name}} lineup is all new: nine fresh faces in {{.Away.Color}} visit the {{.Home.Name}}."
      - "New capsules, new {{.Away.Name}}. Nine players in {{.Away.Color}} take on the {{.Home.Name}}."

  - key: color
    when: { legacy: [batter_returned], event: [plate_appearance_start] }
    text:
      - "{{.Batter}} is back from the Hopper, now in {{.BattingTeam.Name}} {{.BattingTeam.Color}}."
      - "A familiar face: {{.Batter.Last}}, back out of the Hopper and batting for the {{.BattingTeam.Name}}."
      - "Back from the Hopper: {{.Batter}}, in {{.BattingTeam.Color}} now."
      - "The Hopper sent {{.Batter.Last}} back out this week, and the {{.BattingTeam.Name}} got the capsule."
      - "{{.Batter.Last}} steps in, back from the Hopper and wearing {{.BattingTeam.Name}} {{.BattingTeam.Color}}."
  ```
  The `game_start` legacy entries share the plain lines' tier (one tag each), so with weight 2 a champion's opener is a legacy line about half the time, not every game. The `new_faces` entries have two tags, so they always win on those three game-days. Coverage minimums in `coverage_test.go`: 3 lines per legacy `game_start` and `lineups_announced` entry, 5 for `batter_returned`.
- [x] **The offseason copy module** `web/src/offseason/copy.ts` (full content; pure functions over the API types E23.1 defines, `TeamRef`/`PlayerRef` display names):
  ```ts
  export const LEDGER_SEALED = 'THE LEDGER IS SEALED.'
  export const SEALED_UNTIL_AUDIT = 'This season: sealed until the Audit.'
  export const ACCORDS_OBSERVED = 'THE ACCORDS ARE OBSERVED.'
  export const THIRD_CROWN = 'Third crown. The Hopper calls.'
  export const HOPPER_SKIPS_ITEM = 'No item this week. The Hopper calls.'

  /** "OmniDyne Ironclads" (TeamRef city + name) */
  export function teamName(t: TeamRef): string
  /** "the Gulp City Snackhawks'" / "the Helios Blackout's" */
  export function teamPossessive(t: TeamRef): string
  /** 1: "The OmniDyne Ironclads take the crown." 2: "A second crown for the OmniDyne Ironclads."
   *  3: "A third crown for the OmniDyne Ironclads. " + THIRD_CROWN */
  export function crownLine(t: TeamRef, crowns: number): string
  /** "FROM THE HOPPER: Rex 'The Piston' Calloway, last seen with the OmniDyne Ironclads in Season 3." */
  export function fromHopperLine(player: PlayerRef, lastTeam: TeamRef, seasonNumber: number): string
  /** "Nine new faces for the Dreamdeck Snoozers." (+ " Two of them are back from the Hopper." when returns > 0; "One of them" for 1) */
  export function newFacesLine(t: TeamRef, returns: number): string
  /** "A CUSTOM PIECE: the Gulp City Snackhawks' Rex 'The Piston' Calloway receives Hot Sauce's Thunderclap Bat."
   *  "A PROTOTYPE: …"; Standard pieces get gearLine only */
  export function rarePieceLine(g: GearChangeDTO): string
  /** one line per gear change kind: "receives", "crafts", "has … upgraded", "claims … from the Lost & Found",
   *  "steals … from the Helios Blackout", "takes … from the Litigrate Gavels in a Settlement",
   *  "repossesses … from the …", "hands … down to …", "… goes to the Lost & Found." */
  export function gearLine(g: GearChangeDTO): string
  /** "Rex Calloway: Contact +5"; ability: "Rex Calloway learns Moonshot"; forget: forgetsLine;
   *  pitch: "Rex Calloway adds a Slider (grade 52)"; position: "Rex Calloway moves to SS";
   *  lineup: "A new batting order"; anything else: "<player>: <label> <detail>" */
  export function changeLine(c: ChangeDTO): string
  /** "Rex Calloway forgets Night Owl." */
  export function forgetsLine(player: PlayerRef, ability: string): string
  /** "Next season's sky: Warning-Light Red" */
  export function skyLine(name: string): string
  /** "Upheld." / "Dismissed." */
  export function verdictWord(outcome: 'upheld' | 'dismissed'): string
  ```
  If E17.3 has shipped its sealed block with literal strings, replace them with `LEDGER_SEALED` and `SEALED_UNTIL_AUDIT`. If E23.1 hasn't defined `ChangeDTO`/`GearChangeDTO` yet, add them to `web/src/types/api.ts` with the shapes in E23.1's API table.
- [x] **Docs:** `docs/narration.md`: the `legacy` tag row (values and events), the new fields (`.Home.Color`, `.Home.Crowns`, `.Home.Defending`, `.Home.NewFaces`, `.Batter` on a returned player), and a paragraph on `league.yaml`. `content/narration/README.md`: a "The persistent league" paragraph (state crowns and returns, never the reason; "the Hopper" and "capsules" are fine as colour). `docs/events.md` if it documents the setup snapshot's team shape.

## Out of scope

- Gear narration (*"…swinging the Piston Bat"*): E20.3. Grudge and Underdog lines: E21.4, E21.5. Grievance lines: none in M5.
- The Offseason page and the team/player history UI that use the copy module: E23.1, E23.3.
- Sky colour names ("Warning-Light Red"): E18.2.
- Narration of Mid-Season Draws or Sent Away events: later milestone.

## Technical notes

- **Packages / files:** `internal/domain/team.go`, `internal/store` (`TeamLegacy` + test), `internal/games/setup.go` (`WithLegacy`), `internal/league/setup.go`, `internal/narration/{data.go,colours.go,tagger.go,tagschema.go,gamecontext.go}`, `internal/narration/coverage_test.go`, `content/narration/league.yaml`, `web/src/offseason/copy.ts` + `web/src/offseason/__tests__/copy.spec.ts`, `docs/narration.md`, `content/narration/README.md`.
- **Determinism and replay:** the legacy is in `setup_snapshot`, so a replay, a recovery after a crash and `cmd/recompute-stats` narrate exactly as the live game did, even after the team's crowns change. The `narration` stream is untouched: a legacy line is just another candidate in a pool.
- **What must not change:** the engine and its goldens (`Legacy` is nil for every existing fixture and omitted from JSON), the narration golden (`go test ./internal/narration -run TestNarrationGolden` passes **without** `-update`), `web/src/test/fixtures/game.ndjson`, and `make calibrate-smoke` (identical to `main`'s).
- **Purity:** `internal/narration` and `domain` stay free of I/O; only `store` reads the ledger.
- **Lore and style:** every line here and every string the copy module can produce must pass the style checks: no gendered pronouns (players are "they"), the deny-list, at most 120 characters, none of the lore character names in `docs/generation.md` (Kragg, Spectrum, …), no "because", no faction or origin words. The copy module's spec renders every function with fixture data (long team and player names included) and runs those checks.

## Acceptance criteria

- [x] A season game's stored setup has `legacy` for a team with crowns, a defending champion, a team in its first three game-days after a reset, or returned players; an exhibition's and a plain team's have none, and their snapshot bytes are unchanged from before this story.
- [x] Narrating a game whose home team is the defending two-crown champion produces a `league.yaml` `game_start` line in a share of games between 35% and 65% over 400 seeds, and never on a team with no legacy.
- [x] A team on game-day 1-3 after its reset gets a "nine … faces" `lineups_announced` line every game; on game-day 4 it gets the plain lines.
- [x] A returned player's first plate appearance can carry a `batter_returned` colour line (at the colour chance); their second never does.
- [x] `colourWord` maps each table entry to itself and `#9CC9F0` to "sky blue"; an unparsable colour gives "" and no `new_faces` or `batter_returned` tag.
- [x] `TestContentStyle` and `TestContentCoverage` pass with `league.yaml`; the narration golden and the engine goldens are unchanged.
- [x] `copy.ts` produces exactly the example strings above for the fixture inputs, and its spec's style checks pass for every function.
- [x] `docs/narration.md` documents the tag, the fields and the file.

## Test plan

- `go test ./internal/narration -count=1` (new `TestLegacyLines` with a fixture setup per legacy case; the coverage and style tests; the golden without `-update`).
- `go test ./internal/domain ./internal/games ./internal/store ./internal/league -count=1` (clone test, `WithLegacy`, `TeamLegacy` on a fixture ledger, unchanged snapshot bytes for an exhibition).
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1` and `make calibrate-smoke` compared with `main`'s.
- `go test ./internal/games -run TestWebFixture` without `-update` (the fixture must not change).
- Vitest: `web/src/offseason/__tests__/copy.spec.ts`; web checks (`type-check`, `test:unit -- --run`, `check:lint`, `check:format`).
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
