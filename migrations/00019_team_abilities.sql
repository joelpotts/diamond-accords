-- +goose Up
-- Team ability grants (E21.3), keyed by the season number they apply to.
-- Some are decided before that season exists (Sunday's Reveal); the
-- next-season step copies them into the new season's config, which is the
-- truth from then on (each game stores its own copy).
CREATE TABLE team_ability_grants (
    season_number INTEGER NOT NULL CHECK (season_number >= 1), -- the season it applies to
    team_id       TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    ability_id    TEXT NOT NULL,
    params        TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(params)),
    source        TEXT NOT NULL,
    PRIMARY KEY (season_number, team_id, ability_id)
) STRICT;

-- +goose Down
DROP TABLE team_ability_grants;
