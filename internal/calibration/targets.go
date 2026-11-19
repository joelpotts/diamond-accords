package calibration

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"

	"go.yaml.in/yaml/v3"
)

// Target is what one metric should be: it fails outside [Min, Max] and
// warns outside [WarnMin, WarnMax] (when set). Lo and Hi are the target
// itself (equal for a point target), Tol the fail tolerance around it.
type Target struct {
	Name     string
	Lo, Hi   float64
	Tol      float64
	Min, Max float64 // may be infinite (one-sided extremes)
	WarnMin  *float64
	WarnMax  *float64
}

// IsRange reports whether the target is a range (runs per game) rather
// than a point (BA).
func (t Target) IsRange() bool { return t.Lo != t.Hi }

// Targets are the league metrics' and the extremes' targets, in report
// order.
type Targets struct {
	Metrics  []Target
	Extremes []Target
}

// LoadTargets reads a targets file (config/calibration.yaml). Targets
// aren't engine constants, so they're not part of the engine version.
func LoadTargets(path string) (Targets, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Targets{}, err
	}
	t, err := ParseTargets(data)
	if err != nil {
		return Targets{}, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

// targetsFile is the YAML:
//
//	metrics:
//	  ba: { target: 0.245, tolerance: 0.010, warn: 0.005 }   # a point
//	  runs_per_team_game: { range: [4.4, 4.7], tolerance: 0.2 } # warns outside the range
//	extremes:
//	  contact90_ba: { min: 0.290, warn_min: 0.300 }
type targetsFile struct {
	Metrics  map[string]metricSpec  `yaml:"metrics"`
	Extremes map[string]extremeSpec `yaml:"extremes"`
}

type metricSpec struct {
	Target    *float64  `yaml:"target"`
	Range     []float64 `yaml:"range"`
	Tolerance float64   `yaml:"tolerance"`
	Warn      *float64  `yaml:"warn"`
}

type extremeSpec struct {
	Min     *float64 `yaml:"min"`
	Max     *float64 `yaml:"max"`
	WarnMin *float64 `yaml:"warn_min"`
	WarnMax *float64 `yaml:"warn_max"`
}

// ParseTargets parses and checks a targets file: every metric and extreme
// exactly once, sensible bands.
func ParseTargets(data []byte) (Targets, error) {
	var f targetsFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return Targets{}, err
	}
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	for name := range f.Metrics {
		if !slices.Contains(MetricNames, name) {
			add("metrics: unknown metric %q (want one of %v)", name, MetricNames)
		}
	}
	for name := range f.Extremes {
		if !slices.Contains(ExtremeNames, name) {
			add("extremes: unknown extreme %q (want one of %v)", name, ExtremeNames)
		}
	}

	var t Targets
	for _, name := range MetricNames {
		s, ok := f.Metrics[name]
		if !ok {
			add("metrics: %s is missing", name)
			continue
		}
		tg := Target{Name: name, Tol: s.Tolerance}
		switch {
		case s.Target != nil && s.Range == nil:
			tg.Lo, tg.Hi = *s.Target, *s.Target
		case s.Target == nil && len(s.Range) == 2 && s.Range[0] <= s.Range[1]:
			tg.Lo, tg.Hi = s.Range[0], s.Range[1]
		default:
			add("metrics: %s: want a target or a range [lo, hi]", name)
			continue
		}
		if !(s.Tolerance >= 0) {
			add("metrics: %s: tolerance %v, want >= 0", name, s.Tolerance)
		}
		tg.Min, tg.Max = tg.Lo-s.Tolerance, tg.Hi+s.Tolerance
		switch {
		case s.Warn != nil:
			if *s.Warn < 0 || *s.Warn > s.Tolerance {
				add("metrics: %s: warn %v, want 0..tolerance", name, *s.Warn)
			}
			lo, hi := tg.Lo-*s.Warn, tg.Hi+*s.Warn
			tg.WarnMin, tg.WarnMax = &lo, &hi
		case tg.IsRange():
			lo, hi := tg.Lo, tg.Hi // a range warns outside itself
			tg.WarnMin, tg.WarnMax = &lo, &hi
		}
		t.Metrics = append(t.Metrics, tg)
	}
	for _, name := range ExtremeNames {
		s, ok := f.Extremes[name]
		if !ok {
			add("extremes: %s is missing", name)
			continue
		}
		tg := Target{Name: name, Min: math.Inf(-1), Max: math.Inf(1), WarnMin: s.WarnMin, WarnMax: s.WarnMax}
		if s.Min != nil {
			tg.Min = *s.Min
		}
		if s.Max != nil {
			tg.Max = *s.Max
		}
		if s.Min == nil && s.Max == nil {
			add("extremes: %s: want min or max", name)
		}
		if tg.Min > tg.Max || s.WarnMin != nil && *s.WarnMin < tg.Min || s.WarnMax != nil && *s.WarnMax > tg.Max {
			add("extremes: %s: the warn band must lie inside min..max", name)
		}
		// Shown as the target: the warn bound, else the fail bound.
		tg.Lo, tg.Hi = tg.Min, tg.Max
		t.Extremes = append(t.Extremes, tg)
	}
	if err := errors.Join(errs...); err != nil {
		return Targets{}, err
	}
	return t, nil
}
