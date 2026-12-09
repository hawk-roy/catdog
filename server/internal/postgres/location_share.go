package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/hawk-roy/catdog/server/internal/tracker"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateLocationShare(ctx context.Context, userID, petID string, digest [sha256.Size]byte, expiresAt time.Time) error {
	var ownsPet, created bool
	err := s.pool.QueryRow(ctx, `WITH owned_pet AS (
		SELECT pet_id FROM pets WHERE pet_id = $2 AND owner_user_id = $1 AND visible_on_home
	), expired_shares AS (
		DELETE FROM pet_location_shares WHERE expires_at <= statement_timestamp()
	), created_share AS (
		INSERT INTO pet_location_shares (token_hash, binding_id, expires_at)
		SELECT $3, b.binding_id, $4 FROM owned_pet p
		JOIN pet_device_bindings b ON b.pet_id = p.pet_id AND b.valid_to IS NULL
		JOIN `+bindingLatestReport+`
		RETURNING 1
	)
	SELECT EXISTS(SELECT 1 FROM owned_pet), EXISTS(SELECT 1 FROM created_share)`, userID, petID, digest[:], expiresAt).
		Scan(&ownsPet, &created)
	if err != nil {
		return fmt.Errorf("create location share: %w", err)
	}
	if !ownsPet {
		return tracker.ErrNotFound
	}
	if !created {
		return tracker.ErrLocationUnavailable
	}
	return nil
}

func (s *Store) ReadLocationShare(ctx context.Context, digest [sha256.Size]byte) (tracker.SharedLocationReport, error) {
	var (
		share               tracker.SharedLocationReport
		report              tracker.Report
		recordedAt          *time.Time
		latitude, longitude *float64
	)
	err := s.pool.QueryRow(ctx, `SELECT p.name, b.device_id, s.expires_at,
		r.recorded_at, r.latitude, r.longitude, r.battery_pct, r.signal_bars
		FROM pet_location_shares s
		JOIN pet_device_bindings b ON b.binding_id = s.binding_id AND b.valid_to IS NULL
		JOIN pets p ON p.pet_id = b.pet_id AND p.visible_on_home
		LEFT JOIN `+bindingLatestReport+`
		WHERE s.token_hash = $1 AND s.expires_at > statement_timestamp()`, digest[:]).
		Scan(&share.PetName, &share.DeviceID, &share.ExpiresAt,
			&recordedAt, &latitude, &longitude, &report.BatteryPct, &report.SignalBars)
	if errors.Is(err, pgx.ErrNoRows) {
		return tracker.SharedLocationReport{}, tracker.ErrLocationShareNotFound
	}
	if err != nil {
		return tracker.SharedLocationReport{}, fmt.Errorf("read location share: %w", err)
	}
	if recordedAt != nil {
		report.RecordedAt = recordedAt.UTC()
		report.Latitude = *latitude
		report.Longitude = *longitude
		share.Report = &report
	}
	return share, nil
}
