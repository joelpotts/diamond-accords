package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/store/db"
)

// Public league reads (E12.6): teams, rosters, players, seasons, schedules,
// standings and leaders. Like games_read.go these return only what a public
// endpoint may show: no query here selects player_attributes.attrs (the
// hidden attributes) except AdminAttributes, which the admin route alone
// uses. The queries with filters, sorts and stat expressions are plain SQL
// built from whitelists, because sqlc can't take a dynamic ORDER BY; every
// value is a bound parameter.

// ErrBadArgument is returned (wrapped) for a sort, stat or filter outside
// the whitelists.
var ErrBadArgument = errors.New("bad argument")

// ---------------------------------------------------------------- seasons

// SeasonInfo is a season row.
type SeasonInfo struct {
	ID, Name, Status string
	StartsAt, EndsAt *string
	Config           json.RawMessage // the whole config: callers pick the public part
	// Number and PreviousID are a persistent-league season's number and the
	// season before it (E16.3); nil for other seasons.
	Number     *int
	PreviousID *string
	// StatsSealed: the season's cumulative stats are hidden by the public
	// API until its Audit unseals them (E17.1). UnsealsAt is the planned
	// Audit, for display only (RFC3339 UTC, nil when unknown).
	StatsSealed bool
	UnsealsAt   *string
	// Sky is the season's sky (E23.3): the one the previous season's
	// champion chose at its close (E18.2); nil when there is none.
	Sky *Sky
}

func scanSeason(row interface{ Scan(...any) error }) (SeasonInfo, error) {
	var s SeasonInfo
	var cfg string
	var number *int64
	var sealed int64
	var skyName, skyHex *string
	if err := row.Scan(&s.ID, &s.Name, &s.Status, &cfg, &s.StartsAt, &s.EndsAt, &number, &s.PreviousID, &sealed, &s.UnsealsAt, &skyName, &skyHex); err != nil {
		return SeasonInfo{}, err
	}
	if skyName != nil && skyHex != nil {
		s.Sky = &Sky{Name: *skyName, Hex: *skyHex}
	}
	if number != nil {
		n := int(*number)
		s.Number = &n
	}
	s.Config = json.RawMessage(cfg)
	s.StatsSealed = sealed == 1
	return s, nil
}

// seasonCols are a season's columns, then its sky: the previous season's
// sky_name and sky_hex (chosen at that season's close).
const seasonCols = `id, name, status, config, starts_at, ends_at, number, previous_season_id, stats_sealed, unseals_at,
	(SELECT p.sky_name FROM seasons p WHERE p.id = seasons.previous_season_id),
	(SELECT p.sky_hex FROM seasons p WHERE p.id = seasons.previous_season_id)`

// Seasons lists every season, newest first.
func (s *Store) Seasons(ctx context.Context) ([]SeasonInfo, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT `+seasonCols+` FROM seasons ORDER BY COALESCE(starts_at, '') DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("store: seasons: %w", err)
	}
	defer rows.Close()
	var out []SeasonInfo
	for rows.Next() {
		si, err := scanSeason(rows)
		if err != nil {
			return nil, fmt.Errorf("store: seasons: %w", err)
		}
		out = append(out, si)
	}
	return out, rows.Err()
}

