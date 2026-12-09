package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/hawk-roy/catdog/server/internal/pets"
	"github.com/jackc/pgx/v5"
)

func (s *Store) ReadGeofence(ctx context.Context, userID, petID string) (*pets.Geofence, error) {
	var found bool
	var fence pets.Geofence
	err := s.pool.QueryRow(ctx, `SELECT f.pet_id IS NOT NULL, COALESCE(f.latitude, 0), COALESCE(f.longitude, 0),
		COALESCE(f.radius_meters, 0), COALESCE(f.notify_enter, false), COALESCE(f.notify_exit, false), COALESCE(f.address, '')
		FROM pets p LEFT JOIN pet_geofences f ON f.pet_id = p.pet_id
		WHERE p.pet_id = $1 AND p.owner_user_id = $2`, petID, userID).
		Scan(&found, &fence.Latitude, &fence.Longitude, &fence.RadiusMeters, &fence.NotifyEnter, &fence.NotifyExit, &fence.Address)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pets.ErrPetNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read pet geofence: %w", err)
	}
	if !found {
		return nil, nil
	}
	return &fence, nil
}

func (s *Store) SaveGeofence(ctx context.Context, userID, petID string, fence pets.Geofence) (pets.Geofence, error) {
	err := s.pool.QueryRow(ctx, `INSERT INTO pet_geofences (pet_id, latitude, longitude, radius_meters, notify_enter, notify_exit)
		SELECT pet_id, $3, $4, $5, $6, $7 FROM pets WHERE pet_id = $1 AND owner_user_id = $2
		ON CONFLICT (pet_id) DO UPDATE SET
			latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude, radius_meters = EXCLUDED.radius_meters,
			notify_enter = EXCLUDED.notify_enter, notify_exit = EXCLUDED.notify_exit,
			address = CASE WHEN (pet_geofences.latitude, pet_geofences.longitude) = (EXCLUDED.latitude, EXCLUDED.longitude)
				THEN pet_geofences.address ELSE '' END
		RETURNING address`, petID, userID, fence.Latitude, fence.Longitude, fence.RadiusMeters, fence.NotifyEnter, fence.NotifyExit).
		Scan(&fence.Address)
	if errors.Is(err, pgx.ErrNoRows) {
		return pets.Geofence{}, pets.ErrPetNotFound
	}
	if err != nil {
		return pets.Geofence{}, fmt.Errorf("save pet geofence: %w", err)
	}
	return fence, nil
}

func (s *Store) SetGeofenceAddress(ctx context.Context, userID, petID string, latitude, longitude float64, address string) (bool, error) {
	result, err := s.pool.Exec(ctx, `UPDATE pet_geofences f SET address = $5
		FROM pets p WHERE f.pet_id = p.pet_id AND p.pet_id = $1 AND p.owner_user_id = $2
		AND (f.latitude, f.longitude) = ($3, $4) AND f.address = ''`, petID, userID, latitude, longitude, address)
	if err != nil {
		return false, fmt.Errorf("cache pet geofence address: %w", err)
	}
	return result.RowsAffected() != 0, nil
}

func (s *Store) DeleteGeofence(ctx context.Context, userID, petID string) error {
	var ownsPet bool
	err := s.pool.QueryRow(ctx, `WITH owned_pet AS (
			SELECT pet_id FROM pets WHERE pet_id = $1 AND owner_user_id = $2
		), cleared_fence AS (
			DELETE FROM pet_geofences f USING owned_pet p WHERE f.pet_id = p.pet_id
		)
		SELECT EXISTS (SELECT 1 FROM owned_pet)`, petID, userID).Scan(&ownsPet)
	if err != nil {
		return fmt.Errorf("delete pet geofence: %w", err)
	}
	if !ownsPet {
		return pets.ErrPetNotFound
	}
	return nil
}
