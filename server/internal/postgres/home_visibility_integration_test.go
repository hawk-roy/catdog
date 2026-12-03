package postgres

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hawk-roy/catdog/server/internal/pets"
)

func TestPostgresHidePetFromHome(t *testing.T) {
	ctx, store, handler := petIntegrationHandler(t)
	request := func(method, path, user, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if user != "" {
			req.Header.Set("Authorization", "Bearer "+user)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	create := func(body string) pets.Pet {
		t.Helper()
		reply := request(http.MethodPost, "/v1/pets", "alice", body)
		var pet pets.Pet
		if reply.Code != http.StatusCreated || json.Unmarshal(reply.Body.Bytes(), &pet) != nil || pet.PetID == "" {
			t.Fatalf("create pet: %d %s", reply.Code, reply.Body)
		}
		return pet
	}
	assertNoContent := func(reply *httptest.ResponseRecorder) {
		t.Helper()
		if reply.Code != http.StatusNoContent || reply.Body.Len() != 0 {
			t.Fatalf("expected 204 with no response body, got %d %s", reply.Code, reply.Body)
		}
	}
	device, err := store.SeedDevice(ctx, "PT-hide", "test")
	if err != nil {
		t.Fatal(err)
	}
	claim := `{"deviceCode":"` + device.DeviceCode + `"}`
	pet := create(`{"name":"豆豆","avatarUrl":"/static/pets/dog.png","binding":` + claim + `}`)
	if pet.Binding == nil {
		t.Fatal("fixture pet should start with a device")
	}
	petPath := "/v1/pets/" + pet.PetID
	visibilityPath := petPath + "/home-visibility"
	const hide = `{"visibleOnHome":false}`
	assertPetError(t, request(http.MethodPut, visibilityPath, "", hide), 401, "UNAUTHENTICATED")
	assertPetError(t, request(http.MethodPut, visibilityPath, "bob", hide), 404, "NOT_FOUND")
	assertPetError(t, request(http.MethodPatch, "/v1/pets/no-such-pet", "alice", hide), 404, "NOT_FOUND")
	for _, invalid := range []string{
		`{}`, `null`, `false`, `{"visibleOnHome":true}`, `{"visibleOnHome":null}`,
		`{"visibleOnHome":"false"}`, `{"VISIBLEONHOME":false}`, `{"visibleOnHome":false,"name":"别名"}`,
		`{"visibleOnHome":false,"visibleOnHome":false}`, `{"visibleOnHome":false} {}`,
	} {
		assertPetError(t, request(http.MethodPut, visibilityPath, "alice", invalid), 400, "VALIDATION_ERROR")
	}
	assertPetError(t, request(http.MethodPut, visibilityPath, "alice", hide), 409, "PET_STILL_BOUND")

	assertNoContent(request(http.MethodDelete, petPath+"/binding", "alice", ""))
	var visible bool
	var name, avatar string
	var oldEnd time.Time
	if err := store.pool.QueryRow(ctx, `SELECT p.visible_on_home, p.name, p.avatar_url, b.valid_to
		FROM pets p JOIN pet_device_bindings b ON b.pet_id = p.pet_id
		WHERE p.pet_id = $1 AND b.binding_id = $2`, pet.PetID, pet.Binding.BindingID).Scan(&visible, &name, &avatar, &oldEnd); err != nil || !visible {
		t.Fatalf("unbind should keep the pet visible and preserve the ended binding: %v", err)
	}
	assertNoContent(request(http.MethodPut, visibilityPath, "alice", hide))
	assertNoContent(request(http.MethodPatch, petPath, "alice", hide))
	assertNoContent(request(http.MethodPut, visibilityPath, "alice", hide))
	assertPetError(t, request(http.MethodPut, petPath+"/binding", "alice", claim), 404, "NOT_FOUND")
	home := request(http.MethodGet, "/v1/pets", "alice", "")
	if home.Code != http.StatusOK || strings.TrimSpace(home.Body.String()) != `{"pets":[]}` {
		t.Fatalf("hidden pet remains on home: %d %s", home.Code, home.Body)
	}
	var end time.Time
	if err := store.pool.QueryRow(ctx, `SELECT p.visible_on_home, p.name, p.avatar_url, b.valid_to
		FROM pets p JOIN pet_device_bindings b ON b.pet_id = p.pet_id
		WHERE p.pet_id = $1 AND b.binding_id = $2`, pet.PetID, pet.Binding.BindingID).Scan(&visible, &name, &avatar, &end); err != nil ||
		visible || name != pet.Name || avatar != *pet.AvatarURL || !oldEnd.Equal(end) {
		t.Fatalf("hide should persist and leave the profile and earlier binding intact: %v", err)
	}

	contested := create(`{"name":"小花"}`)
	contestedPath := "/v1/pets/" + contested.PetID
	bindResult := make(chan *httptest.ResponseRecorder, 1)
	hideResult := make(chan *httptest.ResponseRecorder, 1)
	go func() { bindResult <- request(http.MethodPut, contestedPath+"/binding", "alice", claim) }()
	go func() { hideResult <- request(http.MethodPut, contestedPath+"/home-visibility", "alice", hide) }()
	bound, hidden := <-bindResult, <-hideResult
	var hasBinding bool
	if err := store.pool.QueryRow(ctx, `SELECT visible_on_home, EXISTS(
		SELECT 1 FROM pet_device_bindings WHERE pet_id = $1 AND valid_to IS NULL
	) FROM pets WHERE pet_id = $1`, contested.PetID).Scan(&visible, &hasBinding); err != nil {
		t.Fatal(err)
	}
	if hidden.Code == http.StatusNoContent {
		assertPetError(t, bound, 404, "NOT_FOUND")
		if visible || hasBinding {
			t.Fatal("archive winning must leave the pet hidden and unbound")
		}
	} else {
		assertPetError(t, hidden, 409, "PET_STILL_BOUND")
		if bound.Code != http.StatusOK || !visible || !hasBinding {
			t.Fatalf("binding winning must leave the pet visible and bound: %d %s", bound.Code, bound.Body)
		}
	}
}
