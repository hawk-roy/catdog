package postgres

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/httpapi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const concurrentLogins = 8

func TestPostgresLoginLifecycle(t *testing.T) {
	databaseURL := os.Getenv("CATDOG_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("CATDOG_TEST_DATABASE_URL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store := isolatedStore(t, ctx, databaseURL)
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("reapply migrations: %v", err)
	}

	wechat := testWeChat{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	concurrentStore := &firstLoginBarrier{Store: store, ready: make(chan struct{})}
	service := auth.New(concurrentStore, wechat, "test-app", "v1", "v1")
	handler := httpapi.New(service, logger)
	const loginPath = "/v1/auth/wechat"
	const logoutPath = "/v1/auth/logout"
	const firstLogin = `{"loginCode":"login","agreementVersion":"v1","privacyVersion":"v1"}`
	results := make(chan *httptest.ResponseRecorder, concurrentLogins)
	for range concurrentLogins {
		go func() { results <- testPost(ctx, handler, loginPath, firstLogin, "") }()
	}
	tokens := make(map[string]bool)
	var userID, firstToken string
	for range concurrentLogins {
		result := readLogin(t, <-results)
		if userID == "" {
			userID, firstToken = result.User.UserID, result.AccessToken
		}
		if result.User.UserID != userID || tokens[result.AccessToken] || result.User.PhoneMasked != nil {
			t.Fatal("parallel sign-ins must share one user without a phone and return distinct sessions")
		}
		tokens[result.AccessToken] = true
	}

	returning := readLogin(t, testPost(ctx, handler, loginPath, `{"loginCode":"again"}`, ""))
	if returning.User.UserID != userID || returning.User.PhoneMasked != nil {
		t.Fatal("returning sign-in should use the same account without asking for a phone")
	}
	newPolicy := httpapi.New(auth.New(store, wechat, "test-app", "v2", "v1"), logger)
	renewed := readLogin(t, testPost(ctx, newPolicy, loginPath, `{"loginCode":"again","agreementVersion":"v2","privacyVersion":"v1"}`, ""))
	account, err := store.FindAccount(ctx, "test-app", "test-open-id")
	if err != nil || renewed.User.UserID != userID || account.AgreementVersion != "v2" {
		t.Fatalf("consent update was not saved: %v", err)
	}

	logout := testPost(ctx, handler, logoutPath, "", firstToken)
	if logout.Code != http.StatusNoContent || logout.Body.Len() != 0 {
		t.Fatalf("logout: %d %s", logout.Code, logout.Body)
	}
	if _, err := service.Authenticate(ctx, firstToken); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("revoked token: %v", err)
	}
	if activeUser, err := service.Authenticate(ctx, returning.AccessToken); err != nil || activeUser != userID {
		t.Fatalf("sibling session should remain active: %v", err)
	}
	returningHash := sha256.Sum256([]byte(returning.AccessToken))
	if _, err := store.SessionUser(ctx, returningHash, time.Now().Add(2*time.Hour)); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expired token: %v", err)
	}
}

func TestPostgresOptionalPhoneMigrationPreservesExistingAccounts(t *testing.T) {
	databaseURL := os.Getenv("CATDOG_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("CATDOG_TEST_DATABASE_URL is unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store := isolatedStore(t, ctx, databaseURL)
	for _, statement := range []string{
		createMigrationHistory,
		authMigration,
		`INSERT INTO schema_migrations (version) VALUES (1)`,
	} {
		if _, err := store.pool.Exec(ctx, statement); err != nil {
			t.Fatalf("prepare v1 schema: %v", err)
		}
	}
	const (
		legacyID    = "legacy-user"
		legacyToken = "legacy-token"
	)
	masked := "138****1234"
	now := time.Now().UTC()
	if _, err := store.StartSession(ctx, auth.Login{
		AppID: "test-app", OpenID: "test-open-id", NewUserID: legacyID, PhoneMasked: &masked,
		AgreementVersion: "v1", PrivacyVersion: "v1",
	}, auth.Session{
		TokenHash: sha256.Sum256([]byte(legacyToken)), IssuedAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("seed v1 account: %v", err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("upgrade v1 schema: %v", err)
	}
	service := auth.New(store, testWeChat{}, "test-app", "v1", "v1")
	if userID, err := service.Authenticate(ctx, legacyToken); err != nil || userID != legacyID {
		t.Fatalf("legacy session no longer resolves to its user: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := httpapi.New(service, logger)
	result := readLogin(t, testPost(ctx, handler, "/v1/auth/wechat", `{"loginCode":"again"}`, ""))
	if result.User.UserID != legacyID || result.User.PhoneMasked == nil || *result.User.PhoneMasked != masked {
		t.Fatal("upgraded account did not retain its ID and masked phone")
	}
	if _, err := store.FindAccount(ctx, "another-app", "test-open-id"); !errors.Is(err, auth.ErrAccountNotFound) {
		t.Fatalf("identity was not isolated to its app: %v", err)
	}
}

func isolatedStore(t *testing.T, ctx context.Context, databaseURL string) *Store {
	t.Helper()
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	schema := "catdog_auth_test_" + strings.ToLower(rand.Text())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		_ = conn.Close(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		defer conn.Close(ctx)
		if _, err := conn.Exec(ctx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &Store{pool: pool}
}

func testPost(ctx context.Context, handler http.Handler, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func readLogin(t *testing.T, res *httptest.ResponseRecorder) auth.LoginResponse {
	t.Helper()
	var result auth.LoginResponse
	if res.Code != http.StatusOK || json.NewDecoder(res.Body).Decode(&result) != nil || result.User.UserID == "" || result.AccessToken == "" {
		t.Fatalf("invalid login response: %d %s", res.Code, res.Body)
	}
	return result
}

type firstLoginBarrier struct {
	*Store
	ready   chan struct{}
	lookups atomic.Int32
}

func (s *firstLoginBarrier) FindAccount(ctx context.Context, appID, openID string) (auth.Account, error) {
	account, err := s.Store.FindAccount(ctx, appID, openID)
	if !errors.Is(err, auth.ErrAccountNotFound) {
		return account, err
	}
	if s.lookups.Add(1) == concurrentLogins {
		close(s.ready)
	}
	// Let every first login see the missing account before any of them writes it.
	select {
	case <-s.ready:
		return account, err
	case <-ctx.Done():
		return auth.Account{}, ctx.Err()
	}
}

type testWeChat struct{}

func (testWeChat) OpenID(context.Context, string) (string, error) {
	return "test-open-id", nil
}

func (testWeChat) PhoneNumber(context.Context, string, string) (string, error) {
	return "", errors.New("WeChat-only login must not exchange a phone code")
}
