package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hawk-roy/catdog/server/internal/avatar"
	"github.com/hawk-roy/catdog/server/internal/pets"
	"github.com/jackc/pgx/v5"
)

var ErrDeviceSerialExists = errors.New("device serial already registered")

type SeededDevice struct {
	pets.Device
	DeviceCode string `json:"deviceCode"`
}

func (s *Store) SeedDevice(ctx context.Context, serial, model string) (SeededDevice, error) {
	device := SeededDevice{
		Device:     pets.Device{DeviceID: "dev_" + rand.Text(), DeviceSerial: serial},
		DeviceCode: "claim_" + rand.Text(),
	}
	digest := sha256.Sum256([]byte(device.DeviceCode))
	result, err := s.pool.Exec(ctx, `INSERT INTO devices (device_id, device_serial, model, claim_code_hash)
		VALUES ($1, $2, $3, $4) ON CONFLICT (device_serial) DO NOTHING`, device.DeviceID, serial, model, digest[:])
	if err != nil {
		return SeededDevice{}, fmt.Errorf("register device: %w", err)
	}
	if result.RowsAffected() == 0 {
		return SeededDevice{}, ErrDeviceSerialExists
	}
	return device, nil
}

func (s *Store) CreatePet(ctx context.Context, userID string, data pets.Create) (pets.Pet, error) {
	pet := pets.Pet{PetID: data.PetID, Name: data.Name, AvatarURL: data.AvatarURL}
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if data.IdempotencyKey != "" {
			var previous pets.Pet
			found, err := previousPetCreation(ctx, tx, userID, data, &previous)
			if err != nil {
				return err
			}
			if found {
				pet = previous
				return nil
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO pets (pet_id, owner_user_id, name, avatar_url)
			VALUES ($1, $2, $3, $4)`, pet.PetID, userID, pet.Name, pet.AvatarURL); err != nil {
			return fmt.Errorf("create pet: %w", err)
		}
		if data.Avatar != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO pet_avatars (pet_id, content_type, image_data) VALUES ($1, $2, $3)`,
				pet.PetID, data.Avatar.ContentType, data.Avatar.Data); err != nil {
				return fmt.Errorf("save pet avatar: %w", err)
			}
		}
		if data.DeviceCodeHash != nil {
			binding, err := bindDevice(ctx, tx, userID, data.PetID, data.BindingID, *data.DeviceCodeHash)
			if err != nil {
				return err
			}
			pet.Binding = &binding
		}
		if data.IdempotencyKey != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO pet_creation_requests (owner_user_id, idempotency_key, request_hash, response)
				VALUES ($1, $2, $3, $4)`, userID, data.IdempotencyKey, data.RequestHash[:], pet); err != nil {
				return fmt.Errorf("record pet creation: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return pets.Pet{}, err
	}
	return pet, nil
}

func (s *Store) PetAvatar(ctx context.Context, userID, petID string) (avatar.Image, error) {
	var photo avatar.Image
	err := s.pool.QueryRow(ctx, `SELECT a.content_type, a.image_data
		FROM pet_avatars a JOIN pets p ON p.pet_id = a.pet_id
		WHERE p.pet_id = $1 AND p.owner_user_id = $2`, petID, userID).Scan(&photo.ContentType, &photo.Data)
	if errors.Is(err, pgx.ErrNoRows) {
		return avatar.Image{}, pets.ErrAvatarNotFound
	}
	if err != nil {
		return avatar.Image{}, fmt.Errorf("read pet avatar: %w", err)
	}
	return photo, nil
}

func (s *Store) HideFromHome(ctx context.Context, userID, petID string) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if _, err := lockOwnedPet(ctx, tx, userID, petID); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `UPDATE pets SET visible_on_home = false
			WHERE pet_id = $1 AND NOT EXISTS (SELECT 1 FROM pet_device_bindings WHERE pet_id = $1 AND valid_to IS NULL)`, petID)
		if err != nil {
			return fmt.Errorf("hide pet from home: %w", err)
		}
		if result.RowsAffected() == 0 {
			return pets.ErrPetStillBound
		}
		return nil
	})
}

func previousPetCreation(ctx context.Context, tx pgx.Tx, userID string, data pets.Create, previous *pets.Pet) (bool, error) {
	// Acquire the same transaction lock before every lookup so simultaneous requests
	// serialize even while the key has no row. The key includes its user scope.
	digest := sha256.Sum256([]byte("pet_creation\n" + userID + "\n" + data.IdempotencyKey))
	lockKey := int64(binary.BigEndian.Uint64(digest[:8]))
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lockKey); err != nil {
		return false, fmt.Errorf("lock pet creation: %w", err)
	}
	var previousHash, response []byte
	err := tx.QueryRow(ctx, `SELECT request_hash, response FROM pet_creation_requests
		WHERE owner_user_id = $1 AND idempotency_key = $2`, userID, data.IdempotencyKey).Scan(&previousHash, &response)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read pet creation: %w", err)
	}
	if !bytes.Equal(previousHash, data.RequestHash[:]) {
		return false, pets.ErrIdempotencyConflict
	}
	if err := json.Unmarshal(response, previous); err != nil {
		return false, fmt.Errorf("decode recorded pet creation: %w", err)
	}
	return true, nil
}

func (s *Store) ListPets(ctx context.Context, userID string) ([]pets.HomePet, error) {
	rows, err := s.pool.Query(ctx, `SELECT p.pet_id, p.name, p.avatar_url, b.binding_id, d.device_id, d.device_serial, b.valid_from
		FROM pets p
		LEFT JOIN pet_device_bindings b ON b.pet_id = p.pet_id AND b.valid_to IS NULL
		LEFT JOIN devices d ON d.device_id = b.device_id
		WHERE p.owner_user_id = $1 AND p.visible_on_home ORDER BY p.created_at, p.pet_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list home pets: %w", err)
	}
	defer rows.Close()
	result := make([]pets.HomePet, 0)
	for rows.Next() {
		var pet pets.HomePet
		var bindingID, deviceID, serial *string
		var from *time.Time
		if err := rows.Scan(&pet.PetID, &pet.Name, &pet.AvatarURL, &bindingID, &deviceID, &serial, &from); err != nil {
			return nil, fmt.Errorf("read home pet: %w", err)
		}
		if bindingID != nil {
			pet.Binding = &pets.Binding{
				BindingID: *bindingID,
				Device:    pets.Device{DeviceID: *deviceID, DeviceSerial: *serial},
				ValidFrom: from.UTC(),
			}
			pet.Device = &pets.DeviceSummary{DeviceID: *deviceID, ConnectionStatus: "unknown"}
		}
		result = append(result, pet)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read home pets: %w", err)
	}
	return result, nil
}
