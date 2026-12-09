CREATE TABLE pet_geofences (
    pet_id text PRIMARY KEY REFERENCES pets (pet_id) ON DELETE CASCADE,
    latitude double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    radius_meters integer NOT NULL CHECK (radius_meters BETWEEN 100 AND 1000),
    notify_enter boolean NOT NULL,
    notify_exit boolean NOT NULL,
    address text NOT NULL DEFAULT ''
);
