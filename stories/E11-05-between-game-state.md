# E11.5 — Between-game state

| Field | Value |
|---|---|
| **Epic** | E11 — League & Season |
| **Milestone** | M4 |
| **Points** | 5 |
| **Depends on** | — |
| **Blocks** | — |
| **Plan refs** | §5.2, §5.3, §6.5, §8.6, §12.1, §13.3, D10 |
| **Area** | backend |
| **Status** | Cancelled |

## Cancelled (2026-11-05)

**Reason:** product decision 2026-11-05 (README working assumption 4). A team is 9 players with one fixed lineup, and its one pitcher pitches every game. There is no rotation, no starting-pitcher selection, no rest, no bullpen, no lineup vs pitcher hand and no fatigue or morale, so nothing about a team changes from one game to the next except its record.

**Where the surviving bits went:**
- Game-to-game state: none needed. Standings updates live in E6.4.
- Building `engine.Setup` at game start (both teams' 9-player rosters and fixed lineups, park, rules, hooks, seed, engine version) and writing `setup_snapshot` (D10): E11.4, as a simple loader inside the atomic claim transaction.
- Probable starters in the `slot` message and schedule view: each team's pitcher is fixed (`Team.Pitcher()`), so E11.4 and E12.3 show that player directly.
- `rotations` and `lineups.vs_hand` tables, the `player_condition` table, reliever availability and `Condition` recovery: dropped (see E1.6).
