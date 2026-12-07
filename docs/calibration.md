# Calibration

The engine should play realistic baseball when everyone is average: an all-average league (every attribute 50, neutral parks, no abilities) has to hit MLB-like rates (plan section 17). `simcli calibrate` measures that (E13.1), `config/sim.yaml` holds the constants that move it (E13.2), and CI checks it on every pull request (E13.3).

- **Targets:** `config/calibration.yaml`. Each metric has a target (or a range), a fail tolerance and a warn band. They're a product decision, not engine constants: editing them doesn't change the engine version.
- **Constants:** `config/sim.yaml`. Any change changes the engine version, so golden files change with it.
- **The tool:** `simcli calibrate` ([flags](../cmd/simcli/README.md#simcli-calibrate)); the metrics and the JSON are in [testing.md](testing.md#calibration-e131).

```sh
make calibrate          # 20,000 games, seed 1: the number to quote
make calibrate-smoke    # exactly the CI gate: 2,000 games, seed 20260101, --fail-on-tolerance
```

## The CI gate (E13.3)

The `calibration-smoke` job in `.github/workflows/ci.yml` runs

```sh
simcli calibrate --games 2000 --seed 20260101 --workers 0 --json calibration.json --fail-on-tolerance
```

then writes the report table to the job summary, attaches `calibration.json` as an artifact, and checks `jq -e '.pass' calibration.json` (it doesn't rely on the exit code alone). The aggregate `ci` check needs it, so it's required wherever `ci` is (README, branch protection). It takes a few seconds after the build.

The seed is fixed, so the result is the same on every run (for any number of workers) and only changes when the engine or `sim.yaml` does. That's exactly what the gate is for.

**When it fails:**
1. Reproduce it: `make calibrate-smoke`. Exit 1 is a metric out of tolerance; exit 2 is an engine error, and the log names the game and its seed.
2. If your change was meant to move the numbers, **re-tune** (below) and update this page's changelog, or **justify a target change** in `config/calibration.yaml` with the reason here.
3. **Never change the seed** to make it pass. A seed that passes by luck hides a real drift.

`.github/workflows/calibration-nightly.yml` runs the full 20,000 games at the same seed every night and from the Actions tab (`workflow_dispatch`). When it fails it opens an issue labelled `calibration`, or comments on the open one, with the table and a link to the run.

## Abilities (E13.4)

The league rates above are for average players with no abilities. How much each ability moves them is `simcli abilities-report` ([abilities.md](abilities.md#balancing-e134)): an A/B experiment in this same average league, plus a win expectancy table, `config/win_expectancy.json`, that is built from it. After a change that moves scoring, rebuild the table with `go run ./cmd/simcli abilities-report --build-we` (about 10 s); the report says when it is from another engine version.

## How to tune (E13.2)

Tune in this order, re-running after each step: each step mostly moves its own metrics, and the later ones depend on the earlier ones.

| Step | Metrics | Main knobs in `sim.yaml` |
|---|---|---|
| 1. Pitches | K%, BB%, pitches/PA | `pitch.zoneRate.base` (BB%), `pitch.contactInZone.base`/`contactOutZone.base` (K%), `pitch.foulShare.base` (pitches/PA), `pitch.swingInZone`/`swingOutZone` |
| 2. Batted balls | mean EV, GB/LD/FB/PU%, barrel%, pull% | `bip.battedBall`: `ev.base`/`ev.sd` (mean EV, barrels), `la.base`/`la.sd` (the hit-type mix), `spray.pullK` (pull%) |
| 3. Balls in play | BABIP, BA, SLG, HR/PA | HR/PA: `bip.battedBall.ev.sd` and `.base` (how many balls carry over the fences). BABIP: `bip.fielding.accelFtS2` (infield for grounders, outfield for flies and liners), `reaction`, the speeds, `catch`. Infield hits: `transfer`, `throw`. Extra bases (SLG): `baseS`, `extraBaseMarginS`, `rollFtS`. With `bip.model: table`, `bip.outcomes` and `bip.zones` instead |
| 4. Errors | errors/game | `bip.errors.base` (grounders), `bip.fielding.catch.routine` (dropped flies) |
| 5. Emergent | runs/team/game, pitches/game | `bip.running`: `jumpS` and `baseS` (extra bases), `go*` (aggressiveness), `groundJumpS` and `pivotS` (double plays, which cost runs); with `bip.model: table`, `bip.advance`. Runs follow OBP and SLG first. Pitches/game is pitches/PA × PA per game, so it follows OBP |
| 6. Spread | the Contact 90/30 and Power 90/30 extremes | `pitch.contactInZone.kContact`/`contactOutZone.kContact`, `pitch.contactQuality.kDiff`, `bip.battedBall.ev.powerK`. The k factors scale rating differences, so they don't move an all-average league |

Try values without editing the file, then write the winners into `sim.yaml` with a comment saying what each mainly drives:

```sh
# one key over a range: one row per value (2,000 games each), ! fails, ~ warns
go run ./cmd/simcli calibrate --sweep pitch.foulShare.base=0.55:0.65:0.05
# a combination, with the extremes, at full size
go run ./cmd/simcli calibrate --set pitch.foulShare.base=0.595 --set pitch.zoneRate.base=0.495 --set 'bip.outcomes[16].hr=0.28'
```

`--set` goes through the same parsing as the file, so the engine version it reports is the one the edited file will have. Search at 2,000 games, confirm at 20,000 (seed 1) and at the CI seed: at 2,000 games BA moves by about ±.001 from noise.

Afterwards:
- `go test ./internal/engine -run Golden -update`, `go test ./internal/narration -run TestNarrationGolden -update` and `go test ./internal/games -run TestWebFixture -update` (the web fixture), then `go test ./...` and the web tests. If the extra-innings golden game no longer goes to extras, pick another seed ([testing.md](testing.md#updating-golden-files-on-purpose)).
- Update `committedVersion` in `internal/config/simcfg/load_test.go`.
- The engine's own `TestCalibrationSmoke` and `TestRatingSpread` check things the report doesn't: the double-play rate (8–14% of chances) and the K%, HR/PA and BB% spreads between extreme hitters and pitchers.
- Add a changelog entry below with the new 20,000-game report.

## Latest report

20,000 games, seed 1, the committed `sim.yaml`. The batted-ball rows (mean EV to pull%) and the Power extreme arrived with E2b.1; since E2b.2 the home runs come from the trajectory and the fences (`bip.model: physics`), since E2b.3 everything else from the fielder race, and since E2b.4 the runners from the runner race:

**Calibration: PASS** · engine `0.11.0+1a762f013a9a` · league avg · 20000 games (+4000 extremes) · seed 1

| Metric | Value | Target | Tolerance | Status |
|---|---:|---:|---:|---|
| BA | .246 | .245 | ±.010 | PASS |
| OBP | .315 | .315 | ±.010 | PASS |
| SLG | .407 | .405 | ±.015 | PASS |
| K% | 22.1% | 22.0% | ±2.0 | PASS |
| BB% | 8.4% | 8.5% | ±2.0 | PASS |
| HR/PA | 3.1% | 3.0% | ±0.5 | PASS |
| BABIP | .292 | .290 | ±.010 | PASS |
| runs/team/game | 4.50 | 4.40–4.70 | ±0.20 | PASS |
| pitches/PA | 3.82 | 3.90 | ±0.15 | PASS |
| errors/game | 0.59 | 0.55 | ±0.15 | PASS |
| pitches/game | 292 | 290–300 | ±15 | PASS |
| mean EV (mph) | 89.11 | 87.00–90.00 | ±0.50 | PASS |
| GB% | 43.1% | 42.0%–46.0% | ±1.0 | PASS |
| LD% | 22.6% | 19.0%–24.0% | ±1.0 | PASS |
| FB% | 25.6% | 24.0%–30.0% | ±1.0 | PASS |
| PU% | 8.7% | 7.0%–12.0% | ±1.0 | PASS |
| barrel% | 5.6% | 5.0%–9.0% | ±1.0 | PASS |
| pull% | 40.1% | 38.0%–45.0% | ±1.0 | PASS |
| Contact90 BA | .388 | ≥ .290 | warn < .300 | PASS |
| Contact30 BA | .193 | ≤ .210 | warn > .200 | PASS |
| Power90-30 EV | 13.89 | ≥ 4.00 | warn < 5.00 | PASS |

Since E24.2 (Rattled) the pitchers' Control and Movement move with their rattle level, and since E24.3 every player has a daily form offset; Contact 30 is off the warning line (.193). The running game's rates are checked by `TestChaosRates` (engine), not this report: 0.98 steal attempts a team-game (78% safe), 0.072 pickoffs, 0.47 wild pitches and passed balls, 1.15 bunt attempts; of bunts in play 13% are hits and 12% popped up.

## The generated league

`--league generated` plays a normal random league instead, as a second check. It doesn't pass, and isn't expected to. With 2,000-20,000 games, a 30-team generated league scores anywhere from about 4.5 to 5.3 runs per team per game depending on its seed (8 teams: 4.1 to 5.6). League seed 1, the one `cmd/seed --seed 1` builds, is at the high end: BA .260, OBP .333, SLG .452, 5.32 runs. Seeds 2 and 3 are near the targets.

That's the fully random generation, not the constants: each team has one pitcher who throws every inning (Article IX), so 8 or 30 random pitchers decide a league's run environment, and the generated parks have random fences and factors. Random leagues also lean high-scoring, because a bad pitcher gives up more than a good one saves. The constants are tuned on the average league, where none of that applies. If a seeded league should be closer to the targets, that's a generation decision (or picking the league seed), not a calibration one.

## Multi-season balance (E22.2)

`simcli seasons` plays N back-to-back seasons of the persistent league (`config/league.yaml`, 20 teams × 114 games) with the full offseason, and `config/multiseason.yaml` judges whether the league stays sane. It is the gate for tuning item sizes, gear and team abilities: the multi-season version of `calibrate`.

```sh
make seasons          # 20 seasons, about 2.5 minutes on an M1
make seasons-smoke    # the CI gate (multiseason-smoke): 10 seasons, seed 20260101
go run ./cmd/simcli seasons --n 20 --offseason off --seed 2    # the baseline at another seed
```

The run is the server's own code on a new temporary SQLite database: `league.Boot` seeds the league; the weekly cycle (E16.4) creates, closes, audits and reveals each season with the server's step functions, on a fake clock; each game's setup is built and stored as the scheduler does it and finished with `store.FinishGame`. Only the playing differs: games run in memory with the engine (no runner, narration or pacing). Within a game-day the setups are built first, the games played in parallel and finished in game ID order, so `--workers` never changes the report (a test compares 1 and 4 workers). The flags are in the [simcli README](../cmd/simcli/README.md#simcli-seasons).

### What the gate checks

A generated league doesn't hit the all-average targets ([The generated league](#the-generated-league)), so offense is shown against `config/calibration.yaml` for reference only and judged against itself: the mean of the last `window` seasons against the first `window` (5, at most half the run). That isolates what the offseason does from what the random league is.

| Rule | What | Fails |
|---|---|---|
| drift | runs/team/game, BA, OBP, SLG, HR/PA, K%, BB%: \|last − first\| | warns above `warn`; never fails in the repo's gate (a metric with a `fail:` key fails above it) |
| bounds | runs/team/game in every season | outside [3.5, 6.5] |
| spread | SD of win%, SD of team quality: last / first; best − worst quality: last − first | above the ratio or increase |
| hopper | Hopper resets per 20 seasons, scaled to the run | above `maxResets.fail`; warns below `minResets.warn` (runs of 20+) |
| firing | an item's no-effect share (drawn but changed nothing) for items drawn ≥ 10 times; an item or category never drawn (warn); a team ability that had games but never triggered | above the share; `teamAbilitySilent: fail` |
| caps | any attribute raised above min(generated + 15, max), a player over 3 abilities or 5 pitches, two pieces in one slot | always |

Team quality is the mean visible overall of a team's nine as the game sees them (gear included), from its first game of the season. The same setups give the **as-played** columns (E22.3): position players' mean Contact, Power, Eye, AvoidK and Gap (`bat hit`), their Range, Reaction, Hands, ArmStrength and ArmAccuracy (`bat fld`), and pitchers' Velocity, Movement and Control (`pitch`). The **Raises** section sums the ledger's positive attribute deltas by group, split by whether the receiver was the audited season's pitcher. Neither is a gate rule: they show which side of the ball the offseason is feeding. Firing rules only apply with the offseason on. `--offseason off` (the baseline) runs the closes and the Hopper only: an empty Audit, a Hopper-only Reveal (`weekend.Revealer.HopperOnly`), no Grievances, and no team abilities in the new season.

### How to tune

1. **Measure the noise floor.** Run the baseline, `--offseason off --n 20`, at seed 20260101 and at league seeds 2 and 3, and record each drift and spread value. The baseline still has Hopper resets (nine new random players), so it moves by itself.
2. **Check the thresholds against it.** Every fail threshold (drift has none since 2026-12-07; the bounds are its hard limit) must be at least 2× the largest baseline value of the three runs, every warn threshold at least 1.25×. Raise any that aren't, and write the numbers and the reason here.
3. **Run with the offseason** at the same seeds. If it fails:
   - offense drifts up (or down): the item pool is lopsided. Shrink the hitting items' numbers (E19.2's item content), add or enlarge pitching and defence items, or change which tags the goofy categories map to (E18.3), so weaknesses get fixed instead of strengths;
   - spread grows: the catch-up isn't catching up. Check how often thefts and Settlements fire, and whether the best teams draw the biggest items;
   - too many resets: dynasties are too easy; too few with `--n 40`: titles spread so evenly nobody reaches three (a warning only);
   - an item has a high no-effect share: its targets are always capped; change its targeting or size.

   Gear bonuses (E20.1's catalog) and `hopper.returnChance` are knobs too. The Grudge's numbers are tuned by E21.4's A/B run, not here.
4. **Never change the seed to make it pass.** A threshold change needs a reason written here, as for `config/calibration.yaml`.

### The noise floor and the thresholds (2026-12-07)

Engine `0.11.0+1a762f013a9a`, 20 seasons. Drift is \|mean of seasons 16-20 − mean of seasons 1-5\|; spread ratios are last/first.

| run | R/G | BA | OBP | SLG | HR/PA | K% | BB% | win% SD | quality SD | gap + | resets | verdict |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 20260101 off | 0.277 | .0059 | .0072 | .0160 | .0023 | .0046 | .0027 | 0.87 | 1.09 | 0.47 | 5 | PASS |
| 2 off | 0.042 | .0013 | .0008 | .0007 | .0000 | .0028 | .0001 | 0.79 | 0.79 | −0.09 | 5 | PASS |
| 3 off | 0.119 | .0050 | .0021 | .0119 | .0017 | .0003 | .0031 | 0.87 | 1.06 | 1.33 | 3 | PASS |
| 20260101 on | **0.637** | .0148 | .0124 | **.0394** | .0060 | .0069 | .0004 | 0.87 | 1.19 | 0.56 | 4 | **FAIL** |
| 2 on | 0.213 | .0062 | .0046 | .0164 | .0030 | .0045 | .0006 | 0.86 | 0.92 | −0.22 | 5 | WARN |
| 3 on | 0.098 | .0028 | .0000 | .0107 | .0023 | .0014 | .0027 | 0.93 | 0.99 | 0.31 | 5 | WARN |

Three thresholds the story proposed were below the 2× rule and were raised: runs/team/game drift fail 0.40 → **0.56**, warn 0.25 → **0.35** (baseline 0.277); SLG drift fail 0.030 → **0.032** (baseline 0.016; warn 0.020 is exactly 1.25×); Hopper resets per 20 seasons fail 5 → **10**, warn 4 → **7** (the baseline has 3 to 5: a fully random league makes dynasties by itself, so the Hopper fires about every four seasons with no offseason at all). Every other proposed number already had the margin; the spread ratios are below 1 in every baseline run.

**What the offseason does.** It pushes offense up at every seed: the signed runs/team/game drift, offseason on minus off, is +0.36, +0.26 and +0.22 over 15 seasons, with SLG and HR/PA following, while the spread doesn't grow (win% SD and quality SD ratios stay near or below 1). Boons only, so the league's quality rises (the best team's 49.8 → 51.4 at the CI seed against 50.6 without the offseason). At seed 20260101 that fails the 20-season gate on runs and SLG drift: by the procedure above the hitting items are too generous next to the pitching and defence ones. That tuning is its own change, recorded here when it's made. The 10-season CI run is WARN (below).

The other warnings are items never drawn in 20 seasons: `hostile_takeover` at all three seeds, `capsule_gift` at two, `heirloom`, `gene_polish` and `talent_subpoena` at one, and the category `most_wild_pitches` at seed 20260101 (Settlement items aren't candidates, so they're counted under Settlements, not here). No item reached the no-effect warning (the worst: 0 of 24 draws), no team ability with games was silent, and no cap was broken.

### Forty seasons: where the raises land (2026-12-07)

`--n 40 --seed 20260101`, with the ledger of the offseason-on run broken down by attribute group. Runs/team/game, 5-season means:

| seasons | 1-5 | 6-10 | 11-15 | 16-20 | 21-25 | 26-30 | 31-35 | 36-40 |
|---|---|---|---|---|---|---|---|---|
| offseason off | 5.12 | 5.30 | 5.38 | 5.40 | 5.28 | 5.28 | 5.43 | 5.58 |
| offseason on | 5.19 | 5.49 | 5.65 | 5.82 | 5.66 | 5.78 | 5.94 | 6.24 |
| on − off | +0.06 | +0.20 | +0.27 | +0.42 | +0.38 | +0.51 | +0.51 | +0.66 |

The gap grows about 0.017 runs a season and doesn't level off; it's power (SLG .444 → .511, HR/PA 3.8% → 4.9%), not K% or BB%. Raise points over the 40 offseasons: hitting about 3,970 (Clutch alone 1,445), running 970, fielding 910, Consistency 890, the pitching core (Velocity, Movement, Control) 180. Gear made in the run adds hitting and fielding, never pitching. The quality spread doesn't widen: every team gets the same lopsided boost. The item retune is E22.3.

### Balancing the item pool (E22.3, 2026-12-07)

E22.3 added run-prevention items behind the offense tags and tuned them with `simcli seasons`, the offseason on against the same seed's baseline (the baseline doesn't use items, so it's run once per seed and length). Runs/team/game, on minus off:

| content | seeds | 16-20 | 36-40 | mean of 21-40 |
|---|---|---|---|---|
| E22.2 (before) | 20260101 / 2 / 3 | +0.42 / +0.36 / +0.17 | +0.66 / +0.14 / +0.03 | +0.51 / +0.10 / +0.16 (mean **+0.26**) |
| 1: five items (two pitcher, two fielding, one Composure), full size | | −0.25 / −0.42 / −0.20 | | |
| 2: the same, pitching amounts −40% | | −0.34 / −0.11 / −0.41 | | |
| 3: three items (Moonshot Insurance, Strike-Zone Firmware, Ground Ball Bootcamp) | | −0.34 / +0.25 / +0.08 | −0.63 / −0.21 / −0.24 | |
| **4: the same three, pitching trimmed (shipped)** | | −0.16 / +0.36 / +0.14 | −0.34 / +0.31 / −0.18 | −0.14 / +0.24 / −0.13 (mean **−0.01**) |

**Reading it.** Before, scoring climbed at every seed and steadily at the CI seed (+0.66 by season 40). Now the mean over seeds and seasons 21-40 is flat, and no seed trends; what's left is noise. One 5-season window of one seed scatters by about ±0.3 (seed 2 is as high as before; the 20260101 baseline alone moves 0.46 over 40 seasons), so a single window can't confirm a tune: compare means over seeds and windows. A pitching point moves scoring far more than a hitting point (one pitcher faces every plate appearance), which is why the first versions overshot.

**Where the raises land now** (seed 20260101, 40 seasons): hitting 3,813 points (was 3,966), fielding 1,259 (910), pitching to the pitchers 448 (177). As played, season 1 to the last 5: position players' hitting +1.49, fielding +1.26, pitchers' pitching +5.92 (before: hitting +2.6, pitching +0.3).

**The spread.** Win% SD doesn't grow in any run (ratios 0.77-0.94; before 0.69-0.99). The quality SD (visible ratings) grows more than before: 40-season ratios 1.35 / 0.96 / **1.70** at seeds 20260101 / 2 / 3, against 1.03 / 0.95 / 1.46 before and 0.99 / 0.81 / 1.22 with the offseason off. A pitching raise moves a pitcher's visible overall more than the same points move a batter's, and a Hoppered team's new nine start from scratch, so ratings spread while results don't. At 20 seasons and at the CI seed it's a warning at most; at seed 3 over 40 seasons it fails the gate's `quality_sd`. Left as found: the gate's thresholds were set on 20-season baselines, and the 40-season noise floor of quality SD (1.22 with the offseason off at seed 3) is close to the warning by itself.

### Latest report (the CI run)

`simcli seasons --n 10 --seed 20260101`, 80 s on an M1 with the offseason (71 s without). Its ten seasons are the first ten of the 20-season run above, exactly.

| run | R/G | BA | OBP | SLG | HR/PA | K% | BB% | win% SD | quality SD | gap + | resets | verdict |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 20260101 off, 10 seasons | 0.175 | .0050 | .0054 | .0114 | .0013 | .0027 | .0013 | 0.87 | 1.00 | 0.00 | 2 | PASS |
| 20260101 on, 10 seasons | 0.309 | .0077 | .0075 | .0188 | .0026 | .0034 | .0010 | 0.92 | 1.00 | −0.33 | 2 | WARN |

With the offseason: three champions in ten seasons, novacast-primetimers (seasons 1-3, Hoppered), deepcore-drillers (4-6, Hoppered, then 8 and 9 again) and synthexa-chimeras (7 and 10); runs/team/game 5.04 → 5.55; the warnings are the never-drawn items and category.

## Changelog

### 2026-12-07: run prevention in the item pool (E22.3)

Three new candidate items, offense-tagged, that raise the pitcher's Movement, Velocity and Control or two fielders' Range and Reaction ([docs/offseason.md](offseason.md#the-perks-e191-e192)). The offseason's runs/team/game, on minus off, averaged over seeds 20260101, 2 and 3 and seasons 21-40: +0.26 → −0.01 ([the runs](#balancing-the-item-pool-e223-2026-12-07)). No engine constant changed; `calibrate-smoke` is identical. The report gained the as-played columns and a Raises section.

### 2026-12-07: drift is a warning

`config/multiseason.yaml`'s drift metrics lost their `fail` thresholds (the warn values stay): the offseason is meant to make teams better, so a moving offense is a warning to look at, and the per-season bounds (runs/team/game in [3.5, 6.5]) are the hard limit. The [40-season numbers](#forty-seasons-where-the-raises-land-2026-12-07) show the drift is lopsided item content; E22.3 retunes the items.

### 2026-12-07: the multi-season gate (E22.2)

`config/multiseason.yaml` added, with three thresholds raised over the story's proposal to keep a 2× margin over the offseason-off noise floor: runs/team/game drift 0.56/0.35, SLG drift 0.032, Hopper resets 10/7 per 20 seasons ([the numbers](#the-noise-floor-and-the-thresholds-2026-12-07)). No engine constant or item changed: the gate found the offseason inflates offense (the 20-season run at the CI seed fails), and that tuning is a later entry.

### 2026-12-04: daily form (E24.3)

Engine `0.10.0+0ecd84d060cb` → `0.11.0+1a762f013a9a`. Each player gets one form offset per game, `round(clamp(N(0, sd), ±2 sd))` with `sd = 5 × (1 − Consistency/100)`, added to the 22 engine-read attributes on the 1-100 scale ([engine README](../internal/engine/README.md)). No constant retuned; `form.maxSD` 5.

- **No other stream moved:** with `form.maxSD: 0` every engine golden was identical to the previous engine's apart from the version.
- **The offsets** (`TestFormSpread`, 20,000 games, one player): Consistency 10 sd 4.29, 50 sd 2.39, 90 sd 0.56, 100 sd 0; means within ±0.03 of 0. (Rounding and the ±2 sd clamp make the sample SD a little under `sd`.)
- **Average league, 20,000 games, seed 1** (before → after): BA .245 → .246, OBP .315 → .315, SLG .405 → .407, K% 22.1 → 22.1, BB% 8.3 → 8.4, HR/PA 3.0 → 3.1%, BABIP .291 → .292, R/G 4.48 → 4.50; the batted-ball rows moved by 0.1 at most. Every player is Consistency 50 there, so offsets are mean zero; the small rises come from the formulas' curvature (a good day helps a hitter more than a bad day of the same size hurts, e.g. home runs from a few more mph of exit velocity). `make calibrate-smoke` passes (2,000 games, so noisier: BA .246 → .246, OBP .316 → .316, SLG .405 → .408, K% 22.2 → 22.3, BB% 8.4 → 8.4, R/G 4.47 → 4.59, inside the 4.40–4.70 band).
- **Generated league** (`--league generated --games 20000`, seed 1): BA .238 → .239, OBP .303 → .304, SLG .392 → .394, K% 23.6 → 23.6, BB% 7.7 → 7.7, R/G 4.22 → 4.25.
- **Abilities** (`simcli abilities-report --games 4000`): the A/B pairs still pair (the same offsets with and without an ability). Three flags changed, each an ability near a threshold: Strikeout Artist is now *strong* (win% +2.5 ± 1.3 → +3.7 ± 1.4; the line is +3), Captain is now *weak* (win% +0.5 ± 0.4 → +0.1 ± 0.4), Bases-Loaded Calm is no longer *weak* (R/9 −.030 ± .023 is now its key rate).

### 2026-12-04: Rattled replaces the Composure rule (E24.2)

Engine `0.9.0+70de07fa6c4b` → `0.10.0+0ecd84d060cb`. `pitch.composureK` is gone; `pitch.rattle` drives a per-game rattle level whose shift, `calmBonus − k × load × shield`, moves the pitcher's Control and Movement on every pitch ([engine README](../internal/engine/README.md)). No other constant retuned.

- **calmBonus, measured** (`RATTLE_GAMES=20000 go test ./internal/engine -run TestRattleNeutralOnAverage -v`): with the placeholder 1.8 the all-average league's mean load was 1.490, so `k × 1.490` = 2.24 → 2.25. Rerun at 2.25: mean load 1.478, mean shift +0.033 in the all-average league, but −0.130 for pitchers at Composure 45..55 in a normal league (just outside ±0.1). **2.30** puts both inside: +0.086 all-average, −0.079 normal-league average pitchers (mean load 1.476).
- **Average league, 20,000 games, seed 1** (before → after): BA .246 → .245, OBP .315 → .315, SLG .406 → .405, K% 22.1 → 22.1, BB% 8.4 → 8.3, R/G 4.43 → 4.48: each within half its tolerance. `make calibrate-smoke` passes (BA .246, K% 22.2, BB% 8.4, R/G 4.47).
- **Generated league** (`--league generated --games 20000`, seed 1): BA .239 → .238, OBP .304 → .303, SLG .393 → .392, K% 23.5 → 23.6, BB% 7.7 → 7.7, R/G 4.19 → 4.22.
- **Composure matters** (`TestComposureLowersRuns`, 4,000 paired all-average games): the home pitcher at Composure 10 allows +0.48 ± 0.08 runs per 9 more than at Composure 90. Pitchers are called rattled about 3 times a game between them (983 `pitcher_rattled`, 855 `pitcher_settled` in 300 random games).
- **Abilities** (`simcli abilities-report --abilities bases_loaded_calm,strikeout_artist,grudge_holder --games 4000`): Bases-Loaded Calm's Composure +12 now shrinks the drop instead of adding a flat +2.4; win% −0.1 ± 0.3 pts (was +0.2 ± 0.3), 0.73 active PAs a game, flagged *weak* (nothing significant; it wasn't before either). Strikeout Artist K% +0.8 ± 0.1 (unchanged), win% +2.5 ± 1.3; Grudge Holder opp BA −.002 ± .001 (was −.003), win% +0.6 ± 0.7. The report notes the win-expectancy table is from engine 0.8.0 (`--build-we` regenerates it).

### 2026-12-04: Clutch in pressure PAs (E24.1)

Engine `0.8.0+48a3884390ad` → `0.9.0+70de07fa6c4b`. In a pressure plate appearance the batter's Contact, Power and Eye move by `(Clutch − 50) × pressure.clutchK` (0.30). No constants retuned.

- **Average league:** `make calibrate-smoke` prints exactly the same metrics as before (every Clutch is 50, so the shift is 0).
- **Generated league** (`simcli calibrate --league generated --games 20000`, seed 1): BA .239, OBP .304, SLG .393, K% 23.5, BB% 7.7, HR/PA 2.8% before and after: every line unchanged at three decimals (the story's bound was .006). Clutch is symmetric around 50.
- **Paired extremes** (`TestMoreClutchHelpsInPressure`, 4,000 average-league games, every batter at Clutch 100 vs Clutch 1): +0.145 on-base and +0.367 total bases per pressure PA.

### 2026-11-13: the running game, bunts, the infield fly (E2b.5–E2b.7)

Engine `0.7.0+b4c07d50817b` → `0.8.0+a2090c24d523`. Steals, pickoffs, wild pitches, passed balls and bunts are rolled around every pitch (`chaos`), and the infield fly rule applies. Errors per game counted only on balls in play now (a wild pickoff or steal throw isn't a plate appearance), and the batted-ball metrics leave bunts out.

| Change | Why |
|---|---|
| `chaos.steal`: `baseAttempt` 0.02, `delivery` 1.3 (flight included, `flightS` 0), `pop` 1.95, `run` 2.8, `jump` 0.3 | First run: 1.5 attempts a team-game at 98% success. Now 0.98 at 78% (the story's 0.4–1.2 and 60–85%) |
| `chaos.pickoff.success` 0.03 | Pickoffs 0.048 → 0.072 a team-game (0.05–0.15) |
| `chaos.wpPb.dirtFt` 1.5, `wideFt` 0.25 | Wild pitches were 8% of WP+PB; now about half (0.47 a team-game in all, 0.35–0.55) |
| `chaos.steal.throwError` 0.015, `chaos.pickoff.error` 0.005 | Errors per game had crept to 0.64 |
| `bip.fielding.baseS` 2.7 → 2.6 | Caught stealings and pickoffs cost runs: 4.40 → 4.43 (and 4.42 at the CI seed) |

Bunts needed no tuning: 1.15 attempts a team-game, 13% hits, 12% popped up.

### 2026-11-12: the runner race (E2b.4)

Engine `0.6.0+b13071f02c79` → `0.7.0+b4c07d50817b`. Every runner on a ball in play decides from his read of the race against the throw, and the fielder throws where he can get somebody (`bip.running`). The first run: runs 3.9 a team-game, runners almost never took two bases (1 percent first to third), 3.6% of double-play chances turned.

| Change | Why |
|---|---|
| `jumpS` -0.6 (a lead), `baseS` 3.0, `turnS` 0.15 | Runners from a standstill were far too slow. Now 72% score from second on a single, 39% go first to third, 32% score from first on a double |
| `fielding.outfieldTransfer` 0.8 (new) | E2b.3's 1.3 s transfer was tuned for infield hits; an outfielder's crow hop is quicker |
| `fielding.transfer.base` 1.3 → 0.8 | With 1.3 s no double play could be turned; infield hits are rarer now (no criterion needs them) |
| `groundJumpS` -0.15, `pivotS` 0.92, `leadRunnerMargin` 0.1 | Double plays 0.73 a team-game, 9% of chances (the story's 0.7–0.9, the engine test's 8–14%) |
| `readSD` [0.9, 0.2], `armRead` 0.5, `goThird`, `goHome` | Runners misread enough to give outfield assists 0.13 a team-game (0.1–0.2), and they don't fully read the arm, so a strong one throws out more |
| `speedK` 0.12, `turnK` 0.5 | Speed and BaseRunning had to matter twice as much: 90s go first to third 2.1× as often as 30s |
| `fielding.baseS` 3.2 → 2.7, `accelFtS2` [31, 15] | SLG and BABIP after the faster throws (.407, .294) |
| `pitch.contactQuality.kDiff` 0.2 → 0.23 | The whole Contact-30 lineup crept to .213 (engine test: .210) |

Result: every metric passes at seed 1 (above) and at the CI seed, with no warnings. `TestRunningSpread` checks the speed and arm spreads, the double-play and assist rates.

### 2026-11-12: the fielder race (E2b.3)

Engine `0.5.0+daf35d46b6fd` → `0.6.0+b13071f02c79`. Balls that stay in the park are decided by who gets to them (`bip.fielding`), not the outcome table. With the story's starting values the race took nearly everything: BABIP .103.

| Change | Why |
|---|---|
| `bip.fielding.accelFtS2` [33, 15] (new) | Fielders had top speed at once and reached everything. Accelerating from a standstill: grounders .265 → line drives .63 and fly balls .10 (outfield 15), and grounders by the infield's first step (33: BABIP .292 overall) |
| `diveWindow` 0.35 → 0.08 | Dives were 14% of balls in play; now 3% (the story's 1–4%) |
| `transfer.base` 0.75 → 1.3 | Infielders got rid of it so fast nobody ever beat a throw: infield hits now about 1.5% of grounders |
| `baseS` 3.9 → 3.2, `extraBaseMarginS` 0.3 → 0 | Too few extra bases (SLG .384); now .402, runs 4.45 |
| `bip.advance.doublePlay.base` 0.37 → 0.39 | The double-play rate fell to 7.75% (engine test: 8–14%) |
| Human Vacuum version 2: trigger `ContactMade` | Its Range and Reaction now count in the race |

Result: every metric passes at seed 1 (above) and at the CI seed (no warnings). Range 80 fielders allow a BABIP .032 below Range 20 ones; a Hands-20 infield makes 1.66× a Hands-80 infield's errors (`TestFieldingSpread`).

### 2026-11-12: trajectories and fences (E2b.2)

Engine `0.4.0+09f8640203ed` → `0.5.0+daf35d46b6fd`. Batted balls now fly (a generated trajectory table), and `bip.model` became `physics`: a home run is a ball that clears the park's fence, not a row of the table. The zones follow the story's spray bands, with a warning track and an upper deck. Before retuning, physics mode hit 4.3% HR/PA in the neutral park and table mode's BABIP rose to .302 with the wider gaps.

| Change | Why |
|---|---|
| Trajectory drag 0.375 (the generator's `cdBase`) | At the short end of the spot checks' ±5% (100 mph/25° at 368 ft, 95/30 at 352 ft and 4.98 s): every foot is home runs |
| `bip.battedBall.ev.sd` 10 → 7.5 | Fewer 105+ mph balls: HR/PA 4.3% → 3.1%, SLG .410. Barrels 6.6% → 5.5% (band 5–9%) |
| `bip.trajectory.parkK` 0.1 | HRFactor 1.2 carries 2% farther and hits about 20% more home runs than a neutral park (0.8: about 20% fewer). 1.0 made 1.2 parks a launching pad |
| `bip.outcomes` singles, doubles, triples × 0.963 | BABIP .301 → .292 after the new zones (wider gaps, pop-ups and long flies in the outfield). The `hr` column only matters in table mode now |

Result: every metric passes at seed 1 (above) and at the CI seed (no warnings). With `bip.model: table` the old tuning no longer fits the new zones: BA .254, BABIP .302 (it's kept for comparison and tests, not calibrated).

### 2026-11-12: generated batted balls (E2b.1)

Engine `0.3.0+2b8d6a3774eb` → `0.4.0+09f8640203ed`. The ball in play is now a generated exit velocity, launch angle and spray, and the outcome table is fed the hit type and quality they classify into. The new generator replaces `bip.hitTypeMix`, `bip.hitType`, `bip.quality` and `bip.direction`. Its constants (`bip.battedBall`) were tuned to the plan's batted-ball bands, then the table was re-fit so the league rates stayed put.

| Change | Why |
|---|---|
| `bip.battedBall.ev`: base 89.5, sd 10, contactK 60, powerK 12, pitchK 2 | Mean EV 88.9 and barrels 6.6%. The story's starting point (base 88, sd 9) gave 2% barrels: few balls reach 98 mph. Contact quality drives most of the spread (contactK), so well-struck balls are hard-hit; Power 90 hits 13 mph harder than Power 30 (HR/PA 6.5% vs 2.1%) |
| `bip.battedBall.la`: base 15.5, sd 15, weakWiden 1.5 | GB 43.1%, LD 22.6%, FB 25.6%, PU 8.7%. Weak contact spreads the launch angle into pop-ups and topped grounders, which keeps the Contact 30 hitter down |
| `bip.battedBall.spray.pullK` 38 | Pull share 40.0% |
| `bip.zones.holeEVK` 0.8 (new) | Grounders are almost all "topped" by the quality rules, so the table can't tell a hard one from a dribbler; hard grounders now find more holes |
| `bip.outcomes`: every row re-fit | Scaled per hit type and outcome so each hit type's single/double/triple/HR rates match the E2.4 model's, then 0.965 on non-HR hits for the new mix (more line drives). The rows' shape within a hit type is unchanged |
| `pitch.contactQuality.kDiff` 0.15 → 0.2, `kContact` 1.1 → 1.2 | The Contact 90/30 spreads (BA .335/.201, K% spread 8.7 points), which a softer link from contact to the batted ball had narrowed |
| `bip.advance.doublePlay.base` 0.35 → 0.37 | Slightly fewer grounders took the double-play rate to 7.9%; now 8.4% |

Result: every metric passes at seed 1 (above) and at the CI seed, where Contact 30 is .193 (no warnings).

### 2026-11-12: first pass (E13.2)

Engine `0.2.0+990c8001d96a` → `0.2.0+2b8d6a3774eb`. Before: pitches/PA 3.71 failed (3.90 ± 0.15); SLG .414 and pitches/game 289 warned.

| Key | Was | Now | Why |
|---|---|---|---|
| `pitch.foulShare.base` | 0.55 | 0.595 | More fouls: pitches/PA 3.71 → 3.83 |
| `pitch.contactInZone.base` | 0.89 | 0.94 | More contact offsets the extra fouls' strikeouts (K% stays 22) |
| `pitch.contactOutZone.base` | 0.68 | 0.75 | Same |
| `pitch.zoneRate.base` | 0.47 | 0.495 | Longer counts walked more; back to BB% 8.4 and OBP .316, which also keeps pitches/game ≤ 300 |
| `bip.outcomes` fly ball solid/barrel `hr` | 0.31/0.80 | 0.28/0.74 | More balls in play hit more home runs; HR/PA back to 3.0%, SLG .407 |
| `bip.advance.singleScoreFrom2nd` | 0.6 | 0.7 | Runs fell to 4.37 with fewer home runs; advancement adds runs without moving the hitting rates |
| `bip.advance.singleFirstToThird` | 0.25 | 0.28 | Same |
| `bip.advance.doubleScoreFrom1st` | 0.4 | 0.45 | Same |
| `bip.advance.groundScoreFrom3rd` | 0.5 | 0.55 | Same |
| `bip.advance.groundSecondToThird` | 0.5 | 0.6 | Same |
| `bip.advance.gapBonus` | 0.5 | 0.8 | Same |
| `bip.advance.tagSecondToThird` | 0.3 | 0.4 | Same |
| `bip.advance.doublePlay.base` | 0.38 | 0.35 | Same. Lower still (0.30) dropped the double-play rate below 8% of chances |
| `pitch.contactInZone.kContact`, `contactOutZone.kContact` | 0.85 | 1.1 | The Contact-30 hitter was at .201 (warn) and the K% spread between Contact 90 and 30 had fallen to 7.6 points (engine test wants 8) |
| `pitch.contactQuality.kDiff` | 0.12 | 0.15 | Wider BA spread: Contact 90 .369, Contact 30 .193 |

Result: every metric passes at seed 1 (above) and at the CI seed (20,000 games; at 2,000 games pitches/game is 300, a warning). The double-play rate is 8.1%, near the bottom of the engine test's 8–14%.
