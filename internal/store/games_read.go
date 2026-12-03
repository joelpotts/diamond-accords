package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/stats"
	"baseball-sim/internal/store/db"
)

// Public reads for the game pages (E6.7). These types carry only what a
// public endpoint may show: never the setup snapshot or attributes.

// TeamRef is a team as the game pages show it.
type TeamRef struct {
	ID, Abbrev, City, Name string
	Colors                 [2]string
}

// GameInfo is a game's public row with its teams.
type GameInfo struct {
	ID, Kind, Status       string
	SeasonID               *string
	GameDay                *int64
	ScheduledAt, StartedAt *string
	EndedAt                *string
	EngineVersion          string
	SchemaVersion          int64
	FailureReason          *string
	AwayScore, HomeScore   *int64
	Innings                *int64
	Final                  *FinalState // nil until final
	Away, Home             TeamRef
	Hooks                  string // games.hooks: the hook set (E8.5), JSON
}

// PlayerName is a player's name parts.
type PlayerName struct {
	ID, FirstName, LastName, Nickname string
}

type gameRow = db.GetGameWithTeamsRow

func gameInfo(r gameRow) (GameInfo, error) {
	g := GameInfo{
		ID: r.ID, Kind: r.Kind, Status: r.Status, SeasonID: r.SeasonID, GameDay: r.GameDay,
		ScheduledAt: r.ScheduledAt, StartedAt: r.StartedAt, EndedAt: r.EndedAt, Hooks: r.Hooks,
		EngineVersion: r.EngineVersion, SchemaVersion: r.SchemaVersion, FailureReason: r.FailureReason,
		AwayScore: r.AwayScore, HomeScore: r.HomeScore, Innings: r.Innings,
		Away: TeamRef{ID: r.AwayID, Abbrev: r.AwayAbbrev, City: r.AwayCity, Name: r.AwayName},
		Home: TeamRef{ID: r.HomeID, Abbrev: r.HomeAbbrev, City: r.HomeCity, Name: r.HomeName},
	}
	if err := json.Unmarshal([]byte(r.AwayColors), &g.Away.Colors); err != nil {
		return GameInfo{}, fmt.Errorf("store: game %s: away colors: %w", r.ID, err)
	}
	if err := json.Unmarshal([]byte(r.HomeColors), &g.Home.Colors); err != nil {
		return GameInfo{}, fmt.Errorf("store: game %s: home colors: %w", r.ID, err)
	}
	if r.FinalState != nil {
		var f FinalState
		if err := json.Unmarshal([]byte(*r.FinalState), &f); err != nil {
			return GameInfo{}, fmt.Errorf("store: game %s: final state: %w", r.ID, err)
		}
		g.Final = &f
	}
	return g, nil
}

