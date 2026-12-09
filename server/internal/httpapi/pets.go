package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/avatar"
	"github.com/hawk-roy/catdog/server/internal/pets"
)

const maxPetsBody = 8 << 10

type petsHandler struct {
	service *pets.Service
	auth    *auth.Service
	logger  *slog.Logger
}

func NewWithPets(authService *auth.Service, petService *pets.Service, logger *slog.Logger) http.Handler {
	return newPetsMux(authService, petService, logger)
}

func newPetsMux(authService *auth.Service, petService *pets.Service, logger *slog.Logger) *http.ServeMux {
	mux := http.NewServeMux()
	registerAuth(mux, authService, logger)
	handler := petsHandler{service: petService, auth: authService, logger: logger}
	mux.HandleFunc("GET /v1/pets", handler.authenticated(handler.list))
	mux.HandleFunc("GET /v1/pets/{petId}/avatar", handler.authenticated(handler.avatar))
	mux.HandleFunc("PATCH /v1/pets/{petId}", handler.authenticated(handler.hideFromHome))
	mux.HandleFunc("PUT /v1/pets/{petId}/home-visibility", handler.authenticated(handler.hideFromHome))
	mux.HandleFunc("PUT /v1/pets/{petId}/binding", handler.authenticated(handler.bindDevice))
	mux.HandleFunc("DELETE /v1/pets/{petId}/binding", handler.authenticated(handler.unbindDevice))
	mux.HandleFunc("GET /v1/pets/{petId}/geofence", handler.authenticated(handler.readGeofence))
	mux.HandleFunc("PUT /v1/pets/{petId}/geofence", handler.authenticated(handler.saveGeofence))
	mux.HandleFunc("DELETE /v1/pets/{petId}/geofence", handler.authenticated(handler.deleteGeofence))
	mux.HandleFunc("POST /v1/pets", handler.authenticated(handler.create))
	mux.HandleFunc("POST /v1/devices/claim-check", handler.authenticated(handler.checkDeviceClaim))
	return mux
}

func (h petsHandler) authenticated(next func(http.ResponseWriter, *http.Request, string, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		requestID := apiResponseHeaders(w)
		userID, err := h.auth.Authenticate(r.Context(), bearerToken(r))
		if err != nil {
			h.writeError(w, requestID, err)
			return
		}
		next(w, r, userID, requestID)
	}
}

func (h petsHandler) list(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	result, err := h.service.ListPets(r.Context(), userID)
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Pets []pets.HomePet `json:"pets"`
	}{Pets: result})
}

func (h petsHandler) create(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	var request pets.CreateRequest
	if len(r.Header.Values("Idempotency-Key")) > 1 {
		h.writeError(w, requestID, pets.ErrInvalidRequest)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		h.writeError(w, requestID, pets.ErrInvalidRequest)
		return
	}
	switch mediaType {
	case "application/json":
		if !decodeStrictJSON(http.MaxBytesReader(w, r.Body, maxPetsBody), &request) {
			err = pets.ErrInvalidRequest
		}
	case "multipart/form-data":
		request, err = decodePetMultipart(w, r)
	default:
		err = pets.ErrInvalidRequest
	}
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	result, err := h.service.CreatePet(r.Context(), userID, r.Header.Get("Idempotency-Key"), request)
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (h petsHandler) checkDeviceClaim(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	var request pets.ClaimRequest
	if !decodeJSON(w, r, maxPetsBody, &request) {
		h.writeError(w, requestID, pets.ErrInvalidRequest)
		return
	}
	result, err := h.service.CheckDeviceClaim(r.Context(), userID, request)
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h petsHandler) bindDevice(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	var request pets.ClaimRequest
	if !decodeJSON(w, r, maxPetsBody, &request) {
		h.writeError(w, requestID, pets.ErrInvalidRequest)
		return
	}
	result, err := h.service.BindDevice(r.Context(), userID, r.PathValue("petId"), request)
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h petsHandler) unbindDevice(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	if err := h.service.UnbindDevice(r.Context(), userID, r.PathValue("petId")); err != nil {
		h.writeError(w, requestID, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h petsHandler) hideFromHome(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	var request hideFromHomeRequest
	if !decodeJSON(w, r, maxPetsBody, &request) {
		h.writeError(w, requestID, pets.ErrInvalidRequest)
		return
	}
	if err := h.service.HideFromHome(r.Context(), userID, r.PathValue("petId")); err != nil {
		h.writeError(w, requestID, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type hideFromHomeRequest struct{}

func (*hideFromHomeRequest) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	// The only supported operation is hiding one pet from its owner's home.
	for _, want := range []json.Token{json.Delim('{'), "visibleOnHome", false, json.Delim('}')} {
		got, err := decoder.Token()
		if err != nil || got != want {
			return pets.ErrInvalidRequest
		}
	}
	return nil
}

func (h petsHandler) writeError(w http.ResponseWriter, requestID string, err error) {
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		writeUnauthenticated(w, requestID)
	case errors.Is(err, pets.ErrInvalidRequest):
		writeFailure(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid pet or device request", requestID)
	case errors.Is(err, avatar.ErrInvalid):
		writeFailure(w, http.StatusBadRequest, "INVALID_AVATAR", "Invalid pet avatar image", requestID)
	case errors.Is(err, avatar.ErrTooLarge):
		writeFailure(w, http.StatusRequestEntityTooLarge, "AVATAR_TOO_LARGE", "Pet avatar exceeds 4 MiB", requestID)
	case errors.Is(err, pets.ErrAvatarNotFound):
		writeFailure(w, http.StatusNotFound, "NOT_FOUND", "Pet avatar was not found", requestID)
	case errors.Is(err, pets.ErrNotFound):
		writeFailure(w, http.StatusNotFound, "NOT_FOUND", "Device claim is unavailable", requestID)
	case errors.Is(err, pets.ErrPetNotFound):
		writeFailure(w, http.StatusNotFound, "NOT_FOUND", "Pet was not found", requestID)
	case errors.Is(err, pets.ErrPetStillBound):
		writeFailure(w, http.StatusConflict, "PET_STILL_BOUND", "Unbind the device before hiding the pet", requestID)
	case errors.Is(err, pets.ErrDeviceAlreadyBound):
		writeFailure(w, http.StatusConflict, "DEVICE_ALREADY_BOUND", "Device is already bound", requestID)
	case errors.Is(err, pets.ErrIdempotencyConflict):
		writeFailure(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "Idempotency key was already used for a different request", requestID)
	default:
		h.logger.Error("pets request failed", "requestId", requestID, "errorType", fmt.Sprintf("%T", err))
		writeFailure(w, http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", "Pet service is temporarily unavailable", requestID)
	}
}
