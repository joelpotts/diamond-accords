package items_test

import (
	"os"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

// The story's 6-team worked example (E19.6 §2) with the shipped items:
// Talent Subpoena and Glove Relic land with E19.5 and E19.3, so the
// Commuter Rail Pass and The Glove Blessing stand in for them. Final
// ranks are T01 (champion) .. T06 (last); seed 7 draws T06 0, T05 2,
// T04 1, T03 0 from offseason.draw:<team>.
func TestRevealWorkedExample(t *testing.T) {
	c := offseasontest.Context(t, 7, 6)
	reg := repoRegistry(t)
	slots := func(ids ...string) []offseason.Candidate {
		out := make([]offseason.Candidate, len(ids))
		for i, id := range ids {
			out[i] = offseason.Candidate{Slot: i + 1, ItemID: id}
		}
		return out
	}
	cands := []offseason.TeamCandidates{
		{TeamID: "T01", Candidates: slots("sleep_study", "premium_coverage", "altitude_training")},
		{TeamID: "T02", Candidates: slots("monastery_retreat", "framing_seminar", "limb_lease_program")},
		{TeamID: "T03", Candidates: slots("remedial_batting_clinic", "glove_blessing", "pep_talk_hologram")},
		{TeamID: "T04", Candidates: slots("deep_core_sample", "matching_jackets", "patch_notes_v2")},
		{TeamID: "T05", Candidates: slots("glove_blessing", "night_shift_bulbs", "hover_hog_tune_up")},
		{TeamID: "T06", Candidates: slots("commuter_rail_pass", "gene_polish", "team_building_retreat")},
	}
	// The Robo-Hounds' batters are all at their Contact and Eye cap, so the
	// Remedial Batting Clinic can't apply.
	for _, id := range c.League.Team("T03").Roster {
		p := c.League.Player(id)
		p.Attrs.Set(domain.Contact, c.Ceiling(id, domain.Contact))
		p.Attrs.Set(domain.Eye, c.Ceiling(id, domain.Eye))
	}
	jackets := 0
	for _, id := range c.League.Team("T04").Roster {
		if c.Headroom(id, domain.Consistency) > 0 {
			jackets++
		}
	}

	res, err := offseason.Reveal(c, reg, cands, offseason.Steps{})
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		team          domain.TeamID
		slot          int
		drawn, chosen string
	}
	want := []row{
		{"T06", 1, "commuter_rail_pass", "commuter_rail_pass"},
		{"T05", 3, "hover_hog_tune_up", "hover_hog_tune_up"},
		{"T04", 2, "matching_jackets", "matching_jackets"},
		{"T03", 1, "remedial_batting_clinic", "glove_blessing"}, // the fallback: slot 2
	}
	for i, w := range want {
		d := res.Draws[i]
		if d.TeamID != w.team || d.RevealOrder != i+1 || d.FinalRank != 6-i || d.Slot != w.slot || d.ItemID != w.drawn || d.AppliedID != w.chosen {
			t.Errorf("draw %d: %+v, want %+v", i+1, d, w)
		}
	}
	if !res.Draws[3].Fallback() {
		t.Error("the Robo-Hounds' draw isn't a fallback")
	}
	var order []domain.TeamID
	for _, d := range res.Draws {
		order = append(order, d.TeamID)
	}
	if !slices.Equal(order, []domain.TeamID{"T06", "T05", "T04", "T03", "T02", "T01"}) {
		t.Errorf("reveal order %v", order)
	}

	byOrder := map[int][]offseason.Change{}
	for _, ch := range res.Changes {
		byOrder[ch.RevealOrder] = append(byOrder[ch.RevealOrder], ch)
	}
	// Hover-Hog: the slowest player, Speed and Stealing.
	if hog := byOrder[2]; len(hog) != 1 || hog[0].ItemID != "hover_hog_tune_up" || hog[0].After.Attrs["Speed"] <= hog[0].Before.Attrs["Speed"] {
		t.Errorf("Hover-Hog rows %+v", hog)
	}
	// Matching Jackets: one row per player who moved.
	if got := byOrder[3]; len(got) != jackets || jackets == 0 {
		t.Errorf("Matching Jackets wrote %d rows, want %d (one per player with headroom)", len(got), jackets)
	}
	for _, ch := range byOrder[3] {
		if ch.ItemID != "matching_jackets" || ch.Kind != offseason.ChangeAttributes || ch.TeamID != "T04" {
			t.Errorf("jackets row %+v", ch)
		}
	}
	for _, ch := range byOrder[4] {
		if ch.ItemID != "glove_blessing" || ch.Source != offseason.SourceItem {
			t.Errorf("Robo-Hounds row %+v, want glove_blessing", ch)
		}
	}
	for i, ch := range res.Changes {
		if ch.Seq != i+1 {
			t.Fatalf("change %d has seq %d", i+1, ch.Seq)
		}
	}
}

// Every non-Hoppered team gets exactly one draw and at least one ledger
// row, and Seq runs 1..n, on a 20-team league with the full registry and
// candidates from the real Audit.
func TestRevealProperty(t *testing.T) {
	seeds := 100
	if testing.Short() {
		seeds = 10
	}
	pool, err := offseason.LoadCategories(os.DirFS("../../../content/categories"))
	if err != nil {
		t.Fatal(err)
	}
	reg := repoRegistry(t)
	for s := range seeds {
		seed := uint64(1000 + s)
		c := offseasontest.Context(t, seed, 20)
		audit, err := offseason.RunAudit(c, pool, reg, nil, nil)
		if err != nil {
			t.Fatalf("seed %d: audit: %v", seed, err)
		}
		var cands []offseason.TeamCandidates
		for _, at := range audit.Teams {
			cands = append(cands, offseason.TeamCandidates{TeamID: at.TeamID, Candidates: at.Candidates})
		}
		res, err := offseason.Reveal(c, reg, cands, offseason.Steps{})
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if len(res.Draws) != 20 {
			t.Fatalf("seed %d: %d draws", seed, len(res.Draws))
		}
		rows := map[domain.TeamID]int{}
		for i, ch := range res.Changes {
			if ch.Seq != i+1 {
				t.Fatalf("seed %d: change %d has seq %d", seed, i+1, ch.Seq)
			}
			rows[ch.TeamID]++
		}
		for _, d := range res.Draws {
			if d.Hoppered || d.ItemID == "" || rows[d.TeamID] == 0 {
				t.Errorf("seed %d: team %s: draw %+v, %d rows", seed, d.TeamID, d, rows[d.TeamID])
			}
		}
	}
}
