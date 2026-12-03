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

func TestPostgresDeviceBindingLifecycle(t *testing.T) {
	ctx, store, handler := petIntegrationHandler(t)
	request := func(method, path, account, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if account != "" {
			req.Header.Set("Authorization", "Bearer "+account)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	seed := func(serial string) SeededDevice {
		t.Helper()
		device, err := store.SeedDevice(ctx, serial, "test")
		if err != nil {
			t.Fatal(err)
		}
		return device
	}
	claim := func(device SeededDevice) string { return `{"deviceCode":"` + device.DeviceCode + `"}` }
	create := func(account string, device SeededDevice) pets.Pet {
		t.Helper()
		body := `{"name":"豆豆","avatarUrl":"/static/pets/dog.png","binding":` + claim(device) + `}`
		res := request(http.MethodPost, "/v1/pets", account, body)
		var pet pets.Pet
		if res.Code != http.StatusCreated || json.Unmarshal(res.Body.Bytes(), &pet) != nil || pet.Binding == nil || pet.Binding.Device != device.Device {
			t.Fatalf("create pet: %d %s", res.Code, res.Body)
		}
		return pet
	}
	activePet := func(account string, pet pets.Pet) pets.HomePet {
		t.Helper()
		res := request(http.MethodGet, "/v1/pets", account, "")
		var list struct{ Pets []pets.HomePet }
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &list) != nil {
			t.Fatalf("home: %d %s", res.Code, res.Body)
		}
		for _, item := range list.Pets {
			if item.PetID == pet.PetID {
				if item.Name != pet.Name || item.AvatarURL == nil || *item.AvatarURL != *pet.AvatarURL {
					t.Fatalf("binding altered the pet profile: %+v", item)
				}
				return item
			}
		}
		t.Fatal("pet should stay visible on home")
		return pets.HomePet{}
	}
	decodeBinding := func(res *httptest.ResponseRecorder, device SeededDevice) pets.Binding {
		t.Helper()
		var binding pets.Binding
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &binding) != nil || binding.BindingID == "" ||
			binding.Device != device.Device || binding.ValidFrom.IsZero() {
			t.Fatalf("bind: %d %s", res.Code, res.Body)
		}
		return binding
	}

	oldDevice, ownerTwoDevice, replacement := seed("PT-old"), seed("PT-owner-two"), seed("PT-replacement")
	alice, bob := create("alice", oldDevice), create("bob", ownerTwoDevice)
	alicePath := "/v1/pets/" + alice.PetID + "/binding"
	bobPath := "/v1/pets/" + bob.PetID + "/binding"
	const checkPath = "/v1/devices/claim-check"
	assertPetError(t, request(http.MethodPut, alicePath, "", claim(replacement)), 401, "UNAUTHENTICATED")
	assertPetError(t, request(http.MethodDelete, alicePath, "", ""), 401, "UNAUTHENTICATED")
	assertPetError(t, request(http.MethodPut, alicePath, "bob", claim(replacement)), 404, "NOT_FOUND")
	assertPetError(t, request(http.MethodDelete, alicePath, "bob", ""), 404, "NOT_FOUND")
	assertPetError(t, request(http.MethodDelete, "/v1/pets/no-such-pet/binding", "alice", ""), 404, "NOT_FOUND")
	assertPetError(t, request(http.MethodPut, alicePath, "alice", `{"deviceCode":"PT-replacement"}`), 404, "NOT_FOUND")
	conflict := request(http.MethodPut, alicePath, "alice", claim(ownerTwoDevice))
	assertPetError(t, conflict, 409, "DEVICE_ALREADY_BOUND")
	if strings.Contains(conflict.Body.String(), bob.PetID) || strings.Contains(conflict.Body.String(), "bob") {
		t.Fatal("binding conflict disclosed the owner")
	}
	if item := activePet("alice", alice); item.Binding == nil || *item.Binding != *alice.Binding {
		t.Fatalf("failed swap changed active binding: %+v", item.Binding)
	}

	newBinding := decodeBinding(request(http.MethodPut, alicePath, "alice", claim(replacement)), replacement)
	if newBinding.BindingID == alice.Binding.BindingID || newBinding.ValidFrom.Before(alice.Binding.ValidFrom) {
		t.Fatal("swap did not create a new binding interval")
	}
	if repeat := decodeBinding(request(http.MethodPut, alicePath, "alice", claim(replacement)), replacement); repeat != newBinding {
		t.Fatalf("repeated PUT changed the binding: %+v", repeat)
	}
	var oldEnd time.Time
	if err := store.pool.QueryRow(ctx, `SELECT valid_to FROM pet_device_bindings WHERE binding_id = $1`, alice.Binding.BindingID).Scan(&oldEnd); err != nil ||
		!oldEnd.Equal(newBinding.ValidFrom) {
		t.Fatalf("swap boundary differs from old binding end: %v %v", oldEnd, err)
	}
	if item := activePet("alice", alice); item.Binding == nil || *item.Binding != newBinding || item.Device == nil {
		t.Fatalf("home did not show the new binding: %+v", item)
	}
	assertPetError(t, request(http.MethodPost, checkPath, "alice", claim(replacement)), 409, "DEVICE_ALREADY_BOUND")
	assertPetError(t, request(http.MethodPost, checkPath, "bob", claim(oldDevice)), 404, "NOT_FOUND")
	assertPetError(t, request(http.MethodPut, bobPath, "bob", claim(oldDevice)), 404, "NOT_FOUND")
	if preview := request(http.MethodPost, checkPath, "alice", claim(oldDevice)); preview.Code != http.StatusOK {
		t.Fatalf("released device unavailable to previous owner: %d %s", preview.Code, preview.Body)
	}
	for range 2 {
		if res := request(http.MethodDelete, alicePath, "alice", ""); res.Code != http.StatusNoContent || res.Body.Len() != 0 {
			t.Fatalf("unbind: %d %s", res.Code, res.Body)
		}
	}
	if item := activePet("alice", alice); item.Binding != nil || item.Device != nil {
		t.Fatalf("unbound pet still has a device: %+v", item)
	}
	returnBinding := decodeBinding(request(http.MethodPut, alicePath, "alice", claim(oldDevice)), oldDevice)
	if returnBinding.BindingID == alice.Binding.BindingID || returnBinding.ValidFrom.Before(oldEnd) {
		t.Fatal("rebinding must open a new interval and preserve the previous one")
	}
	// A released device can also bind during creation under the same account.
	_ = create("alice", replacement)

	target := seed("PT-contested-swap")
	results := make(chan *httptest.ResponseRecorder, 2)
	go func() { results <- request(http.MethodPut, alicePath, "alice", claim(target)) }()
	go func() { results <- request(http.MethodPut, bobPath, "bob", claim(target)) }()
	var successful int
	for range 2 {
		res := <-results
		if res.Code == http.StatusOK {
			_ = decodeBinding(res, target)
			successful++
		} else {
			assertPetError(t, res, 409, "DEVICE_ALREADY_BOUND")
		}
	}
	aliceCurrent, bobCurrent := activePet("alice", alice), activePet("bob", bob)
	if successful != 1 || aliceCurrent.Binding == nil || bobCurrent.Binding == nil ||
		!(aliceCurrent.Binding.Device == target.Device && *bobCurrent.Binding == *bob.Binding ||
			bobCurrent.Binding.Device == target.Device && *aliceCurrent.Binding == returnBinding) {
		t.Fatalf("contested swap should preserve the loser's original binding: %+v %+v", aliceCurrent, bobCurrent)
	}
}
