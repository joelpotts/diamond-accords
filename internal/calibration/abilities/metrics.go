package abilities

import "slices"

// Roles: where an ability's holder is put in an A/B run, and which rates
// describe them.
const (
	RoleBatter  = "batter"
	RolePitcher = "pitcher"
	RoleFielder = "fielder"
	RoleRunner  = "runner"
)

// RoleOf is the role to test an ability in, from its owner ("any" is tested
// as a batter).
func RoleOf(owner string) string {
	switch owner {
	case RolePitcher, RoleFielder, RoleRunner:
		return owner
	}
	return RoleBatter
}

// Metric is one rate in the report.
type Metric struct {
	Name  string
	Label string
	// Good is +1 if a higher value helps the holder, -1 if a lower one
	// does, 0 if neither does (steal attempts).
	Good int
	// Points shows the value as percentage points (K%), not a plain rate.
	Points bool
	Terms  []Term
	// Pair picks the two records to compare for a game; by default the
	// holder's game with the ability against the same game without it.
	Pair func(with, without *Rec) (x, y *Rec)
}

func one(*Rec) float64 { return 1 }

func bat(num, den func(Line) float64) Term {
	return Term{Num: func(r *Rec) float64 { return num(r.Bat) }, Den: func(r *Rec) float64 { return den(r.Bat) }}
}

func opp(num, den func(Line) float64, scale float64) Term {
	return Term{Num: func(r *Rec) float64 { return num(r.Opp) }, Den: func(r *Rec) float64 { return den(r.Opp) }, Scale: scale}
}

func f(get func(Line) int) func(Line) float64 { return func(l Line) float64 { return float64(get(l)) } }

var (
	lH   = f(func(l Line) int { return l.H })
	lAB  = f(func(l Line) int { return l.AB })
	lPA  = f(func(l Line) int { return l.PA })
	lTB  = f(func(l Line) int { return l.TB })
	lBB  = f(func(l Line) int { return l.BB })
	lSO  = f(func(l Line) int { return l.SO })
	lHR  = f(func(l Line) int { return l.HR })
	lOBN = f(func(l Line) int { return l.H + l.BB + l.HBP })
	lOBD = f(func(l Line) int { return l.AB + l.BB + l.HBP + l.SF })
)

var (
	batterMetrics = []Metric{
		{Name: "ba", Label: "BA", Good: 1, Terms: []Term{bat(lH, lAB)}},
		{Name: "obp", Label: "OBP", Good: 1, Terms: []Term{bat(lOBN, lOBD)}},
		{Name: "slg", Label: "SLG", Good: 1, Terms: []Term{bat(lTB, lAB)}},
		{Name: "k_pct", Label: "K%", Good: -1, Points: true, Terms: []Term{bat(lSO, lPA)}},
		{Name: "bb_pct", Label: "BB%", Good: 1, Points: true, Terms: []Term{bat(lBB, lPA)}},
		{Name: "hr_per_pa", Label: "HR/PA", Good: 1, Points: true, Terms: []Term{bat(lHR, lPA)}},
	}
	pitcherMetrics = []Metric{
		{Name: "k_pct", Label: "K%", Good: 1, Points: true, Terms: []Term{opp(lSO, lPA, 1)}},
		{Name: "bb_pct", Label: "BB%", Good: -1, Points: true, Terms: []Term{opp(lBB, lPA, 1)}},
		{Name: "opp_ba", Label: "opp BA", Good: -1, Terms: []Term{opp(lH, lAB, 1)}},
		{Name: "r_per_9", Label: "R/9", Good: -1, Terms: []Term{{
			Num: func(r *Rec) float64 { return float64(r.RA) }, Den: func(r *Rec) float64 { return float64(r.Outs) }, Scale: 27,
		}}},
	}
	fielderMetrics = []Metric{
		{Name: "err_per_chance", Label: "err/chance", Good: -1, Points: true, Terms: []Term{{
			Num: func(r *Rec) float64 { return float64(r.Errors) }, Den: func(r *Rec) float64 { return float64(r.BIP) },
		}}},
		{Name: "out_conv", Label: "outs/chance", Good: 1, Points: true, Terms: []Term{{
			Num: func(r *Rec) float64 { return float64(r.BIPOuts) }, Den: func(r *Rec) float64 { return float64(r.BIP) },
		}}},
		{Name: "assists_per_game", Label: "OF assists/g", Good: 1, Terms: []Term{{
			Num: func(r *Rec) float64 { return float64(r.Assists) }, Den: one,
		}}},
	}
	runnerMetrics = []Metric{
		{Name: "sb_att_per_game", Label: "SB att/g", Good: 0, Terms: []Term{{
			Num: func(r *Rec) float64 { return float64(r.SBAtt) }, Den: one,
		}}},
		{Name: "sb_pct", Label: "SB%", Good: 1, Points: true, Terms: []Term{{
			Num: func(r *Rec) float64 { return float64(r.SB) }, Den: func(r *Rec) float64 { return float64(r.SBAtt) },
		}}},
	}
	// Grudge Holder: the batters it cursed, after the curse against before
	// it (a negative delta is the curse working, which is good for the
	// pitcher). Both sides come from the game with the ability.
	cursedOPS = Metric{
		Name: "cursed_ops", Label: "cursed OPS", Good: -1,
		Terms: []Term{bat(lOBN, lOBD), bat(lTB, lAB)},
		Pair: func(with, _ *Rec) (*Rec, *Rec) {
			return &Rec{Bat: with.CurseAfter}, &Rec{Bat: with.CurseBefore}
		},
	}
)

// MetricsFor is the rates reported for an ability in a role.
func MetricsFor(abilityID, role string) []Metric {
	var ms []Metric
	switch role {
	case RolePitcher:
		ms = slices.Clone(pitcherMetrics)
	case RoleFielder:
		ms = slices.Clone(fielderMetrics)
	case RoleRunner:
		ms = slices.Clone(runnerMetrics)
	default:
		ms = slices.Clone(batterMetrics)
	}
	if abilityID == "grudge_holder" {
		ms = append(ms, cursedOPS)
	}
	return ms
}

// AllMetricNames lists every metric any role reports, sorted: the keys of
// the thresholds in config/ability_balance.yaml.
func AllMetricNames() []string {
	var names []string
	for _, ms := range [][]Metric{batterMetrics, pitcherMetrics, fielderMetrics, runnerMetrics, {cursedOPS}} {
		for _, m := range ms {
			names = append(names, m.Name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// Opportunity is what an ability's procs are counted against: plate
// appearances for a batter or runner, batters faced for a pitcher, balls
// hit toward a fielder.
func Opportunity(role string, r *Rec) (label string, n int) {
	switch role {
	case RolePitcher:
		return "batters faced", r.Opp.PA
	case RoleFielder:
		return "balls hit toward", r.BIP
	}
	return "plate appearances", r.Bat.PA
}
