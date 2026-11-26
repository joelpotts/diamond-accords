# E14.6 — Keep factions and origins out of stored definitions

| Field | Value |
|---|---|
| **Epic** | E14 — Ops & Hardening |
| **Milestone** | M4 (cleanup found while planning M5) |
| **Points** | 2 |
| **Depends on** | — |
| **Blocks** | — (E20.1 already keeps gear factions out; this makes abilities and flavor events match) |
| **Plan refs** | README working assumption 15; lore.md §0.3 |
| **Area** | backend |
| **Status** | To do |

## User story

As the product owner, I want an ability's or flavor event's faction and origin to stay in the content files only, so that the rule "factions and origins are behind-the-scenes design data, never in API responses, event payloads **or the DB**" holds everywhere.

## Context

**Product decisions (already made):**
- Working assumption 15 and lore.md §0.3: factions and origins are design data for writers. They are never sent to clients, never in event payloads and never stored in the database.
- Found 2026-11-26 while writing the M5 stories (the E20/E21 writer's report). Gear (E20.1) already keeps them out; this story fixes the older content.

**How it works today:**
- `abilities.Def` (`internal/abilities/def.go:54-74`) has `Faction string \`json:"faction"\`` and `Origin string \`json:"origin"\``, marked "internal only" in comments, but they **are** serialized.
- The canonical JSON of a definition is stored:
  - in the `abilities` table's `definition` column (`migrations/00002_reference_data.sql`, written by `cmd/seed`, see `cmd/seed/main.go:194` and `internal/store/league.go`);
  - in each game's `setup_snapshot.definitions` (`internal/games/setup.go:183-187`, "stored so an edited content file can't change a replay").
- Flavor events have the same fields: `internal/flavor/def.go:46-47` (`json:"faction"`, `json:"origin"`), stored under `definitions["flavor"]`.
- `setup_snapshot` is admin-only and never served publicly, so nothing leaks to fans today. But the data is in the DB and in the Parquet export if a snapshot or definition is exported (check `internal/export`).

## Scope

1. [ ] **Stop serializing them.** Change the JSON tags of `Faction` and `Origin` to `json:"-"` on `abilities.Def` and `flavor.Def` (and on any other content definition that has them: grep `json:"faction"` and `json:"origin"` across `internal`). YAML tags stay, so the loaders and validation still read and check them.
2. [ ] **Code abilities.** `abilities.Meta` keeps `Faction`/`Origin` for validation. Check that nothing writes Meta into `abilities.definition` or a snapshot with those fields. If something does, exclude them the same way.
3. [ ] **Hashes and replays.**
   - Find every place that hashes or compares a definition's canonical JSON: the hook-set hash (`hooks.Manifest.Hash`), the engine or narration version, `DataFactoryVersion`, the ability balance report, and any "content changed since this game" check.
   - **Old games must still replay:** their stored definitions contain the fields, and decoding must ignore unknown JSON keys (verify; add a test that decodes a stored definition with `faction` and `origin` and gets the same hook).
   - New games get definitions without the fields. If a hash changes because of this, say so in the story's Revised note. Any version bump it causes (e.g. the narration or data-factory version) is acceptable, but the engine golden event streams must not change: the fields never affected play.
4. [ ] **Existing rows.** Add a goose migration that strips `faction` and `origin` from `abilities.definition` (`json_remove(definition, '$.faction', '$.origin')`). Don't rewrite old games' `setup_snapshot`: they're immutable replay records and admin-only. Note this decision in `docs/schema.md`.
5. [ ] **A guard test.** A test that marshals every loaded ability definition, flavor definition, code-ability Meta that reaches storage, and gear type (E20.1, once it exists), then fails if the JSON contains a `faction` or `origin` key, or any faction name from the loaders' faction lists.
6. [ ] **Docs.** `docs/abilities.md` and `docs/flavor.md`: "faction and origin are YAML-only; they're never serialized".

## Out of scope

- Rewriting stored `setup_snapshot` rows of past games.
- Gear (E20.1 already keeps them out of `gear_types.definition`).
- Changing what the content files contain.

## Technical notes

- **Packages / files:** `internal/abilities/def.go`, `internal/flavor/def.go`, `internal/games/setup.go` (read only, for the snapshot path), `cmd/seed`, `internal/store`, a new migration, `docs/schema.md`, `docs/abilities.md`, `docs/flavor.md`.
- **Determinism:** the fields never affected play. Same seed, same events: `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1` must pass **without** `-update`.
- **Gotchas:** a canonical-JSON hash that includes the definition changes for new games. Make sure no check treats "stored definition differs from the current one" as an error for old games.

## Acceptance criteria

- [ ] Marshaling any ability or flavor definition produces no `faction` or `origin` key; the YAML loaders still require and validate both.
- [ ] After the migration, no `abilities.definition` row contains `faction` or `origin`.
- [ ] A game stored before this change (fixture with the old fields in `setup_snapshot.definitions`) replays to the identical event stream.
- [ ] Engine goldens and `make calibrate-smoke` are unchanged.
- [ ] The guard test (scope 5) passes and fails if a `json:"faction"` tag is put back.

## Test plan

- `go test ./internal/abilities ./internal/flavor ./internal/games ./internal/store -count=1`
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1` (no `-update`)
- `make abilities-check`, `make flavor-check`, `make sqlc-check` (if queries change), `make calibrate-smoke`
- The migration on a temp DB seeded with `cmd/seed` (`storetest.New(t)`).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
