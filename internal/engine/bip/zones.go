// Package bip resolves a ball in play with a tunable lookup table (E2.4):
// hit type, quality, direction and zone, then out or hit from
// bip.outcomes in config/sim.yaml, the fielder, errors and runner
// advancement. It implements engine.BIPResolver; the engine validates the
// moves and applies the third-out and walk-off rules.
//
// The physics-lite model (E2b) will replace this resolver behind the same
// interface, with the same events.
package bip

import "baseball-sim/internal/domain"

// zoneClass groups zones by how often a ball there falls in.
type zoneClass uint8

const (
	infieldRoutine zoneClass = iota
	infieldHole
	outfieldRoutine
	outfieldGap
	outfieldLine
)

// zone is a named field zone, its class, the fielder who makes the play on
// an out and the outfielder who retrieves a hit.
type zone struct {
	name      string
	class     zoneClass
	fielder   domain.Position // makes the out (or the error)
	retriever domain.Position // fields the hit
}

// Spray is in degrees from straightaway center; negative is left field.
// Infield bins are 18° wide from the third-base line (−45°) to the
// first-base line (+45°).
var infieldBins = [5]struct{ routine, hole zone }{
	{zone{"third_base", infieldRoutine, domain.Pos3B, domain.PosLF}, zone{"third_base_hole", infieldHole, domain.Pos3B, domain.PosLF}},
	{zone{"shortstop", infieldRoutine, domain.PosSS, domain.PosLF}, zone{"shortstop_hole", infieldHole, domain.PosSS, domain.PosLF}},
	{zone{"pitcher", infieldRoutine, domain.PosP, domain.PosCF}, zone{"up_the_middle", infieldHole, domain.PosSS, domain.PosCF}},
	{zone{"second_base", infieldRoutine, domain.Pos2B, domain.PosRF}, zone{"second_base_hole", infieldHole, domain.Pos2B, domain.PosRF}},
	{zone{"first_base", infieldRoutine, domain.Pos1B, domain.PosRF}, zone{"first_base_line", infieldHole, domain.Pos1B, domain.PosRF}},
}

// Outfield zones, left to right; bip.zones.outfield gives the spray
// angles between them (E2b.2).
var outfieldZones = [7]zone{
	{"left_line", outfieldLine, domain.PosLF, domain.PosLF},
	{"left_field", outfieldRoutine, domain.PosLF, domain.PosLF},
	{"left_center_gap", outfieldGap, domain.PosCF, domain.PosCF},
	{"center", outfieldRoutine, domain.PosCF, domain.PosCF},
	{"right_center_gap", outfieldGap, domain.PosCF, domain.PosCF},
	{"right_field", outfieldRoutine, domain.PosRF, domain.PosRF},
	{"right_line", outfieldLine, domain.PosRF, domain.PosRF},
}

// Pop-ups stay on the infield; by spray, the nearest infielder (the
// catcher drifts toward the lines).
var popupFielders = [5]domain.Position{domain.Pos3B, domain.PosSS, domain.PosC, domain.Pos2B, domain.Pos1B}

func infieldBin(spray float64) int {
	return min(max(int((spray+45)/18), 0), 4)
}

// groundZone is where a grounder goes.
func groundZone(spray float64, hole bool) zone {
	b := infieldBins[infieldBin(spray)]
	if hole {
		return b.hole
	}
	return b.routine
}

// outfieldZone is where a line drive or fly ball lands, by spray and the
// bands between the zones.
func outfieldZone(spray float64, bands [6]float64) zone {
	for i, upTo := range bands {
		if spray < upTo {
			return outfieldZones[i]
		}
	}
	return outfieldZones[len(outfieldZones)-1]
}

// popupZone is where a pop-up comes down. One that drops in is picked up
// by the outfielder on that side.
func popupZone(spray float64) zone {
	b := infieldBin(spray)
	return zone{"infield_in", infieldRoutine, popupFielders[b], infieldBins[b].routine.retriever}
}

// depthZones replace an outfield zone's name near the fence and past it
// (E2b.2).
var depthZones = []string{"warning_track", "upper_deck"}

// ZoneNames lists every zone a ball in play can report, in a stable order,
// for narration filters and docs.
func ZoneNames() []string {
	var out []string
	add := func(n string) {
		for _, x := range out {
			if x == n {
				return
			}
		}
		out = append(out, n)
	}
	for _, b := range infieldBins {
		add(b.routine.name)
		add(b.hole.name)
	}
	for _, z := range outfieldZones {
		add(z.name)
	}
	add("infield_in")
	for _, z := range depthZones {
		add(z)
	}
	return out
}
