# E10.2 — Rain hook

| Field | Value |
|---|---|
| **Epic** | E10 — Random Game Events |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | — |
| **Blocks** | — |
| **Plan refs** | §5.3, §5.4, §5.5, §6.6, §7.2, §8.2, §8.3, §8.5, §10.2, §12.1, §13.1, §13.3 |
| **Area** | engine |
| **Status** | Cancelled |

## Cancelled (2026-11-06)

**Reason:** product decision 2026-11-06 (README working assumption 11). There is no rain for now. Weather may come back later as conditions with in-game effects only; it will never delay, suspend, postpone or call a game. Every game is played to a normal finish.

**Revised 2026-11-11:** E10 is now "Wind & Flavor Events". In the lore it never rains in the Sprawl (banned since 2139) and it's always 72°F, so the weather is the wind alone (E10.1, E10.3). Pauses and other in-game surprises are flavor events (E10.4, E10.6), which replace the separate crowd, animal and outage hooks.

**Where the surviving bits went:**
- Weather (temperature, wind, sky) at game start: E10.1, without a rain plan, `Raining` flag or `Climate.RainProb`.
- Weather modifiers: E10.3 (wind carry and heat). Rain's `Hands`/`ArmAccuracy` penalty is dropped.
- Pacing pauses narrated as custom events: E8.3 `Delay(ms)`, used by flavor events (E10.4). `Suspend`, `CallGame` and `Postpone` are dropped.
- Official-game and called-game rules: dropped from E2b.7, which is now the infield fly rule only.
- `game_suspended`, `game_resumed`, the `rain_*` custom subtypes and the `called` end reason: removed from the event catalog.
- Rain Lover: replaced by Night Owl (E9.3).
- Broken games (engine error, replay mismatch) are marked `failed`, not `suspended` (E3.1, E6.4).
