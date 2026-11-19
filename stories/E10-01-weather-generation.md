# E10.1 — Wind at game start

| Field | Value |
|---|---|
| **Epic** | E10 — Wind & Flavor Events |
| **Milestone** | M3 |
| **Points** | 3 |
| **Depends on** | E8.1, E8.3, E8.5, E1.4, E2.5 |
| **Blocks** | E10.3, E10.4, E10.5, E4b.6 |
| **Plan refs** | §5.3, §5.4, §6.6, §7.2, §8.2, §8.5, §9.2; [lore.md](../lore.md) §7.6, §9 |
| **Area** | engine |
| **Status** | Done |

## User story

As a viewer, I want each game to start with its own wind, set by how exposed the home park is, so that the wind can shape the game and the broadcast can open with a conditions report.

## Context

**Revised 2026-11-12 (implemented):** how the code differs from the text below.
- **Park field:** `domain.Park.Wind` (`WindExposure{MeanMph, SDMph, Prevailing}`), JSON key `wind`. `Climate` is gone. Old snapshots' `climate` key is ignored when decoding (plain `encoding/json`; tested). `domain.WindDir` holds the directions (`WindDirs`, `Out()`, `In()`, `Cross()`). E2b.2's mentions of `Park.Climate` mean `Park.Wind`.
- **Who emits `weather_report`:** hooks can only emit `custom` events, so the **engine** emits the typed `weather_report` whenever a hook's `SetWind` applies, with that hook as the source (`hook:weather`). At `GameStart` it waits until after `lineups_announced`; at `InningStart`/`InningEnd` (E10.6's wind shift) it follows the call. The weather hook itself only calls `SetWind`.
- **`state.wind` in envelopes** appears **from the `weather_report` on**: `game_start` and `lineups_announced` don't have it, because the wind hasn't been announced yet. Conditions see `state.Wind` and `state.Park.Dome` from `GameStart`. Without the weather hook there's no `state.wind` at all (`omitempty`), so old games and hook-less tests keep their shape.
- **`SetWind` validation:** a dome refuses any wind that isn't calm (a diagnostic, nothing changes), rather than silently forcing calm.
- **Generator:** one draw picks the profile (dome 10%, sheltered 25%, open 40%, gusty 20%, exposed 5%), and two more decide a prevailing direction (gusty 60%, exposed 30%). It's always three draws, and the fences and park factors are drawn first, so they didn't change. `NeutralPark` has no wind, so the calibration league is always calm.
- **Speed:** the truncated normal is a redraw until it's within 0..30 (clamped after 100 tries, which never happens in practice), then rounded.
- **No exhibition switch yet:** the weather hook is planned for every new game (`games.GlobalEvents`, ahead of the roster's abilities) and in `simcli`. Turning it off per season or exhibition is E10.5.
- **Narration:** the `weather` tag is now `wind` (`dome`, `calm`, `blowing_out`, `blowing_in`, `crosswind`, `strong`), on every event that has a wind. `WeatherInfo` is `{WindMph, WindDir (words), Dome, Text}`; the fallback line is "It's 72 degrees, as always. The wind: {{.Weather.Text}}."
- **Engine version:** `CodeVersion` 0.2.0 → 0.3.0. The event generator now follows pointer fields, so `state.wind` and the envelope's `debug` are typed in `web/src/types/events.ts`.
- **Tests:** the weather tests live in `internal/gameevents/weather_test.go`: dome draws, ranges, distributions, event order, `SetWind` rules, RNG isolation and determinism over 100 seeds. They're not in the engine's own determinism suite, which has no hooks. `enginetest.Checker` now checks `state.wind` against the last `weather_report`.

**Revised 2026-11-11:** weather is **wind only**. In the lore (§7.6, "Perpetual May and the Untamable Wind"), rain has been banned since 2139 and the temperature is locked at 72°F everywhere. Only the wind, the Canyon Gusts, can't be controlled. So this story no longer generates temperature or sky:
- `Climate.TempMinF`/`TempMaxF`, `Weather.TempF` and `Weather.Sky` are dropped;
- the narration `weather` tag values `hot` and `cold` are gone.

The other random things that happen during a game are now **flavor events** (E10.4, E10.6), not weather. The story was "Weather generation at game start"; the file keeps its name, because story files never move.

**Revised 2026-11-06:** no rain (README working assumption 11). Weather never stops, delays or suspends a game.

Parks (§5.3, `internal/domain/park.go`, E1.4) have a `FenceProfile`, `HRFactor`, `HitFactor`, `Dome` and a `Climate` that today holds only a temperature range. The lore's stadiums (§9) give each park three knobs: **fence distances**, **dome or open**, and **wind exposure**. Examples:
- Cloudtop Park is the windiest in the league;
- the Foundry's updrafts blow out;
- the Reactor has crosswinds;
- domes have no wind.

This story replaces `Climate` with that wind exposure.

§8.5: random and global game events are global hooks registered for all games (configurable per season, E10.5). The wind report is the first of them. It runs at `GameStart`, uses the home park's exposure, and its result drives:
- the wind's carry on fly balls (E10.3);
- ability conditions (`state.Wind`, E9.1);
- the narration `wind` tag (§9.2);
- the Aurelian wind-shift flavor event, which re-rolls it mid-game (E10.6).

The event catalog reserves `weather_report` (E2.5). The name stays: in the Sprawl, the weather *is* the wind. RNG: the hook uses its own stream, `hook:weather` (§6.6).

### Proposed types

```go
// domain (replaces Climate)
type WindExposure struct {
    MeanMph    float64 // e.g. 7; Cloudtop-style parks 14+
    SDMph      float64 // e.g. 4
    Prevailing WindDir // optional bias, e.g. out_to_cf for an updraft park; "" = none
}

// engine state
type Wind struct {
    Mph float64
    Dir WindDir // calm, out_to_lf, out_to_cf, out_to_rf, in_from_lf, in_from_cf, in_from_rf, l_to_r, r_to_l
}
```

`state.Wind` lives in `GameState` and in the envelope `state` as a compact `wind: {mph, dir}`. The park's `Dome` flag is already in the setup snapshot.

### Generation (proposal; defaults tunable in E10.5 and E13)

1. **Dome:** `Wind{0, calm}`, with no draws.
2. `Mph ~ TruncNormal(MeanMph, SDMph, 0, 30)`, rounded to 1 mph. Under 3 mph the direction is `calm`.
3. Otherwise the direction is uniform over the 8 directions, or 50% `Prevailing` if set.

The draw order is fixed (speed, then direction) so the stream is stable. The same function re-rolls the wind for the wind-shift flavor event (E10.6), drawing on that hook's own stream.

### Exposure profiles for the generator (E1.4)

| Profile | Share | Mean / SD mph | Lore example |
|---|---|---|---|
| `dome` | ~10% | (none) | the Greenhouse, Spectacle Stadium, the Cathedral (underground) |
| `sheltered` | ~25% | 4 / 2 | |
| `open` | ~40% | 7 / 4 | Accord Field |
| `gusty` | ~20% | 10 / 5, often with a prevailing direction | the Foundry (out), the Reactor (crosswind) |
| `exposed` | ~5% | 15 / 6 | Cloudtop Park |

## Scope

- [x] Replace `domain.Climate` with `WindExposure` (keep the JSON key `climate`, or rename it to `wind` and accept unknown keys in old snapshots; pick one and note it). Update the park generator (`internal/domain/gen/park.go`) to assign the profiles above, with domes calm.
- [x] `state.Wind` in `GameState` and the envelope `state` (`wind: {mph, dir}`).
- [x] Capability `SetWind(Wind)` on `hooks.Context`, allowed at `GameStart`, `InningStart` and `InningEnd` only, so the wind never changes in the middle of a plate appearance. The engine validates it (dome ⇒ calm; 0..40 mph; `calm` exactly when under 3 mph) and applies it at the end of the invocation.
- [x] Global hook `weather` (`internal/gameevents/weather.go`), priority 10, phase `GameStart`:
  - generates the wind from `Setup.Park` and calls `SetWind`;
  - emits a `weather_report` event, a standard game-flow type (§7.2), with payload `{windMph, windDir, dome}` and `source: hook:weather`.
- [x] Event order at game start: `game_start` → `lineups_announced` → `weather_report`.
- [x] Register the factory `gameevents.weather` (E8.5). It has no params beyond the park's exposure.
- [x] Narration tag `wind` (E4.1): `dome`, `calm`, `blowing_out`, `blowing_in`, `crosswind`, and `strong` (15 mph or more). Add a fallback line for `weather_report` (E4.4). The richer lines are E4b.6.
- [ ] Exhibitions: the weather hook is on unless the request disables it (E3.5 `hooks` option, E10.5 `events`).
- [x] Engine version bump: the park and state shapes change.

## Out of scope

- Temperature, sky, rain, heat: none (lore §7.6, README assumptions 11 and 12). Narration may say "72 degrees", which is always true.
- Wind carry on fly balls: E10.3.
- Mid-game wind shifts: the Aurelian flavor event (E10.6) uses `SetWind`.
- Per-season tuning and turning the hook off: E10.5.
- Park features beyond the existing knobs (fences, HR and hit factors, dome, wind): none. Stadium features were scrapped on 2026-11-11; the exposure profiles only describe the existing wind knob.

## Technical notes

- **Packages / files:** `internal/gameevents/weather.go`, `internal/engine/state/wind.go`, `internal/domain/park.go`, `internal/domain/gen/park.go`.
- **Gotchas:**
  - The weather hook must run before every other `GameStart` hook that reads the wind (priority 10).
  - The dome path draws no RNG (test it).
  - Stored setup snapshots from before this story have `climate: {tempMinF, tempMaxF}`. They're never replayed across engine versions (recovery refuses a version mismatch, E3.4), but decoding must still tolerate them, for example for the export (E6.6).

## Acceptance criteria

- [x] **Dome:** over 10,000 dome games the wind is always calm, and the hook draws no RNG.
- [x] Speeds stay within 0..30 mph, and the direction is `calm` exactly when the speed is under 3 mph.
- [x] An `exposed` park averages at least 2× the wind of a `sheltered` park over 10,000 games each. A park with a prevailing direction gets it on about 50% (± 3) of its non-calm games, plus its uniform share.
- [x] Every game with the hook has exactly one `weather_report` event, after `lineups_announced`, with `source: "hook:weather"`, and the envelope `state.wind` matches it.
- [x] `SetWind` outside the allowed phases is refused (a diagnostic is recorded, nothing changes). A dome stays calm whatever is requested.
- [x] Ability conditions can read `state.Wind.Mph`, `state.Wind.Dir` and `state.Park.Dome` (E9.1 env compile test).
- [x] **Determinism and RNG isolation:** turning on the weather hook changes no engine-stream rolls. Without E10.3, the stream differs from the no-hook baseline only by the inserted `weather_report` event and the wind in `state`.
- [x] The same seed gives the same wind.

## Test plan

- Unit: the generator with a fixed `rand.Rand`, distribution tests (skipped under `-short`), and `SetWind` validation per phase.
- Engine integration: event order at game start, and the state snapshot.
- Determinism harness: add the weather hook to the standard hook set.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194). `docs/events.md` updated for the `weather_report` payload and `state.wind`.
