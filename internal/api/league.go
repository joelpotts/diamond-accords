package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/dto/admin"
	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/config"
	"baseball-sim/internal/store"
	"baseball-sim/internal/teamabilities"
)

// LeagueReader serves the league pages' reads (*store.Store; fakes in
// tests). It only returns public data, except AdminAttributes.
type LeagueReader interface {
	DefaultSeason(ctx context.Context) (string, error)
	Seasons(ctx context.Context) ([]store.SeasonInfo, error)
	Season(ctx context.Context, id string) (store.SeasonInfo, error)
	SeasonGameDays(ctx context.Context, season, now string) (current, total int, err error)
	SeasonStandings(ctx context.Context, season string) ([]store.StandingRow, error)
	HeadToHead(ctx context.Context, season string) ([]store.PairRecord, error)
	SeasonGrievances(ctx context.Context, season string) ([]store.GrievanceRow, error)
	SeasonSchedule(ctx context.Context, season string, f store.ScheduleFilter, limit, offset int) ([]store.ScheduleGame, int, error)
	Leaders(ctx context.Context, season, stat string, limit int) (store.LeaderStat, []store.LeaderRow, error)
	TeamPage(ctx context.Context, id, season string) (store.TeamPage, error)
	TeamSeasonLines(ctx context.Context, team, season string) (store.BattingTotals, store.PitchingTotals, error)
	Players(ctx context.Context, season string, f store.PlayerFilter, limit, offset int) ([]store.PublicPlayer, int, error)
	Player(ctx context.Context, id, season string) (store.PublicPlayer, error)
	PlayerExtras(ctx context.Context, id string) (store.PlayerExtras, error)
	PlayerSeasonLines(ctx context.Context, player, season string) (*store.BattingTotals, *store.PitchingTotals, error)
	PlayerGameLog(ctx context.Context, player, season string, limit, offset int) ([]store.GameLogRow, int, error)
	PlayerCareer(ctx context.Context, player string) ([]store.CareerRow, error)
	AdminAttributes(ctx context.Context, id string) (store.AdminAttributes, error)
	// TeamHonours, TeamAllTime and SeasonResults are the persistent
	// league's history (E18.2; read by E23.3).
	TeamHonours(ctx context.Context) (map[string]store.Honours, error)
	TeamAllTime(ctx context.Context, team string) (store.AllTime, error)
	// History is the History page's read (E23.2): audited seasons only.
	History(ctx context.Context) (store.HistoryView, error)
	SeasonResults(ctx context.Context, season string) ([]store.SeasonResult, error)
}

var _ LeagueReader = (*store.Store)(nil)

func (s *server) leagueRoutes() {
	if s.deps.League == nil {
		return
	}
	s.handle("GET /api/v1/teams/{id}", s.getTeam)
	s.handle("GET /api/v1/players", s.listPlayers)
	s.handle("GET /api/v1/players/{id}", s.getPlayer)
	s.handle("GET /api/v1/seasons", s.listSeasons)
	s.handle("GET /api/v1/seasons/{id}", s.getSeason)
	s.handle("GET /api/v1/seasons/{id}/schedule", s.getSchedule)
	s.handle("GET /api/v1/seasons/{id}/standings", s.getStandings)
	s.handle("GET /api/v1/seasons/{id}/head-to-head", s.getHeadToHead)
	s.handle("GET /api/v1/seasons/{id}/grievances", s.getGrievances)
	s.handle("GET /api/v1/seasons/{id}/leaders", s.getLeaders)
	if s.deps.Offseason != nil {
		s.handle("GET /api/v1/seasons/{id}/offseason", s.getOffseason)
	}
	s.admin("GET /api/v1/admin/players/{id}/attributes", s.adminPlayerAttributes)
}

// leagueErr maps the store's errors onto API errors.
func leagueErr(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("%s", clean(err))
	case errors.Is(err, store.ErrBadArgument):
		return httpx.BadRequest("%s", clean(err))
	}
	return err
}

