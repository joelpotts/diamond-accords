package calibration

import (
	"fmt"
	"strings"
)

// Markdown renders a JSON report as a Markdown table: for the CI step
// summary and docs/calibration.md (E13.3). Warnings say WARN; failures are
// bold.
func Markdown(doc JSON) string {
	var b strings.Builder
	result := "PASS"
	if !doc.Pass {
		result = "FAIL"
	}
	fmt.Fprintf(&b, "**Calibration: %s** · engine `%s` · league %s · %d games (+%d extremes) · seed %d",
		result, doc.EngineVersion, doc.League, doc.Games, doc.ExtremesGames, doc.Seed)
	if len(doc.Overrides) > 0 {
		fmt.Fprintf(&b, " · overrides `%s`", strings.Join(doc.Overrides, "`, `"))
	}
	b.WriteString("\n\n| Metric | Value | Target | Tolerance | Status |\n|---|---:|---:|---:|---|\n")
	for _, m := range doc.Metrics {
		var target string
		var tol float64
		switch {
		case m.Target != nil:
			target, tol = show(m.Name, *m.Target), m.Max-*m.Target
		case m.TargetMin != nil && m.TargetMax != nil:
			target, tol = show(m.Name, *m.TargetMin)+"–"+show(m.Name, *m.TargetMax), m.Max-*m.TargetMax
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", labels[m.Name], show(m.Name, m.Value), target,
			showDelta(m.Name, round(tol)), mdStatus(m.Status))
	}
	for _, x := range doc.Extremes {
		var bounds []string
		if x.Min != nil {
			bounds = append(bounds, "≥ "+show(x.Name, *x.Min))
		}
		if x.Max != nil {
			bounds = append(bounds, "≤ "+show(x.Name, *x.Max))
		}
		var warn []string
		if x.WarnMin != nil {
			warn = append(warn, "warn < "+show(x.Name, *x.WarnMin))
		}
		if x.WarnMax != nil {
			warn = append(warn, "warn > "+show(x.Name, *x.WarnMax))
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", labels[x.Name], show(x.Name, x.Value), strings.Join(bounds, ", "),
			strings.Join(warn, ", "), mdStatus(x.Status))
	}
	return b.String()
}

func mdStatus(s string) string {
	switch s {
	case StatusFail:
		return "**FAIL**"
	case StatusWarn:
		return "WARN"
	}
	return "PASS"
}
