package gen

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"baseball-sim/internal/domain"
)

// AttrStats summarises one attribute over a population.
type AttrStats struct {
	Key      string
	Mean, SD float64
	Min, Max int
}

// Report summarises a generated population.
type Report struct {
	Players, Pitchers int
	Attrs             []AttrStats // registry order
	Bats, Throws      map[domain.Hand]int
	// AbilityCounts: players with 0, 1 and 2 abilities. Abilities: how
	// many players hold each (E9.3).
	AbilityCounts [3]int
	Abilities     map[string]int
}

// Summarize computes distribution statistics for generated players.
func Summarize(ps []domain.Player) Report {
	rep := Report{Players: len(ps), Bats: map[domain.Hand]int{}, Throws: map[domain.Hand]int{}, Abilities: map[string]int{}}
	for _, p := range ps {
		rep.AbilityCounts[min(len(p.Abilities), 2)]++
		for _, a := range p.Abilities {
			rep.Abilities[a.ID]++
		}
		if p.CanPitch() {
			rep.Pitchers++
		}
		rep.Bats[p.Bats]++
		rep.Throws[p.Throws]++
	}
	for _, d := range domain.AllAttrs() {
		s := AttrStats{Key: d.Key, Min: d.Max, Max: d.Min}
		var sum, sumSq float64
		for _, p := range ps {
			v := p.Attrs.Get(d.ID)
			sum += float64(v)
			sumSq += float64(v) * float64(v)
			s.Min, s.Max = min(s.Min, v), max(s.Max, v)
		}
		if n := float64(len(ps)); n > 0 {
			s.Mean = sum / n
			s.SD = math.Sqrt(max(sumSq/n-s.Mean*s.Mean, 0))
		}
		rep.Attrs = append(rep.Attrs, s)
	}
	return rep
}

// String renders the report as a plain-text table (stable order).
func (r Report) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "players: %d (pitchers %d)\n", r.Players, r.Pitchers)
	fmt.Fprintf(&b, "%-12s %6s %6s %4s %4s\n", "attribute", "mean", "sd", "min", "max")
	for _, s := range r.Attrs {
		fmt.Fprintf(&b, "%-12s %6.1f %6.1f %4d %4d\n", s.Key, s.Mean, s.SD, s.Min, s.Max)
	}
	hands := func(label string, m map[domain.Hand]int) {
		fmt.Fprintf(&b, "%s:", label)
		for _, h := range slices.Sorted(maps.Keys(m)) {
			fmt.Fprintf(&b, " %s=%d", h, m[h])
		}
		b.WriteString("\n")
	}
	hands("bats", r.Bats)
	hands("throws", r.Throws)
	fmt.Fprintf(&b, "abilities: none=%d one=%d two=%d\n", r.AbilityCounts[0], r.AbilityCounts[1], r.AbilityCounts[2])
	for _, id := range slices.Sorted(maps.Keys(r.Abilities)) {
		fmt.Fprintf(&b, "  %-18s %d\n", id, r.Abilities[id])
	}
	return b.String()
}

// TeamsReport lists a league's teams, parks and sponsors, and how many
// teams each sponsor has: for the seed command's dry run (developers only;
// the sponsor never reaches the UI or the API).
func TeamsReport(gl GeneratedLeague) string {
	var b strings.Builder
	counts := map[string]int{}
	fmt.Fprintf(&b, "teams: %d\n", len(gl.Teams))
	for i, t := range gl.Teams {
		sponsor := ""
		if i < len(gl.Sponsors) {
			sponsor = gl.Sponsors[i]
			counts[sponsor]++
		}
		fmt.Fprintf(&b, "  %-3s %-34s %-30s %s\n", t.Abbrev, t.City+" "+t.Name, t.Park.Name, sponsor)
	}
	b.WriteString("sponsors:")
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		fmt.Fprintf(&b, " %s=%d", k, counts[k])
	}
	b.WriteString("\n")
	return b.String()
}
