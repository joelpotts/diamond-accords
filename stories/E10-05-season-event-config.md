# E10.5 — Season-level wind & flavor config

| Field | Value |
|---|---|
| **Epic** | E10 — Wind & Flavor Events |
| **Milestone** | M3 |
| **Points** | 2 |
| **Depends on** | E8.5, E10.1, E10.3, E10.4, E10.6 |
| **Blocks** | E11.1, E11.4, E11.7 |
| **Plan refs** | §6.3, §8.5, §8.6, §12.1, §13.3, §14 |
| **Area** | backend |
| **Status** | Done |

## User story

As a league admin, I want to turn the wind and flavor events on or off and tune them per season, so that I can run a chaos season full of brownouts and chant wars, or a clean calibration season, without code changes.

## Context

**Revised 2026-11-13 (implemented):** differences from the text below.

- **Package:** `internal/eventscfg`, not `internal/gameevents/config.go`: `flavor` imports `gameevents`, so a config that validates flavor event IDs and builds the flavor spec can't live in `gameevents`. The embedded file needs a Go file next to it, so `config/embed.go` (package `configfiles`) embeds `config/events.yaml`. `Specs(cfg, catalog)` is `Config.Plan(catalog, park)`, which also returns the flavor definitions and needs the park (the weather and wind shifts read its exposure). `internal/games.GlobalEvents` now takes `Events *eventscfg.Config` (nil: defaults) instead of `Wind` and `FlavorParams`.
- **Merge** is `Config.Merge(raw)` (JSON or YAML, `"off"` allowed) and `MergeFile` (the file shape with the `events:` root). Unknown keys are caught by walking the input against the struct's JSON tags, so the error carries the full path.
- **Exhibitions:** `events` on the request, validated before the game row is created (`games.ErrBadEvents`, 400), passed to `Builder.Build` with `games.WithEvents`. A planner's `ValidateEvents` checks it against the flavor catalog.
- **simcli:** `--events=off|default|<file>` on `game`, `games` and `flavor`. `calibrate` was **not** switched to events off: it keeps its existing baseline (no flavor events, wind on), so the committed calibration report stays valid. Say so if you want the wind off there too.
- **Seasons:** E11.1 doesn't exist yet, so only the parts it will call are done (`Merge`, `Validate`, `Plan`). "An update applies only to games that haven't started" is for E11.7.
- Existing defaults are unchanged: a game with no override plans the same three hooks with the same params as before, so every golden and stored hook set is identical.

**Revised 2026-11-11:** the block now configures three global hooks:
- `weather`: the pregame wind, E10.1;
- `wind`: carry, E10.3;
- `flavor`: E10.4, with the starter events from E10.6.

It replaces the old six: weather, wind, crowd surge, animal on field, fan interference and power outage. Flavor events are tuned as a group (rate, maximum, one at a time) and one by one (on or off, weight, chance), by event ID. The story was "Season-level event config".

**Revised 2026-11-06:** no rain and no heat, so there are no `rain` or `heat` blocks.

§8.5: random and global game events are "implemented as global hooks registered for all games (**configurable per season**)". §8.6: the runner builds each game's hook list from the global hooks in the season config, plus ability hooks and debug hooks, and stores it on the game record (E8.5). Season config lives in `seasons.config` (JSON in `TEXT`, §12.1), created through `POST /admin/seasons` (§14, E11.1, E11.7). Exhibitions (E3.5) have no season, so they use the defaults.

This story defines the **`events` config block**: its Go struct, YAML defaults, validation, and how it becomes `hooks.Spec`s. E11.1 embeds the block in the season config, which is why it blocks E11.1.

### Format (`config/events.yaml` defaults; the same shape under `seasons.config.events`)

```yaml
events:
  weather: { enabled: true }                                 # the pregame wind (E10.1)
  wind:    { enabled: true, ft_per_mph: 3.0, min_la_deg: 10 }  # carry on fly balls (E10.3)
  flavor:
    enabled: true
    rate_per_game: 1.0       # random flavor moments per game (Poisson mean)
    max_per_game: 3
    max_active: 1            # hindrances/boons running at once
    events:                  # optional, by event ID (E10.6); unknown IDs are rejected
      brownout:     { enabled: true, weight: 1.0 }
      chant_war:    { chance: 0.5 }
      power_outage: { enabled: false }
```

