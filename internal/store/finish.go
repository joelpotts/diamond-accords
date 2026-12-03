package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/stats"
	"baseball-sim/internal/store/db"
)

// Game status transitions (E6.4). Each is a conditional update, so a
// repeated or racing call can't move a game twice.
var (
	ErrAlreadyFinal  = errors.New("store: game already final")
	ErrNotInProgress = errors.New("store: game not in progress")
	ErrNotScheduled  = errors.New("store: game not scheduled")
	ErrNotFailed     = errors.New("store: game not failed")
	// ErrSeasonClosed: the game's season is closed (E16.4), so its
	// standings are final and a failed game can't be replayed.
	ErrSeasonClosed = errors.New("store: season closed")
)

// Game statuses.
const (
	StatusScheduled  = "scheduled"
	StatusInProgress = "in_progress"
	StatusFinal      = "final"
	StatusFailed     = "failed"
	StatusAborted    = "aborted"
)

// finishFault, when set (tests), is called at each step of FinishGame and
// ResetFailedGame; an error it returns aborts the transaction there.
var finishFault func(step string) error

func fault(step string) error {
	if finishFault != nil {
		return finishFault(step)
	}
	return nil
}

// FinishGameInput is a game that reached game_end.
type FinishGameInput struct {
	GameID string
	// Events is the full log. Nil reads it back inside the transaction
	// (after flushing Writer), which is the robust choice after a recovery.
	Events []events.Envelope
	// Writer, if set, has its pending events written in the transaction.
	Writer *EventWriter
}

// RHE is a team's runs, hits and errors.
type RHE struct {
	R int `json:"r"`
	H int `json:"h"`
	E int `json:"e"`
}

// FinalState is games.final_state: what the game page (E6.7) shows without
// recomputing anything.
type FinalState struct {
	State     events.StateSnapshot `json:"state"`
	LineScore [2][]int             `json:"lineScore"`
	RHE       struct {
		Away RHE `json:"away"`
		Home RHE `json:"home"`
	} `json:"rhe"`
	Decisions stats.Decisions `json:"decisions"`
	// LOB is each team's runners left on base, counted per half-inning (not
	// the sum of the batters' LOB). Games finished before 2026-11-10 have 0
	// until `recompute-stats --all` rewrites them.
	LOB struct {
		Away int `json:"away"`
		Home int `json:"home"`
	} `json:"lob"`
}

// FinishGame records a finished game in one transaction: flush the
// remaining events, score the log (stats.FromEvents), write the stat
// lines, update the season standings and stat totals (season games only,
// E12.1), and mark the
// game final with its final state. Either all of it happens or none.
// A game already final returns ErrAlreadyFinal and changes nothing.
func (s *Store) FinishGame(ctx context.Context, in FinishGameInput) error {
	return s.writeTx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		g, err := getGame(ctx, q, in.GameID)
		if err != nil {
			return err
		}
		switch g.Status {
		case StatusInProgress:
		case StatusFinal:
			return ErrAlreadyFinal
		default:
			return fmt.Errorf("%w: %s is %s", ErrNotInProgress, in.GameID, g.Status)
		}
		if in.Writer != nil {
			if err := in.Writer.FlushTx(ctx, tx); err != nil {
				return err
			}
		}
		evts := in.Events
		if evts == nil {
			if evts, err = allEnvelopes(ctx, q, in.GameID); err != nil {
				return err
			}
		}
		box, err := stats.FromEvents(evts)
		if err != nil {
			return fmt.Errorf("store: finish %s: %w", in.GameID, err)
		}
		if !box.Final {
			return fmt.Errorf("store: finish %s: the log has no game_end", in.GameID)
		}

		if err := fault("lines"); err != nil {
			return err
		}
		if err := writeLines(ctx, q, in.GameID, box); err != nil {
			return err
		}
		if err := fault("standings"); err != nil {
			return err
		}
		if g.SeasonID != nil {
			if err := applyResult(ctx, q, *g.SeasonID, g.AwayTeamID, g.HomeTeamID, box.Totals[0].R, box.Totals[1].R); err != nil {
				return err
			}
			if err := fault("totals"); err != nil {
				return err
			}
			if err := applySeasonTotals(ctx, q, *g.SeasonID, box); err != nil {
				return err
			}
		}

		final, err := json.Marshal(finalState(evts[len(evts)-1].State, box))
		if err != nil {
			return err
		}
		n, err := q.FinishGameRow(ctx, db.FinishGameRowParams{
			FinalState: ptr(string(final)), AwayScore: ptr(int64(box.Totals[0].R)),
			HomeScore: ptr(int64(box.Totals[1].R)), Innings: ptr(int64(box.Innings)), ID: in.GameID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrAlreadyFinal
		}
		return nil
	})
}

