package dto

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"baseball-sim/internal/store"
)

// HistoryDTO is GET /history (E23.2): every audited season's champion,
// runner-up and last place, every team's honours and all-time record, the
// league's records and the Hopper's resets.
type HistoryDTO struct {
	Seasons []HistorySeasonDTO `json:"seasons"`
	Teams   []HistoryTeamDTO   `json:"teams"`
	Records []HistoryRecordDTO `json:"records"`
	Hopper  HistoryHopperDTO   `json:"hopper"`
}

// HistoryPlaceDTO is a team's place in a season and its record.
type HistoryPlaceDTO struct {
	Team TeamRef `json:"team"`
	W    int     `json:"w"`
	L    int     `json:"l"`
}

// HistorySeasonDTO is one audited season, newest first. ChampionCrowns
// is the champion's crowns after the close; Sky is the sky it chose for
// the next season, once the Reveal announced it; Hopper names the team its
// Reveal sent to the Hopper.
type HistorySeasonDTO struct {
	ID             string            `json:"id"`
	Number         int               `json:"number"`
	Name           string            `json:"name"`
	Champion       HistoryPlaceDTO   `json:"champion"`
	RunnerUp       HistoryPlaceDTO   `json:"runnerUp"`
	Last           HistoryPlaceDTO   `json:"last"`
	ChampionCrowns int               `json:"championCrowns"`
	Sky            *SkyDTO           `json:"sky,omitempty"`
	Hopper         *HistoryHopperTag `json:"hopper,omitempty"`
}

// HistoryHopperTag is the team a season's Reveal Hoppered.
type HistoryHopperTag struct {
	Team TeamRef `json:"team"`
}

// HistoryTeamDTO is a team's honours over the audited seasons: crowns
// now, all-time titles, seasons played, the all-time record, last places
// and the season numbers of its Hopper resets.
type HistoryTeamDTO struct {
	Team       TeamRef `json:"team"`
	Crowns     int     `json:"crowns"`
	Titles     int     `json:"titles"`
	Seasons    int     `json:"seasons"`
	W          int     `json:"w"`
	L          int     `json:"l"`
	Pct        string  `json:"pct"`
	LastPlaces int     `json:"lastPlaces"`
	Hoppered   []int   `json:"hoppered"`
}

// HistoryRecordDTO is one all-time record. SeasonNumber is set for a
// single-season record.
type HistoryRecordDTO struct {
	ID           string  `json:"id"`
	Label        string  `json:"label"`
	Value        string  `json:"value"`
	Team         TeamRef `json:"team"`
	SeasonNumber int     `json:"seasonNumber,omitempty"`
}

// HistoryHopperDTO is the pool's size and every reset, newest first.
type HistoryHopperDTO struct {
	PoolCount int                  `json:"poolCount"`
	Resets    []HistoryHopperReset `json:"resets"`
}

// HistoryHopperReset is one reset: the team and how many of its new
// players came back from the pool.
type HistoryHopperReset struct {
	SeasonID     string  `json:"seasonId"`
	SeasonNumber int     `json:"seasonNumber"`
	Team         TeamRef `json:"team"`
	Returns      int     `json:"returns"`
}

