package calibration

import "fmt"

// Metric names, in report order. Targets must cover exactly these.
const (
	BA              = "ba"
	OBP             = "obp"
	SLG             = "slg"
	KPct            = "k_pct"
	BBPct           = "bb_pct"
	HRPerPA         = "hr_per_pa"
	BABIP           = "babip"
	RunsPerTeamGame = "runs_per_team_game"
	PitchesPerPA    = "pitches_per_pa"
	ErrorsPerGame   = "errors_per_game"
	PitchesPerGame  = "pitches_per_game"

	// Batted balls (E2b.1), per ball in play.
	EVMean    = "ev_mean"
	GBPct     = "gb_pct"
	LDPct     = "ld_pct"
	FBPct     = "fb_pct"
	PUPct     = "pu_pct"
	BarrelPct = "barrel_pct"
	PullPct   = "pull_pct"

	// The extremes: one Contact-90 and one Contact-30 batter in otherwise
	// average lineups.
	Contact90BA = "contact90_ba"
	Contact30BA = "contact30_ba"
	// PowerEVGap: a Power-90 batter's mean exit velocity minus a Power-30
	// batter's (E2b.1).
	PowerEVGap = "power_ev_gap"
)

// MetricNames are the league metrics, in report order.
var MetricNames = []string{BA, OBP, SLG, KPct, BBPct, HRPerPA, BABIP, RunsPerTeamGame, PitchesPerPA, ErrorsPerGame, PitchesPerGame,
	EVMean, GBPct, LDPct, FBPct, PUPct, BarrelPct, PullPct}

// ExtremeNames are the extremes, in report order.
var ExtremeNames = []string{Contact90BA, Contact30BA, PowerEVGap}

// Metrics are rates by metric name.
type Metrics map[string]float64

func ratio(a, b int64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// Metrics are the league rates:
//
//	BA = H/AB                      OBP = (H+BB+HBP)/(AB+BB+HBP+SF)
//	SLG = TB/AB                    K% = SO/PA, BB% = BB/PA, HR/PA
//	BABIP = (H−HR)/(AB−SO−HR+SF)   runs/team/game = R/(2·games)
//	pitches/PA, errors/game and pitches/game (both teams)
//	mean exit velocity, and the shares of grounders, liners, fly balls,
//	pop-ups, barrels and pulled balls, per ball in play
func (c Counts) Metrics() Metrics {
	tb := c.Singles + 2*c.Doubles + 3*c.Triples + 4*c.HR
	return Metrics{
		BA:              ratio(c.H, c.AB),
		OBP:             ratio(c.H+c.BB+c.HBP, c.AB+c.BB+c.HBP+c.SF),
		SLG:             ratio(tb, c.AB),
		KPct:            ratio(c.SO, c.PA),
		BBPct:           ratio(c.BB, c.PA),
		HRPerPA:         ratio(c.HR, c.PA),
		BABIP:           ratio(c.H-c.HR, c.AB-c.SO-c.HR+c.SF),
		RunsPerTeamGame: ratio(c.Runs, 2*c.Games),
		PitchesPerPA:    ratio(c.Pitches, c.PA),
		ErrorsPerGame:   ratio(c.Errors, c.Games),
		PitchesPerGame:  ratio(c.Pitches, c.Games),
		EVMean:          ratio(c.EVTenths, 10*c.BIP),
		GBPct:           ratio(c.GB, c.BIP),
		LDPct:           ratio(c.LD, c.BIP),
		FBPct:           ratio(c.FB, c.BIP),
		PUPct:           ratio(c.PU, c.BIP),
		BarrelPct:       ratio(c.Barrels, c.BIP),
		PullPct:         ratio(c.Pulled, c.BIP),
	}
}

// Metrics are the accumulator's rates.
func (a *Accumulator) Metrics() Metrics { return a.Counts.Metrics() }

// format is how a metric is printed: .245, 22.0%, 4.52 or 291.
type format uint8

const (
	formatAvg   format = iota // .245
	formatPct                 // 22.0%
	formatRate                // 4.52
	formatWhole               // 291
)

var formats = map[string]format{
	BA: formatAvg, OBP: formatAvg, SLG: formatAvg, BABIP: formatAvg, Contact90BA: formatAvg, Contact30BA: formatAvg,
	KPct: formatPct, BBPct: formatPct, HRPerPA: formatPct,
	RunsPerTeamGame: formatRate, PitchesPerPA: formatRate, ErrorsPerGame: formatRate,
	PitchesPerGame: formatWhole,
	EVMean:         formatRate, PowerEVGap: formatRate,
	GBPct: formatPct, LDPct: formatPct, FBPct: formatPct, PUPct: formatPct, BarrelPct: formatPct, PullPct: formatPct,
}

// labels are the text report's names.
var labels = map[string]string{
	BA: "BA", OBP: "OBP", SLG: "SLG", KPct: "K%", BBPct: "BB%", HRPerPA: "HR/PA", BABIP: "BABIP",
	RunsPerTeamGame: "runs/team/game", PitchesPerPA: "pitches/PA", ErrorsPerGame: "errors/game",
	PitchesPerGame: "pitches/game", Contact90BA: "Contact90 BA", Contact30BA: "Contact30 BA",
	EVMean: "mean EV (mph)", GBPct: "GB%", LDPct: "LD%", FBPct: "FB%", PUPct: "PU%", BarrelPct: "barrel%", PullPct: "pull%",
	PowerEVGap: "Power90-30 EV",
}

// show prints a value of metric name; a tolerance (delta) in percentage
// points for percentages.
func show(name string, v float64) string {
	switch formats[name] {
	case formatAvg:
		s := fmt.Sprintf("%.3f", v)
		if v >= 0 && v < 1 {
			s = s[1:] // .245
		}
		return s
	case formatPct:
		return fmt.Sprintf("%.1f%%", 100*v)
	case formatWhole:
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

// showDelta prints a tolerance: ±.010, ±2.0, ±0.15, ±15.
func showDelta(name string, d float64) string {
	if formats[name] == formatPct {
		return fmt.Sprintf("±%.1f", 100*d)
	}
	return "±" + show(name, d)
}

// shorts are the sweep table's column heads.
var shorts = map[string]string{
	BA: "BA", OBP: "OBP", SLG: "SLG", KPct: "K%", BBPct: "BB%", HRPerPA: "HR/PA", BABIP: "BABIP",
	RunsPerTeamGame: "R/G", PitchesPerPA: "P/PA", ErrorsPerGame: "E/G", PitchesPerGame: "P/G",
	EVMean: "EV", GBPct: "GB%", LDPct: "LD%", FBPct: "FB%", PUPct: "PU%", BarrelPct: "Brl%", PullPct: "Pull%",
}

// Short is a metric's column head in a compact table, padded to a fixed
// width that ShortValue matches.
func Short(name string) string { return fmt.Sprintf("%6s", shorts[name]) }

// ShortValue is a row's value for a compact table, with a ! when it fails
// and a ~ when it warns.
func ShortValue(r Row) string {
	mark := " "
	switch r.Status {
	case StatusFail:
		mark = "!"
	case StatusWarn:
		mark = "~"
	}
	return fmt.Sprintf("%5s%s", show(r.Name, r.Value), mark)
}
