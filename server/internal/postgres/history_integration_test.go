package postgres

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/httpapi"
	"github.com/hawk-roy/catdog/server/internal/tracker"
)

func TestPetTrackHistory(t *testing.T) {
	ctx, store, _ := petIntegrationHandler(t)
	service := tracker.New(store)
	t.Cleanup(service.Close)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := httpapi.NewWithTrackers(auth.New(store, testWeChat{}, "test-app", "v1", "v1"), nil, service, "", logger)
	beijing := time.FixedZone("UTC+8", 8*60*60)
	year, month, day := time.Now().In(beijing).Date()
	start := time.Date(year, month, day, 0, 0, 0, 0, beijing).AddDate(0, 0, -7)
	end := start.AddDate(0, 0, 1)
	date, nextDate := start.Format(time.DateOnly), end.Format(time.DateOnly)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := store.pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO pets (pet_id, owner_user_id, name) VALUES ('alice-pet','alice','Alice'), ('bob-pet','bob','Bob'), ('empty-pet','alice','Empty')`)
	seed := func(serial string) string {
		t.Helper()
		result, err := store.SeedDevice(ctx, serial, "test")
		if err != nil {
			t.Fatal(err)
		}
		return result.Device.DeviceID
	}
	oldDevice, replacement := seed("TRACK-OLD"), seed("TRACK-NEW")
	save := func(device string, recordedAt time.Time, latitude float64) {
		t.Helper()
		if err := store.SaveTrackerReport(ctx, device, tracker.Report{
			RecordedAt: recordedAt, Latitude: latitude, Longitude: 104.06, Mode: "normal",
		}); err != nil {
			t.Fatal(err)
		}
	}
	bind := func(binding, pet, device string, at time.Time) {
		t.Helper()
		exec(`INSERT INTO pet_device_bindings(binding_id, pet_id, device_id, valid_from) VALUES ($1,$2,$3,$4)`, binding, pet, device, at)
	}

	save(oldDevice, start.Add(time.Minute), 30.56) // The device was unbound when this packet arrived.
	bind("old", "alice-pet", oldDevice, start.Add(-time.Hour))
	save(oldDevice, start.Add(-2*time.Hour), 30.56) // Recorded before the binding.
	save(oldDevice, start.Add(10*time.Minute), 30.57)
	save(oldDevice, start, 30.58) // Out-of-order arrival at the start of the Beijing day.
	save(oldDevice, start, 30.59) // Replay cannot overwrite the first history point.
	save(oldDevice, end, 30.60)   // Exactly midnight in the next Beijing day.

	// A clock-ahead fix is excluded once its assignment ends before the recorded time.
	now := time.Now().UTC().Truncate(time.Microsecond)
	save(oldDevice, now.Add(time.Minute), 30.61)
	if err := store.UnbindDevice(ctx, "alice", "alice-pet"); err != nil {
		t.Fatal(err)
	}
	var unboundAt time.Time
	if err := store.pool.QueryRow(ctx, `SELECT valid_to FROM pet_device_bindings WHERE binding_id = 'old'`).Scan(&unboundAt); err != nil {
		t.Fatal(err)
	}
	bind("replacement", "alice-pet", replacement, unboundAt)
	save(replacement, unboundAt.Add(-time.Microsecond), 30.62)
	save(replacement, unboundAt, 30.63)
	bind("transfer", "bob-pet", oldDevice, unboundAt)
	save(oldDevice, start, 30.64) // A delayed packet cannot move the original pet's fix to Bob.
	save(oldDevice, unboundAt, 30.65)

	request := func(user, pet, query string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/pets/"+pet+"/track-history"+query, nil)
		if user != "" {
			req.Header.Set("Authorization", "Bearer "+user)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	read := func(user, pet, date string) tracker.TrackHistory {
		t.Helper()
		res := request(user, pet, "?date="+date)
		var history tracker.TrackHistory
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &history) != nil || history.Date != date || history.Points == nil || history.Truncated {
			t.Fatalf("history = %d %s", res.Code, res.Body)
		}
		return history
	}
	for _, check := range []struct {
		user, pet, query string
		status           int
	}{
		{"", "alice-pet", "?date=" + date, http.StatusUnauthorized},
		{"bob", "alice-pet", "?date=" + date, http.StatusNotFound},
		{"alice", "missing", "?date=" + date, http.StatusNotFound},
		{"alice", "alice-pet", "", http.StatusBadRequest},
		{"alice", "alice-pet", "?date=2026-02-29", http.StatusBadRequest},
		{"alice", "alice-pet", "?date=" + date + "&date=" + nextDate, http.StatusBadRequest},
	} {
		if got := request(check.user, check.pet, check.query); got.Code != check.status {
			t.Errorf("history request for %s%s = %d %s, want %d", check.pet, check.query, got.Code, got.Body, check.status)
		}
	}
	if got := read("alice", "empty-pet", date); len(got.Points) != 0 {
		t.Fatalf("unbound pet should have an empty history, got %+v", got)
	}
	if got := read("bob", "bob-pet", date); len(got.Points) != 0 {
		t.Fatalf("replacement binding inherited prior history: %+v", got)
	}
	points := read("alice", "alice-pet", date).Points
	if len(points) != 2 || !points[0].RecordedAt.Equal(start) || !points[1].RecordedAt.Equal(start.Add(10*time.Minute)) {
		t.Fatalf("points within Beijing day = %+v", points)
	}
	var rawLatitude float64
	if err := store.pool.QueryRow(ctx, `SELECT latitude FROM tracker_history_points WHERE binding_id='old' AND recorded_at=$1`, start).Scan(&rawLatitude); err != nil || rawLatitude != 30.58 {
		t.Fatalf("raw point changed after replay: %v (%v)", rawLatitude, err)
	}
	if points[0].Latitude == rawLatitude {
		t.Fatal("location history should return coordinates converted for the map")
	}
	if got := read("alice", "alice-pet", nextDate).Points; len(got) != 1 || !got[0].RecordedAt.Equal(end) {
		t.Fatalf("points on the next day = %+v", got)
	}
	today := unboundAt.In(beijing).Format(time.DateOnly)
	for _, account := range []string{"alice", "bob"} {
		if got := read(account, account+"-pet", today).Points; len(got) != 1 || !got[0].RecordedAt.Equal(unboundAt) {
			t.Fatalf("history after replacement for %s = %+v", account, got)
		}
	}
}

func TestTrackerHistoryBackfill(t *testing.T) {
	databaseURL := os.Getenv("CATDOG_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("CATDOG_TEST_DATABASE_URL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store := isolatedStore(t, ctx, databaseURL)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := store.pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(createMigrationHistory)
	previousMigrations := []string{authMigration, optionalPhoneMigration, petsMigration, petAvatarsMigration,
		deviceBindingHistoryMigration, accountAvatarsMigration, trackerReportsMigration, trackerEmergencyModeMigration}
	for i, migration := range previousMigrations {
		exec(migration)
		exec(`INSERT INTO schema_migrations(version) VALUES ($1)`, i+1)
	}
	exec(`INSERT INTO users(user_id, app_id, open_id, agreement_version, privacy_version, consented_at)
		VALUES ('alice','test','a','v1','v1',now()), ('bob','test','b','v1','v1',now())`)
	exec(`INSERT INTO pets (pet_id, owner_user_id, name) VALUES ('alice-pet','alice','Alice'), ('bob-pet','bob','Bob')`)
	exec(`INSERT INTO devices (device_id, device_serial, model, claim_code_hash) VALUES
		('valid','valid','test',decode(repeat('01',32),'hex')),
		('received-before','received-before','test',decode(repeat('02',32),'hex')),
		('recorded-before','recorded-before','test',decode(repeat('03',32),'hex')),
		('closed','closed','test',decode(repeat('04',32),'hex'))`)
	start := time.Date(2026, 1, 15, 16, 0, 0, 0, time.UTC)
	exec(`INSERT INTO pet_device_bindings(binding_id, pet_id, device_id, valid_from, valid_to) VALUES
		('old','alice-pet','valid',$1::timestamptz,$1+interval '10m'),
		('transfer','bob-pet','valid',$1+interval '10m',NULL),
		('received-before','alice-pet','received-before',$1+interval '10m',$1+interval '20m'),
		('recorded-before','alice-pet','recorded-before',$1+interval '20m',$1+interval '30m'),
		('closed','alice-pet','closed',$1+interval '30m',$1+interval '40m')`, start)
	exec(`INSERT INTO tracker_latest_reports(device_id, recorded_at, received_at, latitude, longitude, mode) VALUES
		('valid',$1::timestamptz+interval '1m',$1+interval '2m',30.57,104.06,'normal'),
		('received-before',$1+interval '11m',$1+interval '9m',30.58,104.06,'normal'),
		('recorded-before',$1+interval '19m',$1+interval '21m',30.59,104.06,'normal'),
		('closed',$1+interval '39m',$1+interval '40m',30.60,104.06,'normal')`, start)
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	points, err := store.ReadTrackHistory(ctx, "alice", "alice-pet", start, start.Add(time.Hour), 10)
	if err != nil || len(points) != 1 || !points[0].RecordedAt.Equal(start.Add(time.Minute)) || points[0].Latitude != 30.57 {
		t.Fatalf("eligible backfilled points = %+v (%v)", points, err)
	}
	points, err = store.ReadTrackHistory(ctx, "bob", "bob-pet", start, start.Add(time.Hour), 10)
	if err != nil || len(points) != 0 {
		t.Fatalf("later binding inherited backfilled points = %+v (%v)", points, err)
	}
}
