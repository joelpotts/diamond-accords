package abilities

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Modes of an analysis.
const (
	ModeAB  = "ab"
	ModeLog = "log"
)

// Ability is what the analysis needs to know about an ability.
type Ability struct {
	ID       string `json:"abilityId"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Polarity string `json:"polarity"`
}

// AbilityResult is one ability's balance numbers.
type AbilityResult struct {
	Ability
	Mode string `json:"mode"`
	// Games is the A/B pairs played, or in log mode the games the holders
	// played.
	Games int `json:"games"`
	// Procs is the ability_triggered events (log mode: in every game of the
	// season, whether or not it finished).
	Procs        int     `json:"procs"`
	ProcsPerGame float64 `json:"procsPerGame"`
	// ActivePAsPerGame is the plate appearances per game in which the
	// ability was active (its modifiers changed a roll, or it announced
	// itself). An ability that never announces still shows here.
	ActivePAsPerGame float64 `json:"activePAsPerGame"`
	// ProcsPerOpportunity is Procs per Opportunity; see Opportunity.
	Opportunity         string  `json:"opportunity"`
	ProcsPerOpportunity float64 `json:"procsPerOpportunity"`
	// RateDeltas are the holder's rates with the ability minus without it
	// (log mode: in plate appearances where it was active minus the rest),
	// by metric name.
	RateDeltas map[string]Estimate `json:"rateDeltas"`
	// KeyMetric is the rate that moved most, in standard errors.
	KeyMetric string `json:"keyMetric"`
	// A/B mode only: the holder's team's runs per game and win%.
	RunsPerGameDelta *Estimate `json:"runsPerGameDelta,omitempty"`
	WinPctDelta      *Estimate `json:"winPctDelta,omitempty"`
	// WPAPerGame is the win probability the holder's team gained across the
	// plate appearances where the ability was active, per game.
	WPAPerGame float64 `json:"wpaPerGame"`
	Flag       string  `json:"flag"`
	FlagReason string  `json:"flagReason,omitempty"`
}

// Report is a whole run: every ability, with what's needed to reproduce it.
type Report struct {
	Mode          string          `json:"mode"`
	EngineVersion string          `json:"engineVersion"`
	Games         int             `json:"games"` // A/B pairs per ability, or the season's games
	Seed          uint64          `json:"seed"`
	Season        string          `json:"season,omitempty"`
	Config        Config          `json:"thresholds"`
	WinExpectancy WEInfo          `json:"winExpectancy"`
	Note          string          `json:"note,omitempty"`
	Abilities     []AbilityResult `json:"abilities"`
}

// WEInfo says which win expectancy table a report used.
type WEInfo struct {
	EngineVersion string `json:"engineVersion"`
	Games         int    `json:"games"`
	// Stale is true if the table was built with another engine version.
	Stale bool `json:"stale"`
}

// ObservationalNote is printed with every log-mode report.
const ObservationalNote = "observational: the abilities fire in particular spots (late, close, runners on), and those plate appearances are compared with the holder's others, so differences are confounded; use --mode ab for the effect of an ability"

// analyze turns paired per-game records into a result. with[i] and
// without[i] are the same game (same seed) played with and without the
// ability.
func analyze(ab Ability, with, without []Rec, cfg Config) AbilityResult {
	res := baseResult(ab, ModeAB, len(with))
	z := cfg.z()
	var procs int
	var wpa float64
	for _, r := range with {
		procs += r.Procs
		wpa += r.WPA
	}
	finishCounts(&res, procs, wpa, with)

	xs, ys := pointers(with), pointers(without)
	ms := MetricsFor(ab.ID, ab.Role)
	res.RateDeltas = rateDeltas(ms, xs, ys, z)
	res.KeyMetric = keyMetric(ms, res.RateDeltas)

	runsA, runsB := make([]float64, len(with)), make([]float64, len(with))
	winA, winB := make([]float64, len(with)), make([]float64, len(with))
	for i := range with {
		runsA[i], runsB[i] = float64(with[i].RunsFor), float64(without[i].RunsFor)
		winA[i], winB[i] = float64(with[i].Win), float64(without[i].Win)
	}
	runs, win := PairedMean(runsA, runsB, z), PairedMean(winA, winB, z)
	res.RunsPerGameDelta, res.WinPctDelta = &runs, &win
	res.Flag, res.FlagReason = flagFor(res, cfg)
	return res
}

func baseResult(ab Ability, mode string, games int) AbilityResult {
	return AbilityResult{Ability: ab, Mode: mode, Games: games}
}

// finishCounts fills the proc rates and WPA from totals over recs.
func finishCounts(res *AbilityResult, procs int, wpa float64, recs []Rec) {
	n := float64(max(len(recs), 1))
	var active int
	for i := range recs {
		active += recs[i].ActivePAs
	}
	res.ActivePAsPerGame = round6(float64(active) / n)
	res.Procs = procs
	res.ProcsPerGame = round6(float64(procs) / n)
	res.WPAPerGame = round6(wpa / n)
	var opp int
	res.Opportunity, _ = Opportunity(res.Role, &Rec{})
	for i := range recs {
		_, k := Opportunity(res.Role, &recs[i])
		opp += k
	}
	if opp > 0 {
		res.ProcsPerOpportunity = round6(float64(procs) / float64(opp))
	}
}

func pointers(rs []Rec) []*Rec {
	out := make([]*Rec, len(rs))
	for i := range rs {
		out[i] = &rs[i]
	}
	return out
}

// rateDeltas estimates each metric over paired games.
func rateDeltas(ms []Metric, with, without []*Rec, z float64) map[string]Estimate {
	out := map[string]Estimate{}
	for _, m := range ms {
		xs, ys := with, without
		if m.Pair != nil {
			xs, ys = make([]*Rec, len(with)), make([]*Rec, len(with))
			for i := range with {
				xs[i], ys[i] = m.Pair(with[i], without[i])
			}
		}
		out[m.Name] = RateDelta(m.Terms, xs, ys, z)
	}
	return out
}

// keyMetric is the metric whose delta is largest in standard errors.
func keyMetric(ms []Metric, deltas map[string]Estimate) string {
	best, bestZ := "", -1.0
	for _, m := range ms {
		e, ok := deltas[m.Name]
		if z := math.Abs(e.Z()); ok && z > bestZ {
			best, bestZ = m.Name, z
		}
	}
	return best
}

// flagFor applies the thresholds in order: unexpected sign, strong, weak.
// In log mode only weak applies: the rates are confounded (an ability that
// needs two strikes is compared with plate appearances that never had
// them), so a big move there says where the ability fires, not what it
// does.
func flagFor(res AbilityResult, cfg Config) (flag, reason string) {
	if res.Mode == ModeLog {
		if res.ProcsPerGame < cfg.MinProcsPerGame && res.ActivePAsPerGame < cfg.MinProcsPerGame {
			return FlagWeak, fmt.Sprintf("fires %.3f times a game", res.ProcsPerGame)
		}
		return FlagNone, ""
	}
	ms := MetricsFor(res.ID, res.Role)
	// polarity is +1 for a boon and -1 for a negative ability: the sign
	// its effects should have for the holder.
	polarity := 1.0
	if res.Polarity == "negative" {
		polarity = -1
	}
	// A rate's z toward the holder's good.
	var against []string
	for _, m := range ms {
		if _, ok := res.RateDeltas[m.Name]; !ok || m.Good == 0 {
			continue
		}
		if z := res.RateDeltas[m.Name].Z() * float64(m.Good) * polarity; z <= -cfg.SignZ {
			against = append(against, fmt.Sprintf("%s %s (%.1f SE)", m.Label, signed(m, res.RateDeltas[m.Name].Delta), -z))
		}
	}
	if res.WinPctDelta != nil {
		if z := res.WinPctDelta.Z() * polarity; z <= -cfg.SignZ {
			against = append(against, fmt.Sprintf("win%% %+.1f pts (%.1f SE)", res.WinPctDelta.Delta*100, -z))
		}
	}
	if len(against) > 0 {
		who := "a boon that hurts its holder"
		if polarity < 0 {
			who = "a negative ability that helps its holder"
		}
		return FlagUnexpectedSign, who + ": " + strings.Join(against, ", ")
	}

	var strong []string
	if res.WinPctDelta != nil && math.Abs(res.WinPctDelta.Delta) > cfg.WinPctStrong {
		strong = append(strong, fmt.Sprintf("win%% %+.1f pts", res.WinPctDelta.Delta*100))
	}
	for _, m := range ms {
		e, ok := res.RateDeltas[m.Name]
		if ok && math.Abs(e.Delta) > cfg.Thresholds[m.Name] && !e.Contains(0) {
			strong = append(strong, fmt.Sprintf("%s %s", m.Label, signed(m, e.Delta)))
		}
	}
	if len(strong) > 0 {
		return FlagStrong, strings.Join(strong, ", ")
	}

	if res.ProcsPerGame < cfg.MinProcsPerGame && res.ActivePAsPerGame < cfg.MinProcsPerGame {
		return FlagWeak, fmt.Sprintf("fires %.3f times a game", res.ProcsPerGame)
	}
	significant := res.WinPctDelta != nil && !res.WinPctDelta.Contains(0)
	for _, m := range ms {
		significant = significant || (res.RateDeltas[m.Name].SE > 0 && !res.RateDeltas[m.Name].Contains(0))
	}
	if !significant {
		return FlagWeak, "nothing it changes is significant"
	}
	return FlagNone, ""
}

// signed formats a delta in the metric's unit: points for percentages,
// else a plain rate.
func signed(m Metric, v float64) string {
	if m.Points {
		return fmt.Sprintf("%+.1f pts", v*100)
	}
	return plainRate(v)
}

func plainRate(v float64) string {
	if math.Abs(v) < 10 && math.Abs(v) >= 0.0005 || v == 0 {
		s := fmt.Sprintf("%+.3f", v)
		if math.Abs(v) < 1 {
			s = strings.Replace(s, "0.", ".", 1)
		}
		return s
	}
	return fmt.Sprintf("%+.2f", v)
}

// halfWidth is the CI's half width.
func halfWidth(e Estimate) float64 { return (e.CIHigh - e.CILow) / 2 }

// deltaText is a delta with its CI half width, as the table shows it.
func deltaText(m Metric, e Estimate) string {
	if m.Points {
		return fmt.Sprintf("%+.1f±%.1f pts", e.Delta*100, halfWidth(e)*100)
	}
	return plainRate(e.Delta) + "±" + strings.TrimPrefix(strings.TrimPrefix(plainRate(halfWidth(e)), "+"), "-")
}

// Text is the report as a table.
func (r Report) Text() string {
	var b strings.Builder
	switch r.Mode {
	case ModeAB:
		fmt.Fprintf(&b, "abilities-report: A/B, %d games per ability (each with and without it, same seeds), seed %d, engine %s\n", r.Games, r.Seed, r.EngineVersion)
	default:
		fmt.Fprintf(&b, "abilities-report: log, season %s, %d games, engine %s\n", r.Season, r.Games, r.EngineVersion)
	}
	fmt.Fprintf(&b, "deltas are with the ability minus without it ± a %.0f%% CI; procs/g are its announcements and active/g the plate appearances where it changed a roll; WPA is the holder team's win probability gained in plate appearances where the ability was active\n", r.Config.Confidence*100)
	if r.Note != "" {
		fmt.Fprintf(&b, "%s\n", r.Note)
	}
	if r.WinExpectancy.Stale {
		fmt.Fprintf(&b, "note: win expectancy table is from engine %s: regenerate with --build-we\n", r.WinExpectancy.EngineVersion)
	}
	fmt.Fprintf(&b, "%-20s %-8s %7s %7s  %-30s %-17s %8s  %s\n", "ability", "role", "procs/g", "active/g", "key rate", "win% delta", "WPA/g", "flag")
	for _, a := range r.Abilities {
		ms := MetricsFor(a.ID, a.Role)
		key := "-"
		if i := slices.IndexFunc(ms, func(m Metric) bool { return m.Name == a.KeyMetric }); i >= 0 {
			key = ms[i].Label + " " + deltaText(ms[i], a.RateDeltas[a.KeyMetric])
		}
		win := "-"
		if a.WinPctDelta != nil {
			win = fmt.Sprintf("%+.1f±%.1f pts", a.WinPctDelta.Delta*100, halfWidth(*a.WinPctDelta)*100)
		}
		fmt.Fprintf(&b, "%-20s %-8s %7.2f %7.2f  %-30s %-17s %+8.3f  %s\n", a.ID, a.Role, a.ProcsPerGame, a.ActivePAsPerGame, key, win, a.WPAPerGame, a.Flag)
	}
	var notes []string
	for _, a := range r.Abilities {
		if a.Flag != "" && a.FlagReason != "" {
			notes = append(notes, fmt.Sprintf("  %s: %s (%s)", a.ID, a.Flag, a.FlagReason))
		}
	}
	if len(notes) > 0 {
		fmt.Fprintf(&b, "flags:\n%s\n", strings.Join(notes, "\n"))
	}
	return b.String()
}
