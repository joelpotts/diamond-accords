package abilities

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

	"baseball-sim/internal/engine/events"
)

// The win expectancy table's key: (inning capped at MaxInning, half, outs,
// base-state bitmask, run differential clamped to ±MaxDiff) → the home
// team's win probability.
const (
	MaxInning = 10
	MaxDiff   = 6

	diffs = 2*MaxDiff + 1
	cells = MaxInning * 2 * 3 * 8 * diffs
)

// shrinkK is how many games' worth of the coarser estimate a cell starts
// with: a cell seen n times is (wins + K·parent) / (n + K).
const shrinkK = 20

// WinExpectancy is the home win probability by game situation, built from
// simulated games (BuildWE) and cached in config/win_expectancy.json.
type WinExpectancy struct {
	// EngineVersion is the engine the games were played with. A table from
	// another version still works, but describes a slightly different game.
	EngineVersion string `json:"engineVersion"`
	Games         int    `json:"games"`
	Seed          uint64 `json:"seed"`
	// HomeWinRate is the share of the games the home team won: the
	// baseline a tied game's first batter stands at.
	HomeWinRate float64 `json:"homeWinRate"`

	p [cells]float64
	n [cells]int
}

func cellIndex(inning int, bottom bool, outs, mask, diff int) int {
	inning = min(max(inning, 1), MaxInning) - 1
	outs = min(max(outs, 0), 2)
	diff = min(max(diff, -MaxDiff), MaxDiff) + MaxDiff
	h := 0
	if bottom {
		h = 1
	}
	return ((((inning*2+h)*3+outs)*8+mask)*diffs + diff)
}

// BaseMask is the bases' bitmask: first is 1, second 2, third 4.
func BaseMask(b events.Bases) int {
	m := 0
	for i, id := range b {
		if id != "" {
			m |= 1 << i
		}
	}
	return m
}

// key is a state's table index. Three outs is the start of the next
// half-inning: the half is over.
func key(s events.StateSnapshot) int {
	inning, bottom, outs, mask := s.Inning, s.Half == events.Bottom, s.Outs, BaseMask(s.Bases)
	if outs >= 3 {
		if bottom {
			inning++
		}
		bottom, outs, mask = !bottom, 0, 0
	}
	return cellIndex(inning, bottom, outs, mask, s.Score.Home-s.Score.Away)
}

// Lookup is the home team's win probability in a state. The state must be
// settled: the one a plate appearance starts in (an event's own state can
// lag the play it describes). In the bottom of the 9th or later with the
// home team ahead the game is over, so that's 1 whatever the table says.
func (w *WinExpectancy) Lookup(s events.StateSnapshot) float64 {
	if s.Half == events.Bottom && s.Inning >= 9 && s.Score.Home > s.Score.Away {
		return 1
	}
	return w.p[key(s)]
}

// At is Lookup for a spelled-out situation (inning from 1, bottom for the
// home half, runs as home minus away).
func (w *WinExpectancy) At(inning int, bottom bool, outs, mask, diff int) float64 {
	if bottom && inning >= 9 && diff > 0 {
		return 1
	}
	return w.p[cellIndex(inning, bottom, outs, mask, diff)]
}

// Samples is how many times a situation was seen while building the table.
func (w *WinExpectancy) Samples(inning int, bottom bool, outs, mask, diff int) int {
	return w.n[cellIndex(inning, bottom, outs, mask, diff)]
}

// WEBuilder counts situations over many games.
type WEBuilder struct {
	wins [cells]int
	seen [cells]int
	home int
	n    int
}

// AddGame counts one game's plate-appearance start states against its
// result. A game without a game_end is skipped.
func (b *WEBuilder) AddGame(evs []events.Event) {
	var keys []int
	var homeWon, ended bool
	for i := range evs {
		switch p := evs[i].Payload.(type) {
		case events.PlateAppearanceStart:
			keys = append(keys, key(evs[i].State))
		case events.GameEnd:
			homeWon, ended = p.Home > p.Away, true
		}
	}
	if !ended {
		return
	}
	b.n++
	if homeWon {
		b.home++
	}
	for _, k := range keys {
		b.seen[k]++
		if homeWon {
			b.wins[k]++
		}
	}
}

// Merge adds o's counts to b's.
func (b *WEBuilder) Merge(o *WEBuilder) {
	for i := range b.seen {
		b.seen[i] += o.seen[i]
		b.wins[i] += o.wins[i]
	}
	b.home += o.home
	b.n += o.n
}

