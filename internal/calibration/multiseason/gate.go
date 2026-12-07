package multiseason

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Gate is config/multiseason.yaml (E22.2). It isn't an engine constant,
// so editing it doesn't change the engine version. A run is compared with
// itself: the mean of the last Window seasons against the first Window.
type Gate struct {
	Window int                  `yaml:"window"`
	Drift  map[string]Threshold `yaml:"drift"`  // |last - first|, on the metric's own scale; fail 0 = warn only
	Bounds map[string]Bounds    `yaml:"bounds"` // every season, absolute
	Spread struct {
		WinPctSD   Ratio    `yaml:"win_pct_sd"`
		QualitySD  Ratio    `yaml:"quality_sd"`
		QualityGap Increase `yaml:"quality_gap"`
	} `yaml:"spread"`
	Hopper struct {
		MaxResets Threshold `yaml:"maxResets"` // per 20 seasons, scaled to the run
		MinResets struct {
			Warn float64 `yaml:"warn"`
		} `yaml:"minResets"` // per 20 seasons; only for runs of 20 seasons or more
	} `yaml:"hopper"`
	Firing struct {
		NoEffectShare struct {
			Fail     float64 `yaml:"fail"`
			Warn     float64 `yaml:"warn"`
			MinDrawn int     `yaml:"minDrawn"` // only items drawn at least this often
		} `yaml:"noEffectShare"`
		NeverDrawn        string `yaml:"neverDrawn"`        // off, warn or fail
		TeamAbilitySilent string `yaml:"teamAbilitySilent"` // off, warn or fail
	} `yaml:"firing"`
	Caps string `yaml:"caps"` // always fail
}

// Threshold fails above Fail and warns above Warn.
type Threshold struct {
	Fail float64 `yaml:"fail"`
	Warn float64 `yaml:"warn"`
}

// Bounds fails outside [Min, Max].
type Bounds struct {
	Min float64 `yaml:"min"`
	Max float64 `yaml:"max"`
}

// Ratio fails when last/first is above FailRatio, warns above WarnRatio.
type Ratio struct {
	FailRatio float64 `yaml:"failRatio"`
	WarnRatio float64 `yaml:"warnRatio"`
}

// Increase fails when last - first is above FailIncrease, warns above
// WarnIncrease.
type Increase struct {
	FailIncrease float64 `yaml:"failIncrease"`
	WarnIncrease float64 `yaml:"warnIncrease"`
}

// Rule levels.
const (
	LevelOff  = "off"
	LevelWarn = "warn"
	LevelFail = "fail"
)

// LoadGate reads and validates a gate file.
func LoadGate(path string) (Gate, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Gate{}, err
	}
	g, err := ParseGate(b)
	if err != nil {
		return Gate{}, fmt.Errorf("%s: %w", path, err)
	}
	return g, nil
}

// ParseGate decodes a gate (unknown keys are errors) and validates it,
// reporting every problem.
func ParseGate(b []byte) (Gate, error) {
	var g Gate
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&g); err != nil {
		return Gate{}, fmt.Errorf("multiseason gate: %w", err)
	}
	if err := g.Validate(); err != nil {
		return Gate{}, err
	}
	return g, nil
}