func finalState(st events.StateSnapshot, box stats.BoxScore) FinalState {
	f := FinalState{State: st, LineScore: box.LineScore, Decisions: box.Decisions}
	t := box.Totals
	f.RHE.Away = RHE{R: t[0].R, H: t[0].H, E: t[0].E}
	f.RHE.Home = RHE{R: t[1].R, H: t[1].H, E: t[1].E}
	f.LOB.Away, f.LOB.Home = t[0].LOB, t[1].LOB
	return f
}

func ptr[T any](v T) *T { return &v }

func getGame(ctx context.Context, q *db.Queries, id string) (db.Game, error) {
	g, err := q.GetGame(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return db.Game{}, fmt.Errorf("store: game %s: %w", id, ErrNotFound)
	}
	return g, err
}

func allEnvelopes(ctx context.Context, q *db.Queries, gameID string) ([]events.Envelope, error) {
	rows, err := q.ListAllEvents(ctx, gameID)
	if err != nil {
		return nil, err
	}
	out := make([]events.Envelope, len(rows))
	for i, r := range rows {
		if out[i], err = RowToEnvelope(r); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// teamLine is one side's team_lines row (E18.1).
func teamLine(gameID string, box stats.BoxScore, side int) db.InsertTeamLineParams {
	t, opp, tg := box.Totals[side], box.Totals[1-side], box.Team[side]
	return db.InsertTeamLineParams{
		GameID: gameID, TeamID: string(box.Pitching[side].TeamID), Home: b2i(side == stats.Home),
		Won: b2i(t.R > opp.R), Rs: int64(t.R), Ra: int64(opp.R), Innings: int64(box.Innings),
		E: int64(t.E), Lob: int64(t.LOB), DpTurned: int64(tg.DPTurned), MaxDeficit: int64(tg.MaxDeficit),
		WalkOffLoss: b2i(tg.WalkOffLoss),
	}
}

func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// writeLines inserts a game's batting, pitching, fielding and team lines.
func writeLines(ctx context.Context, q *db.Queries, gameID string, box stats.BoxScore) error {
	for side := range 2 {
		for _, l := range box.Batting[side] {
			if err := q.InsertBattingLine(ctx, db.InsertBattingLineParams{
				GameID: gameID, PlayerID: string(l.PlayerID), TeamID: string(l.TeamID),
				BattingOrder: int64(l.BattingOrder), Position: l.Position.String(),
				Pa: int64(l.PA), Ab: int64(l.AB), R: int64(l.R), H: int64(l.H), D2b: int64(l.D2B), D3b: int64(l.D3B),
				Hr: int64(l.HR), Rbi: int64(l.RBI), Bb: int64(l.BB), So: int64(l.SO), Hbp: int64(l.HBP),
				Sb: int64(l.SB), Cs: int64(l.CS), Sf: int64(l.SF), Sh: int64(l.SH), Lob: int64(l.LOB),
				PitchesSeen: int64(l.PitchesSeen), Fouls: int64(l.Fouls), Bunts: int64(l.Bunts),
				WtFlyouts: int64(l.WTFlyouts), HrLongFt: int64(l.HRLongFt), AbilityTriggers: int64(l.AbilityTriggers),
			}); err != nil {
				return fmt.Errorf("store: batting line %s: %w", l.PlayerID, err)
			}
		}
		p := box.Pitching[side]
		var decision *string
		if p.Decision != "" {
			decision = ptr(string(p.Decision))
		}
		if err := q.InsertPitchingLine(ctx, db.InsertPitchingLineParams{
			GameID: gameID, PlayerID: string(p.PlayerID), TeamID: string(p.TeamID),
			Outs: int64(p.Outs), Bf: int64(p.BF), H: int64(p.H), R: int64(p.R), Er: int64(p.ER), Bb: int64(p.BB),
			So: int64(p.SO), Hbp: int64(p.HBP), Hr: int64(p.HR), Pitches: int64(p.Pitches), Strikes: int64(p.Strikes),
			Decision: decision, Wp: int64(p.WP),
		}); err != nil {
			return fmt.Errorf("store: pitching line %s: %w", p.PlayerID, err)
		}
		if err := q.InsertTeamLine(ctx, teamLine(gameID, box, side)); err != nil {
			return fmt.Errorf("store: team line %s: %w", p.TeamID, err)
		}
		for _, f := range box.Fielding[side] {
			if err := q.InsertFieldingLine(ctx, db.InsertFieldingLineParams{
				GameID: gameID, PlayerID: string(f.PlayerID), TeamID: string(f.TeamID), Position: f.Position.String(),
				Po: int64(f.PO), A: int64(f.A), E: int64(f.E), Dp: int64(f.DP),
			}); err != nil {
				return fmt.Errorf("store: fielding line %s: %w", f.PlayerID, err)
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------- standings

// applyResult adds one game to both teams' standings.
func applyResult(ctx context.Context, q *db.Queries, seasonID, away, home string, awayRuns, homeRuns int) error {
	for _, t := range []struct {
		team   string
		rs, ra int
	}{{away, awayRuns, homeRuns}, {home, homeRuns, awayRuns}} {
		cur, err := q.GetStanding(ctx, db.GetStandingParams{SeasonID: seasonID, TeamID: t.team})
		if errors.Is(err, sql.ErrNoRows) {
			cur, err = db.Standing{SeasonID: seasonID, TeamID: t.team, Last10: "[]"}, nil
		}
		if err != nil {
			return err
		}
		next, err := addResult(cur, t.rs > t.ra, t.rs, t.ra)
		if err != nil {
			return err
		}
		if err := q.UpsertStanding(ctx, db.UpsertStandingParams{
			SeasonID: seasonID, TeamID: t.team, W: next.W, L: next.L, Rs: next.Rs, Ra: next.Ra,
			Streak: next.Streak, Last10: next.Last10,
			BestWinStreak: next.BestWinStreak, WorstLossStreak: next.WorstLossStreak,
		}); err != nil {
			return err
		}
	}
	return nil
}

// addResult is one game's change to a standing: W or L, runs, the signed
// streak, the season's longest winning and losing streaks so far (E18.1),
// and last10 (newest first, at most 10).
func addResult(s db.Standing, won bool, rs, ra int) (db.Standing, error) {
	var last10 []string
	if err := json.Unmarshal([]byte(s.Last10), &last10); err != nil {
		return s, fmt.Errorf("store: standings %s/%s last10: %w", s.SeasonID, s.TeamID, err)
	}
	s.Rs += int64(rs)
	s.Ra += int64(ra)
	mark := "L"
	if won {
		s.W++
		mark = "W"
		s.Streak = max(s.Streak, 0) + 1
	} else {
		s.L++
		s.Streak = min(s.Streak, 0) - 1
	}
	s.BestWinStreak = max(s.BestWinStreak, s.Streak)
	s.WorstLossStreak = max(s.WorstLossStreak, -s.Streak)
	last10 = append([]string{mark}, last10...)
	if len(last10) > 10 {
		last10 = last10[:10]
	}
	b, _ := json.Marshal(last10)
	s.Last10 = string(b)
	return s, nil
}

// RecomputeStandings rebuilds a season's standings from its final games,
// in schedule order (game day, scheduled time, ID). That is the canonical
// order: games finishing out of schedule order (a backfill) could leave
// incrementally maintained streaks and last10 slightly different, and this
// corrects them.
func (s *Store) RecomputeStandings(ctx context.Context, seasonID string) error {
	return s.WriteTx(ctx, func(q *db.Queries) error { return recomputeStandings(ctx, q, seasonID) })
}

func recomputeStandings(ctx context.Context, q *db.Queries, seasonID string) error {
	if err := q.DeleteSeasonStandings(ctx, seasonID); err != nil {
		return err
	}
	games, err := q.ListFinalSeasonGames(ctx, &seasonID)
	if err != nil {
		return err
	}
	for _, g := range games {
		if g.AwayScore == nil || g.HomeScore == nil {
			return fmt.Errorf("store: final game %s has no score", g.ID)
		}
		if err := applyResult(ctx, q, seasonID, g.AwayTeamID, g.HomeTeamID, int(*g.AwayScore), int(*g.HomeScore)); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- other transitions

// MarkInProgress moves a scheduled game to in_progress. A game that isn't
// scheduled (already started, e.g. a double click) returns ErrNotScheduled.
func (s *Store) MarkInProgress(ctx context.Context, gameID string, startedAt time.Time) error {
	n, err := s.W.MarkGameInProgress(ctx, db.MarkGameInProgressParams{
		StartedAt: ptr(startedAt.UTC().Format(time.RFC3339)), ID: gameID,
	})
	if err != nil || n > 0 {
		return err
	}
	g, err := getGame(ctx, s.W, gameID)
	if err != nil {
		return err
	}
	return fmt.Errorf("%w: %s is %s", ErrNotScheduled, gameID, g.Status)
}

// MarkFailed moves an in_progress game to failed, with the reason. It never
// writes a final state, lines or standings. Repeating it is a no-op; any
// other status returns ErrNotInProgress.
func (s *Store) MarkFailed(ctx context.Context, gameID, reason string) error {
	n, err := s.W.MarkGameFailed(ctx, db.MarkGameFailedParams{Reason: &reason, ID: gameID})
	if err != nil || n > 0 {
		return err
	}
	return s.statusIs(ctx, gameID, StatusFailed)
}

// MarkAborted moves an in_progress game to aborted (an admin stopped it).
// Repeating it is a no-op; any other status returns ErrNotInProgress.
func (s *Store) MarkAborted(ctx context.Context, gameID string) error {
	n, err := s.W.MarkGameAborted(ctx, gameID)
	if err != nil || n > 0 {
		return err
	}
	return s.statusIs(ctx, gameID, StatusAborted)
}

// statusIs returns nil if the game already has status (a repeated call),
// else ErrNotInProgress (or ErrNotFound).
func (s *Store) statusIs(ctx context.Context, gameID, status string) error {
	g, err := getGame(ctx, s.W, gameID)
	if err != nil {
		return err
	}
	if g.Status == status {
		return nil
	}
	return fmt.Errorf("%w: %s is %s", ErrNotInProgress, gameID, g.Status)
}

// ResetFailedGame prepares a failed game to be replayed from the start
// (E3.5): in one transaction it deletes its events and any stat lines, clears its failure,
// end time and final state, records the engine version it will run with,
// and moves it back to scheduled. Any other status returns ErrNotFailed.
func (s *Store) ResetFailedGame(ctx context.Context, gameID, engineVersion string) error {
	return s.WriteTx(ctx, func(q *db.Queries) error {
		g, err := getGame(ctx, q, gameID)
		if err != nil {
			return err
		}
		if g.Status != StatusFailed {
			return fmt.Errorf("%w: %s is %s", ErrNotFailed, gameID, g.Status)
		}
		if g.SeasonID != nil {
			closed, err := q.GetSeasonClosedAt(ctx, *g.SeasonID)
			if err != nil {
				return err
			}
			if closed != nil {
				return fmt.Errorf("%w: %s closed at %s; its standings are final", ErrSeasonClosed, *g.SeasonID, *closed)
			}
		}
		if err := q.DeleteGameEventsForReplay(ctx, gameID); err != nil {
			return err
		}
		// A failed game normally has no lines (FinishGame is atomic), but a
		// replay must start clean whatever happened before.
		for _, del := range lineDeleters(q) {
			if err := del(ctx, gameID); err != nil {
				return err
			}
		}
		if err := fault("reset"); err != nil {
			return err
		}
		_, err = q.ResetFailedGameRow(ctx, db.ResetFailedGameRowParams{EngineVersion: engineVersion, ID: gameID})
		return err
	})
}

// ReplaceLines rewrites a final game's stat lines from its event log, and
// its scores and innings if they differ (cmd/recompute-stats). It reports
// whether anything changed.
func (s *Store) ReplaceLines(ctx context.Context, gameID string, dryRun bool) (changed bool, err error) {
	err = s.WriteTx(ctx, func(q *db.Queries) error {
		g, err := getGame(ctx, q, gameID)
		if err != nil {
			return err
		}
		if g.Status != StatusFinal {
			return fmt.Errorf("store: recompute %s: status %s, want final", gameID, g.Status)
		}
		evts, err := allEnvelopes(ctx, q, gameID)
		if err != nil {
			return err
		}
		box, err := stats.FromEvents(evts)
		if err != nil {
			return fmt.Errorf("store: recompute %s: %w", gameID, err)
		}
		changed, err = linesDiffer(ctx, q, gameID, box)
		if err != nil {
			return err
		}
		final, err := json.Marshal(finalState(evts[len(evts)-1].State, box))
		if err != nil {
			return err
		}
		scoresDiffer := g.AwayScore == nil || g.HomeScore == nil || g.Innings == nil ||
			*g.AwayScore != int64(box.Totals[0].R) || *g.HomeScore != int64(box.Totals[1].R) || *g.Innings != int64(box.Innings) ||
			g.FinalState == nil || *g.FinalState != string(final) // e.g. a field added since (LOB)
		changed = changed || scoresDiffer
		if dryRun || !changed {
			return nil
		}
		for _, del := range lineDeleters(q) {
			if err := del(ctx, gameID); err != nil {
				return err
			}
		}
		if err := writeLines(ctx, q, gameID, box); err != nil {
			return err
		}
		if scoresDiffer {
			return q.UpdateGameResult(ctx, db.UpdateGameResultParams{
				FinalState: ptr(string(final)), AwayScore: ptr(int64(box.Totals[0].R)),
				HomeScore: ptr(int64(box.Totals[1].R)), Innings: ptr(int64(box.Innings)), ID: gameID,
			})
		}
		return nil
	})
	return changed, err
}

// lineDeleters deletes every kind of per-game line.
func lineDeleters(q *db.Queries) []func(context.Context, string) error {
	return []func(context.Context, string) error{q.DeleteBattingLines, q.DeletePitchingLines, q.DeleteFieldingLines, q.DeleteTeamLines}
}

// linesDiffer compares the stored lines with box. Rows missing since a
// newer migration (team_lines before E18.1) count as a difference.
func linesDiffer(ctx context.Context, q *db.Queries, gameID string, box stats.BoxScore) (bool, error) {
	bat, err := q.ListBattingLines(ctx, gameID)
	if err != nil {
		return false, err
	}
	pit, err := q.ListPitchingLines(ctx, gameID)
	if err != nil {
		return false, err
	}
	fld, err := q.ListFieldingLines(ctx, gameID)
	if err != nil {
		return false, err
	}
	tls, err := q.ListTeamLines(ctx, gameID)
	if err != nil {
		return false, err
	}
	want := map[string]bool{}
	for side := range 2 {
		for _, l := range box.Batting[side] {
			want[fmt.Sprintf("b|%s|%s|%d|%s|%d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d|%d %d %d %d %d %d", l.PlayerID, l.TeamID, l.BattingOrder,
				l.Position, l.PA, l.AB, l.R, l.H, l.D2B, l.D3B, l.HR, l.RBI, l.BB, l.SO, l.HBP, l.SB, l.CS, l.SF, l.SH, l.LOB,
				l.PitchesSeen, l.Fouls, l.Bunts, l.WTFlyouts, l.HRLongFt, l.AbilityTriggers)] = true
		}
		p := box.Pitching[side]
		want[fmt.Sprintf("p|%s|%s|%d %d %d %d %d %d %d %d %d %d %d %d|%s", p.PlayerID, p.TeamID, p.Outs, p.BF, p.H, p.R, p.ER,
			p.BB, p.SO, p.HBP, p.HR, p.Pitches, p.Strikes, p.WP, p.Decision)] = true
		want[teamLineKey(db.TeamLine(teamLine(gameID, box, side)))] = true
		for _, f := range box.Fielding[side] {
			want[fmt.Sprintf("f|%s|%s|%s|%d %d %d %d", f.PlayerID, f.TeamID, f.Position, f.PO, f.A, f.E, f.DP)] = true
		}
	}
	have := map[string]bool{}
	for _, l := range bat {
		have[fmt.Sprintf("b|%s|%s|%d|%s|%d %d %d %d %d %d %d %d %d %d %d %d %d %d %d %d|%d %d %d %d %d %d", l.PlayerID, l.TeamID, l.BattingOrder,
			l.Position, l.Pa, l.Ab, l.R, l.H, l.D2b, l.D3b, l.Hr, l.Rbi, l.Bb, l.So, l.Hbp, l.Sb, l.Cs, l.Sf, l.Sh, l.Lob,
			l.PitchesSeen, l.Fouls, l.Bunts, l.WtFlyouts, l.HrLongFt, l.AbilityTriggers)] = true
	}
	for _, p := range pit {
		d := ""
		if p.Decision != nil {
			d = *p.Decision
		}
		have[fmt.Sprintf("p|%s|%s|%d %d %d %d %d %d %d %d %d %d %d %d|%s", p.PlayerID, p.TeamID, p.Outs, p.Bf, p.H, p.R, p.Er,
			p.Bb, p.So, p.Hbp, p.Hr, p.Pitches, p.Strikes, p.Wp, d)] = true
	}
	for _, t := range tls {
		have[teamLineKey(t)] = true
	}
	for _, f := range fld {
		have[fmt.Sprintf("f|%s|%s|%s|%d %d %d %d", f.PlayerID, f.TeamID, f.Position, f.Po, f.A, f.E, f.Dp)] = true
	}
	if len(have) != len(want) {
		return true, nil
	}
	for k := range want {
		if !have[k] {
			return true, nil
		}
	}
	return false, nil
}

func teamLineKey(t db.TeamLine) string {
	return fmt.Sprintf("t|%s|%d %d %d %d %d %d %d %d %d %d", t.TeamID, t.Home, t.Won, t.Rs, t.Ra, t.Innings, t.E, t.Lob,
		t.DpTurned, t.MaxDeficit, t.WalkOffLoss)
}
