-- +goose Up
CREATE TABLE matches (
    hash            text PRIMARY KEY CHECK (hash ~ '^[0-9a-f]{64}$'),
    map_name        text        NOT NULL,
    ct_name         text        NOT NULL,
    ct_score        integer     NOT NULL,
    t_name          text        NOT NULL,
    t_score         integer     NOT NULL,
    rounds          integer     NOT NULL,
    parser_version  text        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    stats           jsonb       NOT NULL
);

CREATE INDEX matches_created_at_idx ON matches (created_at DESC);
CREATE INDEX matches_map_name_idx ON matches (map_name);

CREATE TABLE match_players (
    match_hash          text NOT NULL REFERENCES matches (hash) ON DELETE CASCADE,
    steam_id            bigint NOT NULL,
    name                text NOT NULL,
    team                text NOT NULL,
    rounds_played       integer NOT NULL,

    kills               integer NOT NULL,
    deaths              integer NOT NULL,
    assists             integer NOT NULL,
    total_damage        integer NOT NULL,
    headshots           integer NOT NULL,
    utility_damage      integer NOT NULL,
    enemies_flashed     integer NOT NULL,
    opening_kills       integer NOT NULL,
    opening_deaths      integer NOT NULL,

    rounds_1k           integer NOT NULL,
    rounds_2k           integer NOT NULL,
    rounds_3k           integer NOT NULL,
    rounds_4k           integer NOT NULL,
    rounds_5k           integer NOT NULL,

    trade_kills         integer NOT NULL,
    traded_deaths       integer NOT NULL,
    kast_rounds         integer NOT NULL,

    clutches_1v1        integer NOT NULL,
    clutches_1v2        integer NOT NULL,
    clutches_1v3        integer NOT NULL,
    clutches_1v4        integer NOT NULL,
    clutches_1v5        integer NOT NULL,

    clutches_won_1v1    integer NOT NULL,
    clutches_won_1v2    integer NOT NULL,
    clutches_won_1v3    integer NOT NULL,
    clutches_won_1v4    integer NOT NULL,
    clutches_won_1v5    integer NOT NULL,

    rating              double precision NOT NULL,

    PRIMARY KEY (match_hash, steam_id)
);

CREATE INDEX match_players_steam_id_idx ON match_players (steam_id);

-- +goose Down
DROP TABLE match_players;
DROP TABLE matches;