package multiseason

import (
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"baseball-sim/internal/calibration"
)

// labels are the offense metrics' short names.
var labels = map[string]string{
	calibration.RunsPerTeamGame: "R/G", calibration.BA: "BA", calibration.OBP: "OBP", calibration.SLG: "SLG",
	calibration.HRPerPA: "HR/PA", calibration.KPct: "K%", calibration.BBPct: "BB%", calibration.BABIP: "BABIP",
}

// show prints a metric value: .245, 22.0% or 4.52.
func show(m string, v float64) string {
	switch m {
	case calibration.KPct, calibration.BBPct, calibration.HRPerPA:
		return fmt.Sprintf("%.1f%%", 100*v)
	case calibration.RunsPerTeamGame:
		return fmt.Sprintf("%.2f", v)
	}
	return strings.Replace(fmt.Sprintf("%.3f", v), "0.", ".", 1)
}

func (r Report) reference(m string) string {
	for _, ref := range r.References {
		if ref.Metric != m {
			continue
		}
		if ref.Lo == ref.Hi {
			return show(m, ref.Lo)
		}
		return show(m, ref.Lo) + "-" + show(m, ref.Hi)
	}
	return "-"
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func short(hash string) string {
	if len(hash) > 12 {
		return hash[:12]
	}
	return hash
}

// Header is the text report's first line.
func (r Report) Header() string {
	return fmt.Sprintf("seasons: engine %s, league %s (%s), seed %d, %d seasons, %d teams, offseason %s, workers %d, %.1fs",
		r.EngineVersion, r.LeagueFile, short(r.LeagueHash), r.Seed, r.Seasons, r.Teams, onOff(r.Offseason), r.Workers,
		(time.Duration(r.ElapsedMs) * time.Millisecond).Seconds())
}

// Text is the full text report (Header first).
func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintln(&b, r.Header())

	fmt.Fprintln(&b, "\nSeasons")
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', tabwriter.AlignRight)
	head := []string{"#", "champion", "W-L"}
	for _, m := range OffenseMetrics {
		head = append(head, labels[m])
	}
	head = append(head, "win% SD", "quality SD", "gap", "Hopper", "returns")
	fmt.Fprintln(tw, strings.Join(head, "\t")+"\t")
	ref := []string{"ref", "", ""}
	for _, m := range OffenseMetrics {
		ref = append(ref, r.reference(m))
	}
	ref = append(ref, "", "", "", "", "")
	fmt.Fprintln(tw, strings.Join(ref, "\t")+"\t")
	for _, s := range r.PerSeason {
		row := []string{fmt.Sprint(s.Number), s.Champion, fmt.Sprintf("%d-%d", s.ChampionW, s.ChampionL)}
		for _, m := range OffenseMetrics {
			row = append(row, show(m, s.Offense[m]))
		}
		hop := s.HopperTeam
		if hop == "" {
			hop = "-"
		}
		row = append(row, fmt.Sprintf("%.3f", s.WinPctSD), fmt.Sprintf("%.2f", s.QualitySD), fmt.Sprintf("%.1f", s.QualityGap), hop, fmt.Sprint(s.Returns))
		fmt.Fprintln(tw, strings.Join(row, "\t")+"\t")
	}
	_ = tw.Flush()

	b.WriteString(r.section("Offense drift", "drift", "bounds"))
	b.WriteString(r.crowns())
	b.WriteString(r.section("Spread", "spread"))
	b.WriteString(r.firing())
	b.WriteString(r.section("Caps", "caps"))

	fmt.Fprintf(&b, "\nGate: %s\n", strings.ToUpper(r.Verdict))
	for _, row := range r.Gate {
		if row.Status == StatusWarn || row.Status == StatusFail {
			fmt.Fprintf(&b, "  %s  %s %s: %s\n", strings.ToUpper(row.Status), row.Rule, row.Subject, row.Detail)
		}
	}
	return b.String()
}

