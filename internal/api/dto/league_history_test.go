package dto

import (
	"testing"

	"baseball-sim/internal/store"
)

// E23.2: the History page's seasons, teams, records and ties.
func TestNewHistory(t *testing.T) {
	team := func(id string) store.TeamRef {
		return store.TeamRef{ID: id, Abbrev: id, City: "City", Name: id, Colors: [2]string{"#000000", "#ffffff"}}
	}
	r := func(season string, n int, id string, rank, w, l, rs, ra, crowns int) store.HistoryResult {
		return store.HistoryResult{SeasonID: season, SeasonNumber: n, TeamID: id, Rank: rank, W: w, L: l, RS: rs, RA: ra, Crowns: crowns,
			Champion: rank == 1, RunnerUp: rank == 2, LastPlace: rank == 3}
	}
	v := store.HistoryView{
		Seasons: []store.HistorySeason{
			{ID: "S2", Number: 2, Name: "Two"},
			{ID: "S1", Number: 1, Name: "One", Sky: &store.Sky{Name: "Warning-Light Red", Hex: "#C8102E"}},
		},
		Results: []store.HistoryResult{
			// S1: a wins by 1 game; S2: b wins by 9. a and b both 70-44 (a tie for
			// the best record: the earlier season wins); c last twice.
			r("S1", 1, "a", 1, 70, 44, 600, 401, 3),
			r("S1", 1, "b", 2, 69, 45, 600, 450, 0),
			r("S1", 1, "c", 3, 31, 83, 300, 600, 0),
			r("S2", 2, "b", 1, 70, 44, 650, 401, 1),
			r("S2", 2, "a", 2, 61, 53, 712, 500, 3),
			r("S2", 2, "c", 3, 31, 83, 300, 700, 0),
		},
		Resets: []store.HopperResetView{{SeasonID: "S1", SeasonNumber: 1, Team: team("a"),
			Arrived: []store.HopperArrival{{FromHopper: true}, {}, {FromHopper: true}}}},
		PoolCount: 17,
		Teams:     []store.TeamRef{team("a"), team("b"), team("c"), team("d")},
	}
	h := NewHistory(v)

	if len(h.Seasons) != 2 || h.Seasons[0].ID != "S2" {
		t.Fatalf("seasons %+v", h.Seasons)
	}
	s1 := h.Seasons[1]
	if s1.Champion.Team.ID != "a" || s1.RunnerUp.Team.ID != "b" || s1.Last.Team.ID != "c" || s1.ChampionCrowns != 3 ||
		s1.Sky == nil || s1.Sky.Color != "#C8102E" || s1.Hopper == nil || s1.Hopper.Team.ID != "a" {
		t.Errorf("S1 %+v", s1)
	}
	if h.Seasons[0].Sky != nil || h.Seasons[0].Hopper != nil {
		t.Errorf("S2 %+v", h.Seasons[0])
	}

	byID := map[string]HistoryTeamDTO{}
	for _, tm := range h.Teams {
		byID[tm.Team.ID] = tm
	}
	// a: Hoppered in S1, but S2's close (after it) says 3 again in this
	// made-up data; the reset only zeroes crowns from its season on.
	if a := byID["a"]; a.Titles != 1 || a.Seasons != 2 || a.W != 131 || a.L != 97 || a.Pct != ".575" || a.Crowns != 3 || len(a.Hoppered) != 1 || a.Hoppered[0] != 1 {
		t.Errorf("a %+v", a)
	}
	if c := byID["c"]; c.LastPlaces != 2 || c.Titles != 0 {
		t.Errorf("c %+v", c)
	}
	if d := byID["d"]; d.Seasons != 0 || d.Pct != ".000" || d.Hoppered == nil {
		t.Errorf("a team without seasons: %+v", d)
	}
	if len(h.Teams) != 4 {
		t.Errorf("%d teams", len(h.Teams))
	}

	want := []struct {
		id, value, team string
		season          int
	}{
		{"best_season", "70-44", "a", 1}, // tied with b's S2: the earlier season
		{"worst_season", "31-83", "c", 1},
		{"most_titles", "1", "a", 0}, // a and b one each: a reached it first
		{"most_last_places", "2", "c", 0},
		{"most_runs", "712", "a", 2},
		{"fewest_runs_allowed", "401", "a", 1}, // tied with b's S2
		{"biggest_margin", "9 games", "b", 2},
	}
	if len(h.Records) != len(want) {
		t.Fatalf("records %+v", h.Records)
	}
	for i, w := range want {
		got := h.Records[i]
		if got.ID != w.id || got.Value != w.value || got.Team.ID != w.team || got.SeasonNumber != w.season || got.Label == "" {
			t.Errorf("record %d: %+v, want %+v", i, got, w)
		}
	}
	if h.Hopper.PoolCount != 17 || len(h.Hopper.Resets) != 1 || h.Hopper.Resets[0].Returns != 2 {
		t.Errorf("hopper %+v", h.Hopper)
	}
}

// A Hopper reset after a team's latest close zeroes its crowns; a single
// game's margin reads "1 game".
func TestNewHistoryResetAndMargin(t *testing.T) {
	a := store.TeamRef{ID: "a"}
	v := store.HistoryView{
		Seasons: []store.HistorySeason{{ID: "S1", Number: 1}},
		Results: []store.HistoryResult{
			{SeasonID: "S1", SeasonNumber: 1, TeamID: "a", Rank: 1, W: 10, L: 5, Crowns: 3, Champion: true},
			{SeasonID: "S1", SeasonNumber: 1, TeamID: "b", Rank: 2, W: 9, L: 6, RunnerUp: true},
		},
		Resets: []store.HopperResetView{{SeasonID: "S1", SeasonNumber: 1, Team: a}},
		Teams:  []store.TeamRef{a, {ID: "b"}},
	}
	h := NewHistory(v)
	if h.Teams[0].Crowns != 0 || h.Seasons[0].ChampionCrowns != 3 {
		t.Errorf("crowns after the reset: team %d, season %d", h.Teams[0].Crowns, h.Seasons[0].ChampionCrowns)
	}
	if m := h.Records[len(h.Records)-1]; m.ID != "biggest_margin" || m.Value != "1 game" {
		t.Errorf("margin %+v", m)
	}
}

// An empty league: every team with zeros, no seasons, no records.
func TestNewHistoryEmpty(t *testing.T) {
	h := NewHistory(store.HistoryView{Teams: []store.TeamRef{{ID: "a"}}})
	if h.Seasons == nil || len(h.Seasons) != 0 || h.Records == nil || len(h.Records) != 0 || h.Hopper.Resets == nil || len(h.Teams) != 1 {
		t.Errorf("empty %+v", h)
	}
}
