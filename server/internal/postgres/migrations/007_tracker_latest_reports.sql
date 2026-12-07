CREATE TABLE tracker_latest_reports (
    device_id text PRIMARY KEY REFERENCES devices (device_id) ON DELETE CASCADE,
    recorded_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    latitude double precision NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude double precision NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    battery_pct integer CHECK (battery_pct BETWEEN 0 AND 100),
    signal_bars integer CHECK (signal_bars BETWEEN 0 AND 4),
    mode text NOT NULL CHECK (mode IN ('normal', 'power-saving', 'search'))
);
