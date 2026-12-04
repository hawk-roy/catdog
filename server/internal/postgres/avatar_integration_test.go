package postgres

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hawk-roy/catdog/server/internal/avatar"
	"github.com/hawk-roy/catdog/server/internal/pets"
)

func TestPostgresPrivatePetAvatar(t *testing.T) {
	ctx, store, handler := petIntegrationHandler(t)
	upload := func(fields, key string, data []byte) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		// File order and MIME labels are transport details and cannot determine image format.
		part, err := form.CreateFormFile("avatar", "picture.dat")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := form.WriteField("pet", fields); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/pets", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("Authorization", "Bearer alice")
		req.Header.Set("Idempotency-Key", key)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	get := func(path, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 700, 350)), nil); err != nil {
		t.Fatal(err)
	}
	const privateMetadata = "private-camera-metadata"
	raw := append([]byte{0xff, 0xd8, 0xff, 0xfe}, binary.BigEndian.AppendUint16(nil, uint16(len(privateMetadata)+2))...)
	raw = append(raw, privateMetadata...)
	raw = append(raw, encoded.Bytes()[2:]...)
	const fields = `{"name":"豆豆","avatarUrl":null}`
	assertPetError(t, upload(fields, "invalid", []byte("not an image")), 400, "INVALID_AVATAR")
	assertPetError(t, upload(fields, "empty", nil), 400, "INVALID_AVATAR")
	assertPetError(t, upload(fields, "huge", make([]byte, avatar.MaxBytes+1)), 413, "AVATAR_TOO_LARGE")
	assertPetError(t, upload(`{"name":"豆豆","avatarUrl":"/static/pets/cat.png"}`, "conflicting", raw), 400, "INVALID_AVATAR")
	assertPetError(t, upload(`{"name":"豆豆","binding":{"deviceCode":"display-serial"}}`, "failed-claim", raw), 404, "NOT_FOUND")
	device, err := store.SeedDevice(ctx, "PT-avatar", "test")
	if err != nil {
		t.Fatal(err)
	}
	withBinding := `{"name":"豆豆","binding":{"deviceCode":"` + device.DeviceCode + `"}}`
	created := upload(withBinding, "avatar", raw)
	var pet pets.Pet
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &pet) != nil || pet.AvatarURL == nil ||
		*pet.AvatarURL != "/v1/pets/"+pet.PetID+"/avatar" || pet.Binding == nil || pet.Binding.DeviceID != device.DeviceID {
		t.Fatalf("invalid avatar creation: %d %s", created.Code, created.Body)
	}
	replayed := upload(withBinding, "avatar", raw)
	if replayed.Code != http.StatusCreated || !bytes.Equal(replayed.Body.Bytes(), created.Body.Bytes()) {
		t.Fatalf("did not replay original response: %d %s", replayed.Code, replayed.Body)
	}
	assertPetError(t, upload(withBinding, "avatar", encoded.Bytes()), 409, "IDEMPOTENCY_CONFLICT")
	avatar := get(*pet.AvatarURL, "alice")
	if avatar.Code != http.StatusOK || avatar.Header().Get("Content-Type") != "image/jpeg" || avatar.Header().Get("Cache-Control") != "private, no-store" ||
		bytes.Contains(avatar.Body.Bytes(), []byte(privateMetadata)) {
		t.Fatalf("invalid avatar response: %d %v", avatar.Code, avatar.Header())
	}
	config, err := jpeg.DecodeConfig(avatar.Body)
	if err != nil || config.Width != 512 || config.Height != 256 {
		t.Fatalf("invalid stored image dimensions: %v %v", config, err)
	}
	assertPetError(t, get(*pet.AvatarURL, "bob"), 404, "NOT_FOUND")
	assertPetError(t, get(*pet.AvatarURL, ""), 401, "UNAUTHENTICATED")
	list := get("/v1/pets", "alice")
	var collection struct{ Pets []pets.HomePet }
	if list.Code != http.StatusOK || json.Unmarshal(list.Body.Bytes(), &collection) != nil || len(collection.Pets) != 1 ||
		collection.Pets[0].AvatarURL == nil || *collection.Pets[0].AvatarURL != *pet.AvatarURL {
		t.Fatalf("pet list did not retain uploaded avatar: %d %s", list.Code, list.Body)
	}
	var count int
	if err := store.pool.QueryRow(ctx, `SELECT count(*) FROM pet_avatars`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected one stored avatar after failed claim and replay, got %d: %v", count, err)
	}
	encoded.Reset()
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	pngPet := upload(fields, "png", encoded.Bytes())
	if pngPet.Code != http.StatusCreated || json.Unmarshal(pngPet.Body.Bytes(), &pet) != nil || pet.AvatarURL == nil {
		t.Fatalf("invalid PNG avatar creation: %d %s", pngPet.Code, pngPet.Body)
	}
	if pngAvatar := get(*pet.AvatarURL, "alice"); pngAvatar.Code != http.StatusOK || pngAvatar.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("invalid PNG avatar response: %d %v", pngAvatar.Code, pngAvatar.Header())
	}
}