// NewHistory builds GET /history from the store's view. Ties in a record
// go to the earlier season, then the lower team ID, so the page never
// flips between equal records.
func NewHistory(v store.HistoryView) HistoryDTO {
	teams := make(map[string]TeamRef, len(v.Teams))
	for _, t := range v.Teams {
		teams[t.ID] = NewTeamRef(t)
	}
	bySeason := map[string][]store.HistoryResult{}
	for _, r := range v.Results {
		bySeason[r.SeasonID] = append(bySeason[r.SeasonID], r)
	}

	out := HistoryDTO{Seasons: []HistorySeasonDTO{}, Teams: []HistoryTeamDTO{}, Records: []HistoryRecordDTO{},
		Hopper: HistoryHopperDTO{PoolCount: v.PoolCount, Resets: []HistoryHopperReset{}}}

	// The resets, newest first, and the team each season's Reveal Hoppered.
	hoppered := map[string]store.HopperResetView{}
	for i := len(v.Resets) - 1; i >= 0; i-- {
		r := v.Resets[i]
		e := HistoryHopperReset{SeasonID: r.SeasonID, SeasonNumber: r.SeasonNumber, Team: NewTeamRef(r.Team)}
		for _, a := range r.Arrived {
			if a.FromHopper {
				e.Returns++
			}
		}
		out.Hopper.Resets = append(out.Hopper.Resets, e)
		hoppered[r.SeasonID] = r
	}

	for _, s := range v.Seasons {
		d := HistorySeasonDTO{ID: s.ID, Number: s.Number, Name: s.Name}
		for _, r := range bySeason[s.ID] {
			place := HistoryPlaceDTO{Team: teams[r.TeamID], W: r.W, L: r.L}
			switch {
			case r.Champion:
				d.Champion, d.ChampionCrowns = place, r.Crowns
			case r.RunnerUp:
				d.RunnerUp = place
			case r.LastPlace:
				d.Last = place
			}
		}
		if s.Sky != nil {
			d.Sky = &SkyDTO{Name: s.Sky.Name, Color: s.Sky.Hex}
		}
		if r, ok := hoppered[s.ID]; ok {
			d.Hopper = &HistoryHopperTag{Team: NewTeamRef(r.Team)}
		}
		out.Seasons = append(out.Seasons, d)
	}

	out.Teams = historyTeams(v, teams)
	out.Records = historyRecords(v.Results, teams)
	return out
}

// historyTeams sums each team's audited seasons. Its crowns are those
// after its latest audited season, or 0 when a Reveal since Hoppered it
// (both public), never teams.crowns, which the close moves before the
// Audit publishes it.
func historyTeams(v store.HistoryView, teams map[string]TeamRef) []HistoryTeamDTO {
	type acc struct {
		HistoryTeamDTO
		latest int // the season number of the crowns
	}
	by := make(map[string]*acc, len(v.Teams))
	for _, t := range v.Teams {
		by[t.ID] = &acc{HistoryTeamDTO: HistoryTeamDTO{Team: teams[t.ID], Hoppered: []int{}}}
	}
	for _, r := range v.Results { // by season number
		a, ok := by[r.TeamID]
		if !ok {
			continue
		}
		a.Seasons++
		a.W += r.W
		a.L += r.L
		if r.Champion {
			a.Titles++
		}
		if r.LastPlace {
			a.LastPlaces++
		}
		a.Crowns, a.latest = r.Crowns, r.SeasonNumber
	}
	for _, r := range v.Resets { // oldest first
		a, ok := by[r.Team.ID]
		if !ok {
			continue
		}
		a.Hoppered = append(a.Hoppered, r.SeasonNumber)
		if r.SeasonNumber >= a.latest {
			a.Crowns = 0
		}
	}
	out := make([]HistoryTeamDTO, 0, len(v.Teams))
	for _, t := range v.Teams {
		a := by[t.ID]
		a.Pct = pct(a.W, a.L)
		out = append(out, a.HistoryTeamDTO)
	}
	return out
}

// pctCmp orders two records by win percentage without floats: positive
// when a's is higher.
func pctCmp(aw, al, bw, bl int) int {
	return cmp.Compare(aw*(bw+bl), bw*(aw+al))
}

