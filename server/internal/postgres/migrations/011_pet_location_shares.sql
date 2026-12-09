CREATE TABLE pet_location_shares (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    binding_id text NOT NULL REFERENCES pet_device_bindings (binding_id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE INDEX pet_location_shares_expiration ON pet_location_shares (expires_at);
