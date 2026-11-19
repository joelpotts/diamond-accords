# 0011. v1 product assumptions

- **Status:** Accepted (provisional): in force until the product owner decides otherwise
- **Date:** recorded 2026-11-10 (assumptions dated 2026-11-05 to 2026-11-11)
- **Plan refs:** §1, §20 (open questions); [stories README, working assumptions](../../stories/README.md#working-assumptions-for-open-questions-20)

## Context

The plan leaves product questions open (§20). The stories needed answers to be built, so the backlog records working assumptions. Several shape the code deeply (team size, no injuries, no rain, storage), so they're recorded here, where they can be superseded one at a time. The stories README remains the detailed list.

## Decision

Until decided otherwise, v1 is built on these assumptions:

1. **League size is configurable:** 30 teams × 162 games by default, smaller leagues for dev and tests.
2. **Hidden attributes are admin-only.** Viewers see only the derived visible ratings.
3. **No aging, progression or transactions** across seasons. Players leave rosters only after games, replaced at random (rules still to be decided).
4. **Goofy, fully random teams:** 9 players with a fixed lineup, the pitcher pitches every inning and bats (no DH). No manager AI, substitutions, rotation or bullpen. Generation is fully random. The extra-innings automatic runner is a rule flag, off by default.
5. **Viewers are spectators;** admin uses a single bearer token (`ADMIN_TOKEN`).
6. **One English broadcaster voice;** colour lines are optional second lines.
7. **No injuries** (and no deaths).
8. **Hosting is one VPS or container** with the SQLite file on a persistent volume, HTTP/2 via a reverse proxy.
9. **Storage is SQLite** (ADR [0008](0008-sqlite-source-of-truth.md)); one server instance is enough for v1.
10. **No rain, no heat:** games are never suspended, postponed or called. Wind is the only weather effect on play. A game that breaks is marked `failed`.
11. **No defensive shifts;** stamina stays a derived rating but is hidden (no fatigue).
12. **A simple frontend:** static text and images like the Live Board, no animations (E7.3 cancelled).
13. **Flavor events, not weather events** (2026-11-11): random happenings are hindrances, boons or actions that affect every player in the game on both teams (E10.4, E10.6). The weather is the wind alone (always 72°F in the lore).
14. **Abilities are boons only** for now (2026-11-11). Pitchers draw from pitcher and batter abilities.
15. **The world** is [lore.md](../../lore.md), with ideas in [ability-catalog.md](../../ability-catalog.md). Narration is one neutral voice with light lore references.

## Consequences

- Whole areas aren't built: substitutions and bullpens (E2.6, E2.7, E11.5), rain (E10.2, E11.6) and animations (E7.3) are cancelled stories, kept for traceability.
- The engine assumes nine fixed players per side; changing assumption 4 means engine and schema work, not configuration.
- Hidden attributes never leave admin paths: the API omits them, and exports need `--include-setup` (ADR [0010](0010-snapshot-rosters-version-and-seed.md)).
- Single-instance hosting keeps the hub in-process (ADR [0007](0007-sse-for-live-updates.md)).

## Alternatives considered

Each assumption is a provisional answer to an open question, not a rejected alternative. To change one, write a new ADR that supersedes this one for that point (e.g. "0012. Bullpens and substitutions"), and update the stories README.
