# E11.6 — Postponements & doubleheaders

| Field | Value |
|---|---|
| **Epic** | E11 — League & Season |
| **Milestone** | M4 |
| **Points** | 3 |
| **Depends on** | — |
| **Blocks** | — |
| **Plan refs** | §8.5 (Rain), §12.1, §13.1, §13.2, §13.3, §10.4 |
| **Area** | backend |
| **Status** | Cancelled |

## Cancelled (2026-11-06)

**Reason:** product decision 2026-11-06 (README working assumption 11). There is no rain, so no game is ever postponed, suspended or called. Every game slot produces a finished game (or a `failed` one, which an admin handles). Weather may return later with in-game effects only, never stopping a game.

**Where the surviving bits went:**
- Buffer slots for make-ups, doubleheaders and the `games.attempt` seed counter: dropped. The seed stays `hash(seasonSeed, gameID)` (E11.3).
- Schedule validation "no team twice in a game-day": E11.2, with no doubleheader exception.
- Broken games: marked `failed` (E3.1 `Lifecycle.MarkFailed`, E6.4). Admins list them in E11.7. There is no automatic retry or rescheduling.
