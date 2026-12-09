package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hawk-roy/catdog/server/internal/tracker"
	"github.com/jackc/pgx/v5"
)

const bindingLatestReport = `tracker_latest_reports r ON r.device_id = b.device_id
	AND r.recorded_at >= b.valid_from AND r.received_at >= b.valid_from`

func (s *Store) ResolveTracker(ctx context.Context, identifier string) (string, error) {
	var deviceID string
	err := s.pool.QueryRow(ctx, `SELECT device_id FROM devices
		WHERE device_id = $1 OR device_serial = $1 ORDER BY (device_id = $1) DESC LIMIT 1`, identifier).Scan(&deviceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return deviceID, err
}

func (s *Store) OwnsTracker(ctx context.Context, userID, deviceID string) (bool, error) {
	var owns bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM pet_device_bindings b JOIN pets p ON p.pet_id = b.pet_id
		WHERE b.device_id = $2 AND b.valid_to IS NULL AND p.owner_user_id = $1
	)`, userID, deviceID).Scan(&owns)
	return owns, err
}

func (s *Store) ReadTrackerReport(ctx context.Context, userID, deviceID string) (*tracker.Report, error) {
	var (
		report              tracker.Report
		recordedAt          *time.Time
		latitude, longitude *float64
		mode                *string
	)
	err := s.pool.QueryRow(ctx, `SELECT r.recorded_at, r.latitude, r.longitude, r.battery_pct, r.signal_bars, r.mode
		FROM pet_device_bindings b JOIN pets p ON p.pet_id = b.pet_id
		LEFT JOIN `+bindingLatestReport+`
		WHERE b.device_id = $2 AND b.valid_to IS NULL AND p.owner_user_id = $1`, userID, deviceID).
		Scan(&recordedAt, &latitude, &longitude, &report.BatteryPct, &report.SignalBars, &mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, tracker.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read tracker report: %w", err)
	}
	if recordedAt == nil {
		return nil, nil
	}
	report.RecordedAt = *recordedAt
	report.Latitude = *latitude
	report.Longitude = *longitude
	report.Mode = *mode
	return &report, nil
}

func (s *Store) SaveTrackerReport(ctx context.Context, deviceID string, report tracker.Report) error {
	// Timeline insertion has its own duplicate check. A delayed fix can be a valid history point
	// even when a newer fix already occupies the latest report slot.
	_, err := s.pool.Exec(ctx, `WITH save_latest AS (
			INSERT INTO tracker_latest_reports
				(device_id, recorded_at, latitude, longitude, battery_pct, signal_bars, mode)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (device_id) DO UPDATE SET
				recorded_at = EXCLUDED.recorded_at,
				received_at = EXCLUDED.received_at,
				latitude = EXCLUDED.latitude,
				longitude = EXCLUDED.longitude,
				battery_pct = EXCLUDED.battery_pct,
				signal_bars = EXCLUDED.signal_bars,
				mode = EXCLUDED.mode
			WHERE tracker_latest_reports.recorded_at < EXCLUDED.recorded_at OR EXISTS (
				SELECT 1 FROM pet_device_bindings b
				WHERE b.device_id = EXCLUDED.device_id AND b.valid_to IS NULL
					AND tracker_latest_reports.received_at < b.valid_from
					AND EXCLUDED.recorded_at >= b.valid_from
					AND EXCLUDED.received_at >= b.valid_from
			)
		)
		INSERT INTO tracker_history_points (binding_id, recorded_at, received_at, latitude, longitude)
		SELECT b.binding_id, $2, statement_timestamp(), $3, $4
		FROM pet_device_bindings b
		WHERE b.device_id = $1 AND b.valid_to IS NULL
			AND $2 >= b.valid_from AND statement_timestamp() >= b.valid_from
		ON CONFLICT (binding_id, recorded_at) DO NOTHING`,
		deviceID, report.RecordedAt, report.Latitude, report.Longitude, report.BatteryPct, report.SignalBars, report.Mode)
	if err != nil {
		return fmt.Errorf("save tracker report: %w", err)
	}
	return nil
}
