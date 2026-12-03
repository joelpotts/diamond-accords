package offseason

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"baseball-sim/internal/domain"
)

// SeasonStats is everything a category or an item's "by stats" target
// reads, for one season's final games. The store builds it
// (store.OffseasonStats); it is pure from here on.
type SeasonStats struct {
	SeasonID string
	Teams    []TeamStats   // sorted by TeamID
	Players  []PlayerStats // sorted by PlayerID, then TeamID; one row per (player, team)
}

// TeamStats is a team's season.
type TeamStats struct {
	TeamID                                       domain.TeamID
	W, L, RS, RA                                 int // standings
	AB, H, D2B, D3B, HR, BB, SO, HBP, SB, CS, SF int // sum of season_batting
	Fouls, Bunts, AbilityTriggers                int // sum of season_batting (E18.1)
	PitchSO, PitchBB, PitchHR, PitchHBP, WP      int // sum of season_pitching (wp: E18.1)
	Errors, DPTurned                             int // v_season_team e, dp_turned (E18.1)
	OneRunWins, OneRunGames, ComebackWins        int // v_season_team one_run_w, one_run_g, comeback_w
	WalkOffLosses, ExtraInningGames              int // v_season_team walk_off_l, extra_inning_g
	WorstLossMargin                              int // v_season_team worst_loss_margin
	BestWinStreak, WorstLossStreak               int // standings best_win_streak, worst_loss_streak
}

// PlayerStats is a player's season for one team.
type PlayerStats struct {
	PlayerID                                                       domain.PlayerID
	TeamID                                                         domain.TeamID
	G, PA, AB, R, H, D2B, D3B, HR, RBI, BB, SO, HBP, SB, CS, SF    int // season_batting
	SH, LOB, PitchesSeen, Fouls, Bunts, WTFlyouts, AbilityTriggers int // season_batting (E18.1)
	HRLongFt                                                       int // season_batting.hr_long_ft: feet, 0 without a home run
	Errors                                                         int // sum of fielding_lines.e
	Chances                                                        int // sum of fielding_lines.po + a (E19.3)
	RBIOneRun                                                      int // RBI in final games decided by exactly one run (E19.3)
	Outs, PitchSO, PitchBB, PitchHR, PitchHBP, WP, Pitches         int // season_pitching; 0 for non-pitchers
}

func ratio(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}

// AVG is H/AB; 0 when AB = 0.
func (p PlayerStats) AVG() float64 { return ratio(p.H, p.AB) }

// OBP is (H+BB+HBP)/(AB+BB+HBP+SF); 0 when the denominator is 0.
func (p PlayerStats) OBP() float64 { return ratio(p.H+p.BB+p.HBP, p.AB+p.BB+p.HBP+p.SF) }

// SLG is total bases over AB; 0 when AB = 0.
func (p PlayerStats) SLG() float64 { return ratio(p.H+p.D2B+2*p.D3B+3*p.HR, p.AB) }

// OPS is OBP + SLG.
func (p PlayerStats) OPS() float64 { return p.OBP() + p.SLG() }

func comparePlayers(a, b PlayerStats) int {
	return cmp.Or(cmp.Compare(a.PlayerID, b.PlayerID), cmp.Compare(a.TeamID, b.TeamID))
}

// Check reports unsorted slices, duplicate rows, and players whose team
// isn't in Teams.
func (s *SeasonStats) Check() error {
	var errs []error
	for i := 1; i < len(s.Teams); i++ {
		switch c := cmp.Compare(s.Teams[i-1].TeamID, s.Teams[i].TeamID); {
		case c == 0:
			errs = append(errs, fmt.Errorf("team %s listed twice", s.Teams[i].TeamID))
		case c > 0:
			errs = append(errs, fmt.Errorf("teams not sorted at %s", s.Teams[i].TeamID))
		}
	}
	for i := 1; i < len(s.Players); i++ {
		switch c := comparePlayers(s.Players[i-1], s.Players[i]); {
		case c == 0:
			errs = append(errs, fmt.Errorf("player %s (%s) listed twice", s.Players[i].PlayerID, s.Players[i].TeamID))
		case c > 0:
			errs = append(errs, fmt.Errorf("players not sorted at %s", s.Players[i].PlayerID))
		}
	}
	for _, p := range s.Players {
		if s.Team(p.TeamID) == nil {
			errs = append(errs, fmt.Errorf("player %s: team %s isn't in the season's teams", p.PlayerID, p.TeamID))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("offseason: season %s stats: %w", s.SeasonID, err)
	}
	return nil
}

// Team returns a team's stats, or nil. Teams must be sorted (Check).
func (s *SeasonStats) Team(id domain.TeamID) *TeamStats {
	i, ok := slices.BinarySearchFunc(s.Teams, id, func(t TeamStats, id domain.TeamID) int { return cmp.Compare(t.TeamID, id) })
	if !ok {
		return nil
	}
	return &s.Teams[i]
}

// Player returns a player's first row (by team), or nil. Players must be
// sorted (Check).
func (s *SeasonStats) Player(id domain.PlayerID) *PlayerStats {
	i, ok := slices.BinarySearchFunc(s.Players, id, func(p PlayerStats, id domain.PlayerID) int { return cmp.Compare(p.PlayerID, id) })
	if !ok {
		return nil
	}
	return &s.Players[i]
}