// seasonParam is ?season=, or the default season. An unknown season is a 404.
func (s *server) seasonParam(r *http.Request) (string, error) {
	if id := r.URL.Query().Get("season"); id != "" {
		if _, err := s.deps.League.Season(r.Context(), id); err != nil {
			return "", leagueErr(err)
		}
		return id, nil
	}
	id, err := s.deps.League.DefaultSeason(r.Context())
	if err != nil {
		return "", leagueErr(err)
	}
	return id, nil
}

// seal says whether a season's cumulative stats are sealed (E17.1) and the
// planned Audit, from the season row (seasonParam doesn't read it for the
// default season). Sealed seasons hide leaders, season lines, RS/RA and
// game logs; everything per game stays open.
func (s *server) seal(ctx context.Context, season string) (sealed bool, unsealsAt *string, err error) {
	si, err := s.deps.League.Season(ctx, season)
	if err != nil {
		return false, nil, leagueErr(err)
	}
	if !si.StatsSealed {
		return false, nil, nil
	}
	return true, si.UnsealsAt, nil
}

// teamAbilities is a season's team ability grants (E21.3, from its config)
// and, when there are any, every team's full name ("City Name") for the
// badges' {opponent}.
func (s *server) teamAbilities(ctx context.Context, season string) ([]teamabilities.Grant, map[string]string, error) {
	si, err := s.deps.League.Season(ctx, season)
	if err != nil {
		return nil, nil, leagueErr(err)
	}
	grants := dto.SeasonTeamAbilities(si.Config)
	if len(grants) == 0 {
		return nil, nil, nil
	}
	rows, err := s.deps.League.SeasonStandings(ctx, season)
	if err != nil {
		return nil, nil, err
	}
	names := make(map[string]string, len(rows))
	for _, r := range rows {
		names[r.Team.ID] = r.Team.City + " " + r.Team.Name
	}
	return grants, names, nil
}

// cached sets a league read's max-age. In APP_ENV=dev it is no-cache
// instead, so a change made from the admin panel (the seal toggle,
// fast-forwarded games) shows on the next page load.
func (s *server) cached(w http.ResponseWriter, seconds int) {
	if s.deps.Config.Env == config.EnvDev {
		w.Header().Set("Cache-Control", "no-cache")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(seconds))
}

// ---------------------------------------------------------------- teams

