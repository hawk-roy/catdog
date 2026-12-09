package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/tracker"
)

func TestTrackerHTTPFlow(t *testing.T) {
	const ownerToken = "owner-session"
	const simToken = "simulator-credential"
	const deviceID = "dev_test"
	const base = "/v1/devices/" + deviceID
	const connect = "/v1/dev/trackers/"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	userStore := &testStore{
		account: auth.Account{UserID: "owner"},
		sessions: map[[32]byte]auth.Session{
			sha256.Sum256([]byte(ownerToken)): {ExpiresAt: time.Now().Add(time.Hour)},
		},
	}
	authService := auth.New(userStore, nil, "wx-test", "v1", "v1")
	store := &trackerTestStore{saved: make(chan struct{}, 2)}
	service := tracker.New(store)
	handler := NewWithTrackers(authService, nil, service, simToken, logger)
	server := httptest.NewServer(handler)
	defer server.Close()
	defer service.Close()
	wsBase := "ws" + strings.TrimPrefix(server.URL, "http") + connect
	webSocketDialer := websocket.Dialer{HandshakeTimeout: time.Second}
	get := func(handler http.Handler, path, token, remote string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		if remote != "" {
			req.RemoteAddr = remote
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	assertError(t, get(handler, base+"/telemetry", "", ""), 401, "UNAUTHENTICATED")
	assertError(t, get(handler, "/v1/devices/dev_other/telemetry", ownerToken, ""), 404, "NOT_FOUND")
	assertError(t, post(handler, "/v1/devices/dev_other/commands", `{"action":"sound"}`, ownerToken), 404, "NOT_FOUND")
	assertError(t, get(handler, connect+deviceID+"/connect", simToken, "192.0.2.5:123"), 404, "NOT_FOUND")
	if code := get(NewWithTrackers(authService, nil, service, "", logger), connect+deviceID+"/connect", simToken, "127.0.0.1:123").Code; code != http.StatusNotFound {
		t.Fatalf("disabled simulator gateway = %d, want 404", code)
	}
	assertError(t, post(handler, base+"/commands", `{"action":"sound"}`, ownerToken), 409, "DEVICE_OFFLINE")
	assertError(t, post(handler, base+"/commands", `{"action":"power-on"}`, ownerToken), 400, "VALIDATION_ERROR")
	for _, check := range []struct {
		id, token, origin string
		status            int
	}{
		{deviceID, "wrong-token", "", http.StatusUnauthorized},
		{"dev_unknown", simToken, "", http.StatusNotFound},
		{deviceID, simToken, "https://foreign.example", http.StatusForbidden},
	} {
		headers := http.Header{"Authorization": []string{"Bearer " + check.token}}
		if check.origin != "" {
			headers.Set("Origin", check.origin)
		}
		conn, res, err := webSocketDialer.Dial(wsBase+check.id+"/connect", headers)
		if err == nil {
			conn.Close()
			t.Fatal("unexpectedly connected to simulator gateway")
		}
		if res == nil || res.StatusCode != check.status {
			t.Fatalf("simulator handshake response = %v, want %d", res, check.status)
		}
		res.Body.Close()
	}
	connectDevice := func(identifier, query string) *websocket.Conn {
		conn, _, err := webSocketDialer.Dial(wsBase+identifier+"/connect"+query, http.Header{"Authorization": []string{"Bearer " + simToken}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		return conn
	}
	writeDevice := func(conn *websocket.Conn, msg map[string]any) {
		if err := conn.WriteJSON(msg); err != nil {
			t.Fatal(err)
		}
	}
	report := map[string]any{
		"type": "report", "coordinateSystem": "WGS84", "latitude": 39.908823, "longitude": 116.397470,
		"recordedAt": time.Now().UTC(), "batteryPct": 71, "signalBars": 3, "mode": "normal",
	}
	reportFrom := func(conn *websocket.Conn) {
		writeDevice(conn, report)
		select {
		case <-store.saved:
		case <-time.After(time.Second):
			t.Fatal("device report was not saved")
		}
	}
	readTelemetry := func(wantStatus string, wantModeProtocol int) tracker.Telemetry {
		res := get(handler, base+"/telemetry", ownerToken, "")
		var telemetry tracker.Telemetry
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &telemetry) != nil ||
			telemetry.Status != wantStatus || telemetry.ModeProtocol != wantModeProtocol || !strings.Contains(res.Body.String(), `"modeProtocol":`) {
			t.Fatalf("telemetry = %d %s, want %s with mode protocol %d", res.Code, res.Body, wantStatus, wantModeProtocol)
		}
		return telemetry
	}
	readTelemetry("offline", 0)
	device := connectDevice("SIM-001", "?modeProtocol=2")
	reportFrom(device)
	telemetry := readTelemetry("online", 2)
	if p := telemetry.Position; p == nil || p.Address != nil || math.Abs(p.Latitude-39.910226) > 0.000002 || math.Abs(p.Longitude-116.403714) > 0.000002 {
		t.Fatalf("GCJ-02 position = %+v", p)
	}
	store.mu.Lock()
	raw := *store.report
	store.mu.Unlock()
	if raw.Latitude != 39.908823 || raw.Longitude != 116.397470 {
		t.Fatalf("raw WGS84 report = %+v", raw)
	}

	startCommand := func(body, action, mode string) (string, <-chan *httptest.ResponseRecorder) {
		commandResult := make(chan *httptest.ResponseRecorder, 1)
		go func() { commandResult <- post(handler, base+"/commands", body, ownerToken) }()
		var command struct {
			Type      string `json:"type"`
			Action    string `json:"action"`
			Mode      string `json:"mode"`
			CommandID string `json:"commandId"`
		}
		if err := device.ReadJSON(&command); err != nil || command.Type != "command" || command.Action != action ||
			command.Mode != mode || command.CommandID == "" {
			t.Fatalf("command = %+v, %v", command, err)
		}
		return command.CommandID, commandResult
	}
	acknowledge := func(commandID string, commandResult <-chan *httptest.ResponseRecorder) {
		writeDevice(device, map[string]any{"type": "ack", "commandId": commandID, "ok": true})
		select {
		case res := <-commandResult:
			var result struct {
				CommandID string `json:"commandId"`
				Status    string `json:"status"`
			}
			if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &result) != nil || result.CommandID != commandID || result.Status != "acknowledged" {
				t.Fatalf("command response = %d %s", res.Code, res.Body)
			}
		case <-time.After(time.Second):
			t.Fatal("command acknowledgement timed out")
		}
	}
	assertError(t, post(handler, base+"/commands", `{"action":"set-mode","mode":"unknown"}`, ownerToken), 400, "VALIDATION_ERROR")
	var pong string
	device.SetPongHandler(func(payload string) error {
		pong = payload
		return nil
	})
	if err := device.WriteControl(websocket.PingMessage, []byte("heartbeat"), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"power-saving", "normal", "search", "emergency"} {
		commandID, commandResult := startCommand(`{"action":"set-mode","mode":"`+mode+`"}`, "set-mode", mode)
		report["mode"] = mode
		reportFrom(device)
		acknowledge(commandID, commandResult)
		if got := readTelemetry("online", 2).Mode; got == nil || *got != mode {
			t.Fatalf("reported mode = %v, want %s", got, mode)
		}
	}
	if pong != "heartbeat" {
		t.Fatalf("heartbeat pong = %q", pong)
	}
	commandID, commandResult := startCommand(`{"action":"shutdown"}`, "shutdown", "")
	writeDevice(device, map[string]any{"type": "ack", "commandId": "unrelated", "ok": true})
	reportFrom(device) // Ensures the device reader already processed the unrelated acknowledgement.
	assertError(t, post(handler, base+"/commands", `{"action":"sound"}`, ownerToken), 409, "DEVICE_BUSY")
	acknowledge(commandID, commandResult)
	readTelemetry("shutdown", 0)
	assertError(t, post(handler, base+"/commands", `{"action":"sound"}`, ownerToken), 409, "DEVICE_OFFLINE")
	assertError(t, post(handler, base+"/commands", `{"action":"set-mode","mode":"normal"}`, ownerToken), 409, "DEVICE_OFFLINE")

	device = connectDevice(deviceID, "")
	report["mode"] = "search"
	reportFrom(device)
	telemetry = readTelemetry("online", 1)
	if telemetry.Mode != nil || telemetry.BatteryPct == nil || *telemetry.BatteryPct != 71 || telemetry.Position == nil {
		t.Fatalf("unexpected legacy telemetry = %+v", telemetry)
	}
	assertError(t, post(handler, base+"/commands", `{"action":"set-mode","mode":"search"}`, ownerToken), 409, "DEVICE_UPDATE_REQUIRED")
	assertError(t, post(handler, base+"/commands", `{"action":"set-mode","mode":"emergency"}`, ownerToken), 409, "DEVICE_UPDATE_REQUIRED")
	acknowledge(startCommand(`{"action":"sound"}`, "sound", ""))
	acknowledge(startCommand(`{"action":"shutdown"}`, "shutdown", ""))
	readTelemetry("shutdown", 0)

	device = connectDevice(deviceID, "?modeProtocol=9")
	reportFrom(device)
	if got := readTelemetry("online", 1).Mode; got != nil {
		t.Fatalf("unknown mode protocol exposed a mode: %q", *got)
	}
	assertError(t, post(handler, base+"/commands", `{"action":"set-mode","mode":"search"}`, ownerToken), 409, "DEVICE_UPDATE_REQUIRED")
}

type trackerTestStore struct {
	tracker.Store
	mu     sync.Mutex
	report *tracker.Report
	saved  chan struct{}
}

func (s *trackerTestStore) ResolveTracker(_ context.Context, identifier string) (string, error) {
	if identifier == "SIM-001" || identifier == "dev_test" {
		return "dev_test", nil
	}
	return "", nil
}

func (s *trackerTestStore) OwnsTracker(_ context.Context, userID, deviceID string) (bool, error) {
	return userID == "owner" && deviceID == "dev_test", nil
}

func (s *trackerTestStore) ReadTrackerReport(ctx context.Context, userID, deviceID string) (*tracker.Report, error) {
	if owns, _ := s.OwnsTracker(ctx, userID, deviceID); !owns {
		return nil, tracker.ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.report, nil
}

func (s *trackerTestStore) SaveTrackerReport(_ context.Context, deviceID string, report tracker.Report) error {
	if deviceID != "dev_test" {
		return tracker.ErrNotFound
	}
	s.mu.Lock()
	s.report = &report
	s.mu.Unlock()
	s.saved <- struct{}{}
	return nil
}

func (s *trackerTestStore) ReadTrackHistory(context.Context, string, string, time.Time, time.Time, int) ([]tracker.TrackPoint, error) {
	return nil, tracker.ErrNotFound
}