// section prints the gate rows of the given rules.
func (r Report) section(title string, rules ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s\n", title)
	if title == "Offense drift" {
		fmt.Fprintf(&b, "  (the calibration targets are for an all-average league; a generated league isn't expected to hit them)\n")
	}
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, row := range r.Gate {
		if slices.Contains(rules, row.Rule) {
			subject := row.Subject
			if l, ok := labels[subject]; ok {
				subject = l + " (ref " + r.reference(row.Subject) + ")"
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\n", strings.ToUpper(row.Status), subject, row.Detail)
		}
	}
	_ = tw.Flush()
	return b.String()
}

// crowns is the Crowns and the Hopper section.
func (r Report) crowns() string {
	var b strings.Builder
	fmt.Fprintln(&b, "\nCrowns and the Hopper")
	champs := map[string]bool{}
	resets, returns := 0, 0
	for _, s := range r.PerSeason {
		champs[s.Champion] = true
		var held []string
		for _, t := range sortedKeys(s.Crowns) {
			if n := s.Crowns[t]; n > 0 {
				held = append(held, fmt.Sprintf("%s %d", t, n))
			}
		}
		line := fmt.Sprintf("  season %d: crowns %s", s.Number, strings.Join(held, ", "))
		if s.HopperTeam != "" {
			resets++
			returns += s.Returns
			line += fmt.Sprintf("; the Hopper takes %s (%d from the pool)", s.HopperTeam, s.Returns)
		}
		fmt.Fprintln(&b, line)
	}
	fmt.Fprintf(&b, "  %d distinct champions, %d Hopper resets, %d returns from the pool\n", len(champs), resets, returns)
	for _, row := range r.Gate {
		if row.Rule == "hopper" {
			fmt.Fprintf(&b, "  %s  %s: %s\n", strings.ToUpper(row.Status), row.Subject, row.Detail)
		}
	}
	return b.String()
}

// firing is the Firing section.
func (r Report) firing() string {
	var b strings.Builder
	fmt.Fprintln(&b, "\nFiring")
	if !r.Offseason {
		fmt.Fprintln(&b, "  the offseason is off: no categories, items, Settlements, gear moves or team abilities")
	}
	if len(r.Items) > 0 {
		fmt.Fprintln(&b, "  items")
		tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', tabwriter.AlignRight)
		fmt.Fprintln(tw, "    item\tcandidate\tdrawn\tapplied\tno effect\t")
		for _, it := range r.Items {
			fmt.Fprintf(tw, "    %s\t%d\t%d\t%d\t%d\t\n", it.ID, it.Candidate, it.Drawn, it.Applied, it.NoEffect)
		}
		_ = tw.Flush()
	}
	counts := func(title string, cs []Count) {
		if len(cs) == 0 {
			return
		}
		parts := make([]string, len(cs))
		for i, c := range cs {
			parts[i] = fmt.Sprintf("%s %d", c.ID, c.N)
		}
		fmt.Fprintf(&b, "  %s: %s\n", title, strings.Join(parts, ", "))
	}
	counts("categories drawn", r.Categories)
	if len(r.Gear) > 0 {
		parts := make([]string, len(r.Gear))
		for i, g := range r.Gear {
			parts[i] = fmt.Sprintf("%s %d/%d/%d", g.Type, g.Standard, g.Custom, g.Prototype)
		}
		fmt.Fprintf(&b, "  gear made (standard/custom/prototype): %s\n", strings.Join(parts, ", "))
	}
	counts("gear events", r.GearMoves)
	for _, ta := range r.TeamAbilities {
		fmt.Fprintf(&b, "  team ability %s: %d seasons held, %d games active, %d triggers, %d announcements\n",
			ta.ID, ta.SeasonsHeld, ta.GamesActive, ta.Triggers, ta.Announced)
		if len(ta.Inactive) > 0 {
			fmt.Fprintf(&b, "    no game to apply in: %s\n", strings.Join(ta.Inactive, ", "))
		}
	}
	counts("Settlements", r.Settlements)
	if n := len(r.PerSeason); n > 0 {
		fmt.Fprintf(&b, "  the Lost & Found after the last Reveal: %d pieces\n", r.PerSeason[n-1].LostFound)
	}
	for _, row := range r.Gate {
		if row.Rule == "firing" && row.Status != StatusPass {
			fmt.Fprintf(&b, "  %s  %s: %s\n", strings.ToUpper(row.Status), row.Subject, row.Detail)
		}
	}
	return b.String()
}

// Markdown is the CI job summary: the verdict, the season table and every
// rule.
func Markdown(r Report) string {
	var b strings.Builder
	icon := map[string]string{StatusPass: "✅", StatusWarn: "⚠️", StatusFail: "❌", StatusSkip: "➖"}
	fmt.Fprintf(&b, "## Multi-season balance: %s %s\n\n", icon[r.Verdict], strings.ToUpper(r.Verdict))
	fmt.Fprintf(&b, "%d seasons of `%s` (seed %d, %d teams), offseason %s, engine `%s`.\n\n", r.Seasons, r.LeagueFile, r.Seed, r.Teams, onOff(r.Offseason), r.EngineVersion)
	head := []string{"#", "champion"}
	for _, m := range OffenseMetrics {
		head = append(head, labels[m])
	}
	head = append(head, "win% SD", "quality SD", "Hopper")
	fmt.Fprintf(&b, "| %s |\n|%s\n", strings.Join(head, " | "), strings.Repeat(" ---: |", len(head)))
	for _, s := range r.PerSeason {
		row := []string{fmt.Sprint(s.Number), fmt.Sprintf("%s (%d-%d)", s.Champion, s.ChampionW, s.ChampionL)}
		for _, m := range OffenseMetrics {
			row = append(row, show(m, s.Offense[m]))
		}
		hop := s.HopperTeam
		if hop == "" {
			hop = "-"
		}
		row = append(row, fmt.Sprintf("%.3f", s.WinPctSD), fmt.Sprintf("%.2f", s.QualitySD), hop)
		fmt.Fprintf(&b, "| %s |\n", strings.Join(row, " | "))
	}
	fmt.Fprintf(&b, "\n| | rule | subject | detail |\n| --- | --- | --- | --- |\n")
	for _, row := range r.Gate {
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", icon[row.Status], row.Rule, row.Subject, strings.ReplaceAll(row.Detail, "|", "\\|"))
	}
	return b.String()
}
