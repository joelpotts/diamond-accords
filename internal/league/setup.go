package league

import (
	"context"

	"baseball-sim/internal/games"
)

// BuilderSetups is the real SetupPreparer: a season game's setup is built by
// games.Builder (E3.5) from the season's rosters (copied by CreateSeason),
// each team's fixed lineup and the home park, with the season's rules and
// global events (E10.5), the players' ability hooks (E9) and the season's
// team abilities (E21.3). It draws no
// random numbers and makes no decisions, so the same database state always
// gives the same setup_snapshot bytes; the game's seed is the one E11.3
// stored.
type BuilderSetups struct{ Builder *games.Builder }

var _ SetupPreparer = BuilderSetups{}

// PrepareSetup builds the setup of one scheduled season game.
func (b BuilderSetups) PrepareSetup(ctx context.Context, season SeasonID, cfg SeasonConfig, g StartableGame) (games.Prepared, error) {
	return b.Builder.Build(ctx, g.ID, g.Away, g.Home, g.Seed, season,
		games.WithRules(cfg.Rules.Engine()), games.WithEvents(cfg.Events), games.WithTeamAbilities(cfg.TeamAbilities))
}
