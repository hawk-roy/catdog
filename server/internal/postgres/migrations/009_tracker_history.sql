CREATE TABLE tracker_history_points (
    binding_id text NOT NULL REFERENCES pet_device_bindings (binding_id),
    recorded_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL,
    latitude double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    PRIMARY KEY (binding_id, recorded_at)
);

CREATE INDEX pet_device_bindings_history_pet ON pet_device_bindings (pet_id, valid_from);

INSERT INTO tracker_history_points (binding_id, recorded_at, received_at, latitude, longitude)
SELECT binding.binding_id, r.recorded_at, r.received_at, r.latitude, r.longitude
FROM tracker_latest_reports r
JOIN LATERAL (
    SELECT min(b.binding_id) AS binding_id
    FROM pet_device_bindings b
    WHERE b.device_id = r.device_id
        AND r.recorded_at >= b.valid_from AND r.received_at >= b.valid_from
        AND (b.valid_to IS NULL OR (r.recorded_at < b.valid_to AND r.received_at < b.valid_to))
    HAVING count(*) = 1
) binding ON true;
