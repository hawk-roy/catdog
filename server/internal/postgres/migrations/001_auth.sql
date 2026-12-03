CREATE TABLE users (
    user_id text PRIMARY KEY,
    app_id text NOT NULL,
    open_id text NOT NULL,
    nickname text NOT NULL DEFAULT '',
    avatar_url text,
    phone_masked text NOT NULL CHECK (phone_masked <> ''),
    agreement_version text NOT NULL CHECK (agreement_version <> ''),
    privacy_version text NOT NULL CHECK (privacy_version <> ''),
    consented_at timestamptz NOT NULL,
    UNIQUE (app_id, open_id)
);

CREATE TABLE user_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id text NOT NULL REFERENCES users (user_id),
    issued_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > issued_at),
    revoked_at timestamptz
);
