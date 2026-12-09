package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hawk-roy/catdog/server/internal/pets"
)

func TestPetGeofence(t *testing.T) {
	ctx, store, handler := petIntegrationHandler(t)
	if _, err := store.pool.Exec(ctx, `INSERT INTO pets (pet_id, owner_user_id, name)
		VALUES ('alice-pet','alice','Alice')`); err != nil {
		t.Fatal(err)
	}
	request := func(method, petID, user, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, method, "/v1/pets/"+petID+"/geofence", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if user != "" {
			req.Header.Set("Authorization", "Bearer "+user)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	readFence := func(res *httptest.ResponseRecorder) *pets.Geofence {
		t.Helper()
		var result struct {
			Fence *pets.Geofence `json:"fence"`
		}
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &result) != nil {
			t.Fatalf("unexpected geofence response: %d %s", res.Code, res.Body)
		}
		return result.Fence
	}
	const body = `{"latitude":30.65,"longitude":104.06,"radiusMeters":500,"notifyEnter":false,"notifyExit":true}`
	assertPetError(t, request(http.MethodGet, "alice-pet", "", ""), 401, "UNAUTHENTICATED")
	assertPetError(t, request(http.MethodPut, "alice-pet", "", body), 401, "UNAUTHENTICATED")
	assertPetError(t, request(http.MethodGet, "alice-pet", "bob", ""), 404, "NOT_FOUND")
	assertPetError(t, request(http.MethodPut, "alice-pet", "bob", body), 404, "NOT_FOUND")
	assertPetError(t, request(http.MethodGet, "missing-pet", "alice", ""), 404, "NOT_FOUND")
	for _, invalid := range []string{
		strings.Replace(body, `"latitude":30.65,`, "", 1),
		strings.Replace(body, `104.06`, `181`, 1),
		strings.Replace(body, `500`, `99`, 1),
		strings.Replace(body, `500`, `1001`, 1),
		strings.Replace(body, `true`, `null`, 1),
	} {
		assertPetError(t, request(http.MethodPut, "alice-pet", "alice", invalid), 400, "VALIDATION_ERROR")
	}
	if res := request(http.MethodGet, "alice-pet", "alice", ""); res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != `{"fence":null}` {
		t.Fatalf("owner should see an empty fence: %d %s", res.Code, res.Body)
	}
	want := pets.Geofence{Latitude: 30.65, Longitude: 104.06, RadiusMeters: 500, NotifyExit: true}
	if got := readFence(request(http.MethodPut, "alice-pet", "alice", body)); got == nil || *got != want {
		t.Fatalf("unexpected saved geofence: %+v", got)
	}
	if got := readFence(request(http.MethodGet, "alice-pet", "alice", "")); got == nil || *got != want {
		t.Fatalf("unexpected retrieved geofence: %+v", got)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE pet_geofences SET address = 'fixture address' WHERE pet_id = 'alice-pet'`); err != nil {
		t.Fatal(err)
	}
	want.Address, want.RadiusMeters = "fixture address", 700
	if got := readFence(request(http.MethodPut, "alice-pet", "alice", strings.Replace(body, `500`, `700`, 1))); got == nil || *got != want {
		t.Fatalf("radius update should preserve the center address: %+v", got)
	}
	want.Address, want.Latitude, want.RadiusMeters = "", 30.66, 500
	if got := readFence(request(http.MethodPut, "alice-pet", "alice", strings.Replace(body, `30.65`, `30.66`, 1))); got == nil || *got != want {
		t.Fatalf("changed center should clear the old address: %+v", got)
	}

	assertPetError(t, request(http.MethodDelete, "alice-pet", "", ""), 401, "UNAUTHENTICATED")
	assertPetError(t, request(http.MethodDelete, "alice-pet", "bob", ""), 404, "NOT_FOUND")
	assertPetError(t, request(http.MethodDelete, "missing-pet", "alice", ""), 404, "NOT_FOUND")
	if got := readFence(request(http.MethodGet, "alice-pet", "alice", "")); got == nil || *got != want {
		t.Fatalf("unauthorized requests should leave the fence intact: %+v", got)
	}
	for range 2 {
		if res := request(http.MethodDelete, "alice-pet", "alice", ""); res.Code != http.StatusNoContent || res.Body.Len() != 0 {
			t.Fatalf("deleting the owner's fence: %d %s", res.Code, res.Body)
		}
		if res := request(http.MethodGet, "alice-pet", "alice", ""); res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != `{"fence":null}` {
			t.Fatalf("owner should see an empty fence after deletion: %d %s", res.Code, res.Body)
		}
	}
	want.Latitude = 30.65
	if got := readFence(request(http.MethodPut, "alice-pet", "alice", body)); got == nil || *got != want {
		t.Fatalf("owner should be able to recreate the fence: %+v", got)
	}
}

func TestPetGeofenceAddressCache(t *testing.T) {
	ctx, store, _ := petIntegrationHandler(t)
	if _, err := store.pool.Exec(ctx, `INSERT INTO pets (pet_id, owner_user_id, name)
		VALUES ('alice-pet','alice','Alice')`); err != nil {
		t.Fatal(err)
	}
	var lookups [][2]float64
	lookupErr := context.DeadlineExceeded
	service := pets.NewWithGeofenceAddressResolver(store, func(addressCtx context.Context, latitude, longitude float64) (string, error) {
		if _, bounded := addressCtx.Deadline(); !bounded {
			t.Fatal("geofence address lookup must have a deadline")
		}
		lookups = append(lookups, [2]float64{latitude, longitude})
		return " fixture address ", lookupErr
	})
	latitude, longitude, notifyEnter, notifyExit := 30.65, 104.06, false, true
	request := pets.GeofenceRequest{
		Latitude: &latitude, Longitude: &longitude, RadiusMeters: 500, NotifyEnter: &notifyEnter, NotifyExit: &notifyExit,
	}
	if fence, err := service.ReadGeofence(ctx, "alice", "alice-pet"); err != nil || fence != nil {
		t.Fatalf("empty fence = %+v, %v", fence, err)
	}
	if fence, err := service.ReadGeofence(ctx, "bob", "alice-pet"); !errors.Is(err, pets.ErrPetNotFound) || fence != nil {
		t.Fatalf("unauthorized fence = %+v, %v", fence, err)
	}
	if _, err := service.SaveGeofence(ctx, "bob", "alice-pet", request); !errors.Is(err, pets.ErrPetNotFound) {
		t.Fatalf("unauthorized fence save error = %v", err)
	}
	if len(lookups) != 0 {
		t.Fatalf("unexpected lookup for empty or unauthorized fence: %v", lookups)
	}
	if fence, err := service.SaveGeofence(ctx, "alice", "alice-pet", request); err != nil || fence.Address != "" {
		t.Fatalf("fence should save without an address when lookup times out: %+v, %v", fence, err)
	}
	lookupErr = nil
	if fence, err := service.ReadGeofence(ctx, "alice", "alice-pet"); err != nil || fence == nil || fence.Address != "fixture address" {
		t.Fatalf("reading an existing fence should look up its missing address: %+v, %v", fence, err)
	}
	if fence, err := store.ReadGeofence(ctx, "alice", "alice-pet"); err != nil || fence == nil || fence.Address != "fixture address" {
		t.Fatalf("address should be cached: %+v, %v", fence, err)
	}
	request.RadiusMeters = 700
	if fence, err := service.SaveGeofence(ctx, "alice", "alice-pet", request); err != nil || fence.Address != "fixture address" {
		t.Fatalf("same-center fence update should reuse the cached address: %+v, %v", fence, err)
	}
	if fence, err := service.ReadGeofence(ctx, "alice", "alice-pet"); err != nil || fence == nil || fence.Address != "fixture address" {
		t.Fatalf("reading a cached fence should retain its address: %+v, %v", fence, err)
	}
	if len(lookups) != 2 || lookups[0] != [2]float64{30.65, 104.06} || lookups[1] != lookups[0] {
		t.Fatalf("only the initial attempt and retry should send the selected center: %v", lookups)
	}
	latitude, longitude = 30.66, 104.07
	if fence, err := service.SaveGeofence(ctx, "alice", "alice-pet", request); err != nil || fence.Address != "fixture address" {
		t.Fatalf("a changed center should have its address resolved: %+v, %v", fence, err)
	}
	if len(lookups) != 3 || lookups[2] != [2]float64{30.66, 104.07} {
		t.Fatalf("unexpected changed-center lookups: %v", lookups)
	}
}

func TestPetGeofenceSkipsStaleAddress(t *testing.T) {
	ctx, store, _ := petIntegrationHandler(t)
	if _, err := store.pool.Exec(ctx, `INSERT INTO pets (pet_id, owner_user_id, name)
		VALUES ('alice-pet','alice','Alice')`); err != nil {
		t.Fatal(err)
	}
	for _, clear := range []bool{false, true} {
		original := pets.Geofence{Latitude: 30.65, Longitude: 104.06, RadiusMeters: 500, NotifyExit: true}
		if _, err := store.SaveGeofence(ctx, "alice", "alice-pet", original); err != nil {
			t.Fatal(err)
		}
		service := pets.NewWithGeofenceAddressResolver(store, func(addressCtx context.Context, _, _ float64) (string, error) {
			if clear {
				return "stale address", store.DeleteGeofence(addressCtx, "alice", "alice-pet")
			}
			moved := original
			moved.Latitude = 30.66
			_, err := store.SaveGeofence(addressCtx, "alice", "alice-pet", moved)
			return "stale address", err
		})
		if fence, err := service.ReadGeofence(ctx, "alice", "alice-pet"); err != nil || fence == nil || fence.Address != "" {
			t.Fatalf("a stale address should not appear in the response: %+v, %v", fence, err)
		}
		fence, err := store.ReadGeofence(ctx, "alice", "alice-pet")
		if err != nil {
			t.Fatal(err)
		}
		if clear {
			if fence != nil {
				t.Fatalf("a stale address must not recreate a cleared fence: %+v", fence)
			}
		} else if fence == nil || fence.Latitude != 30.66 || fence.Address != "" {
			t.Fatalf("a stale address must not be written to the new center: %+v", fence)
		}
	}
}
