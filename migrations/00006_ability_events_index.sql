-- +goose Up
-- Ability analysis (E9.4): a partial index over the ability_triggered
-- custom events only. SQLite uses it when a query repeats this WHERE
-- clause exactly (see docs/abilities.md for the sample queries).
CREATE INDEX game_events_ability_triggered ON game_events (game_id, seq)
WHERE type = 'custom' AND json_extract(payload, '$.subtype') = 'ability_triggered';

-- +goose Down
DROP INDEX game_events_ability_triggered;
