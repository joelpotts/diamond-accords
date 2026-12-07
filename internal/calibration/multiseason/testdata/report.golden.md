## Multi-season balance: ❌ FAIL

10 seasons of `league.yaml` (seed 7, 4 teams), offseason on, engine `0.0.0+abc`.

| # | champion | R/G | BA | OBP | SLG | HR/PA | K% | BB% | BABIP | win% SD | quality SD | Hopper |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | - |
| 2 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | - |
| 3 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | - |
| 4 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | - |
| 5 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | a |
| 6 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | - |
| 7 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | - |
| 8 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | - |
| 9 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | - |
| 10 | a (4-2) | 4.50 | .300 | .300 | .300 | 30.0% | 30.0% | 30.0% | .300 | 0.100 | 2.00 | - |

| | rule | subject | detail |
| --- | --- | --- | --- |
| ✅ | drift | runs_per_team_game | first 5 4.5000, last 5 4.5000, \|diff\| 0.0000 (warn 0.35, fail 0.56) |
| ✅ | drift | ba | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.01, fail 0.015) |
| ✅ | drift | obp | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.01, fail 0.015) |
| ✅ | drift | slg | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.02, fail 0.032) |
| ✅ | drift | hr_per_pa | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.004, fail 0.006) |
| ✅ | drift | k_pct | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.015, fail 0.025) |
| ✅ | drift | bb_pct | first 5 0.3000, last 5 0.3000, \|diff\| 0.0000 (warn 0.012, fail 0.02) |
| ✅ | bounds | runs_per_team_game | every season in [3.5, 6.5]: min 4.500, max 4.500 |
| ✅ | spread | win_pct_sd | first 5 0.1000, last 5 0.1000, ratio 1.000 (warn 1.15, fail 1.35) |
| ✅ | spread | quality_sd | first 5 2.0000, last 5 2.0000, ratio 1.000 (warn 1.25, fail 1.5) |
| ✅ | spread | quality_gap | first 5 6.00, last 5 6.00, increase 0.00 (warn 6, fail 10) |
| ✅ | hopper | resets | 1 resets in 10 seasons (warn above 3.50, fail above 5.00: 7 and 10 per 20 seasons) |
| ❌ | firing | item big_bat | no effect 7 of 12 draws, 0.58 (warn 0.25, fail 0.5) |
| ✅ | firing | items | 2 items, 1 categories, 1 team abilities checked |
| ✅ | caps | caps | no attribute above min(generated + 15, max), no player over 3 abilities or 5 pitches, no two pieces in one slot |
