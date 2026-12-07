// Package multiseason is the multi-season balance report (E22.2): the
// numbers `simcli seasons` collects from N back-to-back seasons with the
// full offseason, the gate (config/multiseason.yaml) and the text,
// Markdown and JSON renderers. It is pure: internal/league/multiseason
// plays the seasons and fills a Report; this package only judges and
// prints it.
package multiseason

import (
	"math"

	"baseball-sim/internal/calibration"
)

// Verdicts and row statuses (calibration's).
const (
	StatusPass = calibration.StatusPass
	StatusWarn = calibration.StatusWarn
	StatusFail = calibration.StatusFail
	StatusSkip = "skip" // a rule with too little data (a run shorter than two seasons)
)

// OffenseMetrics are the per-season offense numbers, in report order.
var OffenseMetrics = []string{
	calibration.RunsPerTeamGame, calibration.BA, calibration.OBP, calibration.SLG,
	calibration.HRPerPA, calibration.KPct, calibration.BBPct, calibration.BABIP,
}

// Report is one run: what was played, every season's numbers, the run's
// firing counts and cap violations, and the gate's verdict. Its JSON is
// the --json file; the same flags give the same JSON apart from ElapsedMs
// (Workers is left out of it on purpose).
type Report struct {
	EngineVersion string              `json:"engineVersion"`
	LeagueFile    string              `json:"leagueFile"`
	LeagueHash    string              `json:"leagueHash"` // hex SHA-256 of the league file
	Seed          uint64              `json:"seed"`       // the league seed
	Seasons       int                 `json:"seasons"`
	Offseason     bool                `json:"offseason"` // false: the baseline (closes and the Hopper only)
	Teams         int                 `json:"teams"`
	Workers       int                 `json:"-"` // never changes the numbers, so not in the JSON
	ElapsedMs     int64               `json:"elapsedMs"`
	References    []Reference         `json:"references"` // config/calibration.yaml, for reference only
	PerSeason     []Season            `json:"perSeason"`
	Items         []ItemFiring        `json:"items"`
	Categories    []Count             `json:"categories"`
	Gear          []GearFiring        `json:"gear"`
	GearMoves     []Count             `json:"gearMoves"`
	TeamAbilities []TeamAbilityFiring `json:"teamAbilities"`
	Settlements   []Count             `json:"settlements"`
	CapViolations []string            `json:"capViolations"`
	Raises        []Raise             `json:"raises,omitempty"` // offseason on only (E22.3)
	Gate          []Row               `json:"gate"`
	Verdict       string              `json:"verdict"` // pass, warn or fail
	Pass          bool                `json:"pass"`    // no fail
}

// Reference is a calibration target shown next to the offense: the
// all-average league's, which a generated league isn't expected to hit
// (docs/calibration.md).
type Reference struct {
	Metric string  `json:"metric"`
	Lo     float64 `json:"lo"`
	Hi     float64 `json:"hi"` // equal to Lo for a point target
}

// Season is one season's numbers.
type Season struct {
	Number  int                `json:"number"`
	Games   int                `json:"games"`
	Offense map[string]float64 `json:"offense"` // OffenseMetrics, from this season's games only

	Champion   string         `json:"champion"`
	ChampionW  int            `json:"championW"`
	ChampionL  int            `json:"championL"`
	Crowns     map[string]int `json:"crowns"`                // every team's crowns after the close
	HopperTeam string         `json:"hopperTeam,omitempty"`  // the team the Hopper reset at this season's Reveal
	Returns    int            `json:"hopperReturns"`         // arrivals from the pool
	LostFound  int            `json:"lostAndFound"`          // pieces in the Lost & Found after the Reveal
	Settled    int            `json:"settlements,omitempty"` // Settlements paid at the Reveal

	WinPctSD     float64 `json:"winPctSd"`     // SD of the teams' win percentages
	QualitySD    float64 `json:"qualitySd"`    // SD of team quality
	QualityGap   float64 `json:"qualityGap"`   // best minus worst team quality
	QualityBest  float64 `json:"qualityBest"`  // the best team's quality
	QualityWorst float64 `json:"qualityWorst"` // the worst team's

	// As played (E22.3): the league's mean attributes as the game sees
	// them (gear included), from each team's first setup of the season.
	// Zero in a report from before E22.3.
	BatHitting  float64 `json:"batHitting,omitempty"`  // position players' Contact, Power, Eye, AvoidK, Gap
	BatFielding float64 `json:"batFielding,omitempty"` // position players' Range, Reaction, Hands, ArmStrength, ArmAccuracy
	Pitching    float64 `json:"pitching,omitempty"`    // pitchers' Velocity, Movement, Control
}

