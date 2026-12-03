package store

import (
	"context"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
)

// OffseasonStats reads a season's offseason.SeasonStats (final season
// games only) for the Audit (E18.3) and checks it.
func (s *Store) OffseasonStats(ctx context.Context, season string) (*offseason.SeasonStats, error) {
	return LoadOffseasonStats(ctx, s.R, season)
}

// LoadOffseasonStats is OffseasonStats inside a caller's transaction (the
// Audit, E18.4; the Reveal, E19.6). A season with games played before the
// E18.1 counters existed is an error until `recompute-stats --all` fills
// them in: ranking on zeros would hand out the wrong awards.
func LoadOffseasonStats(ctx context.Context, q *db.Queries, season string) (*offseason.SeasonStats, error) {
	wrap := func(err error) error { return fmt.Errorf("store: offseason stats of %s: %w", season, err) }
	out := &offseason.SeasonStats{SeasonID: season}

	teams, err := q.OffseasonTeams(ctx, season)
	if err != nil {
		return nil, wrap(err)
	}
	for _, t := range teams {
		if t.TlG != t.W+t.L {
			return nil, wrap(fmt.Errorf("team %s has team lines for %d of %d games: run recompute-stats --all", t.TeamID, t.TlG, t.W+t.L))
		}
		out.Teams = append(out.Teams, offseason.TeamStats{
			TeamID: domain.TeamID(t.TeamID), W: int(t.W), L: int(t.L), RS: int(t.Rs), RA: int(t.Ra),
			Errors: int(t.E), DPTurned: int(t.DpTurned), OneRunWins: int(t.OneRunW), OneRunGames: int(t.OneRunG),
			ComebackWins: int(t.ComebackW), WalkOffLosses: int(t.WalkOffL), ExtraInningGames: int(t.ExtraInningG),
			WorstLossMargin: int(t.WorstLossMargin), BestWinStreak: int(t.BestWinStreak), WorstLossStreak: int(t.WorstLossStreak),
		})
	}

	type key struct{ player, team string }
	errs, err := q.OffseasonPlayerErrors(ctx, &season)
	if err != nil {
		return nil, wrap(err)
	}
	fieldErrs, chances := map[key]int{}, map[key]int{}
	for _, r := range errs {
		fieldErrs[key{r.PlayerID, r.TeamID}], chances[key{r.PlayerID, r.TeamID}] = int(r.E), int(r.Chances)
	}
	oneRun, err := q.OffseasonRBIOneRun(ctx, &season)
	if err != nil {
		return nil, wrap(err)
	}
	rbiOneRun := map[key]int{}
	for _, r := range oneRun {
		rbiOneRun[key{r.PlayerID, r.TeamID}] = int(r.Rbi)
	}

	players, err := q.OffseasonPlayers(ctx, season)
	if err != nil {
		return nil, wrap(err)
	}
	for _, r := range players {
		k := key{r.PlayerID, r.TeamID}
		p := offseason.PlayerStats{
			PlayerID: domain.PlayerID(r.PlayerID), TeamID: domain.TeamID(r.TeamID),
			G: int(r.G), PA: int(r.Pa), AB: int(r.Ab), R: int(r.R), H: int(r.H), D2B: int(r.D2b), D3B: int(r.D3b),
			HR: int(r.Hr), RBI: int(r.Rbi), BB: int(r.Bb), SO: int(r.So), HBP: int(r.Hbp), SB: int(r.Sb), CS: int(r.Cs),
			SF: int(r.Sf), SH: int(r.Sh), LOB: int(r.Lob), PitchesSeen: int(r.PitchesSeen), Fouls: int(r.Fouls),
			Bunts: int(r.Bunts), WTFlyouts: int(r.WtFlyouts), HRLongFt: int(r.HrLongFt), AbilityTriggers: int(r.AbilityTriggers),
			Errors: fieldErrs[k], Chances: chances[k], RBIOneRun: rbiOneRun[k],
			Outs: int(r.Outs), PitchSO: int(r.PitchSo), PitchBB: int(r.PitchBb), PitchHR: int(r.PitchHr),
			PitchHBP: int(r.PitchHbp), WP: int(r.Wp), Pitches: int(r.Pitches),
		}
		out.Players = append(out.Players, p)
		// The team's batting and pitching sums are its players'.
		if t := out.Team(p.TeamID); t != nil {
			t.AB, t.H, t.D2B, t.D3B, t.HR = t.AB+p.AB, t.H+p.H, t.D2B+p.D2B, t.D3B+p.D3B, t.HR+p.HR
			t.BB, t.SO, t.HBP, t.SB, t.CS, t.SF = t.BB+p.BB, t.SO+p.SO, t.HBP+p.HBP, t.SB+p.SB, t.CS+p.CS, t.SF+p.SF
			t.Fouls, t.Bunts, t.AbilityTriggers = t.Fouls+p.Fouls, t.Bunts+p.Bunts, t.AbilityTriggers+p.AbilityTriggers
			t.PitchSO, t.PitchBB, t.PitchHR = t.PitchSO+p.PitchSO, t.PitchBB+p.PitchBB, t.PitchHR+p.PitchHR
			t.PitchHBP, t.WP = t.PitchHBP+p.PitchHBP, t.WP+p.WP
		}
	}
	if err := out.Check(); err != nil {
		return nil, wrap(err)
	}
	return out, nil
}
