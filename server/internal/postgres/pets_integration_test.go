package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/httpapi"
	"github.com/hawk-roy/catdog/server/internal/pets"
)

func TestPostgresPetFirstBinding(t *testing.T) {
	ctx, store, handler := petIntegrationHandler(t)
	request := func(method, path, token, key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	const petsPath = "/v1/pets"
	const claimPath = "/v1/devices/claim-check"
	list := func(user string) []pets.HomePet {
		t.Helper()
		res := request(http.MethodGet, petsPath, user, "", "")
		var result struct{ Pets []pets.HomePet }
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &result) != nil || result.Pets == nil {
			t.Fatalf("invalid pet list: %d %s", res.Code, res.Body)
		}
		return result.Pets
	}
	assertPetError(t, request(http.MethodGet, petsPath, "", "", ""), 401, "UNAUTHENTICATED")
	assertPetError(t, request(http.MethodPost, claimPath, "", "", `{}`), 401, "UNAUTHENTICATED")
	assertPetError(t, request(http.MethodPost, petsPath, "", "", `{}`), 401, "UNAUTHENTICATED")
	if got := list("alice"); len(got) != 0 {
		t.Fatalf("expected empty home, got %v", got)
	}
	device, err := store.SeedDevice(ctx, "PT-3056", "test")
	if err != nil {
		t.Fatal(err)
	}
	assertPetError(t, request(http.MethodPost, claimPath, "alice", "", `{"deviceCode":"PT-3056"}`), 404, "NOT_FOUND")
	assertPetError(t, request(http.MethodPost, petsPath, "alice", "bad-serial", `{"name":"豆豆","binding":{"deviceCode":"PT-3056"}}`), 404, "NOT_FOUND")
	claimBody := `{"deviceCode":"` + device.DeviceCode + `"}`
	for _, user := range []string{"alice", "bob"} {
		res := request(http.MethodPost, claimPath, user, "", claimBody)
		var checked pets.Device
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &checked) != nil || checked != device.Device || strings.Contains(res.Body.String(), device.DeviceCode) {
			t.Fatalf("invalid device preview: %d %s", res.Code, res.Body)
		}
	}
	body := `{"name":"豆豆","avatarUrl":"/static/pets/cat.png","binding":` + claimBody + `}`
	const concurrent = 6
	results := make(chan *httptest.ResponseRecorder, concurrent)
	for range concurrent {
		go func() { results <- request(http.MethodPost, petsPath, "alice", "first-pet", body) }()
	}
	original := <-results
	var created pets.Pet
	if original.Code != http.StatusCreated || json.Unmarshal(original.Body.Bytes(), &created) != nil || created.Binding == nil || created.Binding.Device != device.Device {
		t.Fatalf("invalid created pet: %d %s", original.Code, original.Body)
	}
	for range concurrent - 1 {
		replayed := <-results
		if replayed.Code != http.StatusCreated || replayed.Body.String() != original.Body.String() {
			t.Fatalf("idempotent replay changed response: %d %s", replayed.Code, replayed.Body)
		}
	}
	normalized := request(http.MethodPost, petsPath, "alice", "first-pet", strings.Replace(body, "豆豆", " 豆豆 ", 1))
	if normalized.Code != http.StatusCreated || normalized.Body.String() != original.Body.String() {
		t.Fatalf("normalization changed replay: %d %s", normalized.Code, normalized.Body)
	}
	assertPetError(t, request(http.MethodPost, petsPath, "alice", "first-pet", `{"name":"小白"}`), 409, "IDEMPOTENCY_CONFLICT")
	assertPetError(t, request(http.MethodPost, claimPath, "bob", "", claimBody), 409, "DEVICE_ALREADY_BOUND")
	assertPetError(t, request(http.MethodPost, petsPath, "bob", "first-pet", body), 409, "DEVICE_ALREADY_BOUND")
	if got := list("bob"); len(got) != 0 {
		t.Fatalf("failed claim created or exposed pets: %v", got)
	}
	if got := list("alice"); len(got) != 1 || got[0].PetID != created.PetID || got[0].Device == nil || got[0].Device.ConnectionStatus != "unknown" || got[0].Device.BatteryPct != nil || got[0].Device.SignalLevel != nil || got[0].Device.LastSeenAt != nil {
		t.Fatalf("invalid bound home pet: %+v", got)
	}
	// A failed creation does not reserve its key, and the same key can belong to another user.
	unbound := request(http.MethodPost, petsPath, "bob", "first-pet", `{"name":"小白"}`)
	if unbound.Code != http.StatusCreated {
		t.Fatalf("create unbound pet: %d %s", unbound.Code, unbound.Body)
	}
	if got := list("bob"); len(got) != 1 || got[0].Binding != nil || got[0].Device != nil || got[0].AvatarURL != nil {
		t.Fatalf("invalid unbound home pet: %v", got)
	}

	contested, err := store.SeedDevice(ctx, "PT-3057", "test")
	if err != nil {
		t.Fatal(err)
	}
	contestedBody := `{"name":"小花","binding":{"deviceCode":"` + contested.DeviceCode + `"}}`
	for _, user := range []string{"alice", "bob"} {
		go func() { results <- request(http.MethodPost, petsPath, user, "contested", contestedBody) }()
	}
	counts := map[int]int{}
	for range 2 {
		res := <-results
		counts[res.Code]++
		if res.Code != http.StatusCreated {
			assertPetError(t, res, 409, "DEVICE_ALREADY_BOUND")
		}
	}
	if counts[http.StatusCreated] != 1 || counts[http.StatusConflict] != 1 || len(list("alice"))+len(list("bob")) != 3 {
		t.Fatalf("competing claims should create one pet and binding: %v", counts)
	}
	if _, err := store.pool.Exec(ctx, `UPDATE pets SET visible_on_home = false WHERE pet_id = $1`, created.PetID); err != nil {
		t.Fatal(err)
	}
	for _, pet := range list("alice") {
		if pet.PetID == created.PetID {
			t.Fatal("hidden pet appeared on home")
		}
	}
}

func petIntegrationHandler(t *testing.T) (context.Context, *Store, http.Handler) {
	t.Helper()
	databaseURL := os.Getenv("CATDOG_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("CATDOG_TEST_DATABASE_URL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	store := isolatedStore(t, ctx, databaseURL)
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	for _, identity := range []string{"alice", "bob"} {
		now := time.Now().UTC()
		if _, err := store.StartSession(ctx, auth.Login{
			AppID: "test-app", OpenID: identity, NewUserID: identity, AgreementVersion: "v1", PrivacyVersion: "v1",
		}, auth.Session{
			TokenHash: sha256.Sum256([]byte(identity)), IssuedAt: now, ExpiresAt: now.Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := httpapi.NewWithPets(auth.New(store, testWeChat{}, "test-app", "v1", "v1"), pets.New(store), logger)
	return ctx, store, handler
}

func assertPetError(t *testing.T, res *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var result struct {
		Error struct {
			Code      string
			RequestID string
		}
	}
	if res.Code != status || json.Unmarshal(res.Body.Bytes(), &result) != nil || result.Error.Code != code ||
		result.Error.RequestID == "" || result.Error.RequestID != res.Header().Get("X-Request-ID") {
		t.Fatalf("want %d / %s, got %d %s", status, code, res.Code, res.Body)
	}
}
