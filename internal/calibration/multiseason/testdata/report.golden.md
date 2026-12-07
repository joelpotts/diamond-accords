## Multi-season balance: ❌ FAIL

10 seasons of `league.yaml` (seed 7, 4 teams), offseason on, engine `0.0.0+abc`.

| # | champion | R/G | BA | OBP | SLG | HR/PA | K% | BB% | BABIP | win% SD | quality SD | bat hit | bat fld | pitch | Hopper |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 50.00 | 50.00 | 48.00 | - |
| 2 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 50.20 | 50.00 | 48.10 | - |
| 3 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 50.40 | 50.00 | 48.20 | - |
| 4 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 50.60 | 50.00 | 48.30 | - |
| 5 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 50.80 | 50.00 | 48.40 | a |
| 6 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 51.00 | 50.00 | 48.50 | - |
| 7 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 51.20 | 50.00 | 48.60 | - |
| 8 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 51.40 | 50.00 | 48.70 | - |
| 9 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 51.60 | 50.00 | 48.80 | - |
| 10 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | 51.80 | 50.00 | 48.90 | - |

| raises | to position players | to pitchers |
| --- | ---: | ---: |
| Hitting | 120 | 4 |
| Running | 30 | 0 |
| Fielding | 25 | 0 |
| Pitching | 2 | 18 |
| General | 10 | 1 |

| | rule | subject | detail |
| --- | --- | --- | --- |
| ✅ | drift | runs_per_team_game | first 5 4.5000, last 5 4.5000, \|diff\| 0.0000 (warn 0.35, fail off) |
| ✅ | drift | ba | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.01, fail off) |
| ✅ | drift | obp | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.01, fail off) |
| ✅ | drift | slg | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.02, fail off) |
| ✅ | drift | hr_per_pa | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.004, fail off) |
| ✅ | drift | k_pct | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.015, fail off) |
| ✅ | drift | bb_pct | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.012, fail off) |
| ✅ | bounds | runs_per_team_game | every season in [3.5, 6.5]: min 4.500, max 4.500 |
| ✅ | spread | win_pct_sd | first 5 0.1000, last 5 0.1000, ratio 1.000 (warn 1.15, fail 1.35) |
| ✅ | spread | quality_sd | first 5 2.0000, last 5 2.0000, ratio 1.000 (warn 1.25, fail 1.5) |
| ✅ | spread | quality_gap | first 5 6.00, last 5 6.00, increase 0.00 (warn 6, fail 10) |
| ✅ | hopper | resets | 1 resets in 10 seasons (warn above 3.50, fail above 5.00: 7 and 10 per 20 seasons) |
| ❌ | firing | item big_bat | no effect 7 of 12 draws, 0.58 (warn 0.25, fail 0.5) |
| ✅ | firing | items | 2 items, 1 categories, 1 team abilities checked |
| ✅ | caps | caps | no attribute above min(generated + 15, max), no player over 3 abilities or 5 pitches, no two pieces in one slot |