// Season returns one season, or ErrNotFound.
func (s *Store) Season(ctx context.Context, id string) (SeasonInfo, error) {
	si, err := scanSeason(s.reader.QueryRowContext(ctx, `SELECT `+seasonCols+` FROM seasons WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return SeasonInfo{}, fmt.Errorf("%w: season %s", ErrNotFound, id)
	}
	if err != nil {
		return SeasonInfo{}, fmt.Errorf("store: season %s: %w", id, err)
	}
	return si, nil
}

// SeasonGameDays is how many game-days a season has and which one "now"
// falls in: the latest game-day whose games are scheduled at or before now
// (an RFC3339 UTC time), else the first. Both are 0 for a season with no
// games.
func (s *Store) SeasonGameDays(ctx context.Context, season, now string) (current, total int, err error) {
	err = s.reader.QueryRowContext(ctx, `SELECT COALESCE(max(game_day), 0),
  COALESCE(max(CASE WHEN scheduled_at <= ? THEN game_day END), min(game_day), 0)
FROM games WHERE season_id = ?`, now, season).Scan(&total, &current)
	if err != nil {
		return 0, 0, fmt.Errorf("store: game-days of %s: %w", season, err)
	}
	return current, total, nil
}

// DefaultSeason is the season pages show when none is asked for: the one
// running, else paused, else scheduled, else the latest.
func (s *Store) DefaultSeason(ctx context.Context) (string, error) {
	var id string
	err := s.reader.QueryRowContext(ctx, `SELECT id FROM seasons
ORDER BY CASE status WHEN 'running' THEN 0 WHEN 'paused' THEN 1 WHEN 'scheduled' THEN 2 ELSE 3 END,
         COALESCE(starts_at, '') DESC, id DESC LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: no season", ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("store: default season: %w", err)
	}
	return id, nil
}

// ---------------------------------------------------------------- standings

// StandingRow is a team's season record.
type StandingRow struct {
	Team                     TeamSummary
	LeagueName, DivisionName string
	W, L, RS, RA, Streak     int
	Last10                   []string // "W"/"L", newest first
	HasRecord                bool     // a standings row exists
}

// SeasonStandings returns every team with its record in the season (zeros
// before it has played), by league, division and id.
func (s *Store) SeasonStandings(ctx context.Context, season string) ([]StandingRow, error) {
	rows, err := s.reader.QueryContext(ctx, `
SELECT t.id, t.abbrev, t.city, t.name, t.colors, t.division_id, d.league_id, l.name, d.name,
       st.w, st.l, st.rs, st.ra, st.streak, st.last10
FROM teams t
JOIN divisions d ON d.id = t.division_id
JOIN leagues l ON l.id = d.league_id
LEFT JOIN standings st ON st.team_id = t.id AND st.season_id = ?
ORDER BY d.league_id, t.division_id, t.id`, season)
	if err != nil {
		return nil, fmt.Errorf("store: standings: %w", err)
	}
	defer rows.Close()
	var out []StandingRow
	for rows.Next() {
		var r StandingRow
		var colors string
		var w, l, rs, ra, streak sql.NullInt64
		var last10 sql.NullString
		if err := rows.Scan(&r.Team.ID, &r.Team.Abbrev, &r.Team.City, &r.Team.Name, &colors, &r.Team.DivisionID, &r.Team.LeagueID,
			&r.LeagueName, &r.DivisionName, &w, &l, &rs, &ra, &streak, &last10); err != nil {
			return nil, fmt.Errorf("store: standings: %w", err)
		}
		if err := json.Unmarshal([]byte(colors), &r.Team.Colors); err != nil {
			return nil, fmt.Errorf("store: team %s colors: %w", r.Team.ID, err)
		}
		if w.Valid {
			r.HasRecord = true
			r.W, r.L, r.RS, r.RA, r.Streak = int(w.Int64), int(l.Int64), int(rs.Int64), int(ra.Int64), int(streak.Int64)
			if err := json.Unmarshal([]byte(last10.String), &r.Last10); err != nil {
				return nil, fmt.Errorf("store: team %s last10: %w", r.Team.ID, err)
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PairRecord is a team's wins and losses against one opponent (E17.2).
type PairRecord struct {
	TeamID, OpponentID string
	W, L               int
}

// HeadToHead returns the season's head-to-head records: one row per ordered
// pair that has met, both directions, from final season games only (failed,
// aborted and unplayed games never count), by team id then opponent id.
// There are no runs: they are sealed with the season's stats (E17.1).
func (s *Store) HeadToHead(ctx context.Context, season string) ([]PairRecord, error) {
	rows, err := s.reader.QueryContext(ctx, `
SELECT away_team_id, home_team_id,
       sum(away_score > home_score), sum(home_score > away_score)
FROM games
WHERE season_id = ? AND kind = 'season' AND status = 'final'
GROUP BY away_team_id, home_team_id`, season)
	if err != nil {
		return nil, fmt.Errorf("store: head-to-head: %w", err)
	}
	defer rows.Close()
	// Fold the away and home rows into both directions of each pair.
	type pair struct{ team, opp string }
	recs := map[pair]PairRecord{}
	add := func(team, opp string, w, l int) {
		r := recs[pair{team, opp}]
		r.TeamID, r.OpponentID, r.W, r.L = team, opp, r.W+w, r.L+l
		recs[pair{team, opp}] = r
	}
	for rows.Next() {
		var away, home string
		var awayW, homeW int
		if err := rows.Scan(&away, &home, &awayW, &homeW); err != nil {
			return nil, fmt.Errorf("store: head-to-head: %w", err)
		}
		add(away, home, awayW, homeW)
		add(home, away, homeW, awayW)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: head-to-head: %w", err)
	}
	out := slices.Collect(maps.Values(recs))
	slices.SortFunc(out, func(a, b PairRecord) int {
		return cmp.Or(strings.Compare(a.TeamID, b.TeamID), strings.Compare(a.OpponentID, b.OpponentID))
	})
	return out, nil
}

// ---------------------------------------------------------------- schedule

// ScheduleFilter narrows a season's schedule; empty fields don't filter.
type ScheduleFilter struct {
	Date    string // YYYY-MM-DD, the UTC day of scheduled_at
	TeamID  string
	GameDay *int
}

// ScheduleGame is a scheduled or played game of a season.
type ScheduleGame struct {
	ID                   string
	GameDay              *int64
	ScheduledAt          *string
	Status               string
	Away, Home           TeamRef
	AwayScore, HomeScore *int64
	Innings              *int64
}

// SeasonSchedule lists the season's games in scheduled order, a page of
// them, and how many match. Exhibitions have no season, so they never show.
func (s *Store) SeasonSchedule(ctx context.Context, season string, f ScheduleFilter, limit, offset int) ([]ScheduleGame, int, error) {
	where := `g.season_id = ?`
	args := []any{season}
	if f.Date != "" {
		where += ` AND substr(g.scheduled_at, 1, 10) = ?`
		args = append(args, f.Date)
	}
	if f.TeamID != "" {
		where += ` AND (g.away_team_id = ? OR g.home_team_id = ?)`
		args = append(args, f.TeamID, f.TeamID)
	}
	if f.GameDay != nil {
		where += ` AND g.game_day = ?`
		args = append(args, *f.GameDay)
	}
	var total int
	if err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM games g WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("store: schedule: %w", err)
	}
	rows, err := s.reader.QueryContext(ctx, `
SELECT g.id, g.game_day, g.scheduled_at, g.status, g.away_score, g.home_score, g.innings,
       a.id, a.abbrev, a.city, a.name, a.colors, h.id, h.abbrev, h.city, h.name, h.colors
FROM games g
JOIN teams a ON a.id = g.away_team_id
JOIN teams h ON h.id = g.home_team_id
WHERE `+where+` ORDER BY g.scheduled_at, g.id LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("store: schedule: %w", err)
	}
	defer rows.Close()
	var out []ScheduleGame
	for rows.Next() {
		var g ScheduleGame
		var ac, hc string
		if err := rows.Scan(&g.ID, &g.GameDay, &g.ScheduledAt, &g.Status, &g.AwayScore, &g.HomeScore, &g.Innings,
			&g.Away.ID, &g.Away.Abbrev, &g.Away.City, &g.Away.Name, &ac, &g.Home.ID, &g.Home.Abbrev, &g.Home.City, &g.Home.Name, &hc); err != nil {
			return nil, 0, fmt.Errorf("store: schedule: %w", err)
		}
		if err := json.Unmarshal([]byte(ac), &g.Away.Colors); err != nil {
			return nil, 0, err
		}
		if err := json.Unmarshal([]byte(hc), &g.Home.Colors); err != nil {
			return nil, 0, err
		}
		out = append(out, g)
	}
	return out, total, rows.Err()
}

// ---------------------------------------------------------------- players

// PublicPlayer is a player as the league pages show them: bio, visible
// ratings, the team in the season, positions. No attributes.
type PublicPlayer struct {
	ID, FirstName, LastName string
	Nickname                string
	Bats, Throws            string
	Positions               []domain.Position
	Ratings                 ratings.Visible
	Team                    *TeamRef // on a roster in the season; nil otherwise
}

const playerCols = `p.id, p.first_name, p.last_name, COALESCE(p.nickname, ''), p.bats, p.throws, p.positions, pa.visible,
       t.id, t.abbrev, t.city, t.name, t.colors`

// playerFrom is joined to the season's roster (a LEFT join: a player on no
// roster still shows) and to the player's current visible ratings.
const playerFrom = `players p
JOIN player_attributes pa ON pa.player_id = p.id
     AND pa.version = (SELECT max(version) FROM player_attributes WHERE player_id = p.id)
LEFT JOIN roster_entries re ON re.player_id = p.id AND re.season_id = ?
LEFT JOIN teams t ON t.id = re.team_id`

func scanPlayer(row interface{ Scan(...any) error }) (PublicPlayer, error) {
	var p PublicPlayer
	var positions, visible string
	var tid, tab, tcity, tname, tcolors sql.NullString
	if err := row.Scan(&p.ID, &p.FirstName, &p.LastName, &p.Nickname, &p.Bats, &p.Throws, &positions, &visible,
		&tid, &tab, &tcity, &tname, &tcolors); err != nil {
		return PublicPlayer{}, err
	}
	var prs []domain.PositionRating
	if err := json.Unmarshal([]byte(positions), &prs); err != nil {
		return PublicPlayer{}, fmt.Errorf("player %s positions: %w", p.ID, err)
	}
	for _, pr := range prs {
		p.Positions = append(p.Positions, pr.Position)
	}
	if err := json.Unmarshal([]byte(visible), &p.Ratings); err != nil {
		return PublicPlayer{}, fmt.Errorf("player %s ratings: %w", p.ID, err)
	}
	if tid.Valid {
		p.Team = &TeamRef{ID: tid.String, Abbrev: tab.String, City: tcity.String, Name: tname.String}
		if err := json.Unmarshal([]byte(tcolors.String), &p.Team.Colors); err != nil {
			return PublicPlayer{}, err
		}
	}
	return p, nil
}

// PlayerSorts are the sorts GET /players takes, by name; a "-" prefix is
// descending. Ratings sort best first by default.
var playerSorts = map[string]string{
	"name": "p.last_name, p.first_name", "overall": "json_extract(pa.visible, '$.overall')",
	"batting": "json_extract(pa.visible, '$.batting')", "pitching": "json_extract(pa.visible, '$.pitching')",
	"running": "json_extract(pa.visible, '$.running')", "fielding": "json_extract(pa.visible, '$.fielding')",
}

// PlayerFilter is GET /players' filters.
type PlayerFilter struct {
	TeamID, Position, Sort string
}

// Players lists a page of players on rosters of the season, and how many
// match. Sort is "name", "overall", "batting", "pitching", "running" or
// "fielding", with a "-" prefix for descending; ties end by id.
func (s *Store) Players(ctx context.Context, season string, f PlayerFilter, limit, offset int) ([]PublicPlayer, int, error) {
	sortKey, desc := strings.CutPrefix(f.Sort, "-")
	if f.Sort == "" {
		sortKey, desc = "name", false
	}
	expr, ok := playerSorts[sortKey]
	if !ok {
		return nil, 0, fmt.Errorf("%w: sort %q", ErrBadArgument, f.Sort)
	}
	dir := "ASC"
	if desc {
		dir = "DESC"
	}
	order := expr + " " + dir
	if sortKey != "name" { // a rating a player doesn't have (no pitching) sorts last
		order = "(" + expr + " IS NULL), " + expr + " " + dir
	}
	where := `re.season_id IS NOT NULL`
	args := []any{season}
	if f.TeamID != "" {
		where += ` AND re.team_id = ?`
		args = append(args, f.TeamID)
	}
	if f.Position != "" {
		where += ` AND EXISTS (SELECT 1 FROM json_each(p.positions) j WHERE json_extract(j.value, '$.position') = ?)`
		args = append(args, f.Position)
	}
	var total int
	if err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM `+playerFrom+` WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("store: players: %w", err)
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT `+playerCols+` FROM `+playerFrom+` WHERE `+where+
		` ORDER BY `+order+`, p.id LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("store: players: %w", err)
	}
	defer rows.Close()
	var out []PublicPlayer
	for rows.Next() {
		p, err := scanPlayer(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("store: players: %w", err)
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// Player returns one player (with the team they play for in the season, if
// any), or ErrNotFound.
func (s *Store) Player(ctx context.Context, id, season string) (PublicPlayer, error) {
	p, err := scanPlayer(s.reader.QueryRowContext(ctx, `SELECT `+playerCols+` FROM `+playerFrom+` WHERE p.id = ?`, season, id))
	if errors.Is(err, sql.ErrNoRows) {
		return PublicPlayer{}, fmt.Errorf("%w: player %s", ErrNotFound, id)
	}
	if err != nil {
		return PublicPlayer{}, fmt.Errorf("store: player %s: %w", id, err)
	}
	return p, nil
}

// PitchInfo is a pitch of a pitcher's repertoire.
type PitchInfo struct {
	Kind  string
	Grade int
}

// AbilityInfo is an ability a player has, from the catalog.
type AbilityInfo struct {
	ID, Name, Description string
	Polarity, Owner       string
}

// PlayerExtras are a player's repertoire and abilities.
type PlayerExtras struct {
	Pitches   []PitchInfo
	Abilities []AbilityInfo
}

// PlayerExtras reads a player's pitches (in order) and abilities with their
// catalog entries. Polarity and owner come from the ability's definition.
func (s *Store) PlayerExtras(ctx context.Context, id string) (PlayerExtras, error) {
	var out PlayerExtras
	ps, err := s.R.ListPlayerPitches(ctx, id)
	if err != nil {
		return out, fmt.Errorf("store: pitches of %s: %w", id, err)
	}
	for _, p := range ps {
		out.Pitches = append(out.Pitches, PitchInfo{Kind: p.Kind, Grade: int(p.Grade)})
	}
	rows, err := s.reader.QueryContext(ctx, `
SELECT a.id, a.name, a.description, a.definition
FROM player_abilities pa JOIN abilities a ON a.id = pa.ability_id
WHERE pa.player_id = ? ORDER BY pa.slot`, id)
	if err != nil {
		return out, fmt.Errorf("store: abilities of %s: %w", id, err)
	}
	defer rows.Close()
	for rows.Next() {
		var a AbilityInfo
		var def string
		if err := rows.Scan(&a.ID, &a.Name, &a.Description, &def); err != nil {
			return out, err
		}
		var d struct{ Polarity, Owner string }
		_ = json.Unmarshal([]byte(def), &d) // code abilities' metadata has no polarity: positive
		a.Polarity, a.Owner = d.Polarity, d.Owner
		if a.Polarity == "" {
			a.Polarity = "positive"
		}
		out.Abilities = append(out.Abilities, a)
	}
	return out, rows.Err()
}

// AdminAttributes are a player's current hidden attributes: admin only.
type AdminAttributes struct {
	PlayerID  string
	Version   int64
	ValidFrom string
	Attrs     map[string]int
}

// AdminAttributes reads the current attributes version (never call it for a
// public response).
func (s *Store) AdminAttributes(ctx context.Context, id string) (AdminAttributes, error) {
	var a AdminAttributes
	a.PlayerID = id
	var raw string
	err := s.reader.QueryRowContext(ctx, `SELECT version, attrs, valid_from FROM player_attributes
WHERE player_id = ? ORDER BY version DESC LIMIT 1`, id).Scan(&a.Version, &raw, &a.ValidFrom)
	if errors.Is(err, sql.ErrNoRows) {
		return a, fmt.Errorf("%w: player %s", ErrNotFound, id)
	}
	if err != nil {
		return a, fmt.Errorf("store: attributes of %s: %w", id, err)
	}
	if err := json.Unmarshal([]byte(raw), &a.Attrs); err != nil {
		return a, fmt.Errorf("store: attributes of %s: %w", id, err)
	}
	return a, nil
}

// ---------------------------------------------------------------- teams

// TeamPage is a team's detail: its park, the batting order of a season
// (pitcher included) and the players in it.
type TeamPage struct {
	TeamSummary
	Park     string
	Lineup   []LineupSlot
	SeasonID string
}

// LineupSlot is one batting-order entry.
type LineupSlot struct {
	Position domain.Position
	Player   PublicPlayer
}

// TeamPage reads a team with its lineup in the season. A team with no
// lineup that season has an empty one.
func (s *Store) TeamPage(ctx context.Context, id, season string) (TeamPage, error) {
	t, err := s.R.GetTeam(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return TeamPage{}, fmt.Errorf("%w: team %s", ErrNotFound, id)
	}
	if err != nil {
		return TeamPage{}, fmt.Errorf("store: team %s: %w", id, err)
	}
	tp := TeamPage{SeasonID: season, TeamSummary: TeamSummary{
		TeamRef: TeamRef{ID: t.ID, Abbrev: t.Abbrev, City: t.City, Name: t.Name}, LeagueID: t.LeagueID, DivisionID: t.DivisionID}}
	if err := json.Unmarshal([]byte(t.Colors), &tp.Colors); err != nil {
		return TeamPage{}, fmt.Errorf("store: team %s colors: %w", id, err)
	}
	var park struct{ Name string }
	if err := json.Unmarshal([]byte(t.Park), &park); err != nil {
		return TeamPage{}, fmt.Errorf("store: team %s park: %w", id, err)
	}
	tp.Park = park.Name
	raw, err := s.R.GetLineup(ctx, db.GetLineupParams{TeamID: id, SeasonID: season})
	if errors.Is(err, sql.ErrNoRows) {
		return tp, nil
	}
	if err != nil {
		return TeamPage{}, fmt.Errorf("store: lineup of %s: %w", id, err)
	}
	var slots []lineupSlot
	if err := json.Unmarshal([]byte(raw), &slots); err != nil {
		return TeamPage{}, fmt.Errorf("store: lineup of %s: %w", id, err)
	}
	for _, sl := range slots {
		p, err := s.Player(ctx, string(sl.PlayerID), season)
		if err != nil {
			return TeamPage{}, err
		}
		tp.Lineup = append(tp.Lineup, LineupSlot{Position: sl.Position, Player: p})
	}
	return tp, nil
}

// ---------------------------------------------------------------- season lines

// BattingTotals are summed batting lines.
type BattingTotals struct {
	G, PA, AB, R, H, D2B, D3B, HR, RBI, BB, SO, HBP, SB, CS, SF int
}

// PitchingTotals are summed pitching lines.
type PitchingTotals struct {
	G, Outs, BF, H, R, ER, BB, SO, HBP, HR, W, L int
}

const battingSums = `count(*), COALESCE(sum(bl.pa),0), COALESCE(sum(bl.ab),0), COALESCE(sum(bl.r),0), COALESCE(sum(bl.h),0),
 COALESCE(sum(bl.d2b),0), COALESCE(sum(bl.d3b),0), COALESCE(sum(bl.hr),0), COALESCE(sum(bl.rbi),0), COALESCE(sum(bl.bb),0),
 COALESCE(sum(bl.so),0), COALESCE(sum(bl.hbp),0), COALESCE(sum(bl.sb),0), COALESCE(sum(bl.cs),0), COALESCE(sum(bl.sf),0)`

const pitchingSums = `count(*), COALESCE(sum(pl.outs),0), COALESCE(sum(pl.bf),0), COALESCE(sum(pl.h),0), COALESCE(sum(pl.r),0),
 COALESCE(sum(pl.er),0), COALESCE(sum(pl.bb),0), COALESCE(sum(pl.so),0), COALESCE(sum(pl.hbp),0), COALESCE(sum(pl.hr),0),
 COALESCE(sum(pl.decision = 'W'),0), COALESCE(sum(pl.decision = 'L'),0)`

func scanBatting(row interface{ Scan(...any) error }) (BattingTotals, error) {
	var b BattingTotals
	err := row.Scan(&b.G, &b.PA, &b.AB, &b.R, &b.H, &b.D2B, &b.D3B, &b.HR, &b.RBI, &b.BB, &b.SO, &b.HBP, &b.SB, &b.CS, &b.SF)
	return b, err
}

func scanPitching(row interface{ Scan(...any) error }) (PitchingTotals, error) {
	var p PitchingTotals
	err := row.Scan(&p.G, &p.Outs, &p.BF, &p.H, &p.R, &p.ER, &p.BB, &p.SO, &p.HBP, &p.HR, &p.W, &p.L)
	return p, err
}

// final games of a season: the only ones whose lines count.
const finalOf = `g.season_id = ? AND g.status = 'final'`

// seasonBattingSums and seasonPitchingSums total the summary tables' rows
// (E12.1), in the order scanBatting and scanPitching read.
const seasonBattingSums = `COALESCE(sum(g),0), COALESCE(sum(pa),0), COALESCE(sum(ab),0), COALESCE(sum(r),0), COALESCE(sum(h),0),
 COALESCE(sum(d2b),0), COALESCE(sum(d3b),0), COALESCE(sum(hr),0), COALESCE(sum(rbi),0), COALESCE(sum(bb),0),
 COALESCE(sum(so),0), COALESCE(sum(hbp),0), COALESCE(sum(sb),0), COALESCE(sum(cs),0), COALESCE(sum(sf),0)`

const seasonPitchingSums = `COALESCE(sum(g),0), COALESCE(sum(outs),0), COALESCE(sum(bf),0), COALESCE(sum(h),0), COALESCE(sum(r),0),
 COALESCE(sum(er),0), COALESCE(sum(bb),0), COALESCE(sum(so),0), COALESCE(sum(hbp),0), COALESCE(sum(hr),0),
 COALESCE(sum(w),0), COALESCE(sum(l),0)`

// PlayerSeasonLines is a player's season totals (the summary tables,
// current as of the last final game); a nil result means they have none of
// that kind.
func (s *Store) PlayerSeasonLines(ctx context.Context, player, season string) (*BattingTotals, *PitchingTotals, error) {
	b, err := scanBatting(s.reader.QueryRowContext(ctx, `SELECT `+seasonBattingSums+` FROM season_batting
WHERE season_id = ? AND player_id = ?`, season, player))
	if err != nil {
		return nil, nil, fmt.Errorf("store: batting of %s: %w", player, err)
	}
	p, err := scanPitching(s.reader.QueryRowContext(ctx, `SELECT `+seasonPitchingSums+` FROM season_pitching
WHERE season_id = ? AND player_id = ?`, season, player))
	if err != nil {
		return nil, nil, fmt.Errorf("store: pitching of %s: %w", player, err)
	}
	var bp *BattingTotals
	var pp *PitchingTotals
	if b.G > 0 {
		bp = &b
	}
	if p.G > 0 {
		pp = &p
	}
	return bp, pp, nil
}

// TeamSeasonLines totals a team's players' season lines (G counts player
// games, as the lines do).
func (s *Store) TeamSeasonLines(ctx context.Context, team, season string) (BattingTotals, PitchingTotals, error) {
	b, err := scanBatting(s.reader.QueryRowContext(ctx, `SELECT `+seasonBattingSums+` FROM season_batting
WHERE season_id = ? AND team_id = ?`, season, team))
	if err != nil {
		return BattingTotals{}, PitchingTotals{}, fmt.Errorf("store: batting of %s: %w", team, err)
	}
	p, err := scanPitching(s.reader.QueryRowContext(ctx, `SELECT `+seasonPitchingSums+` FROM season_pitching
WHERE season_id = ? AND team_id = ?`, season, team))
	if err != nil {
		return BattingTotals{}, PitchingTotals{}, fmt.Errorf("store: pitching of %s: %w", team, err)
	}
	return b, p, nil
}

// CareerRow is a player's line for one season and team (E17.3): one row of
// the summary tables. A nil line means none of that kind.
type CareerRow struct {
	SeasonID, SeasonName string
	Team                 TeamRef
	Batting              *BattingTotals
	Pitching             *PitchingTotals
}

// careerCols are the sort keys, season and team columns before the stats,
// in the order PlayerCareer scans them.
const careerCols = `COALESCE(s.starts_at, ''), COALESCE(s.number, 0), s.id, s.name, t.id, t.abbrev, t.city, t.name, t.colors`

// careerFrom joins a summary table (alias x) to its season and team: only
// unsealed seasons (E17.1), so a sealed season's line never leaves the store
// through here.
const careerFrom = ` x JOIN seasons s ON s.id = x.season_id JOIN teams t ON t.id = x.team_id
WHERE x.player_id = ? AND s.stats_sealed = 0 AND x.g > 0`

// PlayerCareer is a player's lines by season and team over the unsealed
// seasons, oldest first (start time, season number, season id, team id).
// The batting and pitching rows of a season and team make one row. A player
// with no finished games has none.
func (s *Store) PlayerCareer(ctx context.Context, player string) ([]CareerRow, error) {
	type sortKey struct {
		startsAt string
		number   int64
	}
	type keyed struct {
		CareerRow
		sortKey
	}
	var out []keyed
	idx := map[[2]string]int{}
	// scan reads one row's season and team and returns the merged row.
	scan := func(rows *sql.Rows, stats ...any) (*keyed, error) {
		var r keyed
		var colors string
		dest := append([]any{&r.startsAt, &r.number, &r.SeasonID, &r.SeasonName,
			&r.Team.ID, &r.Team.Abbrev, &r.Team.City, &r.Team.Name, &colors}, stats...)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(colors), &r.Team.Colors); err != nil {
			return nil, fmt.Errorf("team %s colors: %w", r.Team.ID, err)
		}
		k := [2]string{r.SeasonID, r.Team.ID}
		if i, ok := idx[k]; ok {
			return &out[i], nil
		}
		idx[k] = len(out)
		out = append(out, r)
		return &out[len(out)-1], nil
	}
	read := func(what, query string, each func(*sql.Rows) error) error {
		rows, err := s.reader.QueryContext(ctx, query, player)
		if err != nil {
			return fmt.Errorf("store: career %s of %s: %w", what, player, err)
		}
		defer rows.Close()
		for rows.Next() {
			if err := each(rows); err != nil {
				return fmt.Errorf("store: career %s of %s: %w", what, player, err)
			}
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: career %s of %s: %w", what, player, err)
		}
		return nil
	}
	err := read("batting", `SELECT `+careerCols+`, x.g, x.pa, x.ab, x.r, x.h, x.d2b, x.d3b, x.hr, x.rbi,
 x.bb, x.so, x.hbp, x.sb, x.cs, x.sf FROM season_batting`+careerFrom, func(rows *sql.Rows) error {
		var b BattingTotals
		r, err := scan(rows, &b.G, &b.PA, &b.AB, &b.R, &b.H, &b.D2B, &b.D3B, &b.HR, &b.RBI, &b.BB, &b.SO, &b.HBP, &b.SB, &b.CS, &b.SF)
		if err == nil {
			r.Batting = &b
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	err = read("pitching", `SELECT `+careerCols+`, x.g, x.outs, x.bf, x.h, x.r, x.er, x.bb, x.so, x.hbp,
 x.hr, x.w, x.l FROM season_pitching`+careerFrom, func(rows *sql.Rows) error {
		var p PitchingTotals
		r, err := scan(rows, &p.G, &p.Outs, &p.BF, &p.H, &p.R, &p.ER, &p.BB, &p.SO, &p.HBP, &p.HR, &p.W, &p.L)
		if err == nil {
			r.Pitching = &p
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b keyed) int {
		return cmp.Or(cmp.Compare(a.startsAt, b.startsAt), cmp.Compare(a.number, b.number),
			cmp.Compare(a.SeasonID, b.SeasonID), cmp.Compare(a.Team.ID, b.Team.ID))
	})
	rows := make([]CareerRow, len(out))
	for i, r := range out {
		rows[i] = r.CareerRow
	}
	return rows, nil
}

// GameLogRow is one game of a player's log: the opponent and the lines.
type GameLogRow struct {
	GameID    string
	GameDay   *int64
	EndedAt   *string
	Opponent  string // abbrev
	Home      bool
	AwayScore int64
	HomeScore int64
	Batting   *BattingTotals
	Pitching  *PitchingTotals
}

// PlayerGameLog is the player's final games of the season, latest first.
func (s *Store) PlayerGameLog(ctx context.Context, player, season string, limit, offset int) ([]GameLogRow, int, error) {
	const games = `FROM games g WHERE ` + finalOf + ` AND (
  EXISTS (SELECT 1 FROM batting_lines WHERE game_id = g.id AND player_id = ?) OR
  EXISTS (SELECT 1 FROM pitching_lines WHERE game_id = g.id AND player_id = ?))`
	var total int
	if err := s.reader.QueryRowContext(ctx, `SELECT count(*) `+games, season, player, player).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("store: game log of %s: %w", player, err)
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT g.id, g.game_day, g.ended_at, g.away_score, g.home_score,
  (SELECT t.abbrev FROM teams t WHERE t.id = CASE WHEN EXISTS (SELECT 1 FROM batting_lines WHERE game_id = g.id AND player_id = ? AND team_id = g.home_team_id)
       OR EXISTS (SELECT 1 FROM pitching_lines WHERE game_id = g.id AND player_id = ? AND team_id = g.home_team_id) THEN g.away_team_id ELSE g.home_team_id END),
  (EXISTS (SELECT 1 FROM batting_lines WHERE game_id = g.id AND player_id = ? AND team_id = g.home_team_id)
       OR EXISTS (SELECT 1 FROM pitching_lines WHERE game_id = g.id AND player_id = ? AND team_id = g.home_team_id))
`+games+` ORDER BY g.ended_at DESC, g.id DESC LIMIT ? OFFSET ?`,
		player, player, player, player, season, player, player, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("store: game log of %s: %w", player, err)
	}
	var out []GameLogRow
	for rows.Next() {
		var r GameLogRow
		if err := rows.Scan(&r.GameID, &r.GameDay, &r.EndedAt, &r.AwayScore, &r.HomeScore, &r.Opponent, &r.Home); err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, r)
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		b, err := scanBatting(s.reader.QueryRowContext(ctx, `SELECT `+battingSums+` FROM batting_lines bl WHERE bl.game_id = ? AND bl.player_id = ?`, out[i].GameID, player))
		if err != nil {
			return nil, 0, err
		}
		if b.G > 0 {
			out[i].Batting = &b
		}
		p, err := scanPitching(s.reader.QueryRowContext(ctx, `SELECT `+pitchingSums+` FROM pitching_lines pl WHERE pl.game_id = ? AND pl.player_id = ?`, out[i].GameID, player))
		if err != nil {
			return nil, 0, err
		}
		if p.G > 0 {
			out[i].Pitching = &p
		}
	}
	return out, total, nil
}

// ---------------------------------------------------------------- leaders

// ErrUnknownStat is a leaders stat that isn't one of LeaderStats. It wraps
// ErrBadArgument, which the API maps to 400.
var ErrUnknownStat = fmt.Errorf("%w: unknown stat", ErrBadArgument)

// LeaderStat is a stat leaders can be ranked by.
type LeaderStat struct {
	Key      string
	Pitching bool
	Rate     bool // a rate stat: only qualified players rank
	// column is the column of v_season_batting or v_season_pitching (E12.1)
	// that holds the value; asc is the best-first order.
	column string
	asc    bool
}

// leaderStats is the whitelist for ?stat=: each key maps to a fixed column,
// so no request text ever reaches the SQL.
var leaderStats = func() map[string]LeaderStat {
	m := map[string]LeaderStat{}
	for _, c := range []string{"hr", "rbi", "h", "r", "sb", "bb", "so", "d2b", "d3b"} {
		m[c] = LeaderStat{Key: c, column: c}
	}
	for _, c := range []string{"avg", "obp", "slg", "ops"} {
		m[c] = LeaderStat{Key: c, Rate: true, column: c}
	}
	// Pitching. Strikeouts are "k": "so" is the batters' strikeouts.
	m["k"] = LeaderStat{Key: "k", Pitching: true, column: "so"}
	m["w"] = LeaderStat{Key: "w", Pitching: true, column: "w"}
	m["l"] = LeaderStat{Key: "l", Pitching: true, column: "l"}
	m["pitches"] = LeaderStat{Key: "pitches", Pitching: true, column: "pitches"}
	m["era"] = LeaderStat{Key: "era", Pitching: true, Rate: true, column: "era", asc: true}
	m["whip"] = LeaderStat{Key: "whip", Pitching: true, Rate: true, column: "whip", asc: true}
	m["k9"] = LeaderStat{Key: "k9", Pitching: true, Rate: true, column: "k9"}
	return m
}()

// LeaderStats lists the stats Leaders accepts, sorted.
func LeaderStats() []string { return slices.Sorted(maps.Keys(leaderStats)) }

// LookupLeaderStat is the stat Leaders would rank by, without ranking: a
// sealed season's leaders (E17.1) still say whether the stat is a rate
// stat, and an unknown stat is still ErrUnknownStat.
func LookupLeaderStat(stat string) (LeaderStat, error) {
	st, ok := leaderStats[stat]
	if !ok {
		return LeaderStat{}, fmt.Errorf("%w %q (want one of %v)", ErrUnknownStat, stat, LeaderStats())
	}
	return st, nil
}

// LeaderRow is one ranked player.
type LeaderRow struct {
	Rank       int
	PlayerID   string
	Name       string
	TeamAbbrev string
	Value      float64
}

// Leaders ranks players by stat over the season, from the summary tables
// (E12.1), so it is current as soon as a game's transaction commits. Rate
// stats rank only qualified players: plate appearances at least
// qualifyPAPerGame (3.1) per game their team has played, or outs at least
// qualifyOutsPerGame (3) per team game, from the season config. Ties share a
// rank and end by player id.
func (s *Store) Leaders(ctx context.Context, season, stat string, limit int) (LeaderStat, []LeaderRow, error) {
	st, ok := leaderStats[stat]
	if !ok {
		return LeaderStat{}, nil, fmt.Errorf("%w %q (want one of %v)", ErrUnknownStat, stat, LeaderStats())
	}
	view, qualify := "v_season_batting", "v.pa >= COALESCE(json_extract(se.config, '$.qualifyPAPerGame'), 3.1) * COALESCE(st.w + st.l, 0)"
	if st.Pitching {
		view, qualify = "v_season_pitching", "v.outs >= COALESCE(json_extract(se.config, '$.qualifyOutsPerGame'), 3) * COALESCE(st.w + st.l, 0)"
	}
	where := "v." + st.column + " IS NOT NULL"
	if st.Rate {
		where += " AND " + qualify
	}
	order := "DESC"
	if st.asc {
		order = "ASC"
	}
	rows, err := s.reader.QueryContext(ctx, fmt.Sprintf(`
SELECT p.id, p.first_name, p.last_name, t.abbrev, v.%[1]s
FROM %[2]s v
JOIN seasons se ON se.id = v.season_id
JOIN players p ON p.id = v.player_id
JOIN teams t ON t.id = v.team_id
LEFT JOIN standings st ON st.season_id = v.season_id AND st.team_id = v.team_id
WHERE v.season_id = ? AND %[3]s
ORDER BY v.%[1]s %[4]s, p.id LIMIT ?`, st.column, view, where, order), season, limit)
	if err != nil {
		return st, nil, fmt.Errorf("store: leaders: %w", err)
	}
	defer rows.Close()
	var out []LeaderRow
	for rows.Next() {
		var r LeaderRow
		var first, last string
		if err := rows.Scan(&r.PlayerID, &first, &last, &r.TeamAbbrev, &r.Value); err != nil {
			return st, nil, fmt.Errorf("store: leaders: %w", err)
		}
		r.Name = first + " " + last
		r.Rank = len(out) + 1
		if len(out) > 0 && out[len(out)-1].Value == r.Value {
			r.Rank = out[len(out)-1].Rank
		}
		out = append(out, r)
	}
	return st, out, rows.Err()
}
