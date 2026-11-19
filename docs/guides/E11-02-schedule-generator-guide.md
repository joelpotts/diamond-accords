# Guide: building E11.2 (schedule generator) in Go

In this story you build `internal/league/schedule`: a pure function that turns the season config (E11.1) and the league structure into every game of the season. For the default league that is 2,430 games over 162 game-days, 15 games a day. Every team plays one series (2 to 4 games, 3 by default) at a time, division rivals meet most, everyone ends at 81 home games, and the same seed always gives the same schedule. You also add `simcli schedule` to look at the result. The story is [E11.2](../../stories/E11-02-schedule-generator.md).

**Time:** 8 to 10 hours. This is the biggest story so far, so split it: steps 1 to 5 (the matchups), steps 6 to 9 (home/away, validation, `Generate`), then steps 10 to 13 (simcli, tests, lint, docs). Type the code rather than pasting it, and run `go build ./...` after each file. Every listing was compiled and tested with `go1.27.3 darwin/arm64`, on top of **your** E11.1 code in `internal/league`, and the files are ordered so that each step builds on the ones before it.

This guide assumes the [E1.1 guide](E1-01-domain-types-go-guide.md) and the [E1.2 guide](E1-02-visible-rating-derivation-guide.md). Receivers, comma-ok, nil vs empty slices, table-driven tests and `slices.Sorted(maps.Keys(m))` are linked back to there, not re-explained.

---

## 0. What's new in this story

| Python | Go | Where |
|---|---|---|
| `random.Random(seed)` | `*rand.Rand` from `math/rand/v2`, handed out as named streams by `internal/engine/rng` | Steps 3 to 6, 9 |
| `sorted(d)` over a dict | `slices.Sorted(maps.Keys(m))`. Plain `for k := range m` is **random order** | Step 9 |
| list of lists (`[[0]*n for _ in range(n)]`) | `[][]int`, each row made by hand | Step 3 |
| nested `def solve(): ...` recursion | a closure stored in a variable: `var solve func() bool` then `solve = func() bool { ... }` | Step 4 |
| `sort(key=...)`, stable | `slices.SortStableFunc(s, func(a, b T) int {...})`, a comparator returning negative, zero or positive | Step 4 |
| a set of small ints as a bitmask | a `uint32` and `math/bits` | Step 4 |
| `for i in range(n)` / `for _ in range(n)` | `for i := range n` / `for range n` (range over an integer, Go 1.22) | everywhere |
| `min(a, b)`, `max(...)` | builtins since Go 1.21 | everywhere |
| `TeamID = str` | `type TeamID = string`, an **alias** (the same type, not a new one) | Step 1 |
| `__str__` | `func (T) String() string`, which makes `T` a `fmt.Stringer` | Steps 7, 8 |
| `hashlib.sha256()` then `.update()` | `sha256.New()` is an `io.Writer`: `fmt.Fprintf(h, ...)` | Step 1 |
| a dict keyed by a tuple | a map keyed by a small struct (`teamDay`) | Step 7 |
| `for s in series: s.host = x` (mutates the object) | `for _, s := range ss` gives you a **copy**. Use an index or a pointer to change the slice's element | Step 6 |

Files you'll create or change:

```
internal/league/schedule/schedule.go      Step 1   types, Options, Hash
internal/league/schedule/plan.go          Step 2   how many series of each length
internal/league/schedule/allocate.go      Step 3   who plays whom, how often
internal/league/schedule/decompose.go     Step 4   split that into blocks (perfect matchings)
internal/league/schedule/order.go         Step 5   put the blocks in a sequence
internal/league/schedule/homeaway.go      Step 6   who hosts, and the games
internal/league/schedule/validate.go      Step 7   the hard constraints
internal/league/schedule/report.go        Step 8   the soft constraints, measured
internal/league/schedule/generate.go      Step 9   Generate: the pipeline and its retries
cmd/simcli/main.go, schedule.go           Step 10  simcli schedule
internal/league/schedule/*_test.go        Step 11  tests, golden file, benchmark
.golangci.yml                             Step 12  keep the package pure
docs/league.md, cmd/simcli/README.md      Step 13  docs
```

### The design in one page

Read this before typing anything. Every file below is one stage of this pipeline, and the story's [E11.2 scope](../../stories/E11-02-schedule-generator.md) bullets map onto it.

```
config + structure
      │
      ▼
plan.go        162 game-days  =  54 blocks of 3 days                   (Step 2)
      │
      ▼
allocate.go    how many blocks does each pair of teams play?           (Step 3)
      │        division rivals most, other leagues least
      ▼
decompose.go   split that into 54 perfect matchings: one per block     (Step 4)
      │        (in a block, every team is in exactly one series)
      ▼
order.go       put the blocks in a sequence, no pair twice in a row    (Step 5)
      │
      ▼
homeaway.go    who hosts each series; balance to 81 home games         (Step 6)
      │
      ▼
games          2,430 ScheduledGame values, sorted by (day, home)
```

The key idea is the **block**: a stretch of 3 game-days in which every team is in exactly one 3-game series. A block is a *perfect matching* of the 30 teams: 15 pairs, nobody left out. The season is 54 blocks in a row, so "each team plays once per game-day" and "series are 2 to 4 consecutive games between the same two teams" hold by construction. They cannot be violated by a bug in the later stages.

What is left is a counting problem. Over the 54 blocks, a division rival should be met about 4 times, a team in the same league but another division about 2 times, a team in the other league once. Those counts form a symmetric matrix where every row adds up to 54 (one block per team per block-slot). Step 3 builds that matrix. Step 4 splits it into 54 perfect matchings, which is the hard part.

Blocks of different lengths are separate **classes**: 20 game-days is six blocks of 3 plus one of 2, and each class gets its own matrix and its own set of matchings. For the default season there is only one class.

An **odd** number of teams adds a dummy "bye" team: each real team plays the bye in some blocks, and that is its off stretch. Everything else is unchanged, which is why it is nearly free.

Two design rules run through every file:

- **Determinism.** Each stage draws from its own named random stream, derived from the season seed. Maps are never iterated directly. The same input gives byte-identical output.
- **Fail loudly, retry deterministically.** The randomised steps can reach a dead end. `Generate` makes up to 25 attempts, each with the next derived seed, and gives up with an error. It never loops forever. The attempt number is in the `Report`.

---

## Step 1: the types (`schedule.go`)

The public types: a game, a schedule, the options, and a hash for comparing schedules. It also holds the `slot` type the other files use for "a team's place in the layout".

```go
// Package schedule builds a season's schedule (E11.2): which teams meet, in
// series of two to four games, on which game-day, and who is at home.
//
// Generate is a pure function of the season config, the league structure and
// the season's seed: no database, no clock and no global randomness, so the
// same input gives the same schedule byte for byte (checked like an engine
// package, see purity_test.go). E11.3 gives the game-days times and the
// games their seeds; E11.4 plays them.
package schedule

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"baseball-sim/internal/league"
)

// TeamID is a team's ID, as in league.Structure.
type TeamID = string

// ScheduledGame is one game of the schedule.
type ScheduledGame struct {
	GameDay      int // 1-based
	Away, Home   TeamID
	SeriesID     int // 1-based, in order of the first game-day
	GameInSeries int // 1..the series' length
}

// Schedule is every game of a season, sorted by (GameDay, Home).
type Schedule struct {
	Games    []ScheduledGame
	GameDays int
}

// Hash is a short fingerprint of the games (their order included): the same
// schedule always has the same hash, so tests and simcli compare two
// schedules, or a schedule against a golden value, with one string.
func (s Schedule) Hash() string {
	h := sha256.New()
	fmt.Fprintf(h, "%d\n", s.GameDays)
	for _, g := range s.Games {
		fmt.Fprintf(h, "%d %s %s %d %d\n", g.GameDay, g.Away, g.Home, g.SeriesID, g.GameInSeries)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Options tune Generate. The zero value means the defaults.
type Options struct {
	MaxRoadTrip  int // most consecutive away game-days (default 10)
	MaxHomeStand int // most consecutive home game-days (default 10)
	MaxAttempts  int // tries with the next derived seed before giving up (default 25)
}

func (o Options) withDefaults() Options {
	if o.MaxRoadTrip <= 0 {
		o.MaxRoadTrip = 10
	}
	if o.MaxHomeStand <= 0 {
		o.MaxHomeStand = 10
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 25
	}
	return o
}

// preferredSeries is the series length used whenever the game-days allow.
const preferredSeries = 3

// maxOffRun is the longest stretch a team of an odd-sized league should sit
// out. It is used when the game-days can be split that way.
const maxOffRun = 2

// slot is a team's place in the layout: its league and division, or the bye
// (the dummy team an odd-sized league plays on its off days).
type slot struct {
	id               TeamID
	league, division string
	bye              bool
}

func layoutOf(s league.Structure, withBye bool) []slot {
	var out []slot
	for _, l := range s.Leagues {
		for _, d := range l.Divisions {
			for _, t := range d.Teams {
				out = append(out, slot{id: t, league: l.ID, division: d.ID})
			}
		}
	}
	if withBye {
		out = append(out, slot{bye: true})
	}
	return out
}
```

- **`type TeamID = string` is an alias.** With `type TeamID string` (no `=`) it would be a new type and every `league.Structure` team (a plain `string`) would need converting. The alias keeps the name for readability and is interchangeable with `string`.
- **We reuse `league.Structure`** from E11.1 instead of defining a second `Structure` here. The story sketches one, but E11.1 already has the type, and `Structure.Check` and `Assign` come with it.
- **`Options` and its zero value.** `Options{}` means "all defaults". `withDefaults` has a *value* receiver and returns the modified copy, so the caller's struct is never changed. This is the usual Go pattern for optional settings without a config library.
- **`Hash`.** `sha256.New()` returns a `hash.Hash`, which is an `io.Writer`. `fmt.Fprintf(h, ...)` writes text into it like a file. The result is the first 16 hex characters. Two schedules are the same if their hashes are the same, which is how the determinism test and `simcli` compare them.
- **`slot` and the bye.** `slot.bye` marks the dummy team of an odd-sized league. `layoutOf` flattens the structure into one slice, league by league and division by division. A team's index in this slice is its identity inside the algorithms: integer indexes are much faster than string IDs and make matrices possible.
- **The imports are the contract.** This package may import `league` and `engine/rng` but not `os`, `time`, `math/rand`, `database/sql` or `store`. Step 11 adds a test and Step 12 a lint rule that enforce it.

> **Key takeaways: types and options**
> - A type alias (`=`) renames; a defined type (`type T string`) creates a new type.
> - A value receiver that returns a modified copy is the idiom for default-filling an options struct.
> - Hash text through `fmt.Fprintf(h, ...)`: hashes are writers.
> - Convert names to integer indexes once, at the edge. The inner loops use `[][]int`.

---

## Step 2: series lengths (`plan.go`)

How many game-days go to series of 2, of 3, of 4? Prefer 3, and avoid a patchwork when 3s fit.

```go
package schedule

import "errors"

// planLengths says how many series of each length make up total game-days
// when every series length is in [lo, hi]: counts[l] series of l games.
// Series of length prefer (3, kept inside the range) are favoured, so a
// 162-game season is fifty-four 3-game series, not a mix.
func planLengths(total, lo, hi, prefer int) (map[int]int, error) {
	prefer = min(max(prefer, lo), hi)
	const unreachable = 1 << 30
	cost := make([]int, total+1) // cheapest way to fill t days
	last := make([]int, total+1) // the series length that ends it
	for t := 1; t <= total; t++ {
		cost[t] = unreachable
		for l := lo; l <= hi && l <= t; l++ {
			if cost[t-l] == unreachable {
				continue
			}
			d := l - prefer
			if d < 0 {
				d = -d
			}
			if c := cost[t-l] + d*d + 1; c < cost[t] || c == cost[t] && l == prefer {
				cost[t], last[t] = c, l
			}
		}
	}
	if total > 0 && cost[total] == unreachable {
		return nil, errors.New("schedule: game-days cannot be split into series of the allowed lengths")
	}
	counts := map[int]int{}
	for t := total; t > 0; t -= last[t] {
		counts[last[t]]++
	}
	return counts, nil
}
```

- **A bottom-up table, not recursion.** `cost[t]` is the cheapest way to fill `t` days and `last[t]` is the series length that ends that cheapest way. It is Python's `@lru_cache` recursion turned into a loop. The answer is rebuilt by walking `last` back from `total`.
- **The cost, `d*d + 1`,** charges 1 per series and the square of the distance from 3. So 162 days are 54 threes (cost 54), not a mix of 2s and 4s. Twenty days come out as six 3s and one 2: the 2 is cheaper than any pair of 4s.
- **`c == cost[t] && l == prefer`** breaks ties towards the preferred length. Without a rule, the answer would depend on the order the loop tries lengths.
- **Returning a `map[int]int`** is natural here (length to count), but a map has no order. Step 9 must walk it with `slices.Sorted(maps.Keys(plan))`. This is the determinism hazard to remember from this step.
- **`prefer = min(max(prefer, lo), hi)`** clamps with the two builtins. If `seriesLength` is `[4, 6]`, the preferred length becomes 4.
- **It can fail.** With lengths 3 to 4, five days cannot be made (3, 4, 6, 7, 8, ...). The function returns an error rather than guessing.

> **Key takeaways: planning**
> - Fill a small DP table with a `for` loop, then backtrack through a second table.
> - A map result means *you* must sort before iterating if the order can matter.
> - Always say what breaks ties; "whichever the loop sees first" is a hidden dependency.

---

## Step 3: who plays whom (`allocate.go`)

