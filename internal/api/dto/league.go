package dto

import (
	"encoding/json"
	"fmt"
	"math"

	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/league/standings"
	"baseball-sim/internal/store"
	"baseball-sim/internal/teamabilities"
)

// The league pages' public types (E12.6). None holds a domain.Attributes or
// an attribute map: a player is shown by its visible Ratings only, and a
// reflection test fails if a field of that kind is ever added here.

// Record is a team's wins and losses.
type Record struct {
	W int `json:"w"`
	L int `json:"l"`
}

// TeamSummary is a team in GET /teams, with its record in the default
// season when it has one.
type TeamSummary struct {
	TeamRef
	League   string  `json:"league"`
	Division string  `json:"division"`
	Record   *Record `json:"record,omitempty"`
}

// PlayerSummary is a player in a list or a lineup: bio and visible ratings.
type PlayerSummary struct {
	PlayerRef
	Nickname  string   `json:"nickname,omitempty"`
	Bats      string   `json:"bats"`
	Throws    string   `json:"throws"`
	Positions []string `json:"positions"`
	Team      *TeamRef `json:"team,omitempty"` // the team they play for in the season
	Ratings   Ratings  `json:"ratings"`
}

// NewPlayerSummary converts a store player.
func NewPlayerSummary(p store.PublicPlayer) PlayerSummary {
	names := map[string]store.PlayerName{p.ID: {ID: p.ID, FirstName: p.FirstName, LastName: p.LastName, Nickname: p.Nickname}}
	s := PlayerSummary{
		PlayerRef: NewPlayerRef(p.ID, names), Nickname: p.Nickname, Bats: p.Bats, Throws: p.Throws,
		Positions: []string{}, Ratings: NewRatings(p.Ratings),
	}
	for _, pos := range p.Positions {
		s.Positions = append(s.Positions, pos.String())
	}
	if p.Team != nil {
		t := NewTeamRef(*p.Team)
		s.Team = &t
	}
	return s
}

// NewRatings converts visible ratings (no stamina: there is no fatigue).
func NewRatings(v ratings.Visible) Ratings {
	return Ratings{Batting: v.Batting, Power: v.Power, Running: v.Running, Fielding: v.Fielding,
		Catching: v.Catching, Pitching: v.Pitching, Overall: v.Overall}
}

// LineupEntry is one batting-order slot of a team (E12.4): the player, their
// abilities, and their season lines: batting for everyone (the pitcher
// bats), pitching and the repertoire for the pitcher. The lines are absent
// before the player's first game.
type LineupEntry struct {
	Slot      int             `json:"slot"` // 1-9
	Position  string          `json:"position"`
	Player    PlayerSummary   `json:"player"`
	Abilities []AbilityDTO    `json:"abilities"`
	Pitches   []PitchDTO      `json:"pitches,omitempty"`
	Batting   *SeasonBatting  `json:"batting,omitempty"`
	Pitching  *SeasonPitching `json:"pitching,omitempty"`
}

// TeamDetail is GET /teams/{id}: the lineup (pitcher included; there is no
// bench or bullpen) and the team's season so far.
type TeamDetail struct {
	TeamSummary
	LeagueName   string `json:"leagueName,omitempty"`
	DivisionName string `json:"divisionName,omitempty"`
	// DivisionRank is the team's place in its division (1 is first), as
	// the standings order it; 0 before the season's first game.
	DivisionRank int           `json:"divisionRank,omitempty"`
	Park         string        `json:"park"`
	Season       string        `json:"season"`
	Lineup       []LineupEntry `json:"lineup"`
	// TeamAbilities are the team's abilities for the season (E21.3).
	TeamAbilities []TeamAbilityDTO `json:"teamAbilities"`
	// Crowns are the team's current crowns and Titles its championships
	// ever; AllTime its record over closed seasons (E23.3).
	Crowns  int        `json:"crowns"`
	Titles  int        `json:"titles"`
	AllTime AllTimeDTO `json:"allTime"`
	// Grievances are the team's this season (E21.1): the one it filed and
	// the one against it. Absent when the season has none.
	Grievances *TeamGrievances `json:"grievances,omitempty"`
	PitcherID  string          `json:"pitcherId,omitempty"`
	// Stats are absent while the season's stats are sealed (E17.1), and so
	// are the lineup's season lines; Sealed and UnsealsAt say so.
	Stats     *TeamStats `json:"stats,omitempty"`
	Sealed    bool       `json:"sealed,omitempty"`
	UnsealsAt *string    `json:"unsealsAt,omitempty"`
}

