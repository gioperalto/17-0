CREATE TABLE players (
    id text PRIMARY KEY,
    handle text NOT NULL UNIQUE,
    recovery_hash bytea NOT NULL UNIQUE CHECK (octet_length(recovery_hash) = 32),
    score integer NOT NULL DEFAULT 1000 CHECK (score BETWEEN 0 AND 2400),
    wins integer NOT NULL DEFAULT 0 CHECK (wins >= 0),
    losses integer NOT NULL DEFAULT 0 CHECK (losses >= 0)
);

CREATE TABLE player_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    player_id text NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX player_sessions_player ON player_sessions(player_id);

CREATE TABLE player_trophies (
    player_id text NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    achievement_id text NOT NULL,
    unlocked_at timestamptz NOT NULL DEFAULT now(),
    verified_at timestamptz,
    PRIMARY KEY (player_id, achievement_id)
);