// Validate reports every problem, naming the key.
func (g Gate) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	pos := func(v float64) bool { return v > 0 && !math.IsInf(v, 0) && !math.IsNaN(v) }
	if g.Window < 1 {
		add("window (%d): want at least 1", g.Window)
	}
	if len(g.Drift) == 0 {
		add("drift: want at least one metric")
	}
	for _, m := range sortedKeys(g.Drift) {
		t := g.Drift[m]
		if !slices.Contains(OffenseMetrics, m) {
			add("drift.%s: unknown metric (want one of %s)", m, strings.Join(OffenseMetrics, ", "))
		}
		if !pos(t.Warn) || (t.Fail != 0 && (!pos(t.Fail) || t.Warn >= t.Fail)) {
			add("drift.%s: warn %v, fail %v: want 0 < warn < fail, or fail left out (warn only)", m, t.Warn, t.Fail)
		}
	}
	for _, m := range sortedKeys(g.Bounds) {
		b := g.Bounds[m]
		if !slices.Contains(OffenseMetrics, m) {
			add("bounds.%s: unknown metric (want one of %s)", m, strings.Join(OffenseMetrics, ", "))
		}
		if !(b.Min < b.Max) || b.Min < 0 {
			add("bounds.%s: min %v, max %v: want 0 <= min < max", m, b.Min, b.Max)
		}
	}
	for _, r := range []struct {
		key string
		r   Ratio
	}{{"spread.win_pct_sd", g.Spread.WinPctSD}, {"spread.quality_sd", g.Spread.QualitySD}} {
		if !(r.r.WarnRatio > 1) || r.r.WarnRatio >= r.r.FailRatio || math.IsInf(r.r.FailRatio, 0) {
			add("%s: warnRatio %v, failRatio %v: want 1 < warnRatio < failRatio", r.key, r.r.WarnRatio, r.r.FailRatio)
		}
	}
	if q := g.Spread.QualityGap; !pos(q.WarnIncrease) || q.WarnIncrease >= q.FailIncrease {
		add("spread.quality_gap: warnIncrease %v, failIncrease %v: want 0 < warnIncrease < failIncrease", q.WarnIncrease, q.FailIncrease)
	}
	if h := g.Hopper.MaxResets; !pos(h.Warn) || h.Warn >= h.Fail {
		add("hopper.maxResets: warn %v, fail %v: want 0 < warn < fail", h.Warn, h.Fail)
	}
	if w := g.Hopper.MinResets.Warn; w < 0 || w >= g.Hopper.MaxResets.Warn {
		add("hopper.minResets.warn (%v): want 0 to below hopper.maxResets.warn (%v)", w, g.Hopper.MaxResets.Warn)
	}
	n := g.Firing.NoEffectShare
	if !pos(n.Warn) || n.Warn >= n.Fail || n.Fail > 1 {
		add("firing.noEffectShare: warn %v, fail %v: want 0 < warn < fail <= 1", n.Warn, n.Fail)
	}
	if n.MinDrawn < 1 {
		add("firing.noEffectShare.minDrawn (%d): want at least 1", n.MinDrawn)
	}
	for key, v := range map[string]string{"firing.neverDrawn": g.Firing.NeverDrawn, "firing.teamAbilitySilent": g.Firing.TeamAbilitySilent} {
		if v != LevelOff && v != LevelWarn && v != LevelFail {
			add("%s (%q): want off, warn or fail", key, v)
		}
	}
	if g.Caps != LevelFail {
		add("caps (%q): a cap violation always fails; want fail", g.Caps)
	}
	if len(errs) == 0 {
		return nil
	}
	slices.SortFunc(errs, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
	return fmt.Errorf("multiseason gate: %w", errors.Join(errs...))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// eps keeps a value exactly on a threshold inside it.
const eps = 1e-9

// above is the status of v against a warn and a fail threshold.
func above(v, warn, fail float64) string {
	switch {
	case v > fail+eps:
		return StatusFail
	case v > warn+eps:
		return StatusWarn
	}
	return StatusPass
}

// Windows is the window the run is judged with: the gate's, at most half
// the run (0 for a run of one season: no drift or spread rules).
func (g Gate) Windows(seasons int) int { return min(g.Window, seasons/2) }

// Evaluate runs every rule over r, filling r.Gate, r.Verdict and r.Pass.
func Evaluate(r *Report, g Gate) {
	r.Gate = nil
	add := func(rule, subject, status, format string, args ...any) {
		r.Gate = append(r.Gate, Row{Rule: rule, Subject: subject, Detail: fmt.Sprintf(format, args...), Status: status})
	}
	n := len(r.PerSeason)
	w := g.Windows(n)
	window := func(f func(Season) float64) (first, last float64) {
		var a, b []float64
		for i, s := range r.PerSeason {
			if i < w {
				a = append(a, f(s))
			}
			if i >= n-w {
				b = append(b, f(s))
			}
		}
		return Mean(a), Mean(b)
	}

	// Offense drift and bounds.
	for _, m := range OffenseMetrics {
		t, ok := g.Drift[m]
		if !ok {
			continue
		}
		if w == 0 {
			add("drift", m, StatusSkip, "needs at least 2 seasons")
			continue
		}
		first, last := window(func(s Season) float64 { return s.Offense[m] })
		d := math.Abs(last - first)
		fail, failText := t.Fail, fmt.Sprint(t.Fail)
		if fail == 0 { // warn only: the per-season bounds are the hard limit
			fail, failText = math.Inf(1), "off"
		}
		add("drift", m, above(d, t.Warn, fail), "first %d %.4f, last %d %.4f, |diff| %.4f (warn %v, fail %s)", w, first, w, last, d, t.Warn, failText)
	}
	for _, m := range OffenseMetrics {
		b, ok := g.Bounds[m]
		if !ok {
			continue
		}
		status, worst := StatusPass, ""
		for _, s := range r.PerSeason {
			if v := s.Offense[m]; v < b.Min-eps || v > b.Max+eps {
				status = StatusFail
				worst += fmt.Sprintf(" season %d %.3f;", s.Number, v)
			}
		}
		lo, hi := minMax(r.PerSeason, func(s Season) float64 { return s.Offense[m] })
		detail := fmt.Sprintf("every season in [%v, %v]: min %.3f, max %.3f", b.Min, b.Max, lo, hi)
		if worst != "" {
			detail += "; outside:" + strings.TrimSuffix(worst, ";")
		}
		add("bounds", m, status, "%s", detail)
	}

	// Spread.
	ratio := func(subject string, f func(Season) float64, rt Ratio) {
		if w == 0 {
			add("spread", subject, StatusSkip, "needs at least 2 seasons")
			return
		}
		first, last := window(f)
		q := 1.0
		if first > 0 {
			q = last / first
		}
		add("spread", subject, above(q, rt.WarnRatio, rt.FailRatio), "first %d %.4f, last %d %.4f, ratio %.3f (warn %v, fail %v)", w, first, w, last, q, rt.WarnRatio, rt.FailRatio)
	}
	ratio("win_pct_sd", func(s Season) float64 { return s.WinPctSD }, g.Spread.WinPctSD)
	ratio("quality_sd", func(s Season) float64 { return s.QualitySD }, g.Spread.QualitySD)
	if w == 0 {
		add("spread", "quality_gap", StatusSkip, "needs at least 2 seasons")
	} else {
		first, last := window(func(s Season) float64 { return s.QualityGap })
		gi := g.Spread.QualityGap
		add("spread", "quality_gap", above(last-first, gi.WarnIncrease, gi.FailIncrease),
			"first %d %.2f, last %d %.2f, increase %.2f (warn %v, fail %v)", w, first, w, last, last-first, gi.WarnIncrease, gi.FailIncrease)
	}

	// The Hopper.
	resets := 0
	for _, s := range r.PerSeason {
		if s.HopperTeam != "" {
			resets++
		}
	}
	scale := float64(n) / 20
	h := g.Hopper
	add("hopper", "resets", above(float64(resets), h.MaxResets.Warn*scale, h.MaxResets.Fail*scale),
		"%d resets in %d seasons (warn above %.2f, fail above %.2f: %v and %v per 20 seasons)", resets, n, h.MaxResets.Warn*scale, h.MaxResets.Fail*scale, h.MaxResets.Warn, h.MaxResets.Fail)
	if n >= 20 {
		status := StatusPass
		if float64(resets) < h.MinResets.Warn*scale-eps {
			status = StatusWarn
		}
		add("hopper", "min resets", status, "%d resets in %d seasons (warn below %.2f: %v per 20 seasons)", resets, n, h.MinResets.Warn*scale, h.MinResets.Warn)
	}

	// Firing: only with the offseason on (the baseline draws nothing).
	if r.Offseason {
		ne := g.Firing.NoEffectShare
		for _, it := range r.Items {
			if it.Drawn < ne.MinDrawn {
				continue
			}
			share := float64(it.NoEffect) / float64(it.Drawn)
			if st := above(share, ne.Warn, ne.Fail); st != StatusPass {
				add("firing", "item "+it.ID, st, "no effect %d of %d draws, %.2f (warn %v, fail %v)", it.NoEffect, it.Drawn, share, ne.Warn, ne.Fail)
			}
		}
		if lvl := g.Firing.NeverDrawn; lvl != LevelOff {
			for _, it := range r.Items {
				if it.Drawn == 0 {
					add("firing", "item "+it.ID, lvl, "never drawn in %d seasons", n)
				}
			}
			for _, c := range r.Categories {
				if c.N == 0 {
					add("firing", "category "+c.ID, lvl, "never drawn in %d seasons", n)
				}
			}
		}
		if lvl := g.Firing.TeamAbilitySilent; lvl != LevelOff {
			for _, ta := range r.TeamAbilities {
				if len(ta.Silent) > 0 {
					add("firing", "team ability "+ta.ID, lvl, "had games but never triggered: %s", strings.Join(ta.Silent, ", "))
				}
			}
		}
		add("firing", "items", StatusPass, "%d items, %d categories, %d team abilities checked", len(r.Items), len(r.Categories), len(r.TeamAbilities))
	}

	// Caps: always a failure.
	if len(r.CapViolations) == 0 {
		add("caps", "caps", StatusPass, "no attribute above min(generated + 15, max), no player over 3 abilities or 5 pitches, no two pieces in one slot")
	}
	for _, v := range r.CapViolations {
		add("caps", "caps", StatusFail, "%s", v)
	}

	r.Verdict, r.Pass = StatusPass, true
	for _, row := range r.Gate {
		switch row.Status {
		case StatusFail:
			r.Verdict, r.Pass = StatusFail, false
		case StatusWarn:
			if r.Verdict == StatusPass {
				r.Verdict = StatusWarn
			}
		}
	}
}

func minMax(ss []Season, f func(Season) float64) (lo, hi float64) {
	for i, s := range ss {
		v := f(s)
		if i == 0 || v < lo {
			lo = v
		}
		if i == 0 || v > hi {
			hi = v
		}
	}
	return lo, hi
}
