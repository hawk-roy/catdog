package httpapi

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/avatar"
)

const maxProfileBody = 8 << 10
const maxProfileMultipartBody = avatar.MaxBytes + maxProfileBody + maxMultipartOverhead

func (h authHandler) withAccount(next func(http.ResponseWriter, *http.Request, string, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		requestID := apiResponseHeaders(w)
		userID, err := h.service.Authenticate(r.Context(), bearerToken(r))
		if err != nil {
			h.writeProfileError(w, requestID, err)
			return
		}
		next(w, r, userID, requestID)
	}
}

func (h authHandler) updateProfile(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		h.writeProfileError(w, requestID, auth.ErrInvalidProfile)
		return
	}

	var request auth.ProfileUpdate
	switch mediaType {
	case "application/json":
		if !decodeStrictJSON(http.MaxBytesReader(w, r.Body, maxProfileBody), &request) {
			err = auth.ErrInvalidProfile
		}
	case "multipart/form-data":
		request, err = decodeProfileMultipart(w, r)
	default:
		err = auth.ErrInvalidProfile
	}
	if err != nil {
		h.writeProfileError(w, requestID, err)
		return
	}

	user, err := h.service.UpdateProfile(r.Context(), userID, request)
	if err != nil {
		h.writeProfileError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func decodeProfileMultipart(w http.ResponseWriter, r *http.Request) (auth.ProfileUpdate, error) {
	var request auth.ProfileUpdate
	r.Body = http.MaxBytesReader(w, r.Body, maxProfileMultipartBody)
	reader, err := r.MultipartReader()
	if err != nil {
		return request, auth.ErrInvalidProfile
	}
	var nicknameSeen bool
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return request, multipartReadError(err, auth.ErrInvalidProfile)
		}

		switch part.FormName() {
		case "nickname":
			if nicknameSeen || part.FileName() != "" {
				return request, auth.ErrInvalidProfile
			}
			nicknameSeen = true
			data, err := io.ReadAll(io.LimitReader(part, maxProfileBody+1))
			if err != nil {
				return request, multipartReadError(err, auth.ErrInvalidProfile)
			}
			if len(data) > maxProfileBody {
				return request, auth.ErrInvalidProfile
			}
			request.Nickname = string(data)
		case "avatar":
			if request.AvatarUpload != nil {
				return request, avatar.ErrInvalid
			}
			request.AvatarUpload, err = readAvatarPart(part, auth.ErrInvalidProfile)
			if err != nil {
				return request, err
			}
		default:
			return request, auth.ErrInvalidProfile
		}
	}
	return request, nil
}

func (h authHandler) avatar(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	photo, err := h.service.AccountAvatar(r.Context(), userID)
	if err != nil {
		h.writeProfileError(w, requestID, err)
		return
	}
	writeAvatar(w, r, photo)
}

func (h authHandler) writeProfileError(w http.ResponseWriter, requestID string, err error) {
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		writeUnauthenticated(w, requestID)
	case errors.Is(err, auth.ErrInvalidProfile):
		writeFailure(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid profile nickname or request", requestID)
	case errors.Is(err, avatar.ErrInvalid):
		writeFailure(w, http.StatusBadRequest, "INVALID_AVATAR", "Invalid account avatar image", requestID)
	case errors.Is(err, avatar.ErrTooLarge):
		writeFailure(w, http.StatusRequestEntityTooLarge, "AVATAR_TOO_LARGE", "Account avatar exceeds 4 MiB", requestID)
	case errors.Is(err, auth.ErrAvatarNotFound):
		writeFailure(w, http.StatusNotFound, "NOT_FOUND", "Account avatar was not found", requestID)
	default:
		h.logger.Error("account profile request failed", "requestId", requestID, "errorType", fmt.Sprintf("%T", err))
		writeFailure(w, http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", "Account profile is temporarily unavailable", requestID)
	}
}
