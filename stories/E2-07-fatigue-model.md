# E2.7 — Fatigue model

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 2 |
| **Depends on** | — |
| **Blocks** | — |
| **Plan refs** | §6.5, §5.2 (`Stamina`, `Durability`, `Condition`), §8.5 (heat wave), §8.4 (Workhorse), §19.2 (E2.7) |
| **Area** | engine |
| **Status** | Cancelled |

## Cancelled (2026-11-05)

**Reason:** product decision 2026-11-05 (README working assumption 4). There is no fatigue: no in-game or between-game pitcher fatigue, no pitch-count effects on performance and no `Condition` updates between games. The one pitcher throws every pitch of every game at full strength, whatever the score or the pitch count.

**Where the surviving bits went:**
- Pitch count: still tracked on `PitcherState.PitchCount` (E2.2) and shown in events, cards and box scores (E2.5, E7.5, E6.3) for display and stats only. It never changes an attribute or a probability.
- `Stamina` and `Durability`: remain in the attribute registry (E1.1) but have no engine effect in v1. Hooks or abilities may read them.
- `Player.Condition`: removed from the domain type.
- Heat wave: E10.3 gives it a non-fatigue effect. Workhorse: replaced by a different ability in E9.3.
- Modifier layering: E8.2 no longer has a fatigue layer under modifiers.