Events not listed under `flavor.events` use their definition's defaults. `weather.enabled: false` turns off the wind too, because the wind depends on it. The `wind_experiment` flavor event is skipped when the wind is off.

### Relationship to engine versioning

§6.3: the tunables in `config/sim.yaml` are part of the engine version hash. This config is different: it's **per-game input**, so it isn't in the hash. The resolved params are stored in `games.hooks` (E8.5), and the flavor definitions in `setup_snapshot.flavor` (E10.4). So a game always replays with the config it was played with, even if the season config is edited later.

## Scope

- [x] `internal/gameevents/config.go`: an `EventsConfig` struct with YAML/JSON tags; `Defaults()` loaded from the embedded `config/events.yaml`; and `Merge(defaults, override)`, so a season can give only the fields it changes.
- [x] `Validate()`, with errors naming the exact JSON path (`events.flavor.events.brownout.weight`):
  - `rate_per_game` 0..5, `max_per_game` 0..10, `max_active` ≥ 1;
  - weights ≥ 0, chances within 0..1;
  - flavor event IDs exist in the loaded catalog (E10.4);
  - no wind without weather.
- [x] `Specs(cfg, catalog) []hooks.Spec`: the global hook specs (`weather`, `wind`, `flavor`) with resolved params, skipping disabled hooks. The runner (E8.5 `BuildHookSet`) calls it.
- [x] Each hook factory reads its params **only** from `Spec.Params`, never from global config at run time.
- [x] Exhibitions (E3.5): `POST /admin/exhibition` accepts an optional `events` override (same shape), validated and merged over the defaults. `events: "off"` turns them all off.
- [x] Seasons (E11.1, E11.7): `seasons.config.events` is validated on `POST /admin/seasons`. An update applies only to games that haven't started (document it in E11.7).
- [x] `simcli` flag `--events=off|default|<file.yaml>`. E13.1 calibration defaults to `off` unless it's measuring events.
- [x] Document the block in `docs/flavor.md` (or `docs/config.md`).

## Out of scope

- An admin UI for editing these values: E11.7 or later.
- Season creation and league structure: E11.1.
- Per-park overrides beyond the park's wind exposure: none.

## Technical notes

- **Packages / files:** `internal/gameevents/config.go`, `config/events.yaml` (embedded with `embed.FS`), `internal/runner/hookset.go`, the exhibition handler in `internal/api`, `cmd/simcli`.
- **Gotchas:**
  - Keep the specs in a fixed order (priority, then ID) so the `games.hooks` JSON and its hash are stable. The same goes for the `events` map: sort keys when resolving.
  - `null` versus absent in JSON overrides: use pointer fields.
  - Reject unknown keys (strict decoding), so typos don't silently do nothing.

## Acceptance criteria

- [x] `Defaults()` validates, and the specs contain the 3 hooks with the documented params.
- [x] Overrides merge: `{wind: {ft_per_mph: 4.0}}` changes only that value, and `{flavor: {events: {brownout: {enabled: false}}}}` turns off only that event.
- [x] Invalid configs are rejected with path-specific errors: chance 1.2, `wind.enabled` with `weather.enabled: false`, the unknown event ID `events.flavor.events.brwonout`, and the unknown key `events.wnid`.
- [x] `events: "off"` (exhibition), or every hook disabled, gives a game whose `games.hooks` has no global hooks, and whose stream has no `weather_report` or `flavor_event`.
- [x] Changing the season config after a game was played doesn't change that game's replay or recovery.
- [x] `simcli --events=off` and `--events=default` give different streams for the same seed. The same flag gives the same stream.

## Test plan

- Unit: merge, validation (table-driven error paths), spec generation and ordering.
- API test: an exhibition with overrides (httptest), checking the stored `games.hooks`.
- Integration (`storetest.New(t)`): season config → scheduled game → `games.hooks`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