// TeamStats are a team's season totals.
type TeamStats struct {
	Games    int            `json:"games"`
	RS       int            `json:"rs"`
	RA       int            `json:"ra"`
	Batting  SeasonBatting  `json:"batting"`
	Pitching SeasonPitching `json:"pitching"`
}

// PitchDTO is a pitch of a repertoire. The grade is visible (E1.2).
type PitchDTO struct {
	Kind  string `json:"kind"`
	Grade int    `json:"grade"`
}

// AbilityDTO is an ability a player has: its name, description, polarity and
// owner. Never the faction or origin (lore stays behind the scenes).
type AbilityDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Polarity    string `json:"polarity"`
	Owner       string `json:"owner,omitempty"`
}

// SeasonBatting is a batting line summed over a season.
type SeasonBatting struct {
	G   int      `json:"g"`
	PA  int      `json:"pa"`
	AB  int      `json:"ab"`
	R   int      `json:"r"`
	H   int      `json:"h"`
	D2B int      `json:"d2b"`
	D3B int      `json:"d3b"`
	HR  int      `json:"hr"`
	RBI int      `json:"rbi"`
	BB  int      `json:"bb"`
	SO  int      `json:"so"`
	HBP int      `json:"hbp"`
	SB  int      `json:"sb"`
	CS  int      `json:"cs"`
	AVG *float64 `json:"avg,omitempty"`
	OBP *float64 `json:"obp,omitempty"`
	SLG *float64 `json:"slg,omitempty"`
	OPS *float64 `json:"ops,omitempty"`
}

func ratio(n, d int) *float64 {
	if d == 0 {
		return nil
	}
	v := math.Round(1000*float64(n)/float64(d)) / 1000
	return &v
}

// NewSeasonBatting converts summed batting lines.
func NewSeasonBatting(b store.BattingTotals) SeasonBatting {
	out := SeasonBatting{G: b.G, PA: b.PA, AB: b.AB, R: b.R, H: b.H, D2B: b.D2B, D3B: b.D3B, HR: b.HR, RBI: b.RBI,
		BB: b.BB, SO: b.SO, HBP: b.HBP, SB: b.SB, CS: b.CS}
	out.AVG = ratio(b.H, b.AB)
	out.OBP = ratio(b.H+b.BB+b.HBP, b.AB+b.BB+b.HBP+b.SF)
	tb := b.H + b.D2B + 2*b.D3B + 3*b.HR
	out.SLG = ratio(tb, b.AB)
	if out.OBP != nil && out.SLG != nil {
		ops := math.Round(1000*(*out.OBP+*out.SLG)) / 1000
		out.OPS = &ops
	}
	return out
}

// SeasonPitching is a pitching line summed over a season.
type SeasonPitching struct {
	G    int      `json:"g"`
	IP   string   `json:"ip"`
	H    int      `json:"h"`
	R    int      `json:"r"`
	ER   int      `json:"er"`
	BB   int      `json:"bb"`
	SO   int      `json:"so"`
	HR   int      `json:"hr"`
	W    int      `json:"w"`
	L    int      `json:"l"`
	ERA  *float64 `json:"era,omitempty"`
	WHIP *float64 `json:"whip,omitempty"`
}

// NewSeasonPitching converts summed pitching lines.
func NewSeasonPitching(p store.PitchingTotals) SeasonPitching {
	out := SeasonPitching{G: p.G, IP: IP(p.Outs), H: p.H, R: p.R, ER: p.ER, BB: p.BB, SO: p.SO, HR: p.HR, W: p.W, L: p.L}
	if p.Outs > 0 {
		era := math.Round(100*27*float64(p.ER)/float64(p.Outs)) / 100
		whip := math.Round(100*3*float64(p.H+p.BB)/float64(p.Outs)) / 100
		out.ERA, out.WHIP = &era, &whip
	}
	return out
}

// PlayerSeason is a player's season so far. AVG, HR and ERA are at the top
// for the Live Game cards (E7.5); the full lines follow.
type PlayerSeason struct {
	ID       string          `json:"id"`
	AVG      *float64        `json:"avg,omitempty"`
	HR       *int            `json:"hr,omitempty"`
	ERA      *float64        `json:"era,omitempty"`
	Batting  *SeasonBatting  `json:"batting,omitempty"`
	Pitching *SeasonPitching `json:"pitching,omitempty"`
	// Sealed: the season's stats are sealed until its Audit (E17.1): no
	// lines, and the game log is empty.
	Sealed    bool    `json:"sealed,omitempty"`
	UnsealsAt *string `json:"unsealsAt,omitempty"`
}

