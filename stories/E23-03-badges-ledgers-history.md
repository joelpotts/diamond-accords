# E23.3 — Badges, ledgers and history on existing pages

| Field | Value |
|---|---|
| **Epic** | E23 — Persistent League UI and Lore |
| **Milestone** | M5 |
| **Points** | 5 |
| **Depends on** | E18.2, E19.6, E21.1, E21.3, E22.1 (Hopper history), E23.4 (the offseason copy module) |
| **Blocks** | — |
| **Plan refs** | M5 plan §3.2 (the ledger is the history pages), §5 (crowns badge, team ability badge), §11.1, §11.2, §13 (Standings, Team page, Player page), §14 (the sky as text) |
| **Area** | frontend / backend (read endpoints and fields) |
| **Status** | Done |

> **Revised 2026-12-07 (implemented):** What was built, where it differs from the text below:
> - **Fields.** `crowns` on standings rows; `crowns`, `titles` and `allTime {w, l, pct, seasons}` on `GET /teams/{id}` (titles from `store.TeamHonours`, all-time summed from `season_results` by the new `store.TeamAllTime`). The team abilities stay E21.3's arrays (`teamAbilities`), not the singular `teamAbility` the table names.
> - **The sky lives on the season.** `sky {name, color}` is on `SeasonDTO`, so it is on `GET /seasons` and `GET /seasons/{id}`. It is the previous season's stored `sky_name`/`sky_hex`, read through `seasons.previous_season_id`. `RevealDTO.sky` and the footer share the web's `SkyDTO`.
> - **History shapes.** The history endpoints are built from each published Reveal (`OffseasonReveal` and `dto.NewRevealDTO`, then filtered), not from raw ledger rows, so they word everything as the Offseason page does and carry no hidden data. `GET /teams/{id}/history` is `{seasons: [{seasonId, number, rank, w, l, champion, item, settlement, gear, teamAbility, hopper?}]}`: the Reveal's own `item`/`settlement` blocks instead of a flat `changes`, and no `team` key (the page knows the team). `GET /players/{id}/history` entries also carry `seasonId`. A change's `team` is the team whose Reveal made it: a player who lost something to a Hostile Takeover finds it under the receiver's Reveal. Both endpoints 404 for an unknown id, are `max-age=300`, and are tested to hold no `attrs`, `faction` or `origin` keys.
> - **Shared card body.** The Reveal card's body moved into `components/offseason/RevealEntryBody.vue` (rare gear, item, Settlement, Standard gear, team ability), used by the Offseason page's `RevealTeamCard` and the Team page's `TeamHistory`. A History card for a Hopper reset shows `THIRD_CROWN` and `newFacesLine(...)` ("Nine new faces for the … Two of them are back from the Hopper."), not "Nine new players, 2 from the Hopper", and no second "No item this week. The Hopper calls.".
> - **Standings.** On the wide table, `CrownBadge` (aria-hidden there, since the row link's `aria-label` carries "2 crowns" and the ability names) and the team ability's `AbilityTag` sit in a `relative z-10` wrapper above the row link, so hover and tap open the description. Phone rows are buttons or links themselves, so their name line has static `Tag`s with the ability name. The `AbilityTag` with its description is in the opened details ("Team ability"). The name line wraps the badges under a long name instead of cutting it.
> - **Team header.** The `CrownBadge` sits beside the `h1`, not inside it, so the heading's text stays the team's name. On phones, Titles and All-time are full-width tiles ("412-386" doesn't fit half of 375 px).
> - **Player page.** `PlayerHistory.vue` reads `GET /players/{id}/history` with the page and merges it with `hopper.events` (pure helpers in `web/src/offseason/history.ts`: `seasonHeading`, `ownChangeLine`, `playerHistoryLines`). A line drops the player's own name ("Season 2: Remedial Batting Clinic, Contact +5", "Season 2: Capsule Gift, forgets Night Owl"). Gear lines use `rarePieceLine` and link to the piece. Hopper lines come first, then the Reveal's changes and gear in that season.
> - **Offseason page.** The Audit's result cards show `CrownBadge` next to the "3 crowns" text.
> - **Fixtures.** The history fixtures are `web/src/test/historyFixtures.ts`, since E23.2 hasn't created a file. `teamFixtures.ts` has an in-pool player (`p_pool`).

> **Revised 2026-12-07 (planned):** From E21.1 (implemented): the Standings Grievance column is the last column, 136 px, "vs [badge] 3-2", shown only when the division has Grievances, sealed or not; with it the table's min-width is 1200 px so it fits 1280 px with Team at about 230 px. Crowns and ability badges must fit in the Team cell or the phone name line without widening the table. Sealed phone rows carry "Grievance: vs LGV 3-2" under the name.

> **Revised 2026-12-07 (planned):** From E23.4 (implemented): `web/src/offseason/copy.ts` exists; import its phrases rather than write new ones (`crownLine`, `fromHopperLine`, `newFacesLine`, `gearLine`, `rarePieceLine`, `changeLine`, `forgetsLine`, `skyLine`, `verdictWord`, `teamName`, `teamPossessive`, `LEDGER_SEALED`, `SEALED_UNTIL_AUDIT`, `sealedLine`, `ACCORDS_OBSERVED`, `THIRD_CROWN`, `HOPPER_SKIPS_ITEM`). `ChangeDTO`, `GearChangeDTO` and `ChangeSrcDTO` are already in `web/src/types/api.ts` with the served shapes (`ChangeDTO.kind` is a union of the API's kinds; `GearChangeDTO.ability` is `{id, name}`): reuse them. Gear lines name a player without their nickname and the other team by its name alone ("steals Hot Sauce's Thunderclap Bat from the Blackout"); a Settlement's gear reads "seizes … from the …". `sealedCopy.ts` is gone (its strings are in `copy.ts`).

> **Revised 2026-11-26 (planned):** E21.1 builds the Standings Grievance column and the team-page Grievance block, and E21.3 the team-ability badge fields (`StandingsRow.teamAbilities`, `TeamDetail.teamAbilities`): reuse them, don't add second versions. Crowns are `teams.crowns` and titles are counted from `season_results` (E18.2); the sky comes from the previous season's `sky_name`.

> **Revised 2026-12-03 (planned):** From E19.6 (implemented): reuse `dto.OffseasonChanges(changes []offseason.Change, teams map[string]store.TeamRef, abilityNames map[string]string, names map[string]store.PlayerName)` for ledger rows (it turns `before`/`after` into deltas and skips kinds that have their own fields). `store.OffseasonReveal` shows the pattern for reading the ledger with explicit columns (`ListOffseasonLedger`) and the ability names (`ListAbilityNames`).

> **Revised 2026-12-04 (planned):** From E22.1 (implemented): `GET /players/{id}` already has `hopper` (`{inPool, events: [{seasonNumber, kind: entered|returned, team}]}`, only for a player who has been in the pool); `PlayerHopperDTO` is in `web/src/types/api.ts`.

> **Revised 2026-12-04 (planned):** From E21.3 (implemented): standings rows and the team page carry `teamAbilities: TeamAbilityDTO[]` (always an array), and `TeamAbilityDTO` is `{id, family, name, description}` (`family` instead of `kind`); both are in `web/src/types/api.ts`.

> **Revised 2026-12-07 (planned):** From E23.1 (implemented): the Reveal's types are in `web/src/types/api.ts` (`RevealDTO`, `RevealTeamDTO`, `RevealChangeDTO`, `SettlementDTO`, `RevealHopperDTO`, `PublicCycleDTO`); reuse them for the history endpoints. `components/offseason/TeamLine.vue` and `PlayerLink.vue` are small badge-and-name and player links. The Offseason page's Audit result cards show crowns as text ("3 crowns", `OffseasonAudit.vue`): when `CrownBadge` lands, use it there too. The desktop nav has six links at `md:px-3`; another nav link won't fit at 1280 px next to the live status.

## User story

As a fan, I want the Standings, Team and Player pages to show each team's crowns and current team ability, each team's and player's offseason history, and the current sky colour in the header, so that the persistent league is visible everywhere I already look.

## Context

**Product decisions (already made):**
- **Standings** (M5 plan §5, §13): W, L, PCT, GB, streak, last 10, the **crowns** badge (titles toward the Hopper: 👑, 👑👑) and the **team ability badge** (Grudge / Underdog), plus a Grievance column and a head-to-head matrix.
- **Team page** (§13): crowns and titles, the current team ability and Grievance, **offseason history (the ledger)**, the all-time record, the sealed season block.
- **Player page** (§13): career lines by season and team, **ability and upgrade history** ("Season 3: Remedial Batting Clinic, Contact +5"), **Hopper history**, and gear.
- **The sky:** the Reveal announces "Next season's sky: Warning-Light Red", and **the site shows it as text all next season** (§14).
- The `offseason_changes` ledger **is** the team and player history (§3.2). A 4th ability replaces the oldest: "…forgets Night Owl" (§11.2).
- Static UI: no animations, pointer cursor on every clickable, side panels never stretch. Reference the lore, never explain it: the crown badge has an accessible name ("2 crowns") but no tooltip saying what crowns lead to; no glossary entry defines crowns, the Hopper or a team ability's origin. Factions and origins never appear. They/them.

**How it works today:**
- **Standings:** `web/src/components/league/StandingsTable.vue`: the column list (lines 38-48), the wide table's team cell with `TeamBadge` and the row link (lines 184-195), the phone row (lines 245-265). `StandingsRowDTO` (`web/src/types/api.ts` lines 439-455): `team, w, l, pct, gb, rs, ra, diff, streak, last10`. The view is `web/src/views/StandingsView.vue`; the glossary "Reading the standings" lives there.
- **Team page:** `web/src/views/TeamView.vue`: tabs Lineup/Stats in `?tab=` (lines 64-71, the `role="tablist"` pattern through `ToggleGroup`), sections lines 145-221, glossary line 224. The header is `web/src/components/team/TeamHero.vue` (badge, name, league/division, tiles from line 31; `StatTile` line 92). `TeamDetailDTO` (`api.ts` lines 549-573).
- **Player page:** `web/src/views/PlayerView.vue` (ratings line 165, repertoire 190, abilities 222-262, season lines 272-312, game log 314-345). Header `web/src/components/player/PlayerHero.vue` (team link lines 78-85, only when `player.team` is set). `PlayerDetailDTO` (`api.ts` lines 591-604).
- **App shell:** `web/src/layouts/AppLayout.vue`: header and nav (lines 35-90), footer with the theme's corpo name and slogan (lines 115-120).
- **Seasons:** `GET /seasons` items are `{id, name, status, startsAt?, endsAt?}` (`SeasonDTO`, `api.ts` lines 302-308); `useCurrentSeason` picks the current one (`web/src/composables/useSeason.ts`).
- **Design system:** `TeamBadge`, `Pill`, `Tag`, `MonoTag`, `StatTile`, `AbilityTag` (description on hover, focus and tap), `SectionTitle`, `ToggleGroup` (`web/src/components/ds/README.md`).
- These pages are **already redesigned** (Diamond Accords; `docs/ui-page-inventory.md`). **Decision: the additions follow the existing styles with design-system components; no design import is needed.** The crown badge is the one new component (`ds/CrownBadge.vue`, added to `ds/README.md`).
- **Planned by the stories this depends on:** **E18.2** stores crowns and all-time titles per team and each season's sky; **E19.1** the ledger; **E19.6** the public form of a ledger row (E23.1's `ChangeDTO`: `{kind, player?, from?, label, delta?, detail?}`); **E21.1** the Grievance pairing and running series score **in the API and the UI on the Standings and Team pages**; **E21.3** team abilities with "badges in the API"; **E22.1** `hopper` on `GET /players/{id}` (`{inPool, events: [{seasonNumber, kind: 'entered' | 'returned', team}]}`); **E17.3** (sealed blocks and career lines on the same pages, built in parallel).

**Decisions:**
- **Decision: the Grievance column and the team page's Grievance block are E21.1's** (its scope is "API and UI (standings and team pages)"). This story does not build them; it places the crowns badge and team ability badge so they sit beside E21.1's column without crowding it (at 1280 px the Standings table stays one table; at 375 px the badges sit in the phone row's name line).
- **Decision: this story exposes crowns and titles on the existing read responses** (`StandingsRowDTO`, `TeamDetailDTO`, `TeamRef` is not changed), reading E18.2's stored values. If E18.2 already added them, keep its fields and skip that part.
- **Decision: the team ability badge needs `teamAbility` on standings rows and the team detail**, from E21.3. If E21.3 put its badge data elsewhere, add these two fields here from E21.3's storage.
- **Decision: history is two new read endpoints**, `GET /teams/{id}/history` and `GET /players/{id}/history`, loaded only when their section is opened (a tab on the team page, a section on the player page), so the main responses stay small.
- **Decision: the sky shows in the footer as text**, "Sky: Warning-Light Red", next to the theme's slogan, with a small static swatch (`aria-hidden`). It comes from the current season's `sky` on `GET /seasons`.

### API these pages need

| Response (TypeScript, `web/src/types/api.ts`) | Provided by |
|---|---|
| `StandingsRowDTO.crowns: number` (current) | **This story** (E18.2's data) |
| `StandingsRowDTO.teamAbility?: TeamAbilityDTO` `{id, name, description, kind: 'grudge' \| 'underdog'}` for the season shown | E21.3 |
| `StandingsRowDTO.grievance?` | E21.1 (rendered by E21.1) |
| `TeamDetailDTO.crowns: number`, `TeamDetailDTO.titles: number`, `TeamDetailDTO.allTime: {w: number, l: number, pct: string, seasons: number}` (completed seasons only) | **This story** (E18.2, `standings`, `season_results`) |
| `TeamDetailDTO.teamAbility?: TeamAbilityDTO` | E21.3 |
| `GET /teams/{id}/history` → `{team: TeamRef, seasons: {seasonId: string, number: number, rank?: number, w: number, l: number, champion: boolean, changes: ChangeDTO[], gear: GearChangeDTO[], teamAbility?: TeamAbilityDTO, hopper?: {departed: number, arrived: number, returns: number}}[]}`, newest first; one entry per Reveal the team was in | **This story**, reading E19.1's ledger through E19.6's public change form; `GearChangeDTO` from E20.2; `hopper` from E22.1's rows |
| `GET /players/{id}/history` → `{changes: {seasonNumber: number, team: TeamRef, itemId: string, itemName: string, change: ChangeDTO}[], gear: {seasonNumber: number, change: GearChangeDTO}[]}`, oldest first | **This story** (E19.1 ledger, E19.6 change form, E20.2 gear rows) |
| `PlayerDetailDTO.hopper?: {inPool: boolean, events: {seasonNumber: number, kind: 'entered' \| 'returned', team: TeamRef}[]}` | E22.1 |
| `SeasonDTO.sky?: {name: string, color: string}` (the sky of that season, chosen by the previous season's champion) | **This story** (E18.2's stored sky) |

`ChangeDTO` and `GearChangeDTO` are the types E23.1 defines; if E23.1 hasn't landed, this story adds them with the same shape.

## Scope

- [x] **API (Go):**
  - `crowns` on standings rows (`internal/api/league.go` standings handler, `dto`), `crowns`, `titles` and `allTime` on `GET /teams/{id}` (`allTime` sums `standings` over completed seasons; `seasons` counts them).
  - `GET /teams/{id}/history` and `GET /players/{id}/history` (`max-age=300`; 404 for an unknown id). Change rows are converted with E19.6's public-form function, so the Offseason page and these pages say the same thing.
  - `sky` on `GET /seasons` items and `GET /seasons/{id}`.
  - Every new field: DTO, exact-key tests (delete optional keys before comparing), `docs/api.md`, `web/src/types/api.ts`. Cache headers unchanged elsewhere.
- [x] **`web/src/components/ds/CrownBadge.vue`:** props `crowns: number`, `size: 'sm' | 'md'`. Renders nothing for 0; otherwise that many small inline-SVG crowns (`aria-hidden`) and a visually hidden "1 crown"/"2 crowns". Theme colour token for the fill (`accent-2`), never animated. Added to `ds/README.md`. (If E23.2 created it first, reuse it.)
- [x] **Standings** (`StandingsTable.vue`): the `CrownBadge` after the team name in the wide table's team cell and in the phone row's name line; the team ability as an `AbilityTag` (its description on hover, focus and tap) after it. Neither is a column, so sorting is unchanged. `rowLabel` (line 92) adds "2 crowns" and the ability name for screen readers. The "Reading the standings" glossary gets **no** entry for crowns or team abilities (they are lore terms).
- [x] **Team page:**
  - `TeamHero.vue`: the `CrownBadge` (size `md`) beside the name; tiles gain **Titles** (all-time) and **All-time** ("412-386"); the current team ability as an `AbilityTag` under the name.
  - A third tab **History** (`?tab=history`) in `TeamView.vue`: newest Reveal first, one `Frame` per season: "Season 9 · 3rd · 68-46" (a "Champion" `Tag` when it won), then each change as a line ("Remedial Batting Clinic: Rex Calloway, Contact +5"; "Settlement: …"; gear lines with rarity tags; "Grudge"/Underdog ability; for a Hopper reset: "Nine new players, 2 from the Hopper" with `THIRD_CROWN` from E23.4's copy module). Lines use E23.4's `changeLine(...)`. An empty history: "No offseason changes yet."
- [x] **Player page** (`PlayerView.vue`):
  - A **History** section after the abilities: one line per ledger change, oldest first, "Season 3: Remedial Batting Clinic, Contact +5", "Season 5: Capsule Gift, Moonshot", "Season 7: forgets Night Owl", gear lines ("Season 4: the Piston Bat, stolen from the Helios Blackout"), and the Hopper events from `hopper.events` ("Season 9: entered the Hopper from the Dreamdeck Snoozers", "Season 12: back from the Hopper with the OmniDyne Ironclads"), merged by season. Empty: the section is not shown.
  - `PlayerHero.vue`: when `hopper.inPool` is true (and the player has no team), the team link is replaced by a `Tag` "In the Hopper".
- [x] **App shell** (`AppLayout.vue`): the footer gets "Sky: <name>" with a swatch when the current season (from `useCurrentSeason`) has a `sky`; nothing otherwise. One `GET /seasons` request (already cached by the season picker's query key `qk.seasons()`).
- [x] **Fixtures and tests:** extend `web/src/test/leagueFixtures.ts` and `teamFixtures.ts` (crowns, team ability, sky, allTime), add `historyFixtures` for the two history endpoints (reuse E23.2's file name if it exists, else `ledgerFixtures.ts`); update `web/e2e/team-player.spec.ts` and `league.spec.ts` for the badges, the History tab and section, and the footer sky.

## Out of scope

- The Grievance column and the team page's Grievance block: E21.1. The head-to-head matrix: E17.2.
- Sealed season blocks and career lines by season and team: E17.3 (same pages; coordinate the files, don't duplicate).
- Gear slots on the player page and the gear page: E20.3.
- The Offseason page: E23.1. The History page: E23.2.
- The copy wording: E23.4.

## Technical notes

- **Files:** Go: `internal/api/league.go`, `internal/api/teams.go`, `internal/api/dto`, `internal/store/league.go` (+ a `history.go` for the two ledger reads), `docs/api.md`. Web: `web/src/components/ds/CrownBadge.vue`, `web/src/components/league/StandingsTable.vue`, `web/src/components/team/TeamHero.vue`, `web/src/views/TeamView.vue`, `web/src/components/team/TeamHistory.vue` (new), `web/src/views/PlayerView.vue`, `web/src/components/player/PlayerHistory.vue` (new), `web/src/components/player/PlayerHero.vue`, `web/src/layouts/AppLayout.vue`, `web/src/api/league.ts` (`getTeamHistory`, `getPlayerHistory`, `STALE.history`), `web/src/api/queryClient.ts` (`qk.teamHistory`, `qk.playerHistory`), `web/src/types/api.ts`.
- **Merge order with parallel stories:** E17.3, E20.3 and E21.1 touch the same views. Base on `main`, check `git merge-tree` against their branches if they are open, and keep the additions in their own components so conflicts stay small.
- **Hidden data:** a ledger row's before/after JSON may hold attribute values; the API sends only E19.6's public form (label and delta), never the values. A test asserts no `attrs`, `faction` or `origin` key in the two history responses.
- **Lore:** `THIRD_CROWN`, the Hopper lines and the sky line come from E23.4's module; nothing on these pages explains them.
- **Static:** the History tab loads on demand (`enabled` when the tab is active) and shows grey blocks while loading; no transitions.

## Acceptance criteria

- [x] Standings show a crown badge (one crown per crown, none for 0) and the team ability tag next to the team name, wide and on phones; sorting and ranks are unchanged; each row's accessible name includes the crowns.
- [x] The team page header shows crowns, a Titles tile, an All-time tile and the current team ability; the History tab lists the team's Reveals newest first with every change, Settlement, gear move, team ability and Hopper reset, in E23.4's wording.
- [x] The player page lists the player's upgrades, abilities (including "forgets …"), gear changes and Hopper events by season; a player in the pool shows "In the Hopper" instead of a team link.
- [x] The footer shows "Sky: <name>" for a season with a sky and nothing otherwise.
- [x] The new API fields and the two history endpoints have exact-key tests and are documented; no response holds attribute values, factions or origins.
- [x] No glossary entry, tooltip or text explains crowns, the Hopper or a team ability's origin; no animation classes; pointer cursor on the new tab and links.
- [x] At 375 px no page scrolls sideways; the History tab's list is in the main column.
- [x] No request goes to `/admin/`.

## Test plan

- `go test ./internal/api ./internal/store -count=1`: the new fields, both history endpoints (a fixture ledger with an item, a Settlement, a theft, a forget, a Hopper reset), the no-hidden-keys check.
- Vitest: `CrownBadge` (0, 1, 2), `StandingsTable` with badges, `TeamView` History tab, `PlayerView` History section and in-pool hero, `AppLayout` footer sky, the no-admin spy.
- Playwright: `team-player.spec.ts` and `league.spec.ts` updates, at 375 and 1280 px.
- Web checks: `type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `npx prettier --check e2e`, `build-only`, `test:e2e`.
- Look at the pages (the skill's "Running the app safely", a dev-cycle database with a couple of offseasons).
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go test ./... -count=1`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
