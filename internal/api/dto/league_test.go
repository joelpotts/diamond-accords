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

// A division is ordered by win percentage, then run differential, then
// team id (E12.1), with games behind its leader.
func TestStandingsOrder(t *testing.T) {
	rows := []store.StandingRow{
		team("a", "D", 5, 5, 40, 40), // .500, +0
		team("b", "D", 5, 5, 50, 40), // .500, +10
		team("c", "D", 6, 4, 30, 40), // .600
		team("d", "D", 5, 5, 40, 40), // .500, +0: after a by id
		team("e", "D", 4, 6, 60, 20), // .400 despite +40
	}
	got := NewStandings("S", rows, StandingsOptions{}).Leagues[0].Divisions[0].Teams
	var order, gb []string
	for _, r := range got {
		order, gb = append(order, r.Team.ID), append(gb, r.GB)
	}
	if want := []string{"c", "b", "a", "d", "e"}; !equal(order, want) {
		t.Errorf("order %v, want %v", order, want)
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

// While sealed (E17.1) the order skips the run differential, which would
// leak it, and no row carries runs.
func TestSealedStandingsOrder(t *testing.T) {
	rows := []store.StandingRow{
		team("a", "D", 5, 5, 40, 40), // .500, +0
		team("b", "D", 5, 5, 50, 40), // .500, +10: by id now, after a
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
