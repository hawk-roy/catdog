package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/httpapi"
	"github.com/hawk-roy/catdog/server/internal/pets"
	"github.com/hawk-roy/catdog/server/internal/tracker"
)

func TestPostgresLocationShare(t *testing.T) {
	ctx, store, _ := petIntegrationHandler(t)
	resolved := 0
	var resolvedLatitude, resolvedLongitude float64
	service := tracker.NewWithSharedAddressResolver(store, func(_ context.Context, latitude, longitude float64) (string, error) {
		resolved++
		resolvedLatitude, resolvedLongitude = latitude, longitude
		return "测试道路 88 号", nil
	})
	t.Cleanup(service.Close)
	petService := pets.New(store)
	handler := httpapi.NewWithTrackers(auth.New(store, testWeChat{}, "test-app", "v1", "v1"), petService, service, "",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	device, err := store.SeedDevice(ctx, "SHARED-TRACKER", "test")
	if err != nil {
		t.Fatal(err)
	}
	// This report arrives before binding, even though its recorded timestamp is in the future.
	report := tracker.Report{Latitude: 30.57, Longitude: 104.06, Mode: "normal", RecordedAt: time.Now().Add(time.Minute)}
	if err := store.SaveTrackerReport(ctx, device.DeviceID, report); err != nil {
		t.Fatal(err)
	}
	claim := pets.ClaimRequest{DeviceCode: device.DeviceCode}
	pet, err := petService.CreatePet(ctx, "alice", "", pets.CreateRequest{Name: "豆豆", Binding: &claim})
	if err != nil {
		t.Fatal(err)
	}
	createPath := "/v1/pets/" + pet.PetID + "/location-share"
	assertPetError(t, testPost(ctx, handler, createPath, "{}", ""), http.StatusUnauthorized, "UNAUTHENTICATED")
	assertPetError(t, testPost(ctx, handler, createPath, "{}", "bob"), http.StatusNotFound, "NOT_FOUND")
	assertPetError(t, testPost(ctx, handler, createPath, "{}", "alice"), http.StatusConflict, "LOCATION_UNAVAILABLE")

	battery, signal := 42, 0
	report.BatteryPct, report.SignalBars = &battery, &signal
	report.RecordedAt = time.Now().UTC().Truncate(time.Microsecond)
	if err := store.SaveTrackerReport(ctx, device.DeviceID, report); err != nil {
		t.Fatal(err)
	}
	create := func() tracker.LocationShare {
		t.Helper()
		res := testPost(ctx, handler, createPath, "{}", "alice")
		var share tracker.LocationShare
		if res.Code != http.StatusCreated || res.Header().Get("Cache-Control") != "no-store" ||
			json.Unmarshal(res.Body.Bytes(), &share) != nil || len(share.Token) != 43 ||
			share.ExpiresAt.Before(time.Now().Add(23*time.Hour)) || share.ExpiresAt.After(time.Now().Add(24*time.Hour)) {
			t.Fatalf("unexpected share response: %d %s", res.Code, res.Body)
		}
		return share
	}
	get := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/pets/location-shares/"+token+"/position", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	read := func(token string) tracker.SharedLocation {
		t.Helper()
		res := get(token)
		var result tracker.SharedLocation
		if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" ||
			json.Unmarshal(res.Body.Bytes(), &result) != nil || result.Position == nil ||
			strings.Contains(res.Body.String(), device.DeviceID) || strings.Contains(res.Body.String(), pet.PetID) {
			t.Fatalf("unexpected location response: %d %s", res.Code, res.Body)
		}
		return result
	}

	share := create()
	assertPetError(t, get("invalid"), http.StatusNotFound, "SHARE_NOT_FOUND")
	location := read(share.Token)
	if location.PetName != pet.Name || location.Status != "offline" || !location.ExpiresAt.Equal(share.ExpiresAt) ||
		location.Position.Latitude == report.Latitude || location.Position.Longitude == report.Longitude ||
		location.Position.Latitude != resolvedLatitude || location.Position.Longitude != resolvedLongitude ||
		location.Position.Address == nil || *location.Position.Address != "测试道路 88 号" ||
		!location.Position.RecordedAt.Equal(report.RecordedAt) ||
		location.BatteryPct == nil || *location.BatteryPct != battery || location.SignalBars == nil || *location.SignalBars != signal {
		t.Fatalf("unexpected shared location: %+v, position %+v", location, location.Position)
	}
	secondShare := create()
	read(secondShare.Token)
	if resolved != 1 {
		t.Fatalf("same position was resolved %d times", resolved)
	}

	report.Latitude = 30.58
	report.RecordedAt = time.Now().UTC().Truncate(time.Microsecond)
	if err := store.SaveTrackerReport(ctx, device.DeviceID, report); err != nil {
		t.Fatal(err)
	}
	next := read(share.Token)
	if next.Position.Latitude == location.Position.Latitude || next.Position.Address != nil || resolved != 1 {
		t.Fatalf("changed point returned stale position or address: %+v", next.Position)
	}

	value, err := base64.RawURLEncoding.DecodeString(share.Token)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(value)
	if _, err := store.pool.Exec(ctx, `UPDATE pet_location_shares SET expires_at = statement_timestamp() WHERE token_hash = $1`, digest[:]); err != nil {
		t.Fatal(err)
	}
	assertPetError(t, get(share.Token), http.StatusNotFound, "SHARE_NOT_FOUND")
	if err := petService.UnbindDevice(ctx, "alice", pet.PetID); err != nil {
		t.Fatal(err)
	}
	assertPetError(t, get(secondShare.Token), http.StatusNotFound, "SHARE_NOT_FOUND")
	if _, err := petService.BindDevice(ctx, "alice", pet.PetID, claim); err != nil {
		t.Fatal(err)
	}
	assertPetError(t, get(secondShare.Token), http.StatusNotFound, "SHARE_NOT_FOUND")
}
