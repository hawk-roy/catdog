package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/hawk-roy/catdog/server/internal/tracker"
)

func (h trackerHandler) createLocationShare(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	share, err := h.service.CreateLocationShare(r.Context(), userID, r.PathValue("petId"))
	if errors.Is(err, tracker.ErrNotFound) {
		writeFailure(w, http.StatusNotFound, "NOT_FOUND", "Pet was not found", requestID)
		return
	}
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusCreated, share)
}

func (h trackerHandler) readSharedLocation(w http.ResponseWriter, r *http.Request) {
	requestID := apiResponseHeaders(w)
	ctx, cancel := context.WithTimeout(r.Context(), trackerAPITime)
	defer cancel()
	location, err := h.service.ReadSharedLocation(ctx, r.PathValue("token"))
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, location)
}