// LiveGames returns the in-progress games by scheduled time, then id.
func (s *Store) LiveGames(ctx context.Context) ([]GameInfo, error) {
	rows, err := s.R.ListLiveGames(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: live games: %w", err)
	}
	out := make([]GameInfo, 0, len(rows))
	for _, r := range rows {
		g, err := gameInfo(gameRow(r))
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

// GameInfo returns one game's public row, or ErrNotFound.
func (s *Store) GameInfo(ctx context.Context, id string) (GameInfo, error) {
	r, err := s.R.GetGameWithTeams(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return GameInfo{}, fmt.Errorf("store: game %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return GameInfo{}, fmt.Errorf("store: game %s: %w", id, err)
	}
	return gameInfo(r)
}

// LatestState returns the state after the game's latest stored event, or
// nil when it has none.
func (s *Store) LatestState(ctx context.Context, id string) (*events.StateSnapshot, error) {
	raw, err := s.R.GetLatestEventState(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: latest state of %s: %w", id, err)
	}
	var st events.StateSnapshot
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return nil, fmt.Errorf("store: latest state of %s: %w", id, err)
	}
	return &st, nil
}

// PlayerNames returns the names of the given players, by id.
func (s *Store) PlayerNames(ctx context.Context, ids []string) (map[string]PlayerName, error) {
	out := map[string]PlayerName{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.R.ListPlayerNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("store: player names: %w", err)
	}
	for _, r := range rows {
		n := PlayerName{ID: r.ID, FirstName: r.FirstName, LastName: r.LastName}
		if r.Nickname != nil {
			n.Nickname = *r.Nickname
		}
		out[r.ID] = n
	}
	return out, nil
}

// EventsScore is a game scored from its stored events so far.
type EventsScore struct {
	Box     stats.BoxScore
	State   *events.StateSnapshot // after the latest event; nil with none
	LastSeq int64                 // the latest event scored; 0 with none
}

// EventsBoxScore scores a game's stored events so far (stats.FromEvents),
// for games that aren't final yet.
func (s *Store) EventsBoxScore(ctx context.Context, id string) (EventsScore, error) {
	evts, err := allEnvelopes(ctx, s.R, id)
	if err != nil {
		return EventsScore{}, fmt.Errorf("store: events of %s: %w", id, err)
	}
	if len(evts) == 0 {
		return EventsScore{Box: stats.BoxScore{GameID: id}}, nil
	}
	box, err := stats.FromEvents(evts)
	if err != nil {
		return EventsScore{}, fmt.Errorf("store: box score of %s: %w", id, err)
	}
	last := evts[len(evts)-1]
	st := last.State
	return EventsScore{Box: box, State: &st, LastSeq: last.Seq}, nil
}

// GameLineups returns the game's batting orders from its lineups_announced
// event, or nil before it.
func (s *Store) GameLineups(ctx context.Context, id string) (*events.LineupsAnnounced, error) {
	raw, err := s.R.GetLineupsPayload(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: lineups of %s: %w", id, err)
	}
	p, err := events.DecodePayload(events.TypeLineupsAnnounced, []byte(raw))
	if err != nil {
		return nil, fmt.Errorf("store: lineups of %s: %w", id, err)
	}
	l, ok := p.(events.LineupsAnnounced)
	if !ok {
		return nil, fmt.Errorf("store: lineups of %s: payload is %T", id, p)
	}
	return &l, nil
}

// VisibleRatings returns players' current visible ratings, by id. Only the
// visible column is read: attributes are hidden.
func (s *Store) VisibleRatings(ctx context.Context, ids []string) (map[string]ratings.Visible, error) {
	out := map[string]ratings.Visible{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.R.ListVisibleRatings(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("store: visible ratings: %w", err)
	}
	for _, r := range rows {
		var v ratings.Visible
		if err := json.Unmarshal([]byte(r.Visible), &v); err != nil {
			return nil, fmt.Errorf("store: visible ratings of %s: %w", r.PlayerID, err)
		}
		out[r.PlayerID] = v
	}
	return out, nil
}

// StoredBoxScore rebuilds a final game's box score from its stat lines and
// final state (no events read), including the team lines (E18.1). Lines
// are in batting order per team; the
// totals' R, H, E and LOB come from the final state.
func (s *Store) StoredBoxScore(ctx context.Context, g GameInfo) (stats.BoxScore, error) {
	if g.Final == nil {
		return stats.BoxScore{}, fmt.Errorf("store: game %s has no final state", g.ID)
	}
	side := map[string]int{g.Away.ID: stats.Away, g.Home.ID: stats.Home}
	box := stats.BoxScore{GameID: g.ID, LineScore: g.Final.LineScore, Decisions: g.Final.Decisions, Final: true}
	if g.Innings != nil {
		box.Innings = int(*g.Innings)
	}
	f := g.Final
	box.Totals[stats.Away] = stats.TeamTotals{R: f.RHE.Away.R, H: f.RHE.Away.H, E: f.RHE.Away.E, LOB: f.LOB.Away}
	box.Totals[stats.Home] = stats.TeamTotals{R: f.RHE.Home.R, H: f.RHE.Home.H, E: f.RHE.Home.E, LOB: f.LOB.Home}

	bat, err := s.R.ListBattingLines(ctx, g.ID) // by team, then batting order
	if err != nil {
		return stats.BoxScore{}, fmt.Errorf("store: batting lines of %s: %w", g.ID, err)
	}
	order := map[string]int{}
	for _, l := range bat {
		i := side[l.TeamID]
		order[l.PlayerID] = int(l.BattingOrder)
		box.Batting[i] = append(box.Batting[i], stats.BattingLine{
			PlayerID: domain.PlayerID(l.PlayerID), TeamID: domain.TeamID(l.TeamID), BattingOrder: int(l.BattingOrder),
			Position: position(l.Position), PA: int(l.Pa), AB: int(l.Ab), R: int(l.R), H: int(l.H),
			D2B: int(l.D2b), D3B: int(l.D3b), HR: int(l.Hr), RBI: int(l.Rbi), BB: int(l.Bb), SO: int(l.So),
			HBP: int(l.Hbp), SB: int(l.Sb), CS: int(l.Cs), SF: int(l.Sf), SH: int(l.Sh), LOB: int(l.Lob),
			PitchesSeen: int(l.PitchesSeen), Fouls: int(l.Fouls), Bunts: int(l.Bunts), WTFlyouts: int(l.WtFlyouts),
			HRLongFt: int(l.HrLongFt), AbilityTriggers: int(l.AbilityTriggers),
		})
	}
	pit, err := s.R.ListPitchingLines(ctx, g.ID)
	if err != nil {
		return stats.BoxScore{}, fmt.Errorf("store: pitching lines of %s: %w", g.ID, err)
	}
	for _, l := range pit {
		p := stats.PitchingLine{
			PlayerID: domain.PlayerID(l.PlayerID), TeamID: domain.TeamID(l.TeamID), Outs: int(l.Outs), BF: int(l.Bf),
			H: int(l.H), R: int(l.R), ER: int(l.Er), BB: int(l.Bb), SO: int(l.So), HBP: int(l.Hbp), HR: int(l.Hr),
			Pitches: int(l.Pitches), Strikes: int(l.Strikes), WP: int(l.Wp),
		}
		if l.Decision != nil {
			p.Decision = stats.Decision(*l.Decision)
		}
		box.Pitching[side[l.TeamID]] = p
	}
	tls, err := s.R.ListTeamLines(ctx, g.ID) // none for games final before E18.1 until a recompute
	if err != nil {
		return stats.BoxScore{}, fmt.Errorf("store: team lines of %s: %w", g.ID, err)
	}
	for _, t := range tls {
		box.Team[side[t.TeamID]] = stats.TeamGame{
			DPTurned: int(t.DpTurned), MaxDeficit: int(t.MaxDeficit), WalkOffLoss: t.WalkOffLoss == 1,
		}
	}
	fld, err := s.R.ListFieldingLines(ctx, g.ID)
	if err != nil {
		return stats.BoxScore{}, fmt.Errorf("store: fielding lines of %s: %w", g.ID, err)
	}
	for _, l := range fld {
		i := side[l.TeamID]
		box.Fielding[i] = append(box.Fielding[i], stats.FieldingLine{
			PlayerID: domain.PlayerID(l.PlayerID), TeamID: domain.TeamID(l.TeamID), Position: position(l.Position),
			PO: int(l.Po), A: int(l.A), E: int(l.E), DP: int(l.Dp),
		})
	}
	for i := range box.Fielding { // batting order, as FromEvents gives them
		slices.SortStableFunc(box.Fielding[i], func(a, b stats.FieldingLine) int {
			return order[string(a.PlayerID)] - order[string(b.PlayerID)]
		})
	}
	return box, nil
}

// position parses a stored position ("SS"); an unknown one is PosUnknown.
func position(s string) domain.Position {
	var p domain.Position
	_ = p.UnmarshalText([]byte(s))
	return p
}

// TeamSummary is a team in the public team list.
type TeamSummary struct {
	TeamRef
	LeagueID, DivisionID string
}

// Teams lists every team, by league, division and id.
func (s *Store) Teams(ctx context.Context) ([]TeamSummary, error) {
	rows, err := s.R.ListTeams(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: teams: %w", err)
	}
	out := make([]TeamSummary, 0, len(rows))
	for _, r := range rows {
		t := TeamSummary{TeamRef: TeamRef{ID: r.ID, Abbrev: r.Abbrev, City: r.City, Name: r.Name}, LeagueID: r.LeagueID, DivisionID: r.DivisionID}
		if err := json.Unmarshal([]byte(r.Colors), &t.Colors); err != nil {
			return nil, fmt.Errorf("store: team %s colors: %w", r.ID, err)
		}
		out = append(out, t)
	}
	return out, nil
}
