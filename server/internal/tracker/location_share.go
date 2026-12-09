package tracker

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"
)

var (
	ErrLocationShareNotFound = errors.New("location share was not found")
	ErrLocationUnavailable   = errors.New("pet location is unavailable")
)

const locationShareLifetime = 24 * time.Hour

type LocationShare struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type SharedLocationReport struct {
	PetName   string
	DeviceID  string
	Report    *Report
	ExpiresAt time.Time
}

type SharedLocation struct {
	PetName    string    `json:"petName"`
	Status     string    `json:"status"`
	Position   *Position `json:"position"`
	BatteryPct *int      `json:"batteryPct"`
	SignalBars *int      `json:"signalBars"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

func (s *Service) CreateLocationShare(ctx context.Context, userID, petID string) (LocationShare, error) {
	var value [32]byte
	rand.Read(value[:])
	share := LocationShare{
		Token:     base64.RawURLEncoding.EncodeToString(value[:]),
		ExpiresAt: time.Now().UTC().Truncate(time.Microsecond).Add(locationShareLifetime),
	}
	if err := s.store.CreateLocationShare(ctx, userID, petID, sha256.Sum256(value[:]), share.ExpiresAt); err != nil {
		return LocationShare{}, err
	}
	return share, nil
}

func (s *Service) ReadSharedLocation(ctx context.Context, token string) (SharedLocation, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return SharedLocation{}, ErrLocationShareNotFound
	}
	value, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(value) != 32 {
		return SharedLocation{}, ErrLocationShareNotFound
	}
	share, err := s.store.ReadLocationShare(ctx, sha256.Sum256(value))
	if err != nil {
		return SharedLocation{}, err
	}
	telemetry := s.telemetryFromReport(share.DeviceID, share.Report)
	if s.sharedAddresses != nil && telemetry.Position != nil && telemetry.Position.Address == nil {
		address := s.sharedAddresses.address(ctx, share.DeviceID, *telemetry.Position)
		if address != "" {
			telemetry.Position.Address = &address
		}
	}
	return SharedLocation{
		PetName:    share.PetName,
		Status:     telemetry.Status,
		Position:   telemetry.Position,
		BatteryPct: telemetry.BatteryPct,
		SignalBars: telemetry.SignalBars,
		ExpiresAt:  share.ExpiresAt.UTC(),
	}, nil
}
