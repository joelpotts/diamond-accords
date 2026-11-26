# E9.4 — `ability_triggered` events & analytics tags

| Field | Value |
|---|---|
| **Epic** | E9 — Abilities |
| **Milestone** | M3 |
| **Points** | 2 |
| **Depends on** | E8.2, E8.3, E9.1, E7.1c |
| **Blocks** | E9.3, E9.5, E13.4, E4b.6 |
| **Plan refs** | §7.1, §7.2, §8.3, §8.4, §11.4, §12.1, §15.3 |
| **Area** | engine / backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: new custom subtypes `team_ability_active` (E21.3) and `gear_moment` (E20.3).

> **Revised 2026-11-26 (planned, M5/E24):** Announcements of scaled abilities carry the resolved amount (E24.4).

## User story

As an analyst (and as a viewer), I want a standard event every time an ability fires, and tags on the events an ability influenced, so that I can measure ability impact from the event log and see ability moments called out live.

## Context

**Revised 2026-11-11:**
- The non-ability tags are now `wind_active` (E10.3) and `flavor_active:<eventId>` (E10.4), replacing `weather_active:<kind>`.
- The payload does **not** carry the ability's `faction` or `origin`: those are internal design data (E9.1).
- With abilities boons only, no shipped ability is `negative`. The `negative_ability` tag stays for later, and is tested with a fixture ability.

§7.2 defines the `custom` event type with `subtype` `ability_triggered`. §7.1 says `source` is `engine`, `hook:<id>` or `ability:<id>`, and "lets analysis isolate custom events". §15.3 lists "ability triggers" among the big plays (`imp >= 2`) that highlight a Live Board tile and go into the "Around the League" ticker. §8.3 allows the applied modifiers in payloads in debug mode. This story adds a lightweight, **always-on** tag so that analysis (E13.4: "win-probability/rate impact per ability from event logs") doesn't need debug mode.

**Revised 2026-11-11 (implemented):**
- **Where:** `events.AbilityTriggered` and `events.AbilityEffect` are in `internal/engine/events/custom.go`. There's no separate `abilities.Announce`: `kit.Announce` (E9.2) builds the payload, and data abilities call it too.
- **Payload:** `abilityVersion` is a string, because code abilities use semver ("1.0.0") and data abilities their integer as text. `narrationKey` is the custom event's own key, as in E8.3. The payload is documented through a new `events.SubtypePayloads` list: the generator adds a field table per subtype to `docs/events.md` and `CustomSubtypeFields` to `web/src/types/events.ts`. Parse it with `events.ParseAbilityTriggered`.
- **Live summary:** the subtype is `sub` (from E8.3), not `st`, which is already the strike count. `ab` is the ability ID.
- **Tags:** the touched set is per beat, not per event. A pitch's tags carry to its play and outcome events, so `runner_advance` and `run_scored` on that play are tagged too. `plate_appearance_start` never is, and neither is a pitch that didn't read the changed value: a take doesn't read Contact.
- **Tracking:** only modifiers whose source makes a tag (`ability:`, `wind`, `flavor:`) are tracked, unless debug is on. Tag sets are made once and shared between events. Cost (M1):
  - ten generic modifiers: +7%;
  - ten whole-game ability modifiers on all 18 players: about +20% (`BenchmarkGameTenAbilityModifiers`);
  - no hooks: unchanged.
- **Index:** migration `00006_ability_events_index.sql`. The ticker chip's label is the ability ID, title-cased, because the summary carries no name.
- **Determinism:** tested with every ability in the test catalog. The shipped starters come with E9.3.

### Standard envelope (proposal)

```json
{
  "type": "custom", "category": "custom", "importance": 1,
  "source": "ability:clutch_gene",
  "payload": {
    "subtype": "ability_triggered",
    "abilityId": "clutch_gene", "abilityName": "Clutch Gene", "abilityVersion": 1,
    "playerId": "p_1042", "side": "away", "polarity": "positive",
    "trigger": "PlateAppearanceStart",
    "effects": [ { "attr": "Contact", "op": "add", "amount": 12, "duration": "ThisPA", "target": "self" } ],
    "narrationKey": "ability.clutch_gene.trigger"
  },
  "tags": ["ability", "ability:clutch_gene"]
}
```

### Analytics tags (proposal)

