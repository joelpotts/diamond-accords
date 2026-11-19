package calibration

import (
	"fmt"
	"math"
	"strings"
)

// Statuses.
const (
	StatusPass = "pass"
	StatusWarn = "warn"
	StatusFail = "fail"
)

// eps absorbs float noise at the band edges: a value exactly on a bound
// (.255 with .245 ± .010) passes.
const eps = 1e-9

// Row is one metric against its target.
type Row struct {
	Target
	Value  float64
	Status string
}

// Report is a run's metrics against the targets.
type Report struct {
	Rows     []Row
	Extremes []Row // empty when the extremes weren't run
	Pass     bool  // no fail
	Warnings int
}

// Status compares a value with a target: fail outside [Min, Max], warn
// outside [WarnMin, WarnMax], else pass. The bounds are inclusive.
func Status(v float64, t Target) string {
	switch {
	case math.IsNaN(v) || v < t.Min-eps || v > t.Max+eps:
		return StatusFail
	case t.WarnMin != nil && v < *t.WarnMin-eps, t.WarnMax != nil && v > *t.WarnMax+eps:
		return StatusWarn
	}
	return StatusPass
}

// Compare checks every metric, and every extreme m has, against its
// target. A missing metric fails.
func Compare(m Metrics, t Targets) Report {
	r := Report{Pass: true}
	row := func(tg Target, v float64, ok bool) Row {
		s := StatusFail
		if ok {
			s = Status(v, tg)
		}
		switch s {
		case StatusFail:
			r.Pass = false
		case StatusWarn:
			r.Warnings++
		}
		return Row{Target: tg, Value: v, Status: s}
	}
	for _, tg := range t.Metrics {
		v, ok := m[tg.Name]
		r.Rows = append(r.Rows, row(tg, v, ok))
	}
	for _, tg := range t.Extremes {
		if v, ok := m[tg.Name]; ok {
			r.Extremes = append(r.Extremes, row(tg, v, true))
		}
	}
	return r
}

// Result is the last line: PASS or FAIL, with the warnings.
func (r Report) Result() string {
	res := "PASS"
	if !r.Pass {
		res = "FAIL"
	}
	switch r.Warnings {
	case 0:
		return res
	case 1:
		return res + " (1 warning)"
	}
	return fmt.Sprintf("%s (%d warnings)", res, r.Warnings)
}

// Table is the text report's body: one line per metric, the extremes and
// the result.
func (r Report) Table() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-16s %8s %12s %8s   %s\n", "metric", "value", "target", "tol", "status")
	for _, row := range r.Rows {
		target := show(row.Name, row.Lo)
		if row.IsRange() {
			target += "–" + show(row.Name, row.Hi)
		}
		fmt.Fprintf(&b, "%-16s %8s %12s %8s   %s\n", labels[row.Name], show(row.Name, row.Value), target,
			showDelta(row.Name, row.Tol), strings.ToUpper(row.Status))
	}
	if len(r.Extremes) > 0 {
		parts := make([]string, len(r.Extremes))
		for i, row := range r.Extremes {
			parts[i] = fmt.Sprintf("%s %s (%s)", labels[row.Name], show(row.Name, row.Value), strings.ToUpper(row.Status))
		}
		fmt.Fprintf(&b, "extremes: %s\n", strings.Join(parts, "  "))
	}
	fmt.Fprintf(&b, "RESULT: %s\n", r.Result())
	return b.String()
}

// JSON is the report for CI (--json): see docs/testing.md.
type JSON struct {
	EngineVersion string        `json:"engineVersion"`
	SimConfigHash string        `json:"simConfigHash"`
	League        string        `json:"league"`
	Games         int           `json:"games"`
	ExtremesGames int           `json:"extremesGames"`
	Seed          uint64        `json:"seed"`
	Overrides     []string      `json:"overrides,omitempty"` // simcli calibrate --set (E13.2)
	ElapsedMs     int64         `json:"elapsedMs"`           // varies run to run: leave it out of comparisons
	Metrics       []JSONMetric  `json:"metrics"`
	Extremes      []JSONExtreme `json:"extremes"`
	Counts        Counts        `json:"counts"`
	Pass          bool          `json:"pass"`
}

// JSONMetric is one league metric. For a range target, Target is absent
// and TargetMin/TargetMax hold the range.
type JSONMetric struct {
	Name      string   `json:"name"`
	Value     float64  `json:"value"`
	Target    *float64 `json:"target,omitempty"`
	TargetMin *float64 `json:"targetMin,omitempty"`
	TargetMax *float64 `json:"targetMax,omitempty"`
	Min       float64  `json:"min"`
	Max       float64  `json:"max"`
	WarnMin   *float64 `json:"warnMin,omitempty"`
	WarnMax   *float64 `json:"warnMax,omitempty"`
	Status    string   `json:"status"`
}

// JSONExtreme is one extreme; its bounds are one-sided.
type JSONExtreme struct {
	Name    string   `json:"name"`
	Value   float64  `json:"value"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	WarnMin *float64 `json:"warnMin,omitempty"`
	WarnMax *float64 `json:"warnMax,omitempty"`
	Status  string   `json:"status"`
}

// round keeps the JSON readable and stable: 6 decimals.
func round(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func roundPtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := round(*p)
	return &v
}

func finite(v float64) *float64 {
	if math.IsInf(v, 0) {
		return nil
	}
	v = round(v)
	return &v
}

// JSONRows fills the report's metrics and extremes.
func (r Report) JSONRows() ([]JSONMetric, []JSONExtreme) {
	ms := make([]JSONMetric, 0, len(r.Rows))
	for _, row := range r.Rows {
		m := JSONMetric{Name: row.Name, Value: round(row.Value), Min: round(row.Min), Max: round(row.Max),
			WarnMin: roundPtr(row.WarnMin), WarnMax: roundPtr(row.WarnMax), Status: row.Status}
		if row.IsRange() {
			m.TargetMin, m.TargetMax = finite(row.Lo), finite(row.Hi)
		} else {
			m.Target = finite(row.Lo)
		}
		ms = append(ms, m)
	}
	xs := make([]JSONExtreme, 0, len(r.Extremes))
	for _, row := range r.Extremes {
		xs = append(xs, JSONExtreme{Name: row.Name, Value: round(row.Value), Min: finite(row.Min), Max: finite(row.Max),
			WarnMin: roundPtr(row.WarnMin), WarnMax: roundPtr(row.WarnMax), Status: row.Status})
	}
	return ms, xs
}
