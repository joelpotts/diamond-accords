package schedule

import (
	"slices"
	"testing"

	"baseball-sim/internal/league"
)

func TestValidateAcceptsAGoodSchedule(t *testing.T) {
	cfg := league.Dev()
	sch, _, s := generate(t, cfg)
	if v := Validate(sch, cfg, s); len(v) != 0 {
		t.Fatalf("%v", v)
	}
}

func TestValidateReportsEachKind(t *testing.T) {
	cfg := league.Dev()
	good, _, s := generate(t, cfg)
	someTeam := s.Teams()[0]

	tests := []struct {
		name    string
		corrupt func(g []ScheduledGame) []ScheduledGame
		want    string
	}{
		{"a team that is not in the league", func(g []ScheduledGame) []ScheduledGame {
			g[0].Home = "NOPE"
			return g
		}, KindUnknownTeam},
		{"a team playing itself", func(g []ScheduledGame) []ScheduledGame {
			g[0].Away = g[0].Home
			return g
		}, KindSelfPlay},
		{"a game-day outside the season", func(g []ScheduledGame) []ScheduledGame {
			g[0].GameDay = 0
			return g
		}, KindGameDay},
		{"a team in two games of a game-day", func(g []ScheduledGame) []ScheduledGame {
			g[0].GameDay = 2 // every team already plays on day 2
			return g
		}, KindDoubleBooked},
		{"a game-day with too few games", func(g []ScheduledGame) []ScheduledGame {
			return g[1:]
		}, KindGamesPerDay},
		{"a team short of games", func(g []ScheduledGame) []ScheduledGame {
			return g[1:]
		}, KindGamesPerTeam},
		{"too few games overall", func(g []ScheduledGame) []ScheduledGame {
			return g[1:]
		}, KindTotal},
		{"a team that is never at home", func(g []ScheduledGame) []ScheduledGame {
			for i := range g {
				if g[i].Home == someTeam {
					g[i].Home, g[i].Away = g[i].Away, g[i].Home
				}
			}
			return g
		}, KindHomeBalance},
		{"a series that changes host", func(g []ScheduledGame) []ScheduledGame {
			g[0].Home, g[0].Away = g[0].Away, g[0].Home
			return g
		}, KindSeries},
		{"a series cut short", func(g []ScheduledGame) []ScheduledGame {
			// move the last game of the first series into a series of its own
			first := g[0].SeriesID
			last := -1
			for i, x := range g {
				if x.SeriesID == first {
					last = i
				}
			}
			g[last].SeriesID = 1 << 20
			g[last].GameInSeries = 1
			return g
		}, KindSeriesLength},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bad := Schedule{Games: tt.corrupt(slices.Clone(good.Games)), GameDays: good.GameDays}
			got := Validate(bad, cfg, s)
			for _, v := range got {
				if v.Kind == tt.want {
					t.Logf("%s", v)
					return
				}
			}
			t.Errorf("want a %q violation, got %v", tt.want, got)
		})
	}
}
