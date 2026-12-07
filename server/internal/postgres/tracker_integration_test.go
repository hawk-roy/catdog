package postgres

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hawk-roy/catdog/server/internal/tracker"
)

func TestPostgresTrackerReports(t *testing.T) {
	ctx, store, handler := petIntegrationHandler(t)
	device, err := store.SeedDevice(ctx, "TRACKER-TEST", "test")
	if err != nil {
		t.Fatal(err)
	}
	deviceID := device.Device.DeviceID
	// Even a report stamped ahead of the device binding must stay hidden if it arrived before it.
	report := tracker.Report{Latitude: 30.57, Longitude: 104.06, Mode: "normal", RecordedAt: time.Now().Add(time.Minute).Truncate(time.Microsecond)}
	if err := store.SaveTrackerReport(ctx, deviceID, report); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/pets", strings.NewReader(`{"name":"豆豆","binding":{"deviceCode":"`+device.DeviceCode+`"}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer alice")
	req.Header.Set("Idempotency-Key", "tracker-first-binding")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("bind tracker: %d %s", res.Code, res.Body)
	}
	if got, err := store.ReadTrackerReport(ctx, "alice", deviceID); err != nil || got != nil {
		t.Fatalf("report before binding must stay hidden: %+v, %v", got, err)
	}
	if _, err := store.ReadTrackerReport(ctx, "bob", deviceID); !errors.Is(err, tracker.ErrNotFound) {
		t.Fatalf("other account read error: %v", err)
	}
	battery, signal := 72, 0
	report.RecordedAt = time.Now().UTC().Truncate(time.Microsecond)
	report.Mode = "emergency"
	report.BatteryPct, report.SignalBars = &battery, &signal
	if err := store.SaveTrackerReport(ctx, deviceID, report); err != nil {
		t.Fatal(err)
	}
	older := report
	older.RecordedAt = older.RecordedAt.Add(-time.Second)
	older.Latitude = 31
	if err := store.SaveTrackerReport(ctx, deviceID, older); err != nil {
		t.Fatal(err)
	}
	got, err := store.ReadTrackerReport(ctx, "alice", deviceID)
	if err != nil || got == nil || !got.RecordedAt.Equal(report.RecordedAt) || got.Latitude != report.Latitude || got.Longitude != report.Longitude ||
		got.Mode != report.Mode || got.BatteryPct == nil || *got.BatteryPct != battery || got.SignalBars == nil || *got.SignalBars != signal {
		t.Fatalf("expected latest WGS-84 report, got %+v, %v", got, err)
	}
}
