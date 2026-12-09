package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/pets"
	"github.com/hawk-roy/catdog/server/internal/tracker"
)

const (
	maxCommandBody = 1024
	trackerAPITime = 8 * time.Second
)

type trackerHandler struct {
	service  *tracker.Service
	auth     *auth.Service
	logger   *slog.Logger
	simToken [sha256.Size]byte
}

func NewWithTrackers(authService *auth.Service, petService *pets.Service, trackerService *tracker.Service, simToken string, logger *slog.Logger) http.Handler {
	mux := newPetsMux(authService, petService, logger)
	h := trackerHandler{service: trackerService, auth: authService, logger: logger, simToken: sha256.Sum256([]byte(simToken))}
	mux.HandleFunc("GET /v1/devices/{deviceId}/telemetry", h.authenticated(h.telemetry))
	mux.HandleFunc("POST /v1/devices/{deviceId}/commands", h.authenticated(h.command))
	mux.HandleFunc("GET /v1/pets/{petId}/track-history", h.authenticated(h.trackHistory))
	mux.HandleFunc("POST /v1/pets/{petId}/location-share", h.authenticated(h.createLocationShare))
	mux.HandleFunc("GET /v1/pets/location-shares/{token}/position", h.readSharedLocation)
	if simToken != "" {
		mux.HandleFunc("GET /v1/dev/trackers/{identifier}/connect", h.connect)
	}
	return mux
}

func (h trackerHandler) authenticated(next func(http.ResponseWriter, *http.Request, string, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		requestID := apiResponseHeaders(w)
		ctx, cancel := context.WithTimeout(r.Context(), trackerAPITime)
		defer cancel()
		userID, err := h.auth.Authenticate(ctx, bearerToken(r))
		if err != nil {
			h.writeError(w, requestID, err)
			return
		}
		next(w, r.WithContext(ctx), userID, requestID)
	}
}

func (h trackerHandler) telemetry(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	result, err := h.service.ReadTelemetry(r.Context(), userID, r.PathValue("deviceId"))
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h trackerHandler) trackHistory(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	dates := query["date"]
	if err != nil || len(dates) != 1 {
		h.writeError(w, requestID, tracker.ErrInvalid)
		return
	}
	result, err := h.service.ReadTrackHistory(r.Context(), userID, r.PathValue("petId"), dates[0])
	if errors.Is(err, tracker.ErrNotFound) {
		writeFailure(w, http.StatusNotFound, "NOT_FOUND", "Pet was not found", requestID)
		return
	}
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h trackerHandler) command(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	var command tracker.CommandRequest
	if !decodeJSON(w, r, maxCommandBody, &command) {
		h.writeError(w, requestID, tracker.ErrInvalid)
		return
	}
	commandID, err := h.service.SendCommand(r.Context(), userID, r.PathValue("deviceId"), command)
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		CommandID string `json:"commandId"`
		Status    string `json:"status"`
	}{CommandID: commandID, Status: "acknowledged"})
}

func (h trackerHandler) connect(w http.ResponseWriter, r *http.Request) {
	requestID := apiResponseHeaders(w)
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		h.writeError(w, requestID, tracker.ErrNotFound)
		return
	}
	token := sha256.Sum256([]byte(bearerToken(r)))
	if subtle.ConstantTimeCompare(h.simToken[:], token[:]) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="catdog-simulator"`)
		writeFailure(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Invalid simulator token", requestID)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), trackerAPITime)
	deviceID, err := h.service.ResolveTracker(ctx, r.PathValue("identifier"))
	cancel()
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	if deviceID == "" {
		h.writeError(w, requestID, tracker.ErrNotFound)
		return
	}
	modeProtocol := tracker.ModeProtocolV1
	query, err := url.ParseQuery(r.URL.RawQuery)
	if versions := query["modeProtocol"]; err == nil && len(versions) == 1 && versions[0] == "2" {
		modeProtocol = tracker.ModeProtocolV2
	}
	upgrader := websocket.Upgrader{HandshakeTimeout: 3 * time.Second}
	socket, err := upgrader.Upgrade(w, r, w.Header())
	if err != nil {
		return
	}
	if err := h.service.ServeDevice(r.Context(), deviceID, socket, modeProtocol); err != nil {
		h.logger.Error("tracker connection failed", "requestId", requestID, "errorType", fmt.Sprintf("%T", err))
	}
}

func (h trackerHandler) writeError(w http.ResponseWriter, requestID string, err error) {
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		writeUnauthenticated(w, requestID)
	case errors.Is(err, tracker.ErrInvalid):
		writeFailure(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid tracker request", requestID)
	case errors.Is(err, tracker.ErrNotFound):
		writeFailure(w, http.StatusNotFound, "NOT_FOUND", "Tracker was not found", requestID)
	case errors.Is(err, tracker.ErrLocationShareNotFound):
		writeFailure(w, http.StatusNotFound, "SHARE_NOT_FOUND", "Location share was not found", requestID)
	case errors.Is(err, tracker.ErrLocationUnavailable):
		writeFailure(w, http.StatusConflict, "LOCATION_UNAVAILABLE", "Pet location is unavailable", requestID)
	case errors.Is(err, tracker.ErrOffline):
		writeFailure(w, http.StatusConflict, "DEVICE_OFFLINE", "Tracker is offline", requestID)
	case errors.Is(err, tracker.ErrUpdateRequired):
		writeFailure(w, http.StatusConflict, "DEVICE_UPDATE_REQUIRED", "Tracker must be updated to change location mode", requestID)
	case errors.Is(err, tracker.ErrBusy):
		writeFailure(w, http.StatusConflict, "DEVICE_BUSY", "Tracker already has a command in progress", requestID)
	case errors.Is(err, tracker.ErrRejected):
		writeFailure(w, http.StatusConflict, "COMMAND_REJECTED", "Tracker rejected the command", requestID)
	case errors.Is(err, tracker.ErrTimeout):
		writeFailure(w, http.StatusGatewayTimeout, "COMMAND_TIMEOUT", "Tracker did not acknowledge the command in time", requestID)
	default:
		h.logger.Error("tracker request failed", "requestId", requestID, "errorType", fmt.Sprintf("%T", err))
		writeFailure(w, http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", "Tracker service is temporarily unavailable", requestID)
	}
}
