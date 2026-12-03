package httpapi

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/hawk-roy/catdog/server/internal/pets"
)

const maxPetMultipartBody = pets.MaxAvatarBytes + maxPetsBody + (64 << 10)

func decodePetMultipart(w http.ResponseWriter, r *http.Request) (pets.CreateRequest, error) {
	var request pets.CreateRequest
	r.Body = http.MaxBytesReader(w, r.Body, maxPetMultipartBody)
	reader, err := r.MultipartReader()
	if err != nil {
		return request, pets.ErrInvalidRequest
	}
	var petSeen, avatarSeen bool
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return request, multipartReadError(err)
		}
		switch part.FormName() {
		case "pet":
			if petSeen || part.FileName() != "" {
				return request, pets.ErrInvalidRequest
			}
			petSeen = true
			data, err := io.ReadAll(io.LimitReader(part, maxPetsBody+1))
			if err != nil {
				return request, multipartReadError(err)
			}
			if len(data) > maxPetsBody || !decodeStrictJSON(bytes.NewReader(data), &request) {
				return request, pets.ErrInvalidRequest
			}
		case "avatar":
			if avatarSeen || part.FileName() == "" {
				return request, pets.ErrInvalidAvatar
			}
			avatarSeen = true
			data, err := io.ReadAll(io.LimitReader(part, pets.MaxAvatarBytes+1))
			if err != nil {
				return request, multipartReadError(err)
			}
			if len(data) > pets.MaxAvatarBytes {
				return request, pets.ErrAvatarTooLarge
			}
			if len(data) == 0 {
				return request, pets.ErrInvalidAvatar
			}
			request.AvatarUpload = data
		default:
			return request, pets.ErrInvalidRequest
		}
	}
	if !petSeen {
		return request, pets.ErrInvalidRequest
	}
	return request, nil
}

func multipartReadError(err error) error {
	var sizeError *http.MaxBytesError
	if errors.As(err, &sizeError) {
		return pets.ErrAvatarTooLarge
	}
	return pets.ErrInvalidRequest
}

func (h petsHandler) avatar(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	avatar, err := h.service.PetAvatar(r.Context(), userID, r.PathValue("petId"))
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	w.Header().Set("Content-Type", avatar.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(avatar.Data)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(avatar.Data)
}