func (s *server) getTeam(w http.ResponseWriter, r *http.Request) {
	season, err := s.seasonParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	tp, err := s.deps.League.TeamPage(r.Context(), r.PathValue("id"), season)
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	sealed, unsealsAt, err := s.seal(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	grants, names, err := s.teamAbilities(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	honours, err := s.deps.League.TeamHonours(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	allTime, err := s.deps.League.TeamAllTime(r.Context(), tp.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := dto.TeamDetail{
		TeamSummary: dto.TeamSummary{TeamRef: dto.NewTeamRef(tp.TeamRef), League: tp.LeagueID, Division: tp.DivisionID},
		Park:        tp.Park, Season: season, Lineup: []dto.LineupEntry{},
		Sealed: sealed, UnsealsAt: unsealsAt, TeamAbilities: dto.TeamAbilityBadges(grants, tp.ID, names),
		Crowns: honours[tp.ID].Crowns, Titles: honours[tp.ID].Titles, AllTime: dto.NewAllTime(allTime),
	}
	if !sealed {
		bt, pt, err := s.deps.League.TeamSeasonLines(r.Context(), tp.ID, season)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		out.Stats = &dto.TeamStats{Batting: dto.NewSeasonBatting(bt), Pitching: dto.NewSeasonPitching(pt), Games: pt.G}
	}
	for i, sl := range tp.Lineup {
		e := dto.LineupEntry{Slot: i + 1, Position: sl.Position.String(), Player: dto.NewPlayerSummary(sl.Player)}
		extras, err := s.deps.League.PlayerExtras(r.Context(), sl.Player.ID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		e.Abilities = abilityDTOs(extras)
		if sl.Position.String() == "P" {
			out.PitcherID = sl.Player.ID
			e.Pitches = pitchDTOs(extras)
		}
		// Each player's season lines (summary tables, E12.1: a lookup each),
		// unless they are sealed (E17.1).
		if !sealed {
			bat, pit, err := s.deps.League.PlayerSeasonLines(r.Context(), sl.Player.ID, season)
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			if bat != nil {
				b := dto.NewSeasonBatting(*bat)
				e.Batting = &b
			}
			if pit != nil {
				p := dto.NewSeasonPitching(*pit)
				e.Pitching = &p
			}
		}
		out.Lineup = append(out.Lineup, e)
	}
	// The record, runs scored and allowed, the league and division names and
	// the place in the division come from the standings.
	rows, err := s.deps.League.SeasonStandings(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	for _, row := range rows {
		if row.Team.ID != tp.ID {
			continue
		}
		out.LeagueName, out.DivisionName = row.LeagueName, row.DivisionName
		if row.HasRecord {
			out.Record = &dto.Record{W: row.W, L: row.L}
			if out.Stats != nil {
				out.Stats.RS, out.Stats.RA = row.RS, row.RA
			}
		}
	}
	if out.Record != nil {
		recs, err := s.deps.League.HeadToHead(r.Context(), season)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		opts := dto.StandingsOptions{Sealed: sealed, H2H: dto.HeadToHeadOf(recs)}
		for _, l := range dto.NewStandings(season, rows, opts).Leagues {
			for _, d := range l.Divisions {
				for i, t := range d.Teams {
					if t.Team.ID == tp.ID {
						out.DivisionRank = i + 1
					}
				}
			}
		}
	}
	grievances, err := s.deps.League.SeasonGrievances(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out.Grievances = dto.TeamGrievancesOf(grievances, tp.ID)
	// Short: the stats change with every game (the lineup doesn't).
	s.cached(w, 15)
	httpx.WriteJSON(w, http.StatusOK, out)
}

// teamRecords is the default season's records by team id, empty without one.
func (s *server) teamRecords(ctx context.Context) map[string]dto.Record {
	out := map[string]dto.Record{}
	if s.deps.League == nil {
		return out
	}
	season, err := s.deps.League.DefaultSeason(ctx)
	if err != nil {
		return out
	}
	rows, err := s.deps.League.SeasonStandings(ctx, season)
	if err != nil {
		return out
	}
	for _, r := range rows {
		if r.HasRecord {
			out[r.Team.ID] = dto.Record{W: r.W, L: r.L}
		}
	}
	return out
}

// ---------------------------------------------------------------- players

func (s *server) listPlayers(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := httpx.ParseLimitOffset(r, 50, 200)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	season, err := s.seasonParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	q := r.URL.Query()
	ps, total, err := s.deps.League.Players(r.Context(), season,
		store.PlayerFilter{TeamID: q.Get("team"), Position: q.Get("position"), Sort: q.Get("sort")}, limit, offset)
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	out := dto.Page[dto.PlayerSummary]{Items: make([]dto.PlayerSummary, 0, len(ps)), Limit: limit, Offset: offset, Total: total}
	for _, p := range ps {
		out.Items = append(out.Items, dto.NewPlayerSummary(p))
	}
	s.cached(w, 300)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *server) getPlayer(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), r.PathValue("id")
	season, err := s.seasonParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	logLimit, logOffset, err := httpx.ParseLimitOffset(gameLogParams(r), 20, 200)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	p, err := s.deps.League.Player(ctx, id, season)
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	extras, err := s.deps.League.PlayerExtras(ctx, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	gear, err := s.playerGear(ctx, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	hop, err := s.playerHopper(ctx, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := dto.PlayerDetail{
		PlayerSummary: dto.NewPlayerSummary(p), Pitches: pitchDTOs(extras), Abilities: abilityDTOs(extras), Gear: gear, Hopper: hop,
		Season:  dto.PlayerSeason{ID: season},
		GameLog: dto.Page[dto.GameLogRow]{Items: []dto.GameLogRow{}, Limit: logLimit, Offset: logOffset},
	}
	career, err := s.deps.League.PlayerCareer(ctx, id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out.Career = dto.NewCareer(career)
	sealed, unsealsAt, err := s.seal(ctx, season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if sealed {
		// The season line and its pieces, the game log, are sealed (E17.1).
		out.Season.Sealed, out.Season.UnsealsAt = true, unsealsAt
		s.cached(w, 300)
		httpx.WriteJSON(w, http.StatusOK, out)
		return
	}
	bat, pit, err := s.deps.League.PlayerSeasonLines(ctx, id, season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	log, total, err := s.deps.League.PlayerGameLog(ctx, id, season, logLimit, logOffset)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out.GameLog.Total = total
	if bat != nil {
		b := dto.NewSeasonBatting(*bat)
		out.Season.Batting, out.Season.AVG, out.Season.HR = &b, b.AVG, &b.HR
	}
	if pit != nil {
		pp := dto.NewSeasonPitching(*pit)
		out.Season.Pitching, out.Season.ERA = &pp, pp.ERA
	}
	for _, row := range log {
		out.GameLog.Items = append(out.GameLog.Items, dto.NewGameLogRow(row))
	}
	s.cached(w, 300)
	httpx.WriteJSON(w, http.StatusOK, out)
}

// pitchDTOs is a player's repertoire, in order ([] for none).
func pitchDTOs(x store.PlayerExtras) []dto.PitchDTO {
	out := make([]dto.PitchDTO, 0, len(x.Pitches))
	for _, p := range x.Pitches {
		out = append(out, dto.PitchDTO{Kind: p.Kind, Grade: p.Grade})
	}
	return out
}

// abilityDTOs is a player's abilities ([] for none): never the lore.
func abilityDTOs(x store.PlayerExtras) []dto.AbilityDTO {
	out := make([]dto.AbilityDTO, 0, len(x.Abilities))
	for _, a := range x.Abilities {
		out = append(out, dto.AbilityDTO{ID: a.ID, Name: a.Name, Description: a.Description, Polarity: a.Polarity, Owner: a.Owner})
	}
	return out
}

// gameLogParams makes ?gameLogLimit= and ?gameLogOffset= look like the usual
// ?limit= and ?offset= to the shared parser.
func gameLogParams(r *http.Request) *http.Request {
	q := r.URL.Query()
	nq := r.URL.Query()
	nq.Del("limit")
	nq.Del("offset")
	if v := q.Get("gameLogLimit"); v != "" {
		nq.Set("limit", v)
	}
	if v := q.Get("gameLogOffset"); v != "" {
		nq.Set("offset", v)
	}
	r2 := r.Clone(r.Context())
	u := *r.URL
	u.RawQuery = nq.Encode()
	r2.URL = &u
	return r2
}

// ---------------------------------------------------------------- seasons

func (s *server) listSeasons(w http.ResponseWriter, r *http.Request) {
	ss, err := s.deps.League.Seasons(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := struct {
		Seasons []dto.SeasonDTO `json:"seasons"`
	}{Seasons: make([]dto.SeasonDTO, 0, len(ss))}
	for _, si := range ss {
		out.Seasons = append(out.Seasons, dto.NewSeasonDTO(si))
	}
	s.cached(w, 15)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *server) getSeason(w http.ResponseWriter, r *http.Request) {
	si, err := s.deps.League.Season(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	current, total, err := s.deps.League.SeasonGameDays(r.Context(), si.ID, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.cached(w, 15)
	httpx.WriteJSON(w, http.StatusOK, dto.SeasonDetail{SeasonDTO: dto.NewSeasonDTO(si), GameDays: total, CurrentGameDay: current})
}

func (s *server) pathSeason(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if _, err := s.deps.League.Season(r.Context(), id); err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return "", false
	}
	return id, true
}

func (s *server) getSchedule(w http.ResponseWriter, r *http.Request) {
	season, ok := s.pathSeason(w, r)
	if !ok {
		return
	}
	limit, offset, err := httpx.ParseLimitOffset(r, 50, 200)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	q := r.URL.Query()
	f := store.ScheduleFilter{Date: q.Get("date"), TeamID: q.Get("team")}
	if f.Date != "" {
		if _, err := time.Parse("2006-01-02", f.Date); err != nil {
			httpx.WriteError(w, r, httpx.BadRequest("date %q: want YYYY-MM-DD (a UTC day)", f.Date))
			return
		}
	}
	if gd := q.Get("gameDay"); gd != "" {
		n, err := strconv.Atoi(gd)
		if err != nil || n < 1 {
			httpx.WriteError(w, r, httpx.BadRequest("gameDay %q: want a whole number of at least 1", gd))
			return
		}
		f.GameDay = &n
	}
	games, total, err := s.deps.League.SeasonSchedule(r.Context(), season, f, limit, offset)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := dto.Page[dto.ScheduleGame]{Items: make([]dto.ScheduleGame, 0, len(games)), Limit: limit, Offset: offset, Total: total}
	for _, g := range games {
		out.Items = append(out.Items, dto.NewScheduleGame(g))
	}
	s.cached(w, 15)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *server) getStandings(w http.ResponseWriter, r *http.Request) {
	season, ok := s.pathSeason(w, r)
	if !ok {
		return
	}
	sealed, unsealsAt, err := s.seal(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	rows, err := s.deps.League.SeasonStandings(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	recs, err := s.deps.League.HeadToHead(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	grants, names, err := s.teamAbilities(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	grievances, err := s.deps.League.SeasonGrievances(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	honours, err := s.deps.League.TeamHonours(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.cached(w, 15)
	httpx.WriteJSON(w, http.StatusOK, dto.NewStandings(season, rows,
		dto.StandingsOptions{Sealed: sealed, UnsealsAt: unsealsAt, H2H: dto.HeadToHeadOf(recs), TeamAbilities: grants, TeamNames: names,
			Grievances: grievances, Honours: honours}))
}

// getGrievances is the season's Grievances with their series (E21.1):
// wins and losses only, so they stay visible while stats are sealed.
func (s *server) getGrievances(w http.ResponseWriter, r *http.Request) {
	season, ok := s.pathSeason(w, r)
	if !ok {
		return
	}
	rows, err := s.deps.League.SeasonGrievances(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.cached(w, 15)
	httpx.WriteJSON(w, http.StatusOK, dto.NewGrievances(season, rows))
}

// getHeadToHead is every pair's record this season (E17.2): wins and losses
// only, so it stays visible while the season's stats are sealed.
func (s *server) getHeadToHead(w http.ResponseWriter, r *http.Request) {
	season, ok := s.pathSeason(w, r)
	if !ok {
		return
	}
	recs, err := s.deps.League.HeadToHead(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.cached(w, 15)
	httpx.WriteJSON(w, http.StatusOK, dto.NewHeadToHead(season, recs))
}

func (s *server) getLeaders(w http.ResponseWriter, r *http.Request) {
	season, ok := s.pathSeason(w, r)
	if !ok {
		return
	}
	limit, _, err := httpx.ParseLimitOffset(r, 10, 100)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	stat := r.URL.Query().Get("stat")
	if stat == "" {
		httpx.WriteError(w, r, httpx.BadRequest("stat is required (one of %v)", store.LeaderStats()))
		return
	}
	sealed, unsealsAt, err := s.seal(r.Context(), season)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if sealed {
		// An unknown stat is still a 400 (E17.1); the rows are sealed.
		st, err := store.LookupLeaderStat(stat)
		if err != nil {
			httpx.WriteError(w, r, leagueErr(err))
			return
		}
		s.cached(w, 15)
		httpx.WriteJSON(w, http.StatusOK, dto.Leaders{Season: season, Stat: stat, Qualified: st.Rate, Rows: []dto.LeaderRow{}, Sealed: true, UnsealsAt: unsealsAt})
		return
	}
	st, rows, err := s.deps.League.Leaders(r.Context(), season, stat, limit)
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	out := dto.Leaders{Season: season, Stat: stat, Qualified: st.Rate, Rows: make([]dto.LeaderRow, 0, len(rows))}
	for _, row := range rows {
		out.Rows = append(out.Rows, dto.LeaderRow{Rank: row.Rank, PlayerID: row.PlayerID, Name: row.Name, TeamAbbrev: row.TeamAbbrev, Value: row.Value})
	}
	s.cached(w, 15)
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ---------------------------------------------------------------- admin

func (s *server) adminPlayerAttributes(w http.ResponseWriter, r *http.Request) {
	a, err := s.deps.League.AdminAttributes(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, r, leagueErr(err))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, admin.PlayerAttributes{PlayerID: a.PlayerID, Version: a.Version, ValidFrom: a.ValidFrom, Attrs: a.Attrs})
}
