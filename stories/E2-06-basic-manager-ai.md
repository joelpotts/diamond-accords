# E2.6 — Basic manager AI

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | — |
| **Blocks** | — |
| **Plan refs** | §6.5, §5.3 (`Bullpen`, `Strategy.HookQuickness`), §6.6 (`manager` stream), §7.2 (`pitching_change`), §19.2 (E2.6) |
| **Area** | engine |
| **Status** | Cancelled |

## Cancelled (2026-11-05)

**Reason:** product decision 2026-11-05 (README working assumption 4). There is no manager AI at all. A team is 9 players with a fixed batting order, and its one pitcher pitches every inning of every game. There are no pitching changes, relievers, bullpen, pinch hitters, defensive changes, mound visits or intentional walks, and `domain.Strategy` (`HookQuickness` and the other tendencies), `domain.Bullpen` and `domain.BullpenRole` no longer exist. The game is meant to be goofy and unpredictable, not managed.

**Where the surviving bits went:**
- Steal and pickoff attempts: E2b.5, as random chaos driven only by player attributes. Nobody decides.
- Bunt attempts: E2b.6, as random chaos driven only by the batter's `Bunting`.
- The `manager` RNG stream (E2.1) is no longer needed. Random steal and bunt attempts draw from the streams named in E2b.5 and E2b.6.
- Pitching changes, relievers, pinch hitters, intentional walks, mound visits and defensive changes: none. Their event types are removed from the catalog (E2.5).
