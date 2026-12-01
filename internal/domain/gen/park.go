package gen

import (
	"math"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
)

// fenceSpray are the spray angles of the fence profile points (negative = left field).
var fenceSpray = []float64{-45, -30, -15, 0, 15, 30, 45}

// fenceRange is the [min, max] distance in feet for each |spray| angle:
// foul lines, between line and gap, the gaps, and dead centre.
var fenceRange = map[float64][2]int{
	45: {310, 345},
	30: {330, 370},
	15: {360, 390},
	0:  {395, 420},
}

// windProfile is a kind of park for wind (E10.1): how often it comes up,
// how hard the wind blows, and how often it has a prevailing direction.
type windProfile struct {
	name           string
	share          float64 // of parks
	meanMph, sdMph float64
	prevailingRate float64 // chance the park favours one direction
}

// windProfiles, from calm to wild (lore §9: the Greenhouse is a dome,
// Accord Field is open, the Foundry's updrafts blow out, Cloudtop Park is
// the windiest in the league). Domes have no wind at all. The shares sum
// to 1.
var windProfiles = []windProfile{
	{name: "dome", share: 0.10},
	{name: "sheltered", share: 0.25, meanMph: 4, sdMph: 2},
	{name: "open", share: 0.40, meanMph: 7, sdMph: 4},
	{name: "gusty", share: 0.20, meanMph: 10, sdMph: 5, prevailingRate: 0.6},
	{name: "exposed", share: 0.05, meanMph: 15, sdMph: 6, prevailingRate: 0.3},
}

// oldNameChoices is how many park-name suffixes there were before E1.7.
// park still draws one number in [0, 3) first, so every later draw (the
// park's physics) is what it was for a seed.
const oldNameChoices = 3

const (
	tallWallRate  = 0.05
	parkFactorSD  = 0.05
	minParkFactor = 0.85
	maxParkFactor = 1.15
)

// NeutralPark is the calibration park: symmetric, no factors, no dome
// and no wind.
func NeutralPark(name string) domain.Park {
	dist := map[float64]float64{45: 330, 30: 350, 15: 375, 0: 400}
	p := domain.Park{
		Name:      name,
		HRFactor:  1.0,
		HitFactor: 1.0,
	}
	for _, s := range fenceSpray {
		p.Dimensions.Points = append(p.Dimensions.Points, domain.FencePoint{SprayDeg: s, DistanceFt: dist[math.Abs(s)], WallHeightFt: 10})
	}
	return p
}

// park generates a ballpark's physics, and says which wind profile it
// drew ("dome" ... "exposed"). The team generator names it (parkName).
func park(r *rand.Rand) (domain.Park, string) {
	_ = r.IntN(oldNameChoices) // E1.7: the old name draw, kept so physics don't move
	return parkPhysics(r, windProfiles)
}

// ParkFor generates a persistent-league park's physics (E16.2): the same
// fence, wall and factor draws as a random park, without the legacy name
// draw, then a wind profile drawn only among fits (a park name's profiles
// in teams.yaml), each weighted by its share renormalised. The Foundry
// (open, gusty, exposed: 0.40 + 0.20 + 0.05) is open 61.5% of the time,
// gusty 30.8%, exposed 7.7%. It returns the park (unnamed) and its profile.
// Unknown names in fits are ignored; with none left, all five profiles.
func ParkFor(r *rand.Rand, fits []string) (domain.Park, string) {
	var profs []windProfile
	for _, wp := range windProfiles {
		if slices.Contains(fits, wp.name) {
			profs = append(profs, wp)
		}
	}
	if len(profs) == 0 {
		profs = windProfiles
	}
	return parkPhysics(r, profs)
}

// ProfileOf is the wind profile a stored park was drawn with: "dome" for a
// dome, else the profile with the park's mean wind (unique per profile).
// "" for a park matching none (the neutral calibration park).
func ProfileOf(p domain.Park) string {
	if p.Dome {
		return "dome"
	}
	for _, wp := range windProfiles {
		if wp.name != "dome" && wp.meanMph == p.Wind.MeanMph {
			return wp.name
		}
	}
	return ""
}

// parkPhysics draws fences, walls, factors and a wind profile among profs.
func parkPhysics(r *rand.Rand, profs []windProfile) (domain.Park, string) {
	var p domain.Park
	tall := -1
	if r.Float64() < tallWallRate {
		tall = r.IntN(len(fenceSpray))
	}
	for i, s := range fenceSpray {
		rng := fenceRange[math.Abs(s)]   // map lookup, not iteration: deterministic
		height := float64(8 + r.IntN(9)) // 8-16 ft
		if i == tall {
			height = float64(20 + r.IntN(18)) // up to 37 ft
		}
		p.Dimensions.Points = append(p.Dimensions.Points, domain.FencePoint{
			SprayDeg:     s,
			DistanceFt:   float64(rng[0] + r.IntN(rng[1]-rng[0]+1)),
			WallHeightFt: height,
		})
	}

	p.HRFactor = parkFactor(r)
	p.HitFactor = parkFactor(r)

	var profile string
	p.Wind, p.Dome, profile = parkWindAmong(r, profs)
	return p, profile
}

// parkWindAmong draws the park's wind profile among profs, by share
// (renormalised to profs' total): always three draws (profile, prevailing
// chance, prevailing direction), so the stream is stable. With all five
// profiles nothing is scaled, so random parks draw exactly as before E16.2.
// It returns the wind, whether it's a dome, and the profile's name.
func parkWindAmong(r *rand.Rand, profs []windProfile) (domain.WindExposure, bool, string) {
	x, prevailing, dir := r.Float64(), r.Float64(), r.IntN(len(domain.WindDirs))
	if len(profs) < len(windProfiles) {
		// Only a subset is scaled: summing all five shares in floating point
		// needn't give exactly 1, and random parks must not move.
		var total float64
		for _, wp := range profs {
			total += wp.share
		}
		x *= total
	}
	prof := profs[len(profs)-1]
	for _, wp := range profs {
		if x < wp.share {
			prof = wp
			break
		}
		x -= wp.share
	}
	if prof.name == "dome" {
		return domain.WindExposure{}, true, prof.name
	}
	w := domain.WindExposure{MeanMph: prof.meanMph, SDMph: prof.sdMph}
	if prevailing < prof.prevailingRate {
		w.Prevailing = domain.WindDirs[dir]
	}
	return w, false, prof.name
}

func parkFactor(r *rand.Rand) float64 {
	f := 1 + r.NormFloat64()*parkFactorSD
	return math.Round(min(max(f, minParkFactor), maxParkFactor)*100) / 100
}
