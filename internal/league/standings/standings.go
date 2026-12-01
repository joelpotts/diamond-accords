// Package standings orders teams by their record (E17.2): win percentage,
// then head-to-head among the tied teams, then a tie function (team id for
// the standings page, a seeded coin flip at the season's close, E18.2). The
// run differential is never a tiebreaker: it is sealed until the Audit.
//
// The package is pure, with the same rules as internal/league/schedule: no
// I/O, clock, global randomness, database or server imports
// (TestPackageIsPure, the standings-purity depguard rule). Order is a
// function of its inputs only, and doesn't depend on their order.
package standings

import (
	"fmt"
	"slices"
	"strings"
)

// Team is a team's record.
type Team struct {
	ID   string
	W, L int
}

// WL is wins and losses.
type WL struct{ W, L int }

// HeadToHead is each ordered pair's record: H[[2]string{a, b}] is a's wins
// and losses against b. A pair that hasn't met is absent.
type HeadToHead map[[2]string]WL

// Tiebreak says what set a team's place among teams with its record.
type Tiebreak string

// The tiebreaks, from none to the last resort.
const (
	ByRecord     Tiebreak = ""             // its win percentage was its own
	ByHeadToHead Tiebreak = "head_to_head" // head-to-head among the tied teams
	ByTie        Tiebreak = "tie"          // head-to-head couldn't separate them: the TieFunc did
)

// Placed is one team in order.
type Placed struct {
	ID       string
	Tiebreak Tiebreak
}

// TieFunc orders teams head-to-head can't separate. It must return a
// permutation of ids and not depend on their order (Order passes them
// sorted by id, but a TieFunc shouldn't rely on it).
type TieFunc func(ids []string) []string

// ByID orders by team id: the display tiebreak.
func ByID(ids []string) []string {
	out := slices.Clone(ids)
	slices.Sort(out)
	return out
}

// frac is a win percentage as an exact fraction w/n (never a float, so two
// equal records always compare equal).
type frac struct{ w, n int }

// cmpFrac orders best first: negative when a is the better percentage.
func cmpFrac(a, b frac) int {
	x, y := a.w*b.n, b.w*a.n
	switch {
	case x > y:
		return -1
	case x < y:
		return 1
	}
	return 0
}

// record is a team's win percentage; a team with no games is .000.
func record(t Team) frac { return frac{t.W, max(t.W+t.L, 1)} }

// Order returns teams best first: by win percentage; teams with the same
// percentage by their head-to-head record against each other (see
// breakTie); teams head-to-head can't separate by tie. Every team appears
// once, whatever order teams comes in.
func Order(teams []Team, h2h HeadToHead, tie TieFunc) []Placed {
	ts := slices.Clone(teams)
	// The id only makes the sort independent of the input order; ties
	// within a group are settled below, never by this.
	slices.SortFunc(ts, func(a, b Team) int {
		if c := cmpFrac(record(a), record(b)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	out := make([]Placed, 0, len(ts))
	for i := 0; i < len(ts); {
		j := i + 1
		for j < len(ts) && cmpFrac(record(ts[i]), record(ts[j])) == 0 {
			j++
		}
		if j-i == 1 {
			out = append(out, Placed{ID: ts[i].ID, Tiebreak: ByRecord})
		} else {
			ids := make([]string, 0, j-i)
			for _, t := range ts[i:j] {
				ids = append(ids, t.ID)
			}
			out = append(out, breakTie(ids, h2h, tie)...)
		}
		i = j
	}
	return out
}

// breakTie orders ids (sorted, two or more) by their head-to-head record
// against the group's other members only. A team that hasn't played the
// others counts as .500: no reward or penalty for not having met. If that
// separates nobody, tie decides; otherwise each smaller group of equals goes
// round again on its own games.
func breakTie(ids []string, h2h HeadToHead, tie TieFunc) []Placed {
	type member struct {
		id  string
		pct frac
	}
	ms := make([]member, len(ids))
	for i, me := range ids {
		var w, l int
		for _, other := range ids {
			if other != me {
				r := h2h[[2]string{me, other}]
				w, l = w+r.W, l+r.L
			}
		}
		p := frac{1, 2}
		if w+l > 0 {
			p = frac{w, w + l}
		}
		ms[i] = member{me, p}
	}
	if !slices.ContainsFunc(ms, func(m member) bool { return cmpFrac(m.pct, ms[0].pct) != 0 }) {
		return placeTie(ids, tie)
	}
	slices.SortFunc(ms, func(a, b member) int {
		if c := cmpFrac(a.pct, b.pct); c != 0 {
			return c
		}
		return strings.Compare(a.id, b.id)
	})
	var out []Placed
	for i := 0; i < len(ms); {
		j := i + 1
		for j < len(ms) && cmpFrac(ms[i].pct, ms[j].pct) == 0 {
			j++
		}
		if j-i == 1 {
			out = append(out, Placed{ID: ms[i].id, Tiebreak: ByHeadToHead})
		} else {
			sub := make([]string, 0, j-i)
			for _, m := range ms[i:j] {
				sub = append(sub, m.id)
			}
			out = append(out, breakTie(sub, h2h, tie)...)
		}
		i = j
	}
	return out
}

// placeTie orders ids with tie, checking it returned a permutation.
func placeTie(ids []string, tie TieFunc) []Placed {
	got := tie(slices.Clone(ids))
	if sorted := ByID(got); !slices.Equal(sorted, ids) {
		panic(fmt.Sprintf("standings: TieFunc returned %v for %v, not a permutation", got, ids))
	}
	out := make([]Placed, len(got))
	for i, id := range got {
		out[i] = Placed{ID: id, Tiebreak: ByTie}
	}
	return out
}