// Table turns the counts into a table. A thin cell is pulled toward its
// inning, half and score situation (outs and runners ignored), which is
// pulled toward the score alone, which is pulled toward the home win
// rate, so every cell has a sensible value; then the run differential is
// made monotonic, so the table is smooth and never says a bigger lead is
// worse.
func (b *WEBuilder) Table(engineVersion string, seed uint64) *WinExpectancy {
	w := &WinExpectancy{EngineVersion: engineVersion, Games: b.n, Seed: seed}
	base := 0.5
	if b.n > 0 {
		base = float64(b.home) / float64(b.n)
		w.HomeWinRate = round6(base)
	}
	shrink := func(wins, n int, parent float64) float64 {
		return (float64(wins) + shrinkK*parent) / (float64(n) + shrinkK)
	}
	// Level 1: by run differential.
	var dWins, dSeen [diffs]int
	// Level 2: by inning, half and run differential.
	var iWins, iSeen [MaxInning * 2 * diffs]int
	for inning := 1; inning <= MaxInning; inning++ {
		for h := range 2 {
			for outs := range 3 {
				for mask := range 8 {
					for diff := -MaxDiff; diff <= MaxDiff; diff++ {
						k := cellIndex(inning, h == 1, outs, mask, diff)
						d := diff + MaxDiff
						i := ((inning-1)*2+h)*diffs + d
						dWins[d] += b.wins[k]
						dSeen[d] += b.seen[k]
						iWins[i] += b.wins[k]
						iSeen[i] += b.seen[k]
					}
				}
			}
		}
	}
	var l1 [diffs]float64
	for d := range l1 {
		l1[d] = shrink(dWins[d], dSeen[d], base)
	}
	for inning := 1; inning <= MaxInning; inning++ {
		for h := range 2 {
			for diff := -MaxDiff; diff <= MaxDiff; diff++ {
				d := diff + MaxDiff
				i := ((inning-1)*2+h)*diffs + d
				l2 := shrink(iWins[i], iSeen[i], l1[d])
				for outs := range 3 {
					for mask := range 8 {
						k := cellIndex(inning, h == 1, outs, mask, diff)
						w.n[k] = b.seen[k]
						w.p[k] = shrink(b.wins[k], b.seen[k], l2)
					}
				}
			}
		}
	}
	// A bigger lead is never worse: where thin cells say otherwise, pool them.
	for inning := 1; inning <= MaxInning; inning++ {
		for h := range 2 {
			for outs := range 3 {
				for mask := range 8 {
					var v, wt [diffs]float64
					for d := range diffs {
						k := cellIndex(inning, h == 1, outs, mask, d-MaxDiff)
						v[d], wt[d] = w.p[k], float64(w.n[k]+shrinkK)
					}
					isotonic(v[:], wt[:])
					for d := range diffs {
						w.p[cellIndex(inning, h == 1, outs, mask, d-MaxDiff)] = v[d]
					}
				}
			}
		}
	}
	return w
}

// isotonic makes v non-decreasing by pooling adjacent values that break
// the order into their weighted mean (pool adjacent violators).
func isotonic(v, wt []float64) {
	type block struct {
		sum, wt float64
		n       int
	}
	var blocks []block
	for i := range v {
		blocks = append(blocks, block{sum: v[i] * wt[i], wt: wt[i], n: 1})
		for len(blocks) > 1 {
			a, b := blocks[len(blocks)-2], blocks[len(blocks)-1]
			if a.sum/a.wt <= b.sum/b.wt {
				break
			}
			blocks = append(blocks[:len(blocks)-2], block{sum: a.sum + b.sum, wt: a.wt + b.wt, n: a.n + b.n})
		}
	}
	i := 0
	for _, b := range blocks {
		for range b.n {
			v[i] = b.sum / b.wt
			i++
		}
	}
}

// BuildWE is a one-shot WEBuilder over games.
func BuildWE(games [][]events.Event, engineVersion string, seed uint64) *WinExpectancy {
	var b WEBuilder
	for _, g := range games {
		b.AddGame(g)
	}
	return b.Table(engineVersion, seed)
}

// file is the JSON form: one line per cell, [inning, half (0 top, 1
// bottom), outs, bases, diff, samples, p].
type weFile struct {
	EngineVersion string      `json:"engineVersion"`
	Games         int         `json:"games"`
	Seed          uint64      `json:"seed"`
	HomeWinRate   float64     `json:"homeWinRate"`
	Cells         [][]float64 `json:"cells"`
}

// Save writes the table as JSON, one cell per line (so a diff is readable).
func (w *WinExpectancy) Save(path string) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "{\n  \"engineVersion\": %q,\n  \"games\": %d,\n  \"seed\": %d,\n  \"homeWinRate\": %v,\n",
		w.EngineVersion, w.Games, w.Seed, w.HomeWinRate)
	sb.WriteString("  \"cells\": [\n")
	first := true
	for inning := 1; inning <= MaxInning; inning++ {
		for h := range 2 {
			for outs := range 3 {
				for mask := range 8 {
					for diff := -MaxDiff; diff <= MaxDiff; diff++ {
						k := cellIndex(inning, h == 1, outs, mask, diff)
						if !first {
							sb.WriteString(",\n")
						}
						first = false
						fmt.Fprintf(&sb, "    [%d,%d,%d,%d,%d,%d,%.4f]", inning, h, outs, mask, diff, w.n[k], w.p[k])
					}
				}
			}
		}
	}
	sb.WriteString("\n  ]\n}\n")
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

// LoadWE reads a table written by Save and checks it is complete.
func LoadWE(path string) (*WinExpectancy, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f weFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("abilities: %s: %w", path, err)
	}
	if len(f.Cells) != cells {
		return nil, fmt.Errorf("abilities: %s: %d cells, want %d (regenerate with simcli abilities-report --build-we)", path, len(f.Cells), cells)
	}
	w := &WinExpectancy{EngineVersion: f.EngineVersion, Games: f.Games, Seed: f.Seed, HomeWinRate: f.HomeWinRate}
	seen := map[int]bool{}
	for _, c := range f.Cells {
		if len(c) != 7 {
			return nil, fmt.Errorf("abilities: %s: a cell has %d numbers, want 7", path, len(c))
		}
		inning, h, outs, mask, diff := int(c[0]), int(c[1]), int(c[2]), int(c[3]), int(c[4])
		if inning < 1 || inning > MaxInning || h < 0 || h > 1 || outs < 0 || outs > 2 || mask < 0 || mask > 7 ||
			diff < -MaxDiff || diff > MaxDiff || math.IsNaN(c[6]) || c[6] < 0 || c[6] > 1 {
			return nil, fmt.Errorf("abilities: %s: bad cell %v", path, c)
		}
		k := cellIndex(inning, h == 1, outs, mask, diff)
		if seen[k] {
			return nil, fmt.Errorf("abilities: %s: duplicate cell %v", path, c[:5])
		}
		seen[k] = true
		w.n[k], w.p[k] = int(c[5]), c[6]
	}
	return w, nil
}
