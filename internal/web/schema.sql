CREATE TABLE IF NOT EXISTS users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text NOT NULL UNIQUE,
    password_hash bytea NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    token_hash bytea PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE INDEX IF NOT EXISTS sessions_expires_at_idx ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS progress (
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    track text NOT NULL,
    challenge text NOT NULL,
    source text NOT NULL,
    solved boolean NOT NULL,
    attempts integer NOT NULL,
    PRIMARY KEY (user_id, track, challenge)
);
