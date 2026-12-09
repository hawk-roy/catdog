package httpapi

import (
	"net/http"

	"github.com/hawk-roy/catdog/server/internal/pets"
)

type geofenceResponse struct {
	Fence *pets.Geofence `json:"fence"`
}

func (h petsHandler) readGeofence(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	fence, err := h.service.ReadGeofence(r.Context(), userID, r.PathValue("petId"))
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, geofenceResponse{Fence: fence})
}

func (h petsHandler) saveGeofence(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	var request pets.GeofenceRequest
	if !decodeJSON(w, r, maxPetsBody, &request) {
		h.writeError(w, requestID, pets.ErrInvalidRequest)
		return
	}
	fence, err := h.service.SaveGeofence(r.Context(), userID, r.PathValue("petId"), request)
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, geofenceResponse{Fence: &fence})
}

func (h petsHandler) deleteGeofence(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	if err := h.service.DeleteGeofence(r.Context(), userID, r.PathValue("petId")); err != nil {
		h.writeError(w, requestID, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