// historyRecords picks the seven records, in the documented order; none
// without an audited season.
func historyRecords(results []store.HistoryResult, teams map[string]TeamRef) []HistoryRecordDTO {
	out := []HistoryRecordDTO{}
	played := slices.DeleteFunc(slices.Clone(results), func(r store.HistoryResult) bool { return r.W+r.L == 0 })
	if len(played) == 0 {
		return out
	}
	// earlier season, then team ID
	order := func(a, b store.HistoryResult) int {
		return cmp.Or(cmp.Compare(a.SeasonNumber, b.SeasonNumber), cmp.Compare(a.SeasonID, b.SeasonID), cmp.Compare(a.TeamID, b.TeamID))
	}
	single := func(id, label string, better func(a, b store.HistoryResult) int, value func(store.HistoryResult) string) {
		best := slices.MinFunc(played, func(a, b store.HistoryResult) int { return cmp.Or(better(a, b), order(a, b)) })
		out = append(out, HistoryRecordDTO{ID: id, Label: label, Value: value(best), Team: teams[best.TeamID], SeasonNumber: best.SeasonNumber})
	}
	wl := func(r store.HistoryResult) string { return fmt.Sprintf("%d-%d", r.W, r.L) }

	single("best_season", "Best record", func(a, b store.HistoryResult) int { return -pctCmp(a.W, a.L, b.W, b.L) }, wl)
	single("worst_season", "Worst record", func(a, b store.HistoryResult) int { return pctCmp(a.W, a.L, b.W, b.L) }, wl)
	out = append(out, countRecord("most_titles", "Most titles", results, teams, func(r store.HistoryResult) bool { return r.Champion }))
	out = append(out, countRecord("most_last_places", "Most last-place finishes", results, teams, func(r store.HistoryResult) bool { return r.LastPlace }))
	single("most_runs", "Most runs in a season", func(a, b store.HistoryResult) int { return cmp.Compare(b.RS, a.RS) },
		func(r store.HistoryResult) string { return strconv.Itoa(r.RS) })
	single("fewest_runs_allowed", "Fewest runs allowed in a season", func(a, b store.HistoryResult) int { return cmp.Compare(a.RA, b.RA) },
		func(r store.HistoryResult) string { return strconv.Itoa(r.RA) })

	// the champion's wins minus the runner-up's, per season
	type margin struct {
		champ  store.HistoryResult
		margin int
	}
	var margins []margin
	champs := map[string]store.HistoryResult{}
	for _, r := range results {
		if r.Champion {
			champs[r.SeasonID] = r
		}
	}
	for _, r := range results { // by season
		if c, ok := champs[r.SeasonID]; ok && r.RunnerUp {
			margins = append(margins, margin{c, c.W - r.W})
		}
	}
	if len(margins) > 0 {
		m := slices.MinFunc(margins, func(a, b margin) int { return cmp.Or(cmp.Compare(b.margin, a.margin), order(a.champ, b.champ)) })
		games := "games"
		if m.margin == 1 {
			games = "game"
		}
		out = append(out, HistoryRecordDTO{ID: "biggest_margin", Label: "Biggest title margin", Value: fmt.Sprintf("%d %s", m.margin, games),
			Team: teams[m.champ.TeamID], SeasonNumber: m.champ.SeasonNumber})
	}
	return out
}

// countRecord is the team with the most seasons matching hit; a tie goes
// to the team that reached the count first, then the lower team ID.
func countRecord(id, label string, results []store.HistoryResult, teams map[string]TeamRef, hit func(store.HistoryResult) bool) HistoryRecordDTO {
	type acc struct {
		n   int
		seq int // the latest hit's place in results (by season): when it reached n
	}
	by := map[string]*acc{}
	for i, r := range results { // by season
		if !hit(r) {
			continue
		}
		a := by[r.TeamID]
		if a == nil {
			a = &acc{}
			by[r.TeamID] = a
		}
		a.n++
		a.seq = i
	}
	best := ""
	for _, t := range slices.Sorted(maps.Keys(by)) {
		if best == "" {
			best = t
			continue
		}
		a, b := by[t], by[best]
		if a.n > b.n || (a.n == b.n && a.seq < b.seq) {
			best = t
		}
	}
	if best == "" {
		return HistoryRecordDTO{ID: id, Label: label, Value: "0"}
	}
	return HistoryRecordDTO{ID: id, Label: label, Value: strconv.Itoa(by[best].n), Team: teams[best]}
}
