CREATE TABLE pets (
    pet_id text PRIMARY KEY,
    owner_user_id text NOT NULL REFERENCES users (user_id),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
    avatar_url text,
    visible_on_home boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX pets_home_owner ON pets (owner_user_id, created_at, pet_id) WHERE visible_on_home;

CREATE TABLE devices (
    device_id text PRIMARY KEY,
    device_serial text NOT NULL UNIQUE,
    model text NOT NULL,
    claim_code_hash bytea NOT NULL UNIQUE CHECK (octet_length(claim_code_hash) = 32),
    claim_used_at timestamptz
);

CREATE TABLE pet_device_bindings (
    binding_id text PRIMARY KEY,
    pet_id text NOT NULL REFERENCES pets (pet_id),
    device_id text NOT NULL REFERENCES devices (device_id),
    valid_from timestamptz NOT NULL,
    valid_to timestamptz CHECK (valid_to >= valid_from)
);

CREATE UNIQUE INDEX pet_device_bindings_current_pet ON pet_device_bindings (pet_id) WHERE valid_to IS NULL;
CREATE UNIQUE INDEX pet_device_bindings_current_device ON pet_device_bindings (device_id) WHERE valid_to IS NULL;

CREATE TABLE pet_creation_requests (
    owner_user_id text NOT NULL REFERENCES users (user_id),
    idempotency_key text NOT NULL CHECK (octet_length(idempotency_key) BETWEEN 1 AND 128),
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    response jsonb NOT NULL,
    PRIMARY KEY (owner_user_id, idempotency_key)
);
