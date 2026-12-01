-- +goose Up
-- Sealed season stats (E17.1): a persistent-league season's cumulative
-- numbers are hidden by the public API until its Audit (E18.4) unseals
-- them. The stats are still computed and stored as usual.
ALTER TABLE seasons ADD COLUMN stats_sealed INTEGER NOT NULL DEFAULT 0 CHECK (stats_sealed IN (0, 1));
ALTER TABLE seasons ADD COLUMN unseals_at TEXT; -- the planned Audit, RFC3339 UTC; display only

-- +goose Down
ALTER TABLE seasons DROP COLUMN unseals_at;
ALTER TABLE seasons DROP COLUMN stats_sealed;
