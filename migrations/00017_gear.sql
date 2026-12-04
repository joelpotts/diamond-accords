-- +goose Up
-- Gear (E20.1, docs/gear.md): the catalog's types, every piece made, and
-- each piece's history. Faction and origin stay in content/gear and are
-- never stored.
CREATE TABLE gear_types (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL,
    slot        TEXT NOT NULL CHECK (slot IN ('bat', 'glove', 'kit')),
    rarity      TEXT NOT NULL CHECK (rarity IN ('standard', 'custom', 'prototype')),
    definition  TEXT NOT NULL CHECK (json_valid(definition)) -- canonical JSON, without faction or origin
) STRICT;

CREATE TABLE gear (
    serial             TEXT PRIMARY KEY,                 -- 'piston-bat-0042'
    type_id            TEXT NOT NULL REFERENCES gear_types (id) ON DELETE RESTRICT,
    number             INTEGER NOT NULL CHECK (number BETWEEN 1 AND 9999),
    name               TEXT NOT NULL,                    -- display name: fixed when made or upgraded
    slot               TEXT NOT NULL CHECK (slot IN ('bat', 'glove', 'kit')),
    rarity             TEXT NOT NULL CHECK (rarity IN ('standard', 'custom', 'prototype')),
    bonuses            TEXT NOT NULL CHECK (json_valid(bonuses)),   -- {"Power": 4, "Gap": 2}
    ability_id         TEXT REFERENCES abilities (id) ON DELETE RESTRICT,
    holder_player_id   TEXT REFERENCES players (id) ON DELETE RESTRICT, -- NULL: the Lost & Found
    made_for_player_id TEXT REFERENCES players (id) ON DELETE RESTRICT, -- Custom and Prototype pieces made for someone
    acquired_season    INTEGER NOT NULL CHECK (acquired_season >= 0), -- season number the holder got it; 0 = before season 1
    source             TEXT NOT NULL,                    -- how the holder got it: 'starting' or an item ID
    retired_into       TEXT REFERENCES gear (serial),    -- melted by the Workshop (E20.2); NULL while it exists
    created_season     INTEGER NOT NULL CHECK (created_season >= 0),
    UNIQUE (type_id, number),
    UNIQUE (holder_player_id, slot)                      -- one piece per slot; NULL holders don't collide
) STRICT;

CREATE INDEX gear_lost_and_found ON gear (serial) WHERE holder_player_id IS NULL AND retired_into IS NULL;

CREATE TABLE gear_events (
    serial          TEXT NOT NULL REFERENCES gear (serial) ON DELETE CASCADE,
    seq             INTEGER NOT NULL CHECK (seq >= 1),   -- per piece, from 1
    season_number   INTEGER NOT NULL CHECK (season_number >= 0),
    kind            TEXT NOT NULL CHECK (kind IN ('issued', 'made', 'claimed', 'stolen', 'seized', 'repossessed',
                        'handed_down', 'upgraded', 'crafted', 'melted', 'lost')),
    from_player_id  TEXT REFERENCES players (id),
    to_player_id    TEXT REFERENCES players (id),
    from_team_id    TEXT REFERENCES teams (id),
    to_team_id      TEXT REFERENCES teams (id),
    source          TEXT NOT NULL,                       -- 'starting' or the item ID
    change_id       INTEGER,                             -- the E19.1 ledger row, when there is one (E20.2)
    PRIMARY KEY (serial, seq)
) STRICT;

-- +goose Down
DROP TABLE gear_events;
DROP INDEX gear_lost_and_found;
DROP TABLE gear;
DROP TABLE gear_types;
