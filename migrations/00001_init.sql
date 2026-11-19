-- +goose Up
-- schema_info is a tiny key/value table that proves the migration plumbing
-- works. Real tables arrive in E1.6 (reference data) and E6.1 (games/events).
CREATE TABLE schema_info (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

INSERT INTO schema_info (key, value) VALUES ('created_by', 'E0.5');

-- +goose Down
DROP TABLE schema_info;