For one block length, say how many times each pair of teams meets. Three small functions: `weights` (what we want), `ideal` (the exact real-number answer), `allocate` (the whole-number answer closest to it).

```go
package schedule

import (
	"errors"
	"math"
	"math/rand/v2"
)

// weights returns w[i][j], how much more often teams i and j meet: the
// division, league or interleague weight, by how the two are related. The bye
// slot (the dummy team of an odd-sized league) is an equal opponent to
// everyone, so every team sits out equally often.
func weights(layout []slot, ow [3]float64) [][]float64 {
	n := len(layout)
	w := make([][]float64, n)
	for i := range w {
		w[i] = make([]float64, n)
		for j := range w[i] {
			switch {
			case i == j:
			case layout[i].bye || layout[j].bye:
				w[i][j] = ow[2]
			case layout[i].division == layout[j].division:
				w[i][j] = ow[0]
			case layout[i].league == layout[j].league:
				w[i][j] = ow[1]
			default:
				w[i][j] = ow[2]
			}
		}
	}
	return w
}

// ideal scales w into a symmetric matrix of real numbers whose every row sums
// to degree: x[i][j] = d[i]·d[j]·w[i][j]. Scaling rows alone would make
// x[i][j] and x[j][i] differ whenever the rows' weights differ; this
// symmetric scaling (Sinkhorn) keeps one number per pair.
func ideal(w [][]float64, degree int) [][]float64 {
	n := len(w)
	d := make([]float64, n)
	for i := range d {
		d[i] = 1
	}
	for range 500 {
		worst := 0.0
		for i := range n {
			var sum float64
			for j := range n {
				sum += d[j] * w[i][j]
			}
			worst = math.Max(worst, math.Abs(d[i]*sum-float64(degree)))
			d[i] = math.Sqrt(d[i] * float64(degree) / sum)
		}
		if worst < 1e-9 {
			break
		}
	}
	x := make([][]float64, n)
	for i := range x {
		x[i] = make([]float64, n)
		for j := range x[i] {
			x[i][j] = d[i] * d[j] * w[i][j]
		}
	}
	return x
}

// allocate turns the ideal real numbers into whole counts a[i][j] = a[j][i]
// with every row summing to degree: round down, then hand out the missing
// units one pair at a time to the pair furthest below its ideal. Ties are
// broken by r, so a different seed gives a different (equally fair) layout.
func allocate(x [][]float64, degree int, r *rand.Rand) ([][]int, error) {
	n := len(x)
	a := make([][]int, n)
	need := make([]int, n) // units team i still needs
	for i := range a {
		a[i] = make([]int, n)
		need[i] = degree
	}
	for i := range n {
		for j := i + 1; j < n; j++ {
			f := int(math.Floor(x[i][j] + 1e-9))
			a[i][j], a[j][i] = f, f
			need[i] -= f
			need[j] -= f
		}
	}
	order := r.Perm(n) // the scan order breaks ties
	// pick is the pair, of two teams who both need units, furthest below its
	// ideal. With capped, a pair never goes above its ideal rounded up.
	pick := func(capped bool) (int, int) {
		bi, bj, best := -1, -1, math.Inf(-1)
		for _, i := range order {
			for _, j := range order {
				if i >= j || need[i] <= 0 || need[j] <= 0 {
					continue
				}
				if capped && float64(a[i][j]) >= math.Ceil(x[i][j]-1e-9) {
					continue
				}
				if gap := x[i][j] - float64(a[i][j]); gap > best {
					bi, bj, best = i, j, gap
				}
			}
		}
		return bi, bj
	}
	for {
		bi, bj := pick(true)
		if bi < 0 {
			bi, bj = pick(false)
		}
		if bi >= 0 {
			a[bi][bj]++
			a[bj][bi]++
			need[bi]--
			need[bj]--
			continue
		}
		// Nobody pairs up: one team still needs two or more (the total is
		// even, so never exactly one). Take a unit from the pair (j, k)
		// that is furthest above its ideal and give both of them to i.
		i := -1
		for t := range n {
			if need[t] > 0 {
				i = t
			}
		}
		if i < 0 {
			return a, nil
		}
		bj, bk, worst := -1, -1, math.Inf(-1)
		for _, j := range order {
			for _, k := range order {
				if j < k && j != i && k != i && a[j][k] > 0 {
					if over := float64(a[j][k]) - x[j][k]; over > worst {
						bj, bk, worst = j, k, over
					}
				}
			}
		}
		if bj < 0 {
			return nil, errors.New("schedule: cannot balance the matchup counts")
		}
		a[bj][bk]--
		a[bk][bj]--
		a[i][bj]++
		a[bj][i]++
		a[i][bk]++
		a[bk][i]++
		need[i] -= 2
	}
}
```

For the default league, a team's weights are 4 for each of its 4 division rivals, 2 for its 10 other league teams and 1 for its 15 interleague teams. That is 51 in total, and the team gets 54 blocks, so the ideal counts are `54 × 4 / 51 = 4.235` for a rival, `2.118` and `1.059`. Rounding down gives 4, 2 and 1 (51 blocks); every team is 3 short, and the closest-to-ideal ways to add 3 are division rivals. The result is 4 to 5 blocks against a rival (12 to 15 games), 2 to 3 against a league team and 1 to 2 against an interleague team.

