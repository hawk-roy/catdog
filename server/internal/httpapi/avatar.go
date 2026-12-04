package httpapi

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/hawk-roy/catdog/server/internal/avatar"
	"github.com/hawk-roy/catdog/server/internal/pets"
)

const maxMultipartOverhead = 64 << 10
const maxPetMultipartBody = avatar.MaxBytes + maxPetsBody + maxMultipartOverhead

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
			return request, multipartReadError(err, pets.ErrInvalidRequest)
		}
		switch part.FormName() {
		case "pet":
			if petSeen || part.FileName() != "" {
				return request, pets.ErrInvalidRequest
			}
			petSeen = true
			data, err := io.ReadAll(io.LimitReader(part, maxPetsBody+1))
			if err != nil {
				return request, multipartReadError(err, pets.ErrInvalidRequest)
			}
			if len(data) > maxPetsBody || !decodeStrictJSON(bytes.NewReader(data), &request) {
				return request, pets.ErrInvalidRequest
			}
		case "avatar":
			if avatarSeen {
				return request, avatar.ErrInvalid
			}
			avatarSeen = true
			data, err := readAvatarPart(part, pets.ErrInvalidRequest)
			if err != nil {
				return request, err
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

func readAvatarPart(part *multipart.Part, invalidRequest error) ([]byte, error) {
	if part.FileName() == "" {
		return nil, avatar.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(part, avatar.MaxBytes+1))
	if err != nil {
		return nil, multipartReadError(err, invalidRequest)
	}
	if len(data) > avatar.MaxBytes {
		return nil, avatar.ErrTooLarge
	}
	if len(data) == 0 {
		return nil, avatar.ErrInvalid
	}
	return data, nil
}

func multipartReadError(err, invalidRequest error) error {
	var sizeError *http.MaxBytesError
	if errors.As(err, &sizeError) {
		return avatar.ErrTooLarge
	}
	return invalidRequest
}

func (h petsHandler) avatar(w http.ResponseWriter, r *http.Request, userID, requestID string) {
	photo, err := h.service.PetAvatar(r.Context(), userID, r.PathValue("petId"))
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeAvatar(w, r, photo)
}

func writeAvatar(w http.ResponseWriter, r *http.Request, photo avatar.Image) {
	w.Header().Set("Content-Type", photo.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(photo.Data)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(photo.Data)
}