// GameLogRow is one game of a player's log.
type GameLogRow struct {
	GameID   string          `json:"gameId"`
	GameDay  *int64          `json:"gameDay,omitempty"`
	EndedAt  *string         `json:"endedAt,omitempty"`
	Opponent string          `json:"opponent"`
	Home     bool            `json:"home"`
	Score    Score           `json:"score"`
	Batting  *SeasonBatting  `json:"batting,omitempty"`
	Pitching *SeasonPitching `json:"pitching,omitempty"`
}

// NewGameLogRow converts a log row.
func NewGameLogRow(r store.GameLogRow) GameLogRow {
	out := GameLogRow{GameID: r.GameID, GameDay: r.GameDay, EndedAt: r.EndedAt, Opponent: r.Opponent, Home: r.Home,
		Score: Score{Away: int(r.AwayScore), Home: int(r.HomeScore)}}
	if r.Batting != nil {
		b := NewSeasonBatting(*r.Batting)
		out.Batting = &b
	}
	if r.Pitching != nil {
		p := NewSeasonPitching(*r.Pitching)
		out.Pitching = &p
	}
	return out
}

// Page is the list envelope: a page of items and how many there are.
type Page[T any] struct {
	Items  []T `json:"items"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	Total  int `json:"total"`
}

// PlayerDetail is GET /players/{id}.
type PlayerDetail struct {
	PlayerSummary
	Pitches   []PitchDTO   `json:"pitches"`
	Abilities []AbilityDTO `json:"abilities"`
	Gear      []GearDTO    `json:"gear"` // slot order; empty slots absent (E20.3)
	// Hopper is the player's Hopper history (E22.1), only for a player who
	// has been in the pool.
	Hopper  *PlayerHopperDTO `json:"hopper,omitempty"`
	Season  PlayerSeason     `json:"season"`
	GameLog Page[GameLogRow] `json:"gameLog"`
	// Career is every unsealed season's lines (E17.3), whatever ?season=.
	Career Career `json:"career"`
}

// Career is a player's lines by season and team over the unsealed seasons
// (E17.3), and their sums. Batting and Pitching are absent with no rows of
// that kind.
type Career struct {
	Seasons  []CareerSeason  `json:"seasons"` // oldest first; [] for none
	Batting  *SeasonBatting  `json:"batting,omitempty"`
	Pitching *SeasonPitching `json:"pitching,omitempty"`
}

// CareerSeason is one season and team of a career.
type CareerSeason struct {
	Season   CareerSeasonRef `json:"season"`
	Team     TeamRef         `json:"team"`
	Batting  *SeasonBatting  `json:"batting,omitempty"`
	Pitching *SeasonPitching `json:"pitching,omitempty"`
}

// CareerSeasonRef names a career row's season.
type CareerSeasonRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// NewCareer converts career rows. The totals are the summed counts
// converted once, so rates come from the sums (never an average of rates).
func NewCareer(rows []store.CareerRow) Career {
	out := Career{Seasons: make([]CareerSeason, 0, len(rows))}
	var bat store.BattingTotals
	var pit store.PitchingTotals
	var hasBat, hasPit bool
	for _, r := range rows {
		cs := CareerSeason{Season: CareerSeasonRef{ID: r.SeasonID, Name: r.SeasonName}, Team: NewTeamRef(r.Team)}
		if b := r.Batting; b != nil {
			line := NewSeasonBatting(*b)
			cs.Batting, hasBat = &line, true
			bat = store.BattingTotals{G: bat.G + b.G, PA: bat.PA + b.PA, AB: bat.AB + b.AB, R: bat.R + b.R, H: bat.H + b.H,
				D2B: bat.D2B + b.D2B, D3B: bat.D3B + b.D3B, HR: bat.HR + b.HR, RBI: bat.RBI + b.RBI, BB: bat.BB + b.BB,
				SO: bat.SO + b.SO, HBP: bat.HBP + b.HBP, SB: bat.SB + b.SB, CS: bat.CS + b.CS, SF: bat.SF + b.SF}
		}
		if p := r.Pitching; p != nil {
			line := NewSeasonPitching(*p)
			cs.Pitching, hasPit = &line, true
			pit = store.PitchingTotals{G: pit.G + p.G, Outs: pit.Outs + p.Outs, BF: pit.BF + p.BF, H: pit.H + p.H, R: pit.R + p.R,
				ER: pit.ER + p.ER, BB: pit.BB + p.BB, SO: pit.SO + p.SO, HBP: pit.HBP + p.HBP, HR: pit.HR + p.HR, W: pit.W + p.W, L: pit.L + p.L}
		}
		out.Seasons = append(out.Seasons, cs)
	}
	if hasBat {
		b := NewSeasonBatting(bat)
		out.Batting = &b
	}
	if hasPit {
		p := NewSeasonPitching(pit)
		out.Pitching = &p
	}
	return out
}

// SeasonDTO is a season. Config is the public part of its config.
type SeasonDTO struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Status   string          `json:"status"`
	StartsAt *string         `json:"startsAt,omitempty"`
	EndsAt   *string         `json:"endsAt,omitempty"`
	Config   json.RawMessage `json:"config"`
	// Number is a persistent-league season's number (E16.3); absent for
	// other seasons.
	Number *int `json:"number,omitempty"`
	// StatsSealed: its cumulative stats are hidden until its Audit (E17.1);
	// UnsealsAt is the planned Audit, when known.
	StatsSealed bool    `json:"statsSealed"`
	UnsealsAt   *string `json:"unsealsAt,omitempty"`
	// Sky is the season's sky (E23.3), chosen at the previous season's
	// close; absent when there is none.
	Sky *SkyDTO `json:"sky,omitempty"`
}

// SeasonDetail is GET /seasons/{id}: the season, how many game-days it has
// and the one "now" falls in (the schedule page opens on it, E12.3).
type SeasonDetail struct {
	SeasonDTO
	GameDays       int `json:"gameDays"`
	CurrentGameDay int `json:"currentGameDay"`
}

// publicConfigKeys are the season config keys a public client may see.
var publicConfigKeys = []string{"teams", "gamesPerTeam", "slotLength", "ruleset"}

// NewSeasonDTO converts a season, keeping only the public config keys
// (never seeds or the events block's internals).
func NewSeasonDTO(s store.SeasonInfo) SeasonDTO {
	pub := map[string]json.RawMessage{}
	var all map[string]json.RawMessage
	if json.Unmarshal(s.Config, &all) == nil {
		for _, k := range publicConfigKeys {
			if v, ok := all[k]; ok {
				pub[k] = v
			}
		}
	}
	cfg, _ := json.Marshal(pub)
	out := SeasonDTO{ID: s.ID, Name: s.Name, Status: s.Status, StartsAt: s.StartsAt, EndsAt: s.EndsAt, Config: cfg, Number: s.Number,
		StatsSealed: s.StatsSealed, UnsealsAt: s.UnsealsAt}
	if s.Sky != nil {
		out.Sky = &SkyDTO{Name: s.Sky.Name, Color: s.Sky.Hex}
	}
	return out
}

// ScheduleGame is a game of a season's schedule.
type ScheduleGame struct {
	GameID      string     `json:"gameId"`
	GameDay     *int64     `json:"gameDay,omitempty"`
	ScheduledAt *string    `json:"scheduledAt,omitempty"`
	Status      string     `json:"status"`
	Away        TeamAbbrev `json:"away"`
	Home        TeamAbbrev `json:"home"`
	AwayScore   *int64     `json:"awayScore,omitempty"`
	HomeScore   *int64     `json:"homeScore,omitempty"`
	Innings     *int64     `json:"innings,omitempty"`
}

// TeamAbbrev is a team by id and abbreviation.
type TeamAbbrev struct {
	ID     string `json:"id"`
	Abbrev string `json:"abbrev"`
}

// NewScheduleGame converts a schedule row.
func NewScheduleGame(g store.ScheduleGame) ScheduleGame {
	return ScheduleGame{GameID: g.ID, GameDay: g.GameDay, ScheduledAt: g.ScheduledAt, Status: g.Status,
		Away: TeamAbbrev{g.Away.ID, g.Away.Abbrev}, Home: TeamAbbrev{g.Home.ID, g.Home.Abbrev},
		AwayScore: g.AwayScore, HomeScore: g.HomeScore, Innings: g.Innings}
}

// StandingsRow is a team's record in a division.
type StandingsRow struct {
	Team TeamRef `json:"team"`
	W    int     `json:"w"`
	L    int     `json:"l"`
	Pct  string  `json:"pct"` // ".625"
	GB   string  `json:"gb"`  // games behind the division leader: "-", "1.5"
	// RS, RA and Diff are absent while the season's stats are sealed (E17.1).
	RS     *int     `json:"rs,omitempty"`
	RA     *int     `json:"ra,omitempty"`
	Diff   *int     `json:"diff,omitempty"`
	Streak string   `json:"streak"` // "W3", "L2", or ""
	Last10 []string `json:"last10"`
	// Crowns are the team's current crowns (E18.2; shown by E23.3).
	Crowns int `json:"crowns"`
	// TeamAbilities are the team's abilities for the season (E21.3).
	TeamAbilities []TeamAbilityDTO `json:"teamAbilities"`
	// Grievance is the team's own filing this season (E21.1); absent when
	// the season has none.
	Grievance *StandingsGrievance `json:"grievance,omitempty"`
}

// StandingsDivision is a division's teams, best first.
type StandingsDivision struct {
	Name  string         `json:"name"`
	Teams []StandingsRow `json:"teams"`
}

// StandingsLeague is a league's divisions.
type StandingsLeague struct {
	Name      string              `json:"name"`
	Divisions []StandingsDivision `json:"divisions"`
}

// Standings is GET /seasons/{id}/standings.
type Standings struct {
	Season    string            `json:"season"`
	Leagues   []StandingsLeague `json:"leagues"`
	Sealed    bool              `json:"sealed,omitempty"`
	UnsealsAt *string           `json:"unsealsAt,omitempty"`
}

// StandingsOptions adjust NewStandings. Sealed (E17.1): no runs scored or
// allowed. H2H (E17.2) is the season's head-to-head records, which break
// ties in the order (HeadToHeadOf builds it from the store's).
type StandingsOptions struct {
	Sealed    bool
	UnsealsAt *string
	H2H       standings.HeadToHead
	// TeamAbilities are the season's grants (E21.3) and TeamNames every
	// team's full name, for the badges.
	TeamAbilities []teamabilities.Grant
	TeamNames     map[string]string
	// Grievances are the season's (E21.1): each row shows its own filing.
	Grievances []store.GrievanceRow
	// Honours are every team's crowns and titles, by team ID (E23.3).
	Honours map[string]store.Honours
}

// HeadToHeadOf is the store's pair records as a standings.HeadToHead.
func HeadToHeadOf(recs []store.PairRecord) standings.HeadToHead {
	h := make(standings.HeadToHead, len(recs))
	for _, r := range recs {
		h[[2]string{r.TeamID, r.OpponentID}] = standings.WL{W: r.W, L: r.L}
	}
	return h
}

// PairRecord is one team's wins and losses against one opponent.
type PairRecord struct {
	Team     string `json:"team"`
	Opponent string `json:"opponent"`
	W        int    `json:"w"`
	L        int    `json:"l"`
}

// HeadToHead is GET /seasons/{id}/head-to-head (E17.2): every ordered pair
// that has met this season, by team then opponent id. Wins and losses only,
// and visible while the season's stats are sealed.
type HeadToHead struct {
	Season  string       `json:"season"`
	Records []PairRecord `json:"records"`
}

// NewHeadToHead converts the store's pair records.
func NewHeadToHead(season string, recs []store.PairRecord) HeadToHead {
	out := HeadToHead{Season: season, Records: make([]PairRecord, 0, len(recs))}
	for _, r := range recs {
		out.Records = append(out.Records, PairRecord{Team: r.TeamID, Opponent: r.OpponentID, W: r.W, L: r.L})
	}
	return out
}

func pct(w, l int) string {
	if w+l == 0 {
		return ".000"
	}
	s := fmt.Sprintf("%.3f", float64(w)/float64(w+l))
	if w == w+l {
		return "1.000"
	}
	return s[1:]
}

func gamesBehind(leadW, leadL, w, l int) string {
	d := float64(leadW-w+l-leadL) / 2
	if d <= 0 {
		return "-"
	}
	if d == math.Trunc(d) {
		return fmt.Sprintf("%d", int(d))
	}
	return fmt.Sprintf("%.1f", d)
}

func streak(n int) string {
	switch {
	case n > 0:
		return fmt.Sprintf("W%d", n)
	case n < 0:
		return fmt.Sprintf("L%d", -n)
	}
	return ""
}

// NewStandings groups rows (by league, division and id, as the store gives
// them) into leagues and divisions, each division best first
// (standings.Order: win percentage, then head-to-head among tied teams, then
// id; never the run differential), with games behind its leader.
func NewStandings(season string, rows []store.StandingRow, opts StandingsOptions) Standings {
	out := Standings{Season: season, Leagues: []StandingsLeague{}, Sealed: opts.Sealed}
	if opts.Sealed {
		out.UnsealsAt = opts.UnsealsAt
	}
	type key struct{ league, division string }
	groups := map[key][]store.StandingRow{}
	var order []key
	for _, r := range rows {
		k := key{r.Team.LeagueID, r.Team.DivisionID}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	for _, k := range order {
		g := groups[k]
		g = orderDivision(g, opts.H2H)
		div := StandingsDivision{Name: g[0].DivisionName}
		for _, r := range g {
			row := StandingsRow{Team: NewTeamRef(r.Team.TeamRef), W: r.W, L: r.L, Pct: pct(r.W, r.L),
				GB: gamesBehind(g[0].W, g[0].L, r.W, r.L), Streak: streak(r.Streak), Last10: r.Last10}
			if !opts.Sealed {
				rs, ra, diff := r.RS, r.RA, r.RS-r.RA
				row.RS, row.RA, row.Diff = &rs, &ra, &diff
			}
			if row.Last10 == nil {
				row.Last10 = []string{}
			}
			row.TeamAbilities = TeamAbilityBadges(opts.TeamAbilities, r.Team.ID, opts.TeamNames)
			row.Crowns = opts.Honours[r.Team.ID].Crowns
			for _, gr := range opts.Grievances {
				if gr.Plaintiff.ID == r.Team.ID {
					s := NewGrievance(gr)
					row.Grievance = &StandingsGrievance{Defendant: s.Defendant, GrievanceSeries: s.Series}
				}
			}
			div.Teams = append(div.Teams, row)
		}
		if n := len(out.Leagues); n == 0 || out.Leagues[n-1].Name != g[0].LeagueName {
			out.Leagues = append(out.Leagues, StandingsLeague{Name: g[0].LeagueName})
		}
		l := &out.Leagues[len(out.Leagues)-1]
		l.Divisions = append(l.Divisions, div)
	}
	return out
}

// LeaderRow is one ranked player.
type LeaderRow struct {
	Rank       int     `json:"rank"`
	PlayerID   string  `json:"playerId"`
	Name       string  `json:"name"`
	TeamAbbrev string  `json:"teamAbbrev"`
	Value      float64 `json:"value"`
}

// Leaders is GET /seasons/{id}/leaders.
type Leaders struct {
	Season    string      `json:"season"`
	Stat      string      `json:"stat"`
	Qualified bool        `json:"qualified"` // only qualified players rank (rate stats)
	Rows      []LeaderRow `json:"rows"`
	// Sealed: the season's stats are sealed until its Audit (E17.1); Rows
	// is empty.
	Sealed    bool    `json:"sealed,omitempty"`
	UnsealsAt *string `json:"unsealsAt,omitempty"`
}

// orderDivision returns a division's rows best first (standings.Order with
// the id as the last resort).
func orderDivision(rows []store.StandingRow, h2h standings.HeadToHead) []store.StandingRow {
	teams := make([]standings.Team, len(rows))
	byID := make(map[string]store.StandingRow, len(rows))
	for i, r := range rows {
		teams[i] = standings.Team{ID: r.Team.ID, W: r.W, L: r.L}
		byID[r.Team.ID] = r
	}
	out := make([]store.StandingRow, 0, len(rows))
	for _, p := range standings.Order(teams, h2h, standings.ByID) {
		out = append(out, byID[p.ID])
	}
	return out
}

// AllTimeDTO is a team's record over its closed seasons.
type AllTimeDTO struct {
	W       int    `json:"w"`
	L       int    `json:"l"`
	Pct     string `json:"pct"`
	Seasons int    `json:"seasons"`
}

// NewAllTime converts a store.AllTime.
func NewAllTime(a store.AllTime) AllTimeDTO {
	return AllTimeDTO{W: a.W, L: a.L, Pct: pct(a.W, a.L), Seasons: a.Seasons}
}