- **`ideal` scales symmetrically.** The naive way to get each row to sum to 54 is to divide every row by its own total. That makes `x[i][j]` differ from `x[j][i]` whenever two teams' rows total differently (for example a division with a different size). Pair counts must be symmetric, so `d[i]·d[j]·w[i][j]` uses one factor per team and a few rounds of "nudge each factor towards its row's target" (Sinkhorn scaling) converge on it. With a regular league the loop ends in a couple of rounds.
- **`allocate`: round down, then hand out the missing units.** `need[i]` is how many more units team `i` needs. `pick` finds the pair, among teams who both still need units, furthest *below* its ideal (`x - a`). The `capped` mode never lets a pair go above its ideal rounded up, so no pair gets lumped; if that leaves someone short, the uncapped mode takes over.
- **The repair for "one team still needs two".** The total is even, but the needs can end up on one team (it needs 2, nobody else needs anything, so there's no pair). The fix takes one unit away from a pair `(j, k)` that is over its ideal and gives one unit each to `(i, j)` and `(i, k)`. Every other row sum stays unchanged and `i` gains two.
- **`order := r.Perm(n)`** is random tie-breaking. Several pairs often have an identical gap. Scanning in a random order means "first best" is a random best, and each seed gives a different, equally fair, layout. Without it, low-numbered teams would always get the extra blocks.
- **`1e-9`.** `x` is a float. A value that is really 3 may be stored as 2.9999999999, and `math.Floor` would give 2. The small bias protects against that. Never compare floats for exact equality.
- **`weights` and the bye.** The bye slot gets the interleague weight for every team, which makes it a neutral opponent. Because every team treats it identically, every team sits out the same number of times.
- **`[][]int` matrices** are slices of slices. Each row is its own `make`. `a[i][j]` and `a[j][i]` are separate cells and the code writes both, so symmetry is something *you* maintain. The allocation test checks it.
- **`for range 500`** is a loop with no variable, with a bound so a bad input can never hang. `break` leaves it as soon as the factors converge.

> **Key takeaways: allocation**
> - A real-valued "ideal" plus a deterministic rounding and repair step is a clean way to split a hard integer problem in two.
> - `[][]int` is the Go matrix: allocate every row, and write both `[i][j]` and `[j][i]` yourself.
> - Randomise only the tie-breaks, through the stream you were given.
> - Cap every `for` loop that runs until convergence.

---

## Step 4: split the counts into blocks (`decompose.go`)

The hard part. The matrix says pair `(i, j)` meets `a[i][j]` times. Find 54 perfect matchings so that pair `(i, j)` appears in exactly `a[i][j]` of them. Each matching is one block.

```go
package schedule

import (
	"errors"
	"math/bits"
	"math/rand/v2"
	"slices"
)

// decompose splits a, a symmetric matrix of counts whose every row sums to
// degree, into degree perfect matchings: matchings[k][i] is the partner of
// team i in the k-th one, and pair (i, j) appears in exactly a[i][j] of them.
// It takes the matchings one at a time, each time preferring the pairs with
// the most meetings left, and gives up (errStuck) if the leftover cannot be
// matched; the caller retries with another seed.
func decompose(a [][]int, degree int, r *rand.Rand) ([][]int, error) {
	n := len(a)
	left := make([][]int, n)
	for i := range left {
		left[i] = slices.Clone(a[i])
	}
	var out [][]int
	for k := range degree {
		if degree-k <= finishDegree {
			rest, ok := colourEdges(left, degree-k, r)
			if !ok {
				return nil, errStuck
			}
			return append(out, rest...), nil
		}
		m, ok := perfectMatching(left, r)
		if !ok {
			return nil, errStuck
		}
		for i, j := range m {
			if i < j {
				left[i][j]--
				left[j][i]--
			}
		}
		out = append(out, m)
	}
	return out, nil
}

var errStuck = errors.New("schedule: no perfect matching in what is left")

// matchBudget bounds the search for one matching.
const matchBudget = 20000

// perfectMatching finds a perfect matching in the graph of pairs with
// left > 0 by depth-first search: always settle the team with the fewest
// options first, and try its partners with the most meetings left first
// (those pairs are the ones that could not be placed later).
func perfectMatching(left [][]int, r *rand.Rand) ([]int, bool) {
	n := len(left)
	partner := make([]int, n)
	for i := range partner {
		partner[i] = -1
	}
	budget := matchBudget
	var solve func() bool
	solve = func() bool {
		budget--
		if budget < 0 {
			return false
		}
		u, fewest := -1, n+1
		for i := range n {
			if partner[i] >= 0 {
				continue
			}
			options := 0
			for j := range n {
				if left[i][j] > 0 && partner[j] < 0 {
					options++
				}
			}
			if options < fewest {
				u, fewest = i, options
			}
		}
		if u < 0 {
			return true
		}
		cands := r.Perm(n)
		slices.SortStableFunc(cands, func(x, y int) int { return left[u][y] - left[u][x] })
		for _, v := range cands {
			if left[u][v] == 0 {
				break // sorted: only zeros follow
			}
			if partner[v] >= 0 {
				continue
			}
			partner[u], partner[v] = v, u
			if solve() {
				return true
			}
			partner[u], partner[v] = -1, -1
		}
		return false
	}
	return partner, solve()
}

// finishDegree is how many matchings are left when the search switches from
// taking them one at a time to colouring all the remaining edges at once.
// Taking matchings greedily is fine while the leftover is thick, but the
// last two are impossible if the leftover has an odd cycle, so the end is
// searched properly.
const finishDegree = 4

// colourEdges splits left, whose rows all sum to k, into k perfect matchings
// by giving every remaining meeting one of k colours so that no team sees a
// colour twice: depth first, always colouring the meeting with the fewest
// colours still available.
func colourEdges(left [][]int, k int, r *rand.Rand) ([][]int, bool) {
	n := len(left)
	type edge struct{ i, j int }
	var edges []edge
	for i := range n {
		for j := i + 1; j < n; j++ {
			for range left[i][j] {
				edges = append(edges, edge{i, j})
			}
		}
	}
	r.Shuffle(len(edges), func(a, b int) { edges[a], edges[b] = edges[b], edges[a] })
	used := make([]uint32, n) // colours team i already has
	colour := make([]int, len(edges))
	for e := range colour {
		colour[e] = -1
	}
	all := uint32(1)<<k - 1
	budget := 200000
	var solve func(done int) bool
	solve = func(done int) bool {
		budget--
		if budget < 0 {
			return false
		}
		if done == len(edges) {
			return true
		}
		pick, fewest := -1, k+1
		for e, ed := range edges {
			if colour[e] >= 0 {
				continue
			}
			if free := bits.OnesCount32(all &^ (used[ed.i] | used[ed.j])); free < fewest {
				pick, fewest = e, free
			}
		}
		if fewest == 0 {
			return false
		}
		ed := edges[pick]
		for c := range k {
			bit := uint32(1) << c
			if (used[ed.i]|used[ed.j])&bit != 0 {
				continue
			}
			colour[pick] = c
			used[ed.i] |= bit
			used[ed.j] |= bit
			if solve(done + 1) {
				return true
			}
			colour[pick] = -1
			used[ed.i] &^= bit
			used[ed.j] &^= bit
		}
		return false
	}
	if !solve(0) {
		return nil, false
	}
	out := make([][]int, k)
	for c := range out {
		out[c] = make([]int, n)
	}
	for e, ed := range edges {
		out[colour[e]][ed.i] = ed.j
		out[colour[e]][ed.j] = ed.i
	}
	return out, true
}
```

**Why not just take matchings one at a time?** That is what `perfectMatching` does, and it works for most of the season. Pulling a perfect matching out of a graph where every team has `k` blocks left leaves one where every team has `k-1` left. With two blocks left, the leftover is a union of cycles in which every team has two edges. Two matchings can only split it if **every cycle is even**. An odd cycle (three teams that still owe each other a block) is a dead end, and it is decided by choices made 50 blocks earlier. On the default league the greedy approach alone gets stuck with two matchings left in 21 of 50 seeds. So for the last `finishDegree` (4) blocks, `colourEdges` searches properly: give every remaining meeting one of `k` colours so that no team has the same colour twice. A colour is a block.

- **`perfectMatching` is a depth-first search with two heuristics.** Always settle the team with the *fewest* options (the most constrained first, so dead ends show up early), and try the partners with the *most* meetings left first (a pair that owes 4 blocks must not be left for last). `budget` caps the nodes visited, so a bad branch gives up instead of running for minutes.
- **A recursive closure.** `var solve func() bool` is declared first and then assigned, because the function body refers to itself. A function literal cannot refer to the variable it is being assigned to unless the variable already exists. Python's nested `def` does not have this problem.
- **`cands := r.Perm(n)`, then `slices.SortStableFunc`** by remaining meetings, descending. The shuffle first plus a *stable* sort means equal candidates stay in random order. The comparator returns `left[u][y] - left[u][x]`: a negative number means "x before y".
- **`return partner, solve()`.** `partner` is a slice, so the returned value shares the array `solve` fills in. It looks like a trap (the first value is evaluated before the call), but the slice header points at the same memory, so it works. If `partner` were an array it would return the empty one.
- **`left` is a clone.** `slices.Clone(a[i])` copies each row, so `decompose` never changes the caller's matrix. A slice is a view onto an array: `left[i] = a[i]` would have shared memory and silently ruined the allocation. Cloning a `[][]int` needs one clone per row.
- **`colourEdges` is edge colouring with bits.** `used[t]` is a `uint32` with bit `c` set when team `t` already has colour `c`. `all &^ (used[i] | used[j])` is "colours free at both ends" (`&^` is AND-NOT), and `bits.OnesCount32` counts them. Each step colours the edge with the fewest free colours, the same most-constrained-first rule. Edges are expanded one per meeting (`for range left[i][j]`) and shuffled.
- **Why the output of `colourEdges` is shaped like `perfectMatching`'s.** Both give `partner[i]`, so `decompose` can append them to the same slice.

> **Key takeaways: search**
> - Constraint search = pick the most constrained variable, try the most promising value, cap the budget.
> - A greedy method that is right 99% of the time needs an exact method for the last 1%, and the dead end is decided long before it is hit.
> - Closures that recurse need `var f func(...)` first.
> - Clone nested slices row by row if you must not modify the input.

---

## Step 5: put the blocks in order (`order.go`)

The blocks come out in no useful order. Shuffle them, but never let a pair meet in two blocks in a row.

```go
package schedule

import "math/rand/v2"

// block is a stretch of length game-days in which every team is in one
// series: partner[i] is the opponent of team i (the bye slot of an
// odd-sized league counts as an opponent: its partner has an off stretch).
type block struct {
	length  int
	partner []int
}

// repeats counts the teams that meet the same opponent in two blocks in a
// row. Two such series would run together into one longer than allowed.
func repeats(a, b block) int {
	n := 0
	for i, p := range a.partner {
		if b.partner[i] == p {
			n++
		}
	}
	return n
}

// order puts the blocks in a random sequence in which no pair of teams meets
// in two blocks in a row: shuffle, then move one block of the first bad
// neighbour pair to a random place, until none is left.
func order(blocks []block, r *rand.Rand) ([]block, bool) {
	r.Shuffle(len(blocks), func(i, j int) { blocks[i], blocks[j] = blocks[j], blocks[i] })
	for range 20000 {
		bad := -1
		for i := 0; i+1 < len(blocks); i++ {
			if repeats(blocks[i], blocks[i+1]) > 0 {
				bad = i + 1
				break
			}
		}
		if bad < 0 {
			return blocks, true
		}
		other := r.IntN(len(blocks))
		blocks[bad], blocks[other] = blocks[other], blocks[bad]
	}
	return nil, false
}
```

- **Why the rule matters.** Two back-to-back blocks with the same pair of teams would play six days in a row against each other, which is longer than the maximum series length of 4. The test `BackToBackSeries` counts them.
- **Shuffle, then repair.** After shuffling, find the first bad neighbour pair and swap the second block to a random place, repeat. It almost always settles in a handful of swaps because each pair meets in at most 5 of 54 blocks. `for range 20000` is the bound: if it still has not settled (for example with only two teams, where every block is the same pair), `order` returns `false`.
- **`r.Shuffle(n, swap)`** takes the length and a function that swaps two elements. It is `random.shuffle` with the swap spelled out, because Go slices are generic and the standard library cannot know how to swap an element of your type.
- **`block.partner`** is `[]int`, one entry per team. Blocks are passed by value, but the slice header inside points at shared data. Nothing here modifies a block, only the order of the blocks.

> **Key takeaways: ordering**
> - Shuffle-and-repair with a bounded loop is a simple, safe randomised algorithm.
> - Return an explicit "did not work" instead of looping forever.

---

## Step 6: home and away, and the games (`homeaway.go`)

Each block gives series: `(a, b, length, start day)`. Decide who hosts each one, then write the games. This file has two parts: a greedy pass and a repair pass.

```go
package schedule

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
)

// series is one series between two teams, hosted by host (a or b).
type series struct {
	a, b   int
	host   int
	length int
	start  int // first game-day, 1-based
}

func (s series) guest() int { return s.a + s.b - s.host }

// seriesOf lists the real series of the blocks in time order. A pair with the
// bye slot is no series: it is an off stretch.
func seriesOf(layout []slot, blocks []block) []series {
	var out []series
	day := 1
	for _, b := range blocks {
		for i, j := range b.partner {
			if i < j && !layout[i].bye && !layout[j].bye {
				out = append(out, series{a: i, b: j, host: i, length: b.length, start: day})
			}
		}
		day += b.length
	}
	return out
}

// homeAway decides who hosts each series, in two passes. The first walks the
// series in time order and picks the host who is most overdue for home games
// or has been away longest, which keeps streaks short. It cannot see the end
// of the season, so a few teams finish a series or two off an even split. The
// second pass (rebalance) fixes that.
func homeAway(teams int, ss []series, opt Options, r *rand.Rand) error {
	tl := newTally(teams)
	run := make([]int, teams) // consecutive game-days: > 0 at home, < 0 away
	for k := range ss {
		s := &ss[k]
		i, j, l := s.a, s.b, s.length
		// want is how much a team would like to host: more when it is
		// behind on home games or has been away a while, less after a home
		// stand, less when it has already hosted this opponent more.
		want := func(t, other int) int {
			return -tl.diff[t] - 3*run[t] - 2*(tl.hosted[t][other]-tl.hosted[other][t])
		}
		// tooLong counts the streak limits a choice of host would break.
		tooLong := func(host, guest int) (bad int) {
			if run[host] > 0 && run[host]+l > opt.MaxHomeStand {
				bad++
			}
			if run[guest] < 0 && -run[guest]+l > opt.MaxRoadTrip {
				bad++
			}
			return bad
		}
		ci, cj := tooLong(i, j), tooLong(j, i)
		si, sj := want(i, j)-want(j, i), want(j, i)-want(i, j)
		switch {
		case ci != cj:
			if cj < ci {
				s.host = j
			}
		case sj > si, sj == si && r.IntN(2) == 0:
			s.host = j
		}
		tl.add(*s)
		run[s.host] = max(run[s.host], 0) + l
		run[s.guest()] = min(run[s.guest()], 0) - l
	}
	return rebalance(teams, ss, tl, opt)
}

func newMatrix(n int) [][]int {
	m := make([][]int, n)
	for i := range m {
		m[i] = make([]int, n)
	}
	return m
}

// tally is how the hosts of the series add up: diff[t] is team t's home games
// minus away games, hosted[a][b] the games a hosted against b.
type tally struct {
	diff   []int
	hosted [][]int
}

func newTally(teams int) *tally {
	return &tally{diff: make([]int, teams), hosted: newMatrix(teams)}
}

// add counts series s, with its host as it is now.
func (t *tally) add(s series) { t.count(s, 1) }

// flip makes the guest of series k its host.
func (t *tally) flip(ss []series, k int) {
	t.count(ss[k], -1)
	ss[k].host = ss[k].guest()
	t.count(ss[k], 1)
}

func (t *tally) count(s series, sign int) {
	t.diff[s.host] += sign * s.length
	t.diff[s.guest()] -= sign * s.length
	t.hosted[s.host][s.guest()] += sign * s.length
}

// rebalance flips hosts until every team's home games are within one of
// half. It takes the team furthest over and the one furthest under and flips
// a chain of series between them (flipPath): the teams in between each gain
// one home series and lose another, so only the two ends change.
func rebalance(teams int, ss []series, t *tally, opt Options) error {
	for range 10 * teams * teams {
		hi, lo := 0, 0
		for i := range teams {
			if t.diff[i] > t.diff[hi] {
				hi = i
			}
			if t.diff[i] < t.diff[lo] {
				lo = i
			}
		}
		if t.diff[hi] <= 2 && t.diff[lo] >= -2 {
			return nil
		}
		path := flipPath(ss, teams, hi, lo, t, opt)
		if path == nil {
			return errors.New("schedule: home and away cannot be balanced")
		}
		for _, k := range path {
			t.flip(ss, k)
		}
	}
	return errors.New("schedule: home and away did not settle")
}

// flipPath finds, breadth first, a shortest chain of series from team from to
// team to in which each team hosted the next, all of one length l that moves
// both ends towards balance. A series may be flipped only if its pair has not
// hosted it fewer times than the other side (so pairs do not drift apart) and
// if neither team's streaks get longer.
func flipPath(ss []series, teams, from, to int, tl *tally, opt Options) []int {
	var lengths []int
	for _, s := range ss {
		if !slices.Contains(lengths, s.length) {
			lengths = append(lengths, s.length)
		}
	}
	slices.Sort(lengths)
	for _, l := range lengths {
		if tl.diff[from]-2*l < -2 || tl.diff[to]+2*l > 2 {
			continue
		}
		via := make([]int, teams) // the series that first reached each team
		seen := make([]bool, teams)
		seen[from] = true
		queue := []int{from}
		for len(queue) > 0 && !seen[to] {
			t := queue[0]
			queue = queue[1:]
			for k, s := range ss {
				g := s.guest()
				if s.length != l || s.host != t || seen[g] {
					continue
				}
				if tl.hosted[t][g]-tl.hosted[g][t] < l || !flipKeepsStreaks(ss, k, opt) {
					continue
				}
				seen[g] = true
				via[g] = k
				queue = append(queue, g)
			}
		}
		if !seen[to] {
			continue
		}
		var path []int
		for t := to; t != from; t = ss[via[t]].host {
			path = append(path, via[t])
		}
		return path
	}
	return nil
}

// flipKeepsStreaks says whether flipping series k leaves both teams' longest
// road trip and home stand no further over the limits than they were.
func flipKeepsStreaks(ss []series, k int, opt Options) bool {
	for _, t := range []int{ss[k].a, ss[k].b} {
		if streakExcess(ss, t, k, opt) > streakExcess(ss, t, -1, opt) {
			return false
		}
	}
	return true
}

// streakExcess is how far team t's longest road trip and home stand run over
// the limits, with series flip (-1 for none) flipped.
func streakExcess(ss []series, t, flip int, opt Options) int {
	over, run := 0, 0 // run: > 0 home, < 0 away, in game-days
	for k, s := range ss {
		if s.a != t && s.b != t {
			continue
		}
		host := s.host
		if k == flip {
			host = s.guest()
		}
		days := s.length
		if host != t {
			days = -days
		}
		if run*days > 0 { // same kind of stretch as the last one
			run += days
		} else {
			run = days
		}
		over = max(over, run-opt.MaxHomeStand, -run-opt.MaxRoadTrip)
	}
	return over
}

// gamesOf writes the games of the series, sorted by (GameDay, Home).
func gamesOf(layout []slot, ss []series) []ScheduledGame {
	var out []ScheduledGame
	for k, s := range ss {
		for g := range s.length {
			out = append(out, ScheduledGame{
				GameDay: s.start + g, Away: layout[s.guest()].id, Home: layout[s.host].id,
				SeriesID: k + 1, GameInSeries: g + 1,
			})
		}
	}
	slices.SortFunc(out, func(a, b ScheduledGame) int {
		if a.GameDay != b.GameDay {
			return a.GameDay - b.GameDay
		}
		return strings.Compare(a.Home, b.Home)
	})
	return out
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
```

**The two passes.** The greedy pass walks the series in time order and gives the hosting to whichever team wants it more (`want`): behind on home games, away for a while, not hosting this opponent enough. It counts the streak limits first: a host choice that breaks `MaxHomeStand` or `MaxRoadTrip` loses to one that doesn't. It cannot see the end of the season, so some teams finish one or two series off an even split (typically several of the 30). `rebalance` fixes those without breaking anything else.

**`flipPath`, the interesting part.** Say team `A` has too many home games and team `C` too few. Flipping a single series that `A` hosted against `B` fixes `A` but breaks `B`, who now has an extra home game. But if `B` also hosted a series against `C`, and you flip that too, `B` loses one home series and gains one: net zero. A chain `A → B → ... → C` of "who hosted whom", all the same length, flips only the two ends. `flipPath` finds the shortest chain with a breadth-first search over teams.

- **`for k, s := range ss` copies each element.** `s` is a copy of `ss[k]`. In `homeAway` the line `s := &ss[k]` takes a *pointer* into the slice, so `s.host = j` changes the real series. See break-it exercise 6.
- **`tally` has pointer-receiver methods** (`func (t *tally) flip`) because it changes `t`, and it is passed as `*tally` so the greedy pass and `rebalance` share one set of counts. `count(s, sign)` adds or removes a series, so `flip` is "remove, change host, add".
- **`switch` with no value** is a chain of `if`/`else if` where the first true case wins. The three cases are "one choice breaks fewer streak limits", "the other team wants it more", and "equal: flip a coin".
- **`tooLong`** returns `(bad int)`, a named result. It is declared `bad` and `return bad` returns it. Named results are fine in a short closure and a poor idea in long functions.
- **BFS with a slice queue.** `queue = queue[1:]` pops the front. It is O(1) and the slice never reallocates for this, though it keeps the backing array alive until the loop ends. `via[g]` remembers which series first reached team `g`, so the path is rebuilt backwards from `to`.
- **`flipKeepsStreaks`** only allows a flip if neither team's longest road trip or home stand grows past the limit. `streakExcess` recomputes a team's streaks over its series in time order (the slice is in time order), with series `flip` flipped. Teams have 54 series, so it is cheap.
- **A flip is only allowed if the pair leads** (`hosted[t][g] - hosted[g][t] >= l`): the pair has not hosted fewer series than the other side, so rebalancing never makes a pair *less* even.
- **`gamesOf`** sorts with `slices.SortFunc` and `strings.Compare` for the string tie-break. The sort is the story's required output order, `(GameDay, Home)`, and it is total (a team hosts at most once a day), so the result does not depend on the sort being stable.
- **Pair balance is best effort.** The `want` function leans towards the team that hosted the pair less often, and `flipPath` never makes a pair worse, but the streak limits and each team's own total come first. After a season the widest pair gap is usually 9 games (6 to 12). The story asked for "±1"; see the deviations.

> **Key takeaways: home and away**
> - `range` gives copies; use `&ss[k]` or `ss[k].field = ...` to change the slice.
> - A chain of flips that cancels at every middle node is a classic way to repair a balance without a solver.
> - Put the hard rule first and the soft preference after it in a `switch`.
> - A struct with pointer-receiver methods lets two functions share and update one set of counts.

---

## Step 7: the hard constraints (`validate.go`)

`Validate` looks only at the games, so it checks any schedule, including a corrupted one in a test. It returns **every** violation (not the first), so a test can see all of them.

```go
package schedule

import (
	"fmt"
	"maps"
	"slices"

	"baseball-sim/internal/league"
)

// Violation kinds: the hard constraints Validate checks.
const (
	KindUnknownTeam  = "unknown-team"  // a team that is not in the league
	KindSelfPlay     = "self-play"     // a team playing itself
	KindGameDay      = "game-day"      // a game-day outside 1..GameDays
	KindDoubleBooked = "double-booked" // a team in two games of one game-day
	KindGamesPerDay  = "games-per-day" // the wrong number of games in a game-day
	KindGamesPerTeam = "games-per-team"
	KindHomeBalance  = "home-balance" // home games not within one of half
	KindSeries       = "series"       // a series that is not one pair, one host, consecutive days
	KindSeriesLength = "series-length"
	KindTotal        = "total" // the wrong number of games overall
)

// Violation is one broken hard constraint.
type Violation struct {
	Kind   string
	Team   TeamID // when it is about one team
	Day    int    // when it is about one game-day
	Detail string
}

// A misspelled String would still compile and print the raw struct.
var _ fmt.Stringer = Violation{}

func (v Violation) String() string {
	s := v.Kind
	if v.Team != "" {
		s += " " + v.Team
	}
	if v.Day != 0 {
		s += fmt.Sprintf(" day %d", v.Day)
	}
	return s + ": " + v.Detail
}

// teamDay is one team on one game-day.
type teamDay struct {
	team TeamID
	day  int
}

// Validate checks the hard constraints of a schedule against the config and
// the league, and returns every violation (none: it is valid). It looks only
// at the games, so it also checks schedules from elsewhere.
func Validate(sch Schedule, cfg league.SeasonConfig, s league.Structure) []Violation {
	var out []Violation
	add := func(kind string, team TeamID, day int, format string, args ...any) {
		out = append(out, Violation{kind, team, day, fmt.Sprintf(format, args...)})
	}
	teams := map[TeamID]bool{}
	for _, t := range s.Teams() {
		teams[t] = true
	}
	if sch.GameDays != cfg.GameDays() {
		add(KindGameDay, "", 0, "%d game-days, want %d", sch.GameDays, cfg.GameDays())
	}
	if len(sch.Games) != cfg.TotalGames() {
		add(KindTotal, "", 0, "%d games, want %d", len(sch.Games), cfg.TotalGames())
	}
	played := map[TeamID]int{}
	home := map[TeamID]int{}
	booked := map[teamDay]bool{}
	perDay := map[int]int{}
	type seriesInfo struct {
		home, away TeamID
		days       []int
		nums       []int
	}
	series := map[int]*seriesInfo{}
	for _, g := range sch.Games {
		bad := false
		for _, t := range []TeamID{g.Home, g.Away} {
			if !teams[t] {
				add(KindUnknownTeam, t, g.GameDay, "not in the league")
				bad = true
			}
		}
		if g.Home == g.Away {
			add(KindSelfPlay, g.Home, g.GameDay, "plays itself")
			bad = true
		}
		if g.GameDay < 1 || g.GameDay > sch.GameDays {
			add(KindGameDay, "", g.GameDay, "outside 1..%d", sch.GameDays)
			bad = true
		}
		if bad {
			continue
		}
		perDay[g.GameDay]++
		for _, t := range []TeamID{g.Home, g.Away} {
			key := teamDay{t, g.GameDay}
			if booked[key] {
				add(KindDoubleBooked, t, g.GameDay, "plays twice")
			}
			booked[key] = true
			played[t]++
		}
		home[g.Home]++
		si := series[g.SeriesID]
		if si == nil {
			si = &seriesInfo{home: g.Home, away: g.Away}
			series[g.SeriesID] = si
		}
		if si.home != g.Home || si.away != g.Away {
			add(KindSeries, g.Home, g.GameDay, "series %d changes teams or host", g.SeriesID)
		}
		si.days = append(si.days, g.GameDay)
		si.nums = append(si.nums, g.GameInSeries)
	}
	for d := 1; d <= sch.GameDays; d++ {
		if want := cfg.Teams / 2; perDay[d] != want {
			add(KindGamesPerDay, "", d, "%d games, want %d", perDay[d], want)
		}
	}
	for _, t := range s.Teams() {
		if played[t] != cfg.GamesPerTeam {
			add(KindGamesPerTeam, t, 0, "plays %d games, want %d", played[t], cfg.GamesPerTeam)
		}
		// within one game of half: |home - G/2| <= 1, in whole numbers
		if abs(2*home[t]-cfg.GamesPerTeam) > 2 {
			add(KindHomeBalance, t, 0, "%d home games of %d", home[t], cfg.GamesPerTeam)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(series)) {
		si := series[id]
		slices.Sort(si.days)
		slices.Sort(si.nums)
		if n := len(si.days); n < cfg.SeriesLength[0] || n > cfg.SeriesLength[1] {
			add(KindSeriesLength, si.home, si.days[0], "series %d has %d games, want %d to %d", id, n, cfg.SeriesLength[0], cfg.SeriesLength[1])
		}
		for k, d := range si.days {
			if d != si.days[0]+k || si.nums[k] != k+1 {
				add(KindSeries, si.home, si.days[0], "series %d is not on consecutive game-days, numbered from 1", id)
				break
			}
		}
	}
	return out
}
```

- **`var _ fmt.Stringer = Violation{}`** is a compile-time check. `String()` is only used through the `fmt.Stringer` interface by `%s`, so a typo (`Strin`) compiles and prints a raw struct. The line turns that into a build error at the right place (break-it exercise 6). Same idea as the E1.2 guide, Step 1.
- **Kinds are `const` strings,** so a test can say "I expect a `KindDoubleBooked` violation" without matching message text.
- **`add := func(kind string, team TeamID, day int, format string, args ...any)`** is a closure over `out` with a variadic `...any` tail, like Python's `*args`. It saves repeating `out = append(out, Violation{...})`.
- **`map[teamDay]bool`**: a struct of comparable fields is a valid map key, the Go replacement for a Python tuple key. (`[2]any` would also work and loses the field names.)
- **The home balance check is `abs(2*home - G) > 2`.** "Within 1 of half" means `|home - G/2| <= 1`, and multiplying by two keeps it in integers even when `G` is odd.
- **Series checks.** Games sharing a `SeriesID` must keep the same home and away team, be numbered `1..n` and sit on consecutive days. They are sorted first, because the games arrive sorted by day, not by series.
- **`slices.Sorted(maps.Keys(series))`** walks the series in ID order so the violations come out in the same order every run.

> **Key takeaways: validation**
> - Validate from the output alone; then it also guards schedules built any other way.
> - Return all violations, and make the kinds constants.
> - A compile-time `var _ Interface = T{}` guards methods that exist only for an interface.

---

## Step 8: the soft constraints, measured (`report.go`)

`Report` measures what `Validate` does not forbid: how long the road trips are, how the matchups came out, how many attempts it took. It is built from the games alone.

```go
package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"baseball-sim/internal/league"
)

// Range is the fewest and most of something.
type Range struct{ Min, Max int }

// Report measures a schedule: the soft constraints (how long the road trips
// are, whether the same teams meet twice in a row) and the shape of the
// matchups. The code that creates a season logs it.
type Report struct {
	Attempts int // attempts it took (1 is the first seed)
	Games    int
	GameDays int

	Teams            []TeamStats // one per team, in league order
	Home             Range       // team home games
	LongestRoadTrip  int         // consecutive away game-days, any team
	LongestHomeStand int
	LongestOffRun    int // consecutive off game-days (odd-sized leagues), any team
	MaxPairHomeGap   int // most a pair's home games differ, either way round
	BackToBackSeries int // times a team meets the same opponent in two series in a row
	SeriesByLength   map[int]int
	Division         Range // games per pair, by how the two teams are related
	League           Range
	Interleague      Range
}

// TeamStats is how one team's season looks.
type TeamStats struct {
	Team             TeamID
	Games, Home      int
	LongestRoadTrip  int // consecutive away game-days
	LongestHomeStand int
	LongestOffRun    int // consecutive off game-days (odd-sized leagues)
}

var _ fmt.Stringer = Report{}

// String lists the report, one line per measure.
func (r Report) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "games %d over %d game-days (attempt %d)\n", r.Games, r.GameDays, r.Attempts)
	fmt.Fprintf(&b, "home games per team %d to %d\n", r.Home.Min, r.Home.Max)
	fmt.Fprintf(&b, "longest road trip %d days, longest home stand %d days, longest off run %d days\n", r.LongestRoadTrip, r.LongestHomeStand, r.LongestOffRun)
	fmt.Fprintf(&b, "same opponent in back-to-back series %d, widest pair home gap %d games\n", r.BackToBackSeries, r.MaxPairHomeGap)
	b.WriteString("series by length:")
	for _, l := range slices.Sorted(maps.Keys(r.SeriesByLength)) {
		fmt.Fprintf(&b, " %d×%d", r.SeriesByLength[l], l)
	}
	fmt.Fprintf(&b, "\ngames per pair: division %d to %d, league %d to %d, interleague %d to %d", r.Division.Min, r.Division.Max, r.League.Min, r.League.Max, r.Interleague.Min, r.Interleague.Max)
	return b.String()
}

// stretch is what one team does on one game-day: off, or a game.
type stretch struct {
	played bool
	opp    int
	home   bool
	series int
}

// measure fills in the report from the games alone.
func measure(sch Schedule, s league.Structure) Report {
	layout := layoutOf(s, false)
	index := map[TeamID]int{}
	for i, t := range layout {
		index[t.id] = i
	}
	n := len(layout)
	days := make([][]stretch, n) // days[team][day-1]
	for i := range days {
		days[i] = make([]stretch, sch.GameDays)
	}
	pair := make([][]int, n) // games between two teams
	hosted := make([][]int, n)
	for i := range n {
		pair[i], hosted[i] = make([]int, n), make([]int, n)
	}
	seriesLen := map[int]int{}
	for _, g := range sch.Games {
		h, a := index[g.Home], index[g.Away]
		days[h][g.GameDay-1] = stretch{true, a, true, g.SeriesID}
		days[a][g.GameDay-1] = stretch{true, h, false, g.SeriesID}
		pair[h][a]++
		pair[a][h]++
		hosted[h][a]++
		seriesLen[g.SeriesID]++
	}
	r := Report{Games: len(sch.Games), GameDays: sch.GameDays, SeriesByLength: map[int]int{}}
	for _, l := range seriesLen {
		r.SeriesByLength[l]++
	}
	r.Home = Range{Min: 1 << 30}
	for t := range n {
		ts := TeamStats{Team: layout[t].id}
		var run, last int // run of the same kind: 1 home, -1 away, 0 off
		prev, prevSeries := -1, 0
		for _, d := range days[t] {
			kind := 0
			switch {
			case d.played && d.home:
				kind, ts.Home = 1, ts.Home+1
			case d.played:
				kind = -1
			}
			if d.played {
				ts.Games++
			}
			if kind == last {
				run++
			} else {
				last, run = kind, 1
			}
			switch kind {
			case 1:
				ts.LongestHomeStand = max(ts.LongestHomeStand, run)
			case -1:
				ts.LongestRoadTrip = max(ts.LongestRoadTrip, run)
			default:
				ts.LongestOffRun = max(ts.LongestOffRun, run)
			}
			if d.played && d.series != prevSeries {
				if prev == d.opp {
					r.BackToBackSeries++
				}
				prev, prevSeries = d.opp, d.series
			}
		}
		r.Teams = append(r.Teams, ts)
		r.Home.Min, r.Home.Max = min(r.Home.Min, ts.Home), max(r.Home.Max, ts.Home)
		r.LongestRoadTrip = max(r.LongestRoadTrip, ts.LongestRoadTrip)
		r.LongestHomeStand = max(r.LongestHomeStand, ts.LongestHomeStand)
		r.LongestOffRun = max(r.LongestOffRun, ts.LongestOffRun)
	}
	first := [3]bool{true, true, true}
	for i := range n {
		for j := i + 1; j < n; j++ {
			r.MaxPairHomeGap = max(r.MaxPairHomeGap, abs(hosted[i][j]-hosted[j][i]))
			kind, rg := 2, &r.Interleague
			switch {
			case layout[i].division == layout[j].division:
				kind, rg = 0, &r.Division
			case layout[i].league == layout[j].league:
				kind, rg = 1, &r.League
			}
			if first[kind] {
				*rg, first[kind] = Range{pair[i][j], pair[i][j]}, false
			}
			rg.Min, rg.Max = min(rg.Min, pair[i][j]), max(rg.Max, pair[i][j])
		}
	}
	return r
}
```

- **`measure`** lays every team out as a row of `stretch` values, one per game-day (`days[team][day-1]`), and then everything is a scan along a row: longest run of home days, away days or off days; times a team meets the same opponent in consecutive series.
- **A "run" counter that works for three kinds of day** (`kind` 1, -1 or 0): if the kind equals the previous one, the run grows; otherwise it restarts at 1. The same code measures home stands, road trips and off runs.
- **`Range{Min, Max}`** starts at `1 << 30` for the minimum, so the first value always replaces it. `first[kind]` handles the three pair kinds: the first pair seen sets both ends.
- **`String()`** formats the report. It uses `slices.Sorted(maps.Keys(...))` for the series lengths so the text is the same every time.
- **Compile-time check again.** `var _ fmt.Stringer = Report{}`, for the same reason as in Step 7.
- **`TeamStats` per team** is what `simcli schedule` prints as a table.

> **Key takeaways: reports**
> - A report measured *from the output* never lies about the algorithm that made it.
> - One run-length loop can measure three things if the "kind" is the variable.
> - A min/max that starts at `1<<30` (or a `first` flag) avoids a special case for the first element.

---

## Step 9: `Generate` (`generate.go`)

The pipeline, with the retries. This is where the pieces are called in order.

```go
package schedule

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/league"
)

// Generate builds the schedule for cfg and the league s with the default
// options. See GenerateWith.
func Generate(cfg league.SeasonConfig, s league.Structure) (Schedule, Report, error) {
	return GenerateWith(cfg, s, Options{})
}

// GenerateWith builds the schedule. Each attempt draws from streams seeded by
// hash(seasonSeed, "schedule", attempt): the first attempt that passes
// Validate wins, so the result still depends only on the inputs. It fails
// loudly after MaxAttempts.
func GenerateWith(cfg league.SeasonConfig, s league.Structure, opt Options) (Schedule, Report, error) {
	opt = opt.withDefaults()
	if err := cfg.Validate(); err != nil {
		return Schedule{}, Report{}, fmt.Errorf("schedule: invalid config: %w", err)
	}
	if err := s.Check(cfg); err != nil {
		return Schedule{}, Report{}, fmt.Errorf("schedule: %w", err)
	}
	odd := cfg.Teams%2 == 1
	days := cfg.GameDays()
	if odd && days*(cfg.Teams-1) != cfg.Teams*cfg.GamesPerTeam {
		return Schedule{}, Report{}, fmt.Errorf("schedule: with %d teams exactly one team sits out each game-day only if gamesPerTeam (%d) is a multiple of %d", cfg.Teams, cfg.GamesPerTeam, cfg.Teams-1)
	}
	layout := layoutOf(s, odd)
	plan, err := lengthPlan(cfg, odd)
	if err != nil {
		return Schedule{}, Report{}, err
	}
	// The first attempt with no hard violation and no streak over the limits
	// wins. If every attempt has some streak over, the one with the least
	// excess is returned (the report says so): the streak limits are soft.
	var (
		best     Schedule
		bestRep  Report
		bestOver = -1
		last     error
	)
	for attempt := range opt.MaxAttempts {
		seed := rng.Hash64(uint64(cfg.Seed), "schedule", strconv.Itoa(attempt))
		sch, rep, err := build(cfg, s, layout, plan, opt, rng.New(seed))
		if err == nil {
			if v := Validate(sch, cfg, s); len(v) > 0 {
				err = fmt.Errorf("attempt broke a hard constraint: %s", v[0])
			}
		}
		if err != nil {
			last = err
			continue
		}
		rep.Attempts = attempt + 1
		over := max(rep.LongestRoadTrip-opt.MaxRoadTrip, 0) + max(rep.LongestHomeStand-opt.MaxHomeStand, 0) + rep.BackToBackSeries
		if over == 0 {
			return sch, rep, nil
		}
		if bestOver < 0 || over < bestOver {
			best, bestRep, bestOver = sch, rep, over
		}
	}
	if bestOver >= 0 {
		return best, bestRep, nil
	}
	return Schedule{}, Report{}, fmt.Errorf("schedule: no schedule found in %d attempts: %w", opt.MaxAttempts, last)
}

// lengthPlan says how many blocks of each length the season has. With an odd
// number of teams every block has one team sitting out, and every team must
// sit out the same number of blocks of each length. So each length is used a
// multiple of n times: the plan is made for one team's share of the
// game-days, then multiplied by n.
func lengthPlan(cfg league.SeasonConfig, odd bool) (map[int]int, error) {
	lo, hi := cfg.SeriesLength[0], cfg.SeriesLength[1]
	if !odd {
		return planLengths(cfg.GameDays(), lo, hi, preferredSeries)
	}
	if cfg.GameDays()%cfg.Teams != 0 {
		return nil, fmt.Errorf("schedule: %d game-days cannot be shared evenly by %d teams", cfg.GameDays(), cfg.Teams)
	}
	per := cfg.GameDays() / cfg.Teams // each team's share of the game-days
	// Short off stretches if the game-days can be split that way.
	counts, err := planLengths(per, lo, min(hi, maxOffRun), preferredSeries)
	if err != nil {
		if counts, err = planLengths(per, lo, hi, preferredSeries); err != nil {
			return nil, err
		}
	}
	for l := range counts {
		counts[l] *= cfg.Teams
	}
	return counts, nil
}

// build makes one attempt at a schedule.
func build(cfg league.SeasonConfig, s league.Structure, layout []slot, plan map[int]int, opt Options, src *rng.RNG) (Schedule, Report, error) {
	ow := [3]float64{cfg.OpponentWeights.Division, cfg.OpponentWeights.League, cfg.OpponentWeights.Interleague}
	w := weights(layout, ow)
	var blocks []block
	for _, l := range slices.Sorted(maps.Keys(plan)) { // sorted: map order is random
		a, err := allocate(ideal(w, plan[l]), plan[l], src.Stream("allocate"))
		if err != nil {
			return Schedule{}, Report{}, err
		}
		matchings, err := decompose(a, plan[l], src.Stream("decompose"))
		if err != nil {
			return Schedule{}, Report{}, err
		}
		for _, m := range matchings {
			blocks = append(blocks, block{length: l, partner: m})
		}
	}
	blocks, ok := order(blocks, src.Stream("order"))
	if !ok {
		return Schedule{}, Report{}, errors.New("schedule: could not order the blocks without repeats")
	}
	ss := seriesOf(layout, blocks)
	if err := homeAway(len(layout), ss, opt, src.Stream("homeaway")); err != nil {
		return Schedule{}, Report{}, err
	}
	sch := Schedule{Games: gamesOf(layout, ss), GameDays: cfg.GameDays()}
	return sch, measure(sch, s), nil
}
```

- **Derived seeds.** `rng.Hash64(seed, "schedule", attempt)` mixes the season seed with a label and the attempt number. `rng.New` then hands out one *named stream* per stage (`"allocate"`, `"decompose"`, `"order"`, `"homeaway"`). Streams are independent: if a later stage draws more or fewer numbers, an earlier stage's numbers don't move. That keeps a change to home/away from reshuffling who plays whom.
- **`slices.Sorted(maps.Keys(plan))`** is the fix for Step 2's map. See break-it exercise 1: the default league has one series length, so it passes without it. The dev league has two.
- **The attempt loop.** Each attempt builds a whole schedule, runs `Validate`, and measures the soft constraints. The first attempt with no hard violation and no streak over the limits wins. If every attempt has some streak over the limit, the one with least excess is returned and the report says so, because those limits are soft. If no attempt is even valid, `Generate` returns an error that says why the last one failed.
- **Retries have a cost.** `Report.Attempts` shows how many it took. For the default league about 9 in 10 seeds pass on the first attempt, and none of 300 needed more than 6. Break-it exercise 2 shows why you should watch this number: retries hide a weaker algorithm.
- **Odd leagues.** With an odd number of teams, `GameDays()` is `ceil(total / floor(n/2))`. Exactly one team sits out each day only if that division is exact, which needs `gamesPerTeam` to be a multiple of `teams - 1`; otherwise `Generate` returns an error that says so. `lengthPlan` plans one team's share of the days with short off stretches (series of 2, up to `maxOffRun`) if that adds up, and otherwise with any length. Then each length's count is multiplied by `n`, so every team sits out equally often.
- **`errors.New`, `fmt.Errorf("...: %w", err)`.** `%w` wraps the cause so callers can still use `errors.Is`/`errors.As`.

> **Key takeaways: the pipeline**
> - Seed per stage with named streams so stages don't disturb each other.
> - Bounded, deterministic retries beat unbounded loops; surface the attempt count.
> - Treat hard constraints as "reject the attempt" and soft ones as "keep the best".

---

## Step 10: `simcli schedule` (`cmd/simcli/`)

In `cmd/simcli/main.go` add the command to the doc comment, the usage text and the `switch`:

```go
//	simcli schedule --seed 7             a season's schedule and how it measures (E11.2)
```

```go
  schedule   generate a season schedule and report on it
```

```go
	case "schedule":
		cmd = cmdSchedule
```

Then create `cmd/simcli/schedule.go`:

```go
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"baseball-sim/internal/config"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
)

// cmdSchedule generates a season's schedule in memory (E11.2): no database,
// teams named T01, T02, ... laid out as the config says.
func cmdSchedule(_ context.Context, _ config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("schedule", stderr)
	configPath := fs.String("config", "", "season config YAML, giving what it changes from config/season.default.yaml")
	seed := fs.Uint64("seed", 0, "season seed (default: the config's)")
	list := fs.Bool("games", false, "also list every game")
	if err := parse(fs, args); err != nil {
		return err
	}
	seedGiven := false
	fs.Visit(func(f *flag.Flag) { seedGiven = seedGiven || f.Name == "seed" })

	sc := league.Default()
	if *configPath != "" {
		raw, err := os.ReadFile(*configPath)
		if err != nil {
			return err
		}
		if sc, err = sc.Merge(raw); err != nil {
			return usageError{err.Error()}
		}
	}
	if seedGiven {
		sc.Seed = league.Seed(*seed)
	}
	if err := sc.Validate(); err != nil {
		return usageError{err.Error()}
	}

	width := len(strconv.Itoa(sc.Teams))
	ids := make([]string, sc.Teams)
	for i := range ids {
		ids[i] = fmt.Sprintf("T%0*d", width, i+1)
	}
	layout, err := league.Assign(ids, sc)
	if err != nil {
		return err
	}
	sch, rep, err := schedule.Generate(sc, layout)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "%s: %d teams, %d games each, %d games over %d game-days, seed %d\n", sc.Name, sc.Teams, sc.GamesPerTeam, len(sch.Games), sch.GameDays, sc.Seed)
	fmt.Fprintf(stdout, "schedule hash %s\n%s\n\n", sch.Hash(), rep)
	fmt.Fprintf(stdout, "%-*s  games  home  away  road trip  home stand  off\n", width+1, "team")
	for _, ts := range rep.Teams {
		fmt.Fprintf(stdout, "%-*s  %5d  %4d  %4d  %9d  %10d  %3d\n", width+1, ts.Team, ts.Games, ts.Home, ts.Games-ts.Home, ts.LongestRoadTrip, ts.LongestHomeStand, ts.LongestOffRun)
	}
	if *list {
		fmt.Fprintln(stdout)
		for _, g := range sch.Games {
			fmt.Fprintf(stdout, "day %3d  %s @ %s  series %d game %d\n", g.GameDay, g.Away, g.Home, g.SeriesID, g.GameInSeries)
		}
	}
	return nil
}
```

- **No database.** The teams are `T01`, `T02`, ... and `league.Assign` lays them out as the config says, the same function the seed command's tests use.
- **`--config` gives only what changes.** `league.Default().Merge(raw)` is E11.1's merge: a file with just `teams: 12` works, and unknown keys are errors.
- **Was `--seed` given?** `flag` has no "was it set" for a plain value, and `0` is a valid seed, so `fs.Visit` (which walks only the flags that were set) answers it.
- **Exit codes follow the other commands:** a bad config is a `usageError` (exit 2), a missing file is a plain error (exit 1).
- **The table uses `%-*s`**, where `*` takes the width from the argument list, so the column fits the longest team ID.

Run it:

```sh
go run ./cmd/simcli schedule --seed 7
go run ./cmd/simcli schedule --config config/season.dev.yaml --games
```

> **Key takeaways: the command**
> - `flag.FlagSet.Visit` tells you which flags were actually set.
> - A command in `cmd/` may do I/O (`os.ReadFile`) so the package it calls doesn't have to.

---

## Step 11: tests

The helpers build a resized config and a structure, and fail the test on any violation. Create `internal/league/schedule/helpers_test.go`:

```go
package schedule

import (
	"fmt"
	"testing"
	"time"

	"baseball-sim/internal/league"
)

// testConfig is the default season resized to teams × leagues × divisions
// and games per team, with a season long enough for its game-days.
func testConfig(t testing.TB, teams, leagues, divisions, games int) league.SeasonConfig {
	t.Helper()
	c := league.Default()
	c.Teams, c.Leagues, c.DivisionsPerLeague, c.GamesPerTeam = teams, leagues, divisions, games
	c.SeasonDuration = league.Duration(time.Duration(c.GameDays()+6) * c.SlotLength.D())
	if err := c.Validate(); err != nil {
		t.Fatalf("test config %d×%d: %v", teams, games, err)
	}
	return c
}

// testStructure lays out teams T01, T02, ... as the config says.
func testStructure(t testing.TB, cfg league.SeasonConfig) league.Structure {
	t.Helper()
	ids := make([]string, cfg.Teams)
	for i := range ids {
		ids[i] = fmt.Sprintf("T%02d", i+1)
	}
	s, err := league.Assign(ids, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// generate runs Generate and fails the test on an error or a violation.
func generate(t testing.TB, cfg league.SeasonConfig) (Schedule, Report, league.Structure) {
	t.Helper()
	s := testStructure(t, cfg)
	sch, rep, err := Generate(cfg, s)
	if err != nil {
		t.Fatalf("seed %d: %v", cfg.Seed, err)
	}
	if v := Validate(sch, cfg, s); len(v) > 0 {
		t.Fatalf("seed %d: %d violations, first: %s", cfg.Seed, len(v), v[0])
	}
	return sch, rep, s
}
```

`allocate_test.go` covers the planner, the allocation and the decomposition on their own, so a failure there points at one stage:

```go
package schedule

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// thirtyTeams is the default league's layout: 2 leagues × 3 divisions × 5.
func thirtyTeams() []slot {
	var out []slot
	for l := range 2 {
		for d := range 3 {
			for range 5 {
				out = append(out, slot{league: fmt.Sprint(l), division: fmt.Sprint(l, "-", d)})
			}
		}
	}
	return out
}

func TestPlanLengths(t *testing.T) {
	tests := []struct {
		name          string
		total, lo, hi int
		want          map[int]int // nil: an error
	}{
		{"all threes", 162, 2, 4, map[int]int{3: 54}},
		{"a two to fill", 20, 2, 4, map[int]int{3: 6, 2: 1}},
		{"threes and fours", 7, 3, 4, map[int]int{3: 1, 4: 1}},
		{"nothing fits", 5, 3, 4, nil},
		{"prefer is clamped into the range", 12, 4, 6, map[int]int{4: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := planLengths(tt.total, tt.lo, tt.hi, 3)
			if tt.want == nil {
				if err == nil {
					t.Fatalf("got %v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			sum := 0
			for l, n := range got {
				sum += l * n
			}
			if sum != tt.total || fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("got %v (%d days), want %v (%d days)", got, sum, tt.want, tt.total)
			}
		})
	}
}

func TestAllocate(t *testing.T) {
	layout := thirtyTeams()
	w := weights(layout, [3]float64{4, 2, 1})
	x := ideal(w, 54)
	for i := range x {
		var sum float64
		for _, v := range x[i] {
			sum += v
		}
		if sum < 53.999 || sum > 54.001 {
			t.Fatalf("ideal row %d sums to %v, want 54", i, sum)
		}
	}
	for seed := uint64(1); seed <= 20; seed++ {
		a, err := allocate(x, 54, rand.New(rand.NewPCG(seed, 0)))
		if err != nil {
			t.Fatal(err)
		}
		for i := range a {
			sum := 0
			for j := range a[i] {
				sum += a[i][j]
				if a[i][j] != a[j][i] {
					t.Fatalf("seed %d: a[%d][%d] = %d but a[%d][%d] = %d", seed, i, j, a[i][j], j, i, a[j][i])
				}
			}
			if sum != 54 || a[i][i] != 0 {
				t.Fatalf("seed %d: row %d sums to %d (diagonal %d), want 54", seed, i, sum, a[i][i])
			}
		}
		// team 0's rivals are 1-4, its league 5-14, the other league 15-29
		if lo, hi := slices.Min(a[0][1:5]), slices.Max(a[0][5:15]); lo < hi {
			t.Errorf("seed %d: a division rival met %d times, a league team %d", seed, lo, hi)
		}
		if lo, hi := slices.Min(a[0][5:15]), slices.Max(a[0][15:]); lo < hi {
			t.Errorf("seed %d: a league team met %d times, an interleague team %d", seed, lo, hi)
		}
	}
}

func TestDecompose(t *testing.T) {
	layout := thirtyTeams()
	x := ideal(weights(layout, [3]float64{4, 2, 1}), 54)
	for seed := uint64(1); seed <= 20; seed++ {
		r := rand.New(rand.NewPCG(seed, 1))
		a, err := allocate(x, 54, r)
		if err != nil {
			t.Fatal(err)
		}
		ms, err := decompose(a, 54, r)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if len(ms) != 54 {
			t.Fatalf("seed %d: %d matchings, want 54", seed, len(ms))
		}
		meet := make([][]int, len(a))
		for i := range meet {
			meet[i] = make([]int, len(a))
		}
		for k, m := range ms {
			for i, j := range m {
				if j < 0 || j == i || m[j] != i {
					t.Fatalf("seed %d: matching %d is not a perfect matching at team %d", seed, k, i)
				}
				meet[i][j]++
			}
		}
		if fmt.Sprint(meet) != fmt.Sprint(a) {
			t.Fatalf("seed %d: the matchings do not add up to the allocation", seed)
		}
	}
}

func TestDecomposeGivesUpOnAnOddCycle(t *testing.T) {
	// A triangle of teams plus a fourth that meets nobody cannot be matched.
	a := [][]int{{0, 1, 1, 0}, {1, 0, 1, 0}, {1, 1, 0, 0}, {0, 0, 0, 0}}
	if _, err := decompose(a, 2, rand.New(rand.NewPCG(1, 1))); err == nil {
		t.Fatal("want an error")
	}
}
```

`schedule_test.go` is the acceptance suite: the default season, many configs and seeds, pair ordering, odd leagues, determinism, the golden file, soft limits, refusals and the benchmark:

```go
package schedule

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseball-sim/internal/league"
)

var update = flag.Bool("update", false, "rewrite testdata/dev.seed1.golden")

func TestDefaultSeason(t *testing.T) {
	cfg := league.Default()
	sch, rep, s := generate(t, cfg)
	if len(sch.Games) != 2430 || sch.GameDays != 162 {
		t.Fatalf("%d games over %d game-days, want 2430 over 162", len(sch.Games), sch.GameDays)
	}
	perDay := map[int]int{}
	played, home := map[string]int{}, map[string]int{}
	for _, g := range sch.Games {
		perDay[g.GameDay]++
		played[g.Home]++
		played[g.Away]++
		home[g.Home]++
	}
	for d := 1; d <= 162; d++ {
		if perDay[d] != 15 {
			t.Fatalf("game-day %d has %d games, want 15", d, perDay[d])
		}
	}
	for _, id := range s.Teams() {
		if played[id] != 162 || home[id] != 81 {
			t.Errorf("%s plays %d games, %d at home; want 162 and 81", id, played[id], home[id])
		}
	}
	// the soft constraints: the report lists the values
	if rep.LongestRoadTrip > 10 || rep.LongestHomeStand > 10 || rep.BackToBackSeries != 0 {
		t.Errorf("road trip %d, home stand %d, back to back %d", rep.LongestRoadTrip, rep.LongestHomeStand, rep.BackToBackSeries)
	}
	// 12 or more against a division rival, 6 or more against the rest of the
	// league, 3 or more across leagues: ordered, as the weights are
	if rep.Division.Min < rep.League.Max || rep.League.Min < rep.Interleague.Max {
		t.Errorf("pair games not ordered: division %v, league %v, interleague %v", rep.Division, rep.League, rep.Interleague)
	}
	t.Logf("\n%s", rep)
}

func TestSeasonsAcrossConfigs(t *testing.T) {
	tests := []struct {
		name                        string
		teams, leagues, divs, games int
		seeds                       int
	}{
		{"default 30×162", 30, 2, 3, 162, 10},
		{"dev 6×20", 6, 2, 1, 20, 60},
		{"12×60", 12, 2, 2, 60, 40},
		{"4×10 one division", 4, 1, 1, 10, 40},
		{"10×30", 10, 2, 1, 30, 40},
		{"odd 5×16", 5, 1, 1, 16, 40},
		{"odd 7×12", 7, 1, 1, 12, 40},
		{"odd 9×16", 9, 1, 1, 16, 40},
		{"odd 5×20 (an off stretch of three)", 5, 1, 1, 20, 40},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig(t, tt.teams, tt.leagues, tt.divs, tt.games)
			for seed := 1; seed <= tt.seeds; seed++ {
				cfg.Seed = league.Seed(seed)
				sch, rep, _ := generate(t, cfg)
				lo, hi := rep.Home.Min, rep.Home.Max
				if 2*lo < tt.games-2 || 2*hi > tt.games+2 {
					t.Fatalf("seed %d: home games %d to %d of %d", seed, lo, hi, tt.games)
				}
				if rep.LongestRoadTrip > 10 || rep.LongestHomeStand > 10 || rep.BackToBackSeries != 0 {
					t.Fatalf("seed %d: road trip %d, home stand %d, back to back %d", seed, rep.LongestRoadTrip, rep.LongestHomeStand, rep.BackToBackSeries)
				}
				if len(sch.Games) != cfg.TotalGames() {
					t.Fatalf("seed %d: %d games, want %d", seed, len(sch.Games), cfg.TotalGames())
				}
			}
		})
	}
}

// meanGames is the average number of games per pair of the kind (division,
// league or interleague), over all pairs.
func meanGames(sch Schedule, s league.Structure) (div, lg, inter float64) {
	type pair struct{ a, b string }
	games := map[pair]int{}
	for _, g := range sch.Games {
		a, b := g.Home, g.Away
		if a > b {
			a, b = b, a
		}
		games[pair{a, b}]++
	}
	leagueOf := map[string]string{}
	divOf := map[string]string{}
	for _, l := range s.Leagues {
		for _, d := range l.Divisions {
			for _, t := range d.Teams {
				leagueOf[t], divOf[t] = l.ID, d.ID
			}
		}
	}
	var sum, count [3]int
	teams := s.Teams()
	for i, a := range teams {
		for _, b := range teams[i+1:] {
			k := 2
			switch {
			case divOf[a] == divOf[b]:
				k = 0
			case leagueOf[a] == leagueOf[b]:
				k = 1
			}
			p := pair{min(a, b), max(a, b)}
			sum[k] += games[p]
			count[k]++
		}
	}
	mean := func(k int) float64 {
		if count[k] == 0 {
			return -1
		}
		return float64(sum[k]) / float64(count[k])
	}
	return mean(0), mean(1), mean(2)
}

func TestDivisionRivalsMeetMost(t *testing.T) {
	for _, cfg := range []league.SeasonConfig{league.Default(), league.Dev(), testConfig(t, 12, 2, 2, 60)} {
		sch, _, s := generate(t, cfg)
		div, lg, inter := meanGames(sch, s)
		t.Logf("%d teams: division %.1f, league %.1f, interleague %.1f games per pair", cfg.Teams, div, lg, inter)
		if lg >= 0 && div < lg || inter >= 0 && lg >= 0 && lg < inter || lg < 0 && div < inter {
			t.Errorf("%d teams: division %.1f, league %.1f, interleague %.1f", cfg.Teams, div, lg, inter)
		}
	}
}

func TestOddLeague(t *testing.T) {
	cfg := testConfig(t, 5, 1, 1, 16)
	sch, rep, _ := generate(t, cfg)
	if sch.GameDays != 20 || len(sch.Games) != 40 {
		t.Fatalf("%d games over %d game-days, want 40 over 20", len(sch.Games), sch.GameDays)
	}
	// Two games a day among five teams: exactly one team is off each day
	// (Validate checks the count), and none for more than two days running.
	if rep.LongestOffRun < 1 || rep.LongestOffRun > 2 {
		t.Errorf("longest off run %d days, want 1 or 2", rep.LongestOffRun)
	}
	for _, ts := range rep.Teams {
		if ts.Games != 16 {
			t.Errorf("%s plays %d games, want 16", ts.Team, ts.Games)
		}
	}

	// 5 × 20 needs 25 game-days, which no run of two-game blocks adds up to,
	// so one off stretch per team is three days: still valid, and reported.
	_, rep, _ = generate(t, testConfig(t, 5, 1, 1, 20))
	if rep.LongestOffRun != 3 {
		t.Errorf("5×20: longest off run %d, want 3", rep.LongestOffRun)
	}
}

func TestDeterminism(t *testing.T) {
	// The dev season uses two series lengths, so it also catches code that
	// walks them in map order.
	for _, cfg := range []league.SeasonConfig{league.Default(), league.Dev()} {
		first, _, _ := generate(t, cfg)
		for range 5 {
			again, _, _ := generate(t, cfg)
			if again.Hash() != first.Hash() {
				t.Fatalf("%d teams, same seed, hashes %s and %s", cfg.Teams, first.Hash(), again.Hash())
			}
		}
		cfg.Seed++
		other, _, _ := generate(t, cfg)
		if other.Hash() == first.Hash() {
			t.Errorf("%d teams: seeds %d and %d give the same schedule", cfg.Teams, cfg.Seed-1, cfg.Seed)
		}
	}
}

// The dev season at seed 1 is the golden schedule. Changing the generator
// changes it (and every schedule): review the diff, then
//
//	go test ./internal/league/schedule -run Golden -update
func TestGolden(t *testing.T) {
	sch, _, _ := generate(t, league.Dev())
	var b strings.Builder
	fmt.Fprintf(&b, "hash %s\n", sch.Hash())
	for _, g := range sch.Games {
		fmt.Fprintf(&b, "day %2d  %s @ %s  series %2d game %d\n", g.GameDay, g.Away, g.Home, g.SeriesID, g.GameInSeries)
	}
	path := filepath.Join("testdata", "dev.seed1.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if string(want) != b.String() {
		t.Errorf("the dev schedule changed; run with -update after reviewing the diff.\nhash now %s, golden %s", sch.Hash(), strings.SplitN(string(want), "\n", 2)[0])
	}
}

func TestStreakLimitsAreSoft(t *testing.T) {
	cfg := league.Default()
	s := testStructure(t, cfg)
	// A road trip of a single series cannot be kept: the best attempt is
	// returned, still valid, and the report says what it came to.
	sch, rep, err := GenerateWith(cfg, s, Options{MaxRoadTrip: 3, MaxAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	if v := Validate(sch, cfg, s); len(v) > 0 {
		t.Fatal(v[0])
	}
	if rep.LongestRoadTrip <= 3 {
		t.Errorf("longest road trip %d: the limit of 3 cannot hold with 3-game series", rep.LongestRoadTrip)
	}
}

func TestGenerateRefuses(t *testing.T) {
	cfg := league.Default()
	s := testStructure(t, cfg)

	bad := cfg
	bad.Teams = 31
	if _, _, err := Generate(bad, s); err == nil || !strings.Contains(err.Error(), "invalid config") {
		t.Errorf("invalid config: %v", err)
	}

	small := testConfig(t, 6, 2, 1, 20)
	if _, _, err := Generate(small, s); err == nil || !strings.Contains(err.Error(), "leagues") && !strings.Contains(err.Error(), "divisions") {
		t.Errorf("structure of another shape: %v", err)
	}

	// 5 × 18: every team plays 18 games, but 18 is not a multiple of 4, so
	// one team cannot sit out every game-day.
	odd := testConfig(t, 5, 1, 1, 18)
	if _, _, err := Generate(odd, testStructure(t, odd)); err == nil || !strings.Contains(err.Error(), "multiple of 4") {
		t.Errorf("odd league: %v", err)
	}

	// Two teams meet in every block, so no order avoids a repeat: it fails
	// loudly rather than looping.
	two := testConfig(t, 2, 1, 1, 10)
	if _, _, err := Generate(two, testStructure(t, two)); err == nil || !strings.Contains(err.Error(), "attempts") {
		t.Errorf("two teams: %v", err)
	}
}

func BenchmarkGenerateDefault(b *testing.B) {
	cfg := league.Default()
	s := testStructure(b, cfg)
	b.ResetTimer()
	for i := range b.N {
		cfg.Seed = league.Seed(i + 1)
		if _, _, err := Generate(cfg, s); err != nil {
			b.Fatal(err)
		}
	}
}
```

`validate_test.go` corrupts a good schedule in ten ways and checks each is reported:

```go
package schedule

import (
	"slices"
	"testing"

	"baseball-sim/internal/league"
)

func TestValidateAcceptsAGoodSchedule(t *testing.T) {
	cfg := league.Dev()
	sch, _, s := generate(t, cfg)
	if v := Validate(sch, cfg, s); len(v) != 0 {
		t.Fatalf("%v", v)
	}
}

func TestValidateReportsEachKind(t *testing.T) {
	cfg := league.Dev()
	good, _, s := generate(t, cfg)
	someTeam := s.Teams()[0]

	tests := []struct {
		name    string
		corrupt func(g []ScheduledGame) []ScheduledGame
		want    string
	}{
		{"a team that is not in the league", func(g []ScheduledGame) []ScheduledGame {
			g[0].Home = "NOPE"
			return g
		}, KindUnknownTeam},
		{"a team playing itself", func(g []ScheduledGame) []ScheduledGame {
			g[0].Away = g[0].Home
			return g
		}, KindSelfPlay},
		{"a game-day outside the season", func(g []ScheduledGame) []ScheduledGame {
			g[0].GameDay = 0
			return g
		}, KindGameDay},
		{"a team in two games of a game-day", func(g []ScheduledGame) []ScheduledGame {
			g[0].GameDay = 2 // every team already plays on day 2
			return g
		}, KindDoubleBooked},
		{"a game-day with too few games", func(g []ScheduledGame) []ScheduledGame {
			return g[1:]
		}, KindGamesPerDay},
		{"a team short of games", func(g []ScheduledGame) []ScheduledGame {
			return g[1:]
		}, KindGamesPerTeam},
		{"too few games overall", func(g []ScheduledGame) []ScheduledGame {
			return g[1:]
		}, KindTotal},
		{"a team that is never at home", func(g []ScheduledGame) []ScheduledGame {
			for i := range g {
				if g[i].Home == someTeam {
					g[i].Home, g[i].Away = g[i].Away, g[i].Home
				}
			}
			return g
		}, KindHomeBalance},
		{"a series that changes host", func(g []ScheduledGame) []ScheduledGame {
			g[0].Home, g[0].Away = g[0].Away, g[0].Home
			return g
		}, KindSeries},
		{"a series cut short", func(g []ScheduledGame) []ScheduledGame {
			// move the last game of the first series into a series of its own
			first := g[0].SeriesID
			last := -1
			for i, x := range g {
				if x.SeriesID == first {
					last = i
				}
			}
			g[last].SeriesID = 1 << 20
			g[last].GameInSeries = 1
			return g
		}, KindSeriesLength},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bad := Schedule{Games: tt.corrupt(slices.Clone(good.Games)), GameDays: good.GameDays}
			got := Validate(bad, cfg, s)
			for _, v := range got {
				if v.Kind == tt.want {
					t.Logf("%s", v)
					return
				}
			}
			t.Errorf("want a %q violation, got %v", tt.want, got)
		})
	}
}
```

`purity_test.go` parses the package's own imports:

```go
package schedule

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// forbidden lists what the generator must not import: it is a pure function
// of its inputs, so no I/O, no clock, no global randomness and nothing that
// talks to the database or the server. Same rules as the engine's.
var forbidden = []string{
	"os", "os/exec", "io", "io/fs", "io/ioutil", "net", "syscall", "path/filepath",
	"database/sql", "log", "log/slog", "time", "math/rand", "crypto/rand",
	"baseball-sim/internal/store", "baseball-sim/internal/runner",
	"baseball-sim/internal/realtime", "baseball-sim/internal/api",
}

func TestPackageIsPure(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			for _, bad := range forbidden {
				if p == bad || strings.HasPrefix(p, bad+"/") && strings.HasPrefix(bad, "baseball-sim/") {
					t.Errorf("%s imports %q", path, p)
				}
			}
		}
	}
	if checked < 5 {
		t.Fatalf("only %d files checked; is the glob broken?", checked)
	}
}
```

And the `simcli` tests, in `cmd/simcli/schedule_test.go`:

```go
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScheduleCommand(t *testing.T) {
	testEnv(t)
	a, stderr, code := simcli(t, "schedule", "--seed", "7")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	b, _, _ := simcli(t, "schedule", "--seed", "7")
	if a != b {
		t.Fatal("same flags, different output")
	}
	for _, want := range []string{"30 teams, 162 games each, 2430 games over 162 game-days, seed 7", "schedule hash", "longest road trip", "T01  ", "T30  "} {
		if !strings.Contains(a, want) {
			t.Errorf("output lacks %q:\n%s", want, a)
		}
	}
	c, _, _ := simcli(t, "schedule", "--seed", "8")
	if a == c {
		t.Error("different seeds, same output")
	}
}

func TestScheduleCommandConfig(t *testing.T) {
	testEnv(t)
	out, stderr, code := simcli(t, "schedule", "--config", "../../config/season.dev.yaml", "--games")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(out, "6 teams, 20 games each, 60 games over 20 game-days") || strings.Count(out, " @ ") != 60 {
		t.Errorf("unexpected output:\n%s", out)
	}

	// a config that gives only what it changes
	path := filepath.Join(t.TempDir(), "small.yaml")
	if err := os.WriteFile(path, []byte("teams: 12\nleagues: 2\ndivisionsPerLeague: 2\ngamesPerTeam: 30\nseasonDuration: 48h\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, stderr, code = simcli(t, "schedule", "--config", path)
	if code != 0 || !strings.Contains(out, "12 teams, 30 games each, 180 games") {
		t.Fatalf("exit %d: %s\n%s", code, stderr, out)
	}

	// problems: an invalid config is a usage error, a missing file a failure
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(bad, []byte("teams: 31\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code = simcli(t, "schedule", "--config", bad); code != 2 || !strings.Contains(stderr, "teams (31)") {
		t.Errorf("invalid config: exit %d: %s", code, stderr)
	}
	if _, _, code = simcli(t, "schedule", "--config", filepath.Join(t.TempDir(), "missing.yaml")); code != 1 {
		t.Errorf("missing file: exit %d, want 1", code)
	}
}
```

The idioms used:

- **Table-driven tests with `t.Run`.** Each row is a subtest, so a failure names the row (`TestSeasonsAcrossConfigs/odd_5×16`) and `-run 'TestSeasonsAcrossConfigs/12'` runs one.
- **Property tests.** The same assertions run for many seeds and shapes: 30 × 162, 6 × 20, 12 × 60, 4 × 10, 10 × 30 and four odd leagues. A bug that shows up in 1 seed of 40 is still caught.
- **`t.Helper()`** in `generate` and `testConfig` makes failures point at the calling test's line, not the helper's.
- **Golden file with `-update`.** `TestGolden` writes the dev season at seed 1 as text (hash, then one line per game). Changing the generator changes it; review the diff, then `go test ./internal/league/schedule -run Golden -update`. A golden file in plain text is reviewable in a pull request, unlike a bare hash.
- **Corrupting a copy.** `slices.Clone(good.Games)` before each corruption: the `[]ScheduledGame` shares memory with `good`, so editing it without a clone would corrupt the next case.
- **Testing the hard cases.** `TestGenerateRefuses` has a two-team league (every block is the same pair) to prove the failure is an error after bounded attempts, not an endless loop.
- **A benchmark.** `BenchmarkGenerateDefault` uses `for i := range b.N` and a different seed each round. It must stay far under the story's 5 second budget: on the machine used for this guide it is about 5 ms.
- **Strict and loose ordering.** `TestDefaultSeason` asserts the strong form (the *fewest* games with any division rival is at least the *most* with any league team), which the default weights give. `TestDivisionRivalsMeetMost` asserts the average for tiny leagues, where a few pairs are lumpy.

### Run them

```sh
go test ./internal/league/schedule -count=1
go test ./internal/league/schedule -count=1 -race
go test ./internal/league/schedule -run XXX -bench Generate -benchtime 30x
go test ./cmd/simcli -run Schedule -count=1
go test ./internal/league/schedule -run Golden -update    # only after reviewing a change
```

Create the golden file once with the last command. The package has 15 tests and 24 subtests, and about 98% statement coverage.

---

## Step 12: keep it pure (`.golangci.yml`)

The story says the package is checked like an engine package. The test in Step 11 reads the imports; the lint rule fails the build in CI the same way. In `.golangci.yml`, add a `schedule-purity` rule before the `no-global-rand` one:

```yaml
        # The schedule generator is a pure function of config, structure and
        # seed (E11.2): same rules as the engine, so no I/O, clock, global
        # randomness, database or server packages.
        schedule-purity:
          files:
            - "**/internal/league/schedule/**"
            - "!$test"
          deny:
            - pkg: "os"
              desc: "schedule-purity: Generate is pure; callers do the I/O"
            - pkg: "net"
              desc: "schedule-purity: no network in the schedule generator"
            - pkg: "time"
              desc: "schedule-purity: no clock; slot times are E11.3's job"
            - pkg: "database/sql"
              desc: "schedule-purity: storage belongs in internal/store"
            - pkg: "log"
              desc: "schedule-purity: return errors and a Report; callers log"
            - pkg: "math/rand$"
              desc: "schedule-purity: use math/rand/v2 with a seeded stream from internal/engine/rng"
            - pkg: "crypto/rand"
              desc: "schedule-purity: all randomness comes from seeded streams"
            - pkg: "baseball-sim/internal/store"
              desc: "schedule-purity: the scheduler service (E11.4) reads the store, not Generate"
            - pkg: "baseball-sim/internal/runner"
              desc: "schedule-purity: the schedule knows nothing of the runner"
            - pkg: "baseball-sim/internal/realtime"
              desc: "schedule-purity: the schedule knows nothing of live delivery"
            - pkg: "baseball-sim/internal/api"
              desc: "schedule-purity: the schedule knows nothing of the HTTP API"
```

and widen the `forbidigo` exclusion (which stops the "no global random functions" rule applying outside the engine) to include the schedule package:

```yaml
      # forbidigo guards the engine and the schedule generator only.
      - path-except: 'internal/(engine|hooks|league/schedule)/'
```

Check it with `make lint`. It reports `0 issues`.

---

## Step 13: document it

Add a section to `docs/league.md`:

```md
## The schedule (E11.2)

`schedule.Generate(cfg, structure)` (`internal/league/schedule`) builds every game of a season: 2,430 games over 162 game-days for the default league. It is a pure function of the season config, the stored structure and the season's seed: no database, clock or global randomness, so the same input gives the same schedule (`Schedule.Hash()` compares two). E11.3 turns game-days into times and gives each game its seed; E11.4 plays them.

**How it works.** The season is a row of *blocks*: 3 game-days in which every team is in exactly one series (a perfect matching of the teams). The default season is 54 blocks of 3; a season whose game-days are not a multiple of 3 also has some blocks of 2 or 4. `opponentWeights` decide how many blocks each pair of teams meets (division rivals most), the blocks are chosen so every pair gets exactly that many, they are ordered so no pair meets in two blocks in a row, and then a host is chosen for each series. With the default weights a division rival is met 12 to 15 games, another team in the league 6 to 9, a team in the other league 3 to 6.

**Hard constraints** (`schedule.Validate` returns each violation by kind): every team plays exactly `gamesPerTeam` games, home games are within one of half (81 and 81 by default), nobody plays twice in a game-day, every game-day has `teams / 2` games, and each series is one pair, one host and consecutive days, with a length within `seriesLength`.

**Soft constraints** (`Report`): longest road trip and home stand (at most 10 game-days, `Options.MaxRoadTrip` and `MaxHomeStand`), the same opponent in back-to-back series (none), and how far a pair's home games differ (best effort, usually 9 games). If no attempt keeps the streaks within the limits, the best attempt is returned and the report shows the excess.

**Attempts.** The random steps can reach a dead end, so `Generate` tries up to `Options.MaxAttempts` (25) times, each with the next seed derived from `hash(seed, "schedule", attempt)`. About 9 in 10 seeds pass on the first attempt for the default league. It fails with an error after the last.

**Odd numbers of teams.** A dummy "bye" team is added, and a team's off days are its blocks against the bye. One team sits out each game-day, which needs `gamesPerTeam` to be a multiple of `teams - 1` (5 teams need 4, 8, 12, 16, 20, ...). Off stretches are 2 days when the game-days can be split into 2-day blocks (5 × 16, 7 × 12) and otherwise as long as a series (5 × 20 has one 3-day off stretch per team; `Report.LongestOffRun` says so).

**Known limits.** A season where every team's number of series is odd and every series is 3 games (for example 30 teams, 165 games) cannot be balanced to within one game of 82.5 and fails with `home and away cannot be balanced`.

Try it with `simcli schedule` (see [cmd/simcli/README.md](../cmd/simcli/README.md)).
```

and a section to `cmd/simcli/README.md` (also add it to the list of sections at the top):

```md
## simcli schedule

Generates a season's schedule in memory (no database) and reports on it: the schedule hash, the soft constraints, the games per pair, and a table with each team's home and away games, longest road trip and longest home stand.

```sh
go run ./cmd/simcli schedule --seed 7                                   # the default 30-team season
go run ./cmd/simcli schedule --config config/season.dev.yaml --games   # the dev season, every game listed
```

`--config` is a season YAML that gives only what it changes from `config/season.default.yaml`. `--seed` overrides the season seed. `--games` lists every game. Teams are named `T01`, `T02`, ... and laid out as the config says. The same flags give the same output.
```

---

## Break it on purpose

Each of these was run against the code above, and the output is real.

**1. Iterate the plan map directly.** In `generate.go`, replace the sorted loop with a plain range over the map:

```go
for l := range plan {
```

(Keep `_ = slices.Sorted(maps.Keys(plan))` above it, so the imports are still used.) The default league **still passes**: it has one series length, so the map has one key. The dev league has two (3 and 2), and the order they are visited in changes every run, and so do the random numbers each stage draws:

```
--- FAIL: TestDeterminism (0.07s)
    schedule_test.go:179: 6 teams, same seed, hashes 1ab0cd0bb8ef2dce and 2e68f756e347bde3
```

The lesson: a determinism test must exercise a config where the hazard exists, which is why `TestDeterminism` includes the dev season.

**2. Drop the end-game search.** Set `const finishDegree = 0` in `decompose.go`, so the greedy matchings are used all the way down:

```
--- FAIL: TestDecompose (0.00s)
    allocate_test.go:109: seed 1: schedule: no perfect matching in what is left
```

`Generate` itself **still works**, because the retries cover for it. It just needs more: with `finishDegree = 4`, 263 of 300 seeds of the default league pass on the first attempt; with 0, only 137 do, 78 need a second, and one needs ten. Retries make a weak stage look fine, so watch `Report.Attempts`, and test each stage on its own as `TestDecompose` does.

**3. Allow the same pair twice in a row.** In `order.go`, change the check to `if false {`:

```
--- FAIL: TestDefaultSeason (0.12s)
    schedule_test.go:42: road trip 9, home stand 9, back to back 32
```

All 25 attempts have the problem, so `Generate` returns the best one (the soft rule is best-effort), and the report is what catches it. The schedule is still *valid*: `Validate` passes, because the two series have different `SeriesID`s. Only the soft report notices, which is why it exists.

**4. Skip the rebalance.** In `homeaway.go`, replace `return rebalance(teams, ss, tl, opt)` with `return nil` (and `_ = rebalance` so it still compiles):

```
--- FAIL: TestDefaultSeason (0.11s)
    schedule_test.go:18: seed 1: schedule: no schedule found in 25 attempts: attempt broke a hard constraint: home-balance T01: 84 home games of 162
```

The greedy pass alone leaves some teams two series off an even split. `Validate` inside `Generate` rejects every attempt, which is the point of the check.

**5. Change a copy instead of the slice.** In `homeAway`, change `s := &ss[k]` to `s := ss[k]` (and `tl.add(*s)` to `tl.add(s)`). It compiles. The greedy pass records its choices in the copy and never in `ss`, so every series stays hosted by team `a`:

```
--- FAIL: TestSeasonsAcrossConfigs (0.06s)
    --- FAIL: TestSeasonsAcrossConfigs/dev_6×20 (0.00s)
        schedule_test.go:73: seed 1: schedule: no schedule found in 25 attempts: attempt broke a hard constraint: home-balance T01: 20 home games of 20
```

`range` and `s := ss[k]` give you a copy of a struct; `&ss[k]` points at the element.

**6. Break the package's purity, or misspell `String`.** Add `"time"` to `schedule.go`'s imports (with `var _ = time.Second` to use it):

```
--- FAIL: TestPackageIsPure (0.00s)
    purity_test.go:41: schedule.go imports "time"
```

`golangci-lint` says it too, with the message from the rule:

```
internal/league/schedule/schedule.go:12:2: import 'time' is not allowed from list 'schedule-purity': schedule-purity: no clock; slot times are E11.3's job (depguard)
```

Swapping `r.Shuffle(...)` in `order.go` for the package-level `rand.Shuffle(...)` gets through `go vet`, and only the determinism test and the linter see it:

```
--- FAIL: TestDeterminism (0.03s)
    schedule_test.go:179: 30 teams, same seed, hashes f582d63f7a1a9d33 and 7a366b16cfdf9175
internal/league/schedule/order.go:29:2: use of `rand.Shuffle` forbidden because "engine-purity: no global random functions; draw from an rng stream" (forbidigo)
```

Finally, rename `String` to `Strin` on `Violation`. With the `var _ fmt.Stringer = Violation{}` line the build fails at the declaration:

```
validate.go:34:22: cannot use Violation{} (value of struct type Violation) as fmt.Stringer value in variable declaration: Violation does not implement fmt.Stringer (missing method String)
```

Without that line the code still builds, and `go vet` complains at each `%s` that uses it (`fmt.Errorf format %s has arg v[0] of wrong type`) which is far from the typo.

---

## Acceptance criteria

| Story criterion | Where it is checked |
|---|---|
| Default config: 2,430 games, 162 game-days, 15 per day | `TestDefaultSeason` |
| Every team plays `gamesPerTeam` (162 by default, 20 in dev) | `Validate` (`KindGamesPerTeam`) inside every `generate` call; `TestDefaultSeason`; the dev row of `TestSeasonsAcrossConfigs` |
| Home games within ±1 of `gamesPerTeam/2` (81/81) | `TestDefaultSeason` (81 each), `TestSeasonsAcrossConfigs`, `Validate` (`KindHomeBalance`) |
| No team twice in a game-day | `Validate` (`KindDoubleBooked`), tested in `TestValidateReportsEachKind` |
| Series lengths in `SeriesLength`; consecutive days, same pair, same host | `Validate` (`KindSeries`, `KindSeriesLength`), tested in `TestValidateReportsEachKind` |
| Division pairs ≥ league pairs ≥ interleague pairs | `TestDefaultSeason` (strict), `TestDivisionRivalsMeetMost` (averages), `TestAllocate` |
| Soft constraints with defaults: road trip ≤ `maxRoadTrip`, no back-to-back opponent; report lists them | `TestDefaultSeason`, `TestSeasonsAcrossConfigs`, `TestStreakLimitsAreSoft`, `Report.String` |
| Determinism: same seed same hash, other seed different | `TestDeterminism` (default and dev) |
| `Validate` reports each kind of violation | `TestValidateReportsEachKind` (10 corruptions) |
| Odd leagues: at most one team off a day, no more than 2 consecutive off days | `TestOddLeague` (5 × 16), the odd rows of `TestSeasonsAcrossConfigs` (see deviation 3 for 5 × 20) |
| Under 5 s; fail loudly instead of looping | `BenchmarkGenerateDefault` (about 5 ms); `TestGenerateRefuses` (two teams) |
| Not importing `store`, `time`, global `math/rand` | `TestPackageIsPure`; the `schedule-purity` depguard rule |
| Golden test, `-update` | `TestGolden`, `testdata/dev.seed1.golden` |

Final commands:

```sh
gofmt -l .
go vet ./...
make test
make lint
```

Then follow the Definition of Done: mark E11.2 **Done** in the story and in [stories/README.md](../../stories/README.md), and add a `Revised <date> (implemented)` note to the story's Context with the deviations below.

---

## Deliberate deviations from the story

Phrased so you can paste them into a PR description.

1. **No new `Structure` type.** `Generate(cfg league.SeasonConfig, s league.Structure)` takes E11.1's `league.Structure`, and `TeamID` is an alias for `string`. The story's sketch defined its own; reusing E11.1's avoids a second layout type and a conversion.
2. **Series are built from blocks.** All series in a block have the same length and start together, so "each team once per game-day" and "series are consecutive games between the same pair" hold by construction. A season whose game-days are not a multiple of the preferred length mixes blocks of 3 with a few of 2 or 4. Each length is allocated separately, so tiny leagues have lumpy matchups (the dev season has one interleague pair with 8 games). The strict "division ≥ league ≥ interleague" check is asserted for the default and 12-team seasons; smaller leagues are checked on averages.
3. **Odd leagues need `gamesPerTeam` to be a multiple of `teams - 1`, and 5 × 20 has a 3-day off stretch.** Exactly one team sits out each game-day only then, so other odd configs get an error that says so. A block holds one team off for the whole block, so off stretches are as long as the block: 2 days (5 × 16, 7 × 12, 9 × 16, which meet "no more than 2") when the days split into 2-day blocks, and otherwise as long as a series. 5 × 20 needs 25 game-days, which no run of 2-day blocks adds up to, so each team has one 3-day off stretch. It is a valid schedule and `Report.LongestOffRun` says 3. The story's example "5 × 20, when valid" is therefore valid but not within 2 days; other odd configs are tested within 2.
4. **The streak limits are soft and best effort.** `Generate(cfg, s)` is `GenerateWith(cfg, s, Options{})`. `Options` adds `MaxRoadTrip`, `MaxHomeStand` (both 10) and `MaxAttempts` (25). An attempt that breaks a hard constraint is rejected; if every attempt has some streak over the limit, the best is returned with the excess in the report. With default config none was needed in 300 seeds (the longest streak was 9 days every time).
5. **A pair's home games are balanced best effort, not ±1.** Each team's total is exact (±1 of half), and a flip never makes a pair less even, but the pair gap is usually 9 games (three series) for the default league. The report's `MaxPairHomeGap` shows it. Making it ±1 needs the pairs and the teams solved together.
6. **Seeds.** Each attempt uses `hash(seasonSeed, "schedule", attempt)`, with one named stream per stage, as the story's "retry with the next derived sub-seed" asks. The first attempt is not the bare `hash(seasonSeed, "schedule")`.
7. **Known limit.** A league where every team has an odd number of 3-game series (30 teams, 165 games: 55 series) cannot reach "within one game of half" with only 3-game series and fails after 25 attempts with `home and away cannot be balanced`.
8. **Extras.** `Schedule.Hash()`, per-team lines in `Report`, `.golangci.yml` rule `schedule-purity` and its `forbidigo` scope (the story says "checked like an engine package"), and `simcli schedule`. The report is returned, not logged: `Generate` is pure, so E11.3/E11.4 log it when a season is created.

---

## Summary: what this story taught

1. `math/rand/v2` generators are handed out as named, independent streams derived from one seed, and nothing in the package touches the global one.
2. Go map iteration order is random: sort the keys (`slices.Sorted(maps.Keys(m))`) wherever the order can change the output.
3. `[][]int` matrices: make every row, write both `[i][j]` and `[j][i]`, and clone row by row.
4. Recursive closures need `var f func(...)` first, and search needs a budget.
5. `slices.SortStableFunc` with a comparator, a shuffle before a stable sort for random tie-breaking.
6. A `uint32` as a set, with `&^`, `|` and `math/bits`.
7. `range` gives copies of structs: use `&s[i]` or index to change them.
8. Pointer receivers for shared counters (`*tally`).
9. A compile-time `var _ fmt.Stringer = T{}` for methods that only an interface uses.
10. Table-driven property tests over many seeds and shapes, a golden text file with `-update`, a benchmark against a stated budget.
11. Purity enforced three ways: an import test, a `depguard` rule and a `forbidigo` rule.
12. Bounded, deterministic retries, with the attempt count in the report.

Next in dependency order: [E11.3: slot assignment and seeds](../../stories/E11-03-slot-assignment-and-seeds.md), which turns each game-day into a wall-clock time (with a small stagger) and gives every game its seed with `hash(seasonSeed, gameID)`. It reads the `Schedule` you just built.
