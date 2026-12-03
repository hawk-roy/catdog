package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/hawk-roy/catdog/server/internal/pets"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type deviceClaim struct {
	pets.Device
	used           bool
	bindingID      *string
	petID, ownerID *string
	from, until    *time.Time
}

func (c deviceClaim) active() bool {
	return c.bindingID != nil && c.until == nil
}

func (c deviceClaim) eligible(userID string) error {
	if c.active() {
		return pets.ErrDeviceAlreadyBound
	}
	if c.used && (c.ownerID == nil || *c.ownerID != userID) {
		return pets.ErrNotFound
	}
	return nil
}

type claimQueries interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func readDeviceClaim(ctx context.Context, db claimQueries, digest [sha256.Size]byte) (deviceClaim, error) {
	var claim deviceClaim
	err := db.QueryRow(ctx, `SELECT d.device_id, d.device_serial, d.claim_used_at IS NOT NULL,
		b.binding_id, b.pet_id, p.owner_user_id, b.valid_from, b.valid_to
		FROM devices d
		LEFT JOIN LATERAL (
			SELECT binding_id, pet_id, valid_from, valid_to FROM pet_device_bindings
			WHERE device_id = d.device_id ORDER BY valid_to DESC NULLS FIRST, valid_from DESC, binding_id DESC LIMIT 1
		) b ON true
		LEFT JOIN pets p ON p.pet_id = b.pet_id
		WHERE d.claim_code_hash = $1`, digest[:]).Scan(&claim.DeviceID, &claim.DeviceSerial, &claim.used,
		&claim.bindingID, &claim.petID, &claim.ownerID, &claim.from, &claim.until)
	if errors.Is(err, pgx.ErrNoRows) {
		return deviceClaim{}, pets.ErrNotFound
	}
	if err != nil {
		return deviceClaim{}, fmt.Errorf("read device claim: %w", err)
	}
	return claim, nil
}

func (s *Store) CheckDeviceClaim(ctx context.Context, userID string, digest [sha256.Size]byte) (pets.Device, error) {
	claim, err := readDeviceClaim(ctx, s.pool, digest)
	if err != nil {
		return pets.Device{}, err
	}
	if err := claim.eligible(userID); err != nil {
		return pets.Device{}, err
	}
	return claim.Device, nil
}

func (s *Store) BindDevice(ctx context.Context, userID, petID, bindingID string, digest [sha256.Size]byte) (pets.Binding, error) {
	var binding pets.Binding
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		visible, err := lockOwnedPet(ctx, tx, userID, petID)
		if err != nil {
			return err
		}
		if !visible {
			return pets.ErrPetNotFound
		}
		binding, err = bindDevice(ctx, tx, userID, petID, bindingID, digest)
		return err
	})
	if err != nil {
		return pets.Binding{}, err
	}
	return binding, nil
}

func (s *Store) UnbindDevice(ctx context.Context, userID, petID string) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if _, err := lockOwnedPet(ctx, tx, userID, petID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE pet_device_bindings SET valid_to = GREATEST(clock_timestamp(), valid_from)
			WHERE pet_id = $1 AND valid_to IS NULL`, petID); err != nil {
			return fmt.Errorf("end device binding: %w", err)
		}
		return nil
	})
}

func lockOwnedPet(ctx context.Context, tx pgx.Tx, userID, petID string) (bool, error) {
	var visible bool
	err := tx.QueryRow(ctx, `SELECT visible_on_home FROM pets WHERE pet_id = $1 AND owner_user_id = $2 FOR UPDATE`, petID, userID).Scan(&visible)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, pets.ErrPetNotFound
	}
	if err != nil {
		return false, fmt.Errorf("lock owned pet: %w", err)
	}
	return visible, nil
}

func bindDevice(ctx context.Context, tx pgx.Tx, userID, petID, bindingID string, digest [sha256.Size]byte) (pets.Binding, error) {
	var deviceID string
	err := tx.QueryRow(ctx, `SELECT device_id FROM devices WHERE claim_code_hash = $1 FOR UPDATE`, digest[:]).Scan(&deviceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return pets.Binding{}, pets.ErrNotFound
	}
	if err != nil {
		return pets.Binding{}, fmt.Errorf("lock device claim: %w", err)
	}
	// Read in a separate statement after locking, so a waiting claim sees bindings
	// committed by the holder of the device lock.
	claim, err := readDeviceClaim(ctx, tx, digest)
	if err != nil {
		return pets.Binding{}, err
	}
	if claim.active() && *claim.petID == petID {
		return pets.Binding{BindingID: *claim.bindingID, Device: claim.Device, ValidFrom: claim.from.UTC()}, nil
	}
	if err := claim.eligible(userID); err != nil {
		return pets.Binding{}, err
	}

	var at time.Time
	if err := tx.QueryRow(ctx, `SELECT GREATEST(clock_timestamp(), $1::timestamptz, (
		SELECT valid_from FROM pet_device_bindings WHERE pet_id = $2 AND valid_to IS NULL
	))`, claim.until, petID).Scan(&at); err != nil {
		return pets.Binding{}, fmt.Errorf("determine binding time: %w", err)
	}
	at = at.UTC()
	if _, err := tx.Exec(ctx, `UPDATE pet_device_bindings SET valid_to = $2
		WHERE pet_id = $1 AND valid_to IS NULL`, petID, at); err != nil {
		return pets.Binding{}, fmt.Errorf("end previous device binding: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pet_device_bindings (binding_id, pet_id, device_id, valid_from)
		VALUES ($1, $2, $3, $4)`, bindingID, petID, deviceID, at); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "pet_device_bindings_current_device" {
			return pets.Binding{}, pets.ErrDeviceAlreadyBound
		}
		return pets.Binding{}, fmt.Errorf("create device binding: %w", err)
	}
	if !claim.used {
		if _, err := tx.Exec(ctx, `UPDATE devices SET claim_used_at = $2 WHERE device_id = $1`, deviceID, at); err != nil {
			return pets.Binding{}, fmt.Errorf("consume device claim: %w", err)
		}
	}
	return pets.Binding{BindingID: bindingID, Device: claim.Device, ValidFrom: at}, nil
}