Any event whose resolution read an effective attribute or param changed by an **ability-sourced** modifier gets the tag `ability_active:<abilityId>`. The tag is computed from the E8.2 modifier table, like the debug list but deduped by ability ID. Examples: the `strikeout` that followed a Strikeout Artist +Movement pitch, or the `hit` in a Clutch Gene PA. Wind modifiers give `wind_active` (E10.3), and flavor-event modifiers give `flavor_active:<eventId>` (E10.4), by the same mechanism.

## Scope

- [x] `abilities.Announce(hc, def, owner, payload)` (shared by the data hook in E9.1 and by `kit.Announce` in E9.2): builds the payload above and emits it via `Emit` with `importance` from the definition (default 1), `NarrationKey` = `narration_key`, and tags `ability`, `ability:<id>`, plus `negative_ability` when `polarity: negative`.
- [x] The `ability_triggered` payload Go struct (`events.AbilityTriggered`) is registered in the payload catalog and documented in `docs/events.md` with its JSON schema.
- [x] Engine: when emitting any event, collect the distinct `Source` values of ability modifiers that were applied during that event's rolls. Add the `ability_active:<id>` tags in a stable order (sorted). This needs a per-event "touched modifiers" set in the E8.2 effective table.
- [x] Narration context (E4.1 tagger): expose `{{.Ability.Name}}`, `{{.Player}}` and `{{.Ability.Effect}}` (e.g. "+12 Contact") to templates for `ability_triggered`.
- [x] Live summary (E5.2): `t: "custom"` plus the subtype. Proposal: add `st: "ability_triggered"` and `ab: "clutch_gene"` so the ticker can show an ability chip. Coordinate with E5.2 and the TS type.
- [x] DB: a partial index for analysis, `CREATE INDEX ... ON game_events (game_id, seq) WHERE type = 'custom' AND json_extract(payload, '$.subtype') = 'ability_triggered'` (SQLite; `payload` is JSON in `TEXT`). Queries must repeat the same `WHERE` expression for SQLite to use the partial index. Document a sample DuckDB/SQL query in `docs/abilities.md` (triggers per ability per season, and outcomes of `ability_active` PAs vs. the baseline).
- [x] Stats (E6.3) ignore `custom` events. Verify with a test.
- [x] Big-plays ticker (E7.1c, shipped in M2 without abilities): show an ability chip (the `ab` field) on `ability_triggered` entries. *(Added 2026-11-06 when E7.1c stopped depending on this story.)*

## Out of scope

- The impact report itself: E13.4.
- UI rendering of ability chips on tiles and in the feed beyond the existing importance styling and the ticker chip above: E7.4 consumes the fields. The player page is E9.5.

## Technical notes

- **Packages / files:** `internal/engine/events/ability.go`, `internal/abilities/announce.go`, `internal/engine/mods` (touched set), `migrations/` (index), `docs/events.md`.
- **Gotchas:**
  - Tags are part of the stored event and the determinism hash. The order must be deterministic (sort).
  - The touched-set must reset per emitted event. Modifiers touched while resolving a pitch belong to that pitch's events (pitch plus outcome), not to the next PA.
  - Keep the tag cardinality small: only ability, wind and flavor sources, never per-player IDs.

## Acceptance criteria

- [x] Every ability announcement produces exactly one `custom` event with `payload.subtype = "ability_triggered"`, `source = "ability:<id>"`, all payload fields above, and the tags `ability` and `ability:<id>`.
- [x] An announcement by a `polarity: negative` fixture ability additionally has the tag `negative_ability`.
- [x] In a scripted Clutch Gene PA, every pitch event of that PA and its outcome event carry `ability_active:clutch_gene`. Events of the next PA don't.
- [x] An ability with `importance: 2` (Moonshot) appears in the Live summary with `imp: 2` and is picked up by the big-plays logic (E7.1c reducer test with a fixture).
- [x] The sample SQL in `docs/abilities.md` runs against an integration DB and returns per-ability trigger counts. *(The two SQLite queries; the DuckDB one is untested, because DuckDB isn't installed.)*
- [x] Box scores computed with and without `custom` events in the stream are identical.
- [x] Determinism remains green (100 seeds with all starter abilities). *(The test catalog's abilities: the starters ship in E9.3, which extends `TestDeterminismWithAbilities`.)*

## Test plan

- Unit: payload builder, tag ordering, touched-set reset.
- Engine integration: scripted ability scenarios asserting tags per event.
- Store integration: index migration plus the sample query (`storetest.New(t)`; check `EXPLAIN QUERY PLAN` uses the index).
- Summary projection test for `ability_triggered`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194). `docs/events.md` and `docs/abilities.md` updated.