// Raise is the run's attribute raises in one group (E22.3): the sum of
// the ledger's positive attribute deltas, split by who received them in
// the audited season's lineup.
type Raise struct {
	Group    string `json:"group"` // Hitting, Running, Fielding, Pitching, General
	Batters  int    `json:"batters"`
	Pitchers int    `json:"pitchers"`
}

// ItemFiring is one candidate-pool item over the run (Settlement items
// are counted in Report.Settlements).
type ItemFiring struct {
	ID        string `json:"id"`
	Candidate int    `json:"candidate"` // times a Saturday candidate
	Drawn     int    `json:"drawn"`     // times drawn on Sunday
	Applied   int    `json:"applied"`   // times it changed something (drawn or as a fallback)
	NoEffect  int    `json:"noEffect"`  // times drawn and changed nothing: it didn't apply, or every change was capped away
}

// Count is a named count.
type Count struct {
	ID string `json:"id"`
	N  int    `json:"n"`
}

// GearFiring is the pieces of one gear type made in the run, by rarity.
type GearFiring struct {
	Type      string `json:"type"`
	Standard  int    `json:"standard"`
	Custom    int    `json:"custom"`
	Prototype int    `json:"prototype"`
}

// TeamAbilityFiring is one team ability over the run.
type TeamAbilityFiring struct {
	ID          string `json:"id"`
	SeasonsHeld int    `json:"seasonsHeld"` // grants (a team holding it for a season)
	GamesActive int    `json:"gamesActive"` // team-games with its hook
	Triggers    int    `json:"triggers"`    // events it changed (tagged team_active:<id>)
	Announced   int    `json:"announced"`   // team_ability_active events
	// Silent lists the grants (season and team) that had games but never
	// triggered; Inactive those that had no game (a Grudge whose target
	// the schedule never paired it with).
	Silent   []string `json:"silent"`
	Inactive []string `json:"inactive"`
}

// Row is one gate check.
type Row struct {
	Rule    string `json:"rule"`    // drift, bounds, spread, hopper, firing, caps
	Subject string `json:"subject"` // the metric, item or ability
	Detail  string `json:"detail"`  // the values and the threshold
	Status  string `json:"status"`
}

// round keeps six decimals, as calibration's JSON does, so the JSON
// doesn't print float noise.
func round(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

// Round rounds every float of s to six decimals (the driver calls it once
// per season).
func (s *Season) Round() {
	for k, v := range s.Offense {
		s.Offense[k] = round(v)
	}
	s.WinPctSD, s.QualitySD, s.QualityGap = round(s.WinPctSD), round(s.QualitySD), round(s.QualityGap)
	s.QualityBest, s.QualityWorst = round(s.QualityBest), round(s.QualityWorst)
	s.BatHitting, s.BatFielding, s.Pitching = round(s.BatHitting), round(s.BatFielding), round(s.Pitching)
}

// SD is the population standard deviation (0 for fewer than two values).
func SD(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	m := Mean(xs)
	var ss float64
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	return math.Sqrt(ss / float64(len(xs)))
}

// Mean is the arithmetic mean (0 for none).
func Mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}
