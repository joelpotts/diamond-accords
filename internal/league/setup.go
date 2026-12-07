package league

import (
	"context"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/games"
	"baseball-sim/internal/store"
)

// BuilderSetups is the real SetupPreparer: a season game's setup is built by
// games.Builder (E3.5) from the season's rosters (copied by CreateSeason),
// each team's fixed lineup and the home park, with the season's rules and
// global events (E10.5), the players' ability hooks (E9) and the season's
// team abilities (E21.3). It draws no
// random numbers and makes no decisions, so the same database state always
// gives the same setup_snapshot bytes; the game's seed is the one E11.3
// stored.
//
// Legacy, when set, freezes each team's history into the setup for
// narration (E23.4: crowns, the defending champion, a Hopper reset and
// returns); nil gives none.
type BuilderSetups struct {
	Builder *games.Builder
	Legacy  LegacyReader
}

// LegacyReader reads a team's legacy for a season game (store.Store).
type LegacyReader interface {
	TeamLegacy(ctx context.Context, teamID, season string, gameDay int) (*domain.TeamLegacy, error)
}

var (
	_ SetupPreparer = BuilderSetups{}
	_ LegacyReader  = (*store.Store)(nil)
)

// PrepareSetup builds the setup of one scheduled season game.
func (b BuilderSetups) PrepareSetup(ctx context.Context, season SeasonID, cfg SeasonConfig, g StartableGame) (games.Prepared, error) {
	opts := []games.BuildOpt{games.WithRules(cfg.Rules.Engine()), games.WithEvents(cfg.Events), games.WithTeamAbilities(cfg.TeamAbilities)}
	if b.Legacy != nil {
		var legacy [2]*domain.TeamLegacy
		for i, team := range []string{g.Away, g.Home} {
			l, err := b.Legacy.TeamLegacy(ctx, team, season, g.GameDay)
			if err != nil {
				return games.Prepared{}, fmt.Errorf("league: setup of %s: %w", g.ID, err)
			}
			legacy[i] = l
		}
		opts = append(opts, games.WithLegacy(legacy[0], legacy[1]))
	}
	return b.Builder.Build(ctx, g.ID, g.Away, g.Home, g.Seed, season, opts...)
}
