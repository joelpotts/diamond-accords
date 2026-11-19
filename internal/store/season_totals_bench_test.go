package store_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"

	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// fullSeason stores a generated full season of final games with stat
// lines (synthetic numbers, no events): 20 teams × 114 games = 1,140, or
// 30 × 162 = 2,430, then builds standings and totals from them.
func fullSeason(b *testing.B, teams, games int) *store.Store {
	b.Helper()
	s := newStore(b)
	gl := league(b, teams, 2, teams/10)
	save(b, s, gl)
	ctx := context.Background()
	r := rand.New(rand.NewPCG(1, 2))
	n := teams * games / 2
	err := s.WriteTx(ctx, func(q *db.Queries) error {
		for i := range n {
			away, home := gl.Teams[i%teams], gl.Teams[(i+1+i/teams)%teams]
			if away.ID == home.ID {
				home = gl.Teams[(i+2)%teams]
			}
			id := fmt.Sprintf("B%04d", i)
			p := gameParams(id, string(away.ID), string(home.ID))
			p.GameDay = ptr(int64(i/(teams/2) + 1))
			if err := q.CreateGame(ctx, p); err != nil {
				return err
			}
			if _, err := q.MarkGameInProgress(ctx, db.MarkGameInProgressParams{StartedAt: ptr("2026-01-05T00:00:00Z"), ID: id}); err != nil {
				return err
			}
			ar, hr := int64(r.IntN(10)), int64(r.IntN(10))
			if ar == hr {
				hr++
			}
			if _, err := q.FinishGameRow(ctx, db.FinishGameRowParams{FinalState: ptr("{}"), AwayScore: &ar, HomeScore: &hr, Innings: ptr(int64(9)), ID: id}); err != nil {
				return err
			}
			for _, tm := range []struct {
				id     string
				roster []string
				won    bool
			}{{string(away.ID), ids(away.Roster), ar > hr}, {string(home.ID), ids(home.Roster), hr > ar}} {
				for k, pl := range tm.roster {
					ab := int64(3 + r.IntN(3))
					if err := q.InsertBattingLine(ctx, db.InsertBattingLineParams{
						GameID: id, PlayerID: pl, TeamID: tm.id, BattingOrder: int64(k + 1), Position: "CF",
						Pa: ab + 1, Ab: ab, H: int64(r.IntN(int(ab))), Hr: int64(r.IntN(2)), Bb: 1,
					}); err != nil {
						return err
					}
				}
				d := "L"
				if tm.won {
					d = "W"
				}
				if err := q.InsertPitchingLine(ctx, db.InsertPitchingLineParams{
					GameID: id, PlayerID: tm.roster[8], TeamID: tm.id, Outs: 27, H: int64(r.IntN(12)), Er: int64(r.IntN(6)),
					So: int64(r.IntN(12)), Pitches: 120, Decision: &d,
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	if err := s.RecomputeStandings(ctx, season); err != nil {
		b.Fatal(err)
	}
	if err := s.RecomputeSeasonTotals(ctx, season); err != nil {
		b.Fatal(err)
	}
	return s
}

func ids[T ~string](xs []T) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = string(x)
	}
	return out
}

// The story's targets: leaders under 20 ms, standings under 10 ms, on a
// full season.
func BenchmarkSeasonReads(b *testing.B) {
	for _, size := range []struct{ teams, games int }{{20, 114}, {30, 162}} {
		s := fullSeason(b, size.teams, size.games)
		ctx := context.Background()
		for _, stat := range []string{"avg", "hr", "era"} {
			b.Run(fmt.Sprintf("%dx%d/leaders-%s", size.teams, size.games, stat), func(b *testing.B) {
				for range b.N {
					if _, rows, err := s.Leaders(ctx, season, stat, 10); err != nil || len(rows) == 0 {
						b.Fatal(rows, err)
					}
				}
			})
		}
		b.Run(fmt.Sprintf("%dx%d/standings", size.teams, size.games), func(b *testing.B) {
			for range b.N {
				if rows, err := s.SeasonStandings(ctx, season); err != nil || len(rows) != size.teams {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("%dx%d/recompute-totals", size.teams, size.games), func(b *testing.B) {
			for range b.N {
				if err := s.RecomputeSeasonTotals(ctx, season); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
