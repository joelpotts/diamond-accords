package dto

import (
	"testing"

	"baseball-sim/internal/store"
)

func team(id, div string, w, l, rs, ra int) store.StandingRow {
	r := store.StandingRow{W: w, L: l, RS: rs, RA: ra, LeagueName: "L", DivisionName: div, HasRecord: true}
	r.Team.ID, r.Team.LeagueID, r.Team.DivisionID = id, "L", div
	return r
}

// A division is ordered by win percentage, then head-to-head among the tied
// teams, then team id (E17.2), with games behind its leader. The run
// differential never orders anything.
func TestStandingsOrder(t *testing.T) {
	rows := []store.StandingRow{
		team("a", "D", 5, 5, 40, 40), // .500, +0
		team("b", "D", 5, 5, 50, 40), // .500, +10
		team("c", "D", 6, 4, 30, 40), // .600
		team("d", "D", 5, 5, 40, 40), // .500, +0
		team("e", "D", 4, 6, 60, 20), // .400 despite +40
	}
	order := func(h2h []store.PairRecord) []string {
		var out []string
		for _, r := range NewStandings("S", rows, StandingsOptions{H2H: HeadToHeadOf(h2h)}).Leagues[0].Divisions[0].Teams {
			out = append(out, r.Team.ID)
		}
		return out
	}
	// No head-to-head games: a, b and d by id, whatever their differential.
	if got, want := order(nil), []string{"c", "a", "b", "d", "e"}; !equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
	// d beat b twice, b beat a once: d 2-0, b 1-2, a 0-1 (.000) among them.
	h2h := []store.PairRecord{
		{TeamID: "d", OpponentID: "b", W: 2}, {TeamID: "b", OpponentID: "d", L: 2},
		{TeamID: "b", OpponentID: "a", W: 1}, {TeamID: "a", OpponentID: "b", L: 1},
		{TeamID: "e", OpponentID: "c", W: 3}, {TeamID: "c", OpponentID: "e", L: 3}, // no tie: ignored
	}
	if got, want := order(h2h), []string{"c", "d", "b", "a", "e"}; !equal(got, want) {
		t.Errorf("order with head-to-head %v, want %v", got, want)
	}
	got := NewStandings("S", rows, StandingsOptions{}).Leagues[0].Divisions[0].Teams
	var gb []string
	for _, r := range got {
		gb = append(gb, r.GB)
	}
	if want := []string{"-", "1", "1", "1", "2"}; !equal(gb, want) {
		t.Errorf("games behind %v, want %v", gb, want)
	}
	if got[0].Pct != ".600" || *got[4].Diff != 40 {
		t.Errorf("rows %+v", got)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// While sealed (E17.1) no row carries runs, and the order is the same as
// unsealed (the run differential is never a tiebreaker, E17.2).
func TestSealedStandingsOrder(t *testing.T) {
	rows := []store.StandingRow{
		team("a", "D", 5, 5, 40, 40), // .500, +0
		team("b", "D", 5, 5, 50, 40), // .500, +10: by id, after a
		team("c", "D", 6, 4, 30, 40), // .600
		team("d", "D", 5, 5, 40, 40), // .500
		team("e", "D", 4, 6, 60, 20), // .400
	}
	unsealsAt := "2026-12-19T00:00:00Z"
	s := NewStandings("S", rows, StandingsOptions{Sealed: true, UnsealsAt: &unsealsAt})
	got := s.Leagues[0].Divisions[0].Teams
	var order []string
	for _, r := range got {
		order = append(order, r.Team.ID)
		if r.RS != nil || r.RA != nil || r.Diff != nil {
			t.Errorf("%s carries runs while sealed: %+v", r.Team.ID, r)
		}
	}
	if want := []string{"c", "a", "b", "d", "e"}; !equal(order, want) {
		t.Errorf("order %v, want %v", order, want)
	}
	if !s.Sealed || s.UnsealsAt == nil || *s.UnsealsAt != unsealsAt {
		t.Errorf("standings %+v", s)
	}
}
