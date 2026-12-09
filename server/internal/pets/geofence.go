package pets

import (
	"context"
	"strings"
	"time"
)

const geofenceAddressTimeout = 3 * time.Second

type Geofence struct {
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
	RadiusMeters int     `json:"radiusMeters"`
	NotifyEnter  bool    `json:"notifyEnter"`
	NotifyExit   bool    `json:"notifyExit"`
	Address      string  `json:"address"`
}

type GeofenceRequest struct {
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
	RadiusMeters int      `json:"radiusMeters"`
	NotifyEnter  *bool    `json:"notifyEnter"`
	NotifyExit   *bool    `json:"notifyExit"`
}

func (s *Service) ReadGeofence(ctx context.Context, userID, petID string) (*Geofence, error) {
	fence, err := s.store.ReadGeofence(ctx, userID, petID)
	if err == nil && fence != nil {
		s.fillGeofenceAddress(ctx, userID, petID, fence)
	}
	return fence, err
}

func (s *Service) DeleteGeofence(ctx context.Context, userID, petID string) error {
	return s.store.DeleteGeofence(ctx, userID, petID)
}

func (s *Service) SaveGeofence(ctx context.Context, userID, petID string, request GeofenceRequest) (Geofence, error) {
	if !inRange(request.Latitude, -90, 90) || !inRange(request.Longitude, -180, 180) ||
		request.RadiusMeters < 100 || request.RadiusMeters > 1000 || request.NotifyEnter == nil || request.NotifyExit == nil {
		return Geofence{}, ErrInvalidRequest
	}
	fence, err := s.store.SaveGeofence(ctx, userID, petID, Geofence{
		Latitude:     *request.Latitude,
		Longitude:    *request.Longitude,
		RadiusMeters: request.RadiusMeters,
		NotifyEnter:  *request.NotifyEnter,
		NotifyExit:   *request.NotifyExit,
	})
	if err == nil {
		s.fillGeofenceAddress(ctx, userID, petID, &fence)
	}
	return fence, err
}

func (s *Service) fillGeofenceAddress(ctx context.Context, userID, petID string, fence *Geofence) {
	if s.resolveGeofenceAddress == nil || fence.Address != "" || ctx.Err() != nil {
		return
	}
	addressCtx, cancel := context.WithTimeout(ctx, geofenceAddressTimeout)
	defer cancel()
	address, err := s.resolveGeofenceAddress(addressCtx, fence.Latitude, fence.Longitude)
	address = strings.TrimSpace(address)
	if err != nil || addressCtx.Err() != nil || address == "" {
		return
	}
	// An address is optional, so a timeout or a concurrent edit cannot fail the fence request.
	if saved, err := s.store.SetGeofenceAddress(addressCtx, userID, petID, fence.Latitude, fence.Longitude, address); err == nil && saved {
		fence.Address = address
	}
}

func inRange(value *float64, lower, upper float64) bool {
	return value != nil && *value >= lower && *value <= upper
}
