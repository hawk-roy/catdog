package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/avatar"
)

func TestLoginAndLogout(t *testing.T) {
	store := &testStore{sessions: make(map[[32]byte]auth.Session)}
	wechat := &testWeChat{}
	service := auth.New(store, wechat, "wx-test", "v1", "v1")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(service, logger)

	assertError(t, post(handler, "/v1/auth/wechat", `{"loginCode":"first"}`, ""), 400, "CONSENT_REQUIRED")
	assertError(t, post(handler, "/v1/auth/wechat", `{"loginCode":"first","agreementVersion":"v1"}`, ""), 400, "CONSENT_REQUIRED")
	assertError(t, post(handler, "/v1/auth/wechat", `{"loginCode":"expired"}`, ""), 401, "WECHAT_CODE_INVALID")
	if store.account.UserID != "" || len(store.sessions) != 0 {
		t.Fatal("failed login created an account or session")
	}

	first := assertLogin(t, post(handler, "/v1/auth/wechat", `{"loginCode":"first","agreementVersion":"v1","privacyVersion":"v1"}`, ""))
	second := assertLogin(t, post(handler, "/v1/auth/wechat", `{"loginCode":"returning"}`, ""))
	if first.User.UserID == "" || first.User.UserID != second.User.UserID || first.AccessToken == second.AccessToken || wechat.phoneRequests != 0 {
		t.Fatal("both logins should work with the same account and distinct sessions without phone authorization")
	}
	if first.User.PhoneMasked != nil || first.User.AvatarURL != nil {
		t.Fatal("first login returned unexpected user fields")
	}

	assertError(t, post(handler, "/v1/auth/logout", "", ""), 401, "UNAUTHENTICATED")
	logout := post(handler, "/v1/auth/logout", "", first.AccessToken)
	if logout.Code != http.StatusNoContent || logout.Body.Len() != 0 {
		t.Fatalf("logout = %d %s, want empty 204", logout.Code, logout.Body)
	}
	if _, err := service.Authenticate(context.Background(), first.AccessToken); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("revoked session accepted: %v", err)
	}
	if userID, err := service.Authenticate(context.Background(), second.AccessToken); err != nil || userID != first.User.UserID {
		t.Fatalf("sibling session invalidated: %v", err)
	}
	assertError(t, post(handler, "/v1/auth/logout", "", first.AccessToken), 401, "UNAUTHENTICATED")

	newPolicy := New(auth.New(store, wechat, "wx-test", "v2", "v1"), logger)
	assertError(t, post(newPolicy, "/v1/auth/wechat", `{"loginCode":"returning","agreementVersion":"v1","privacyVersion":"v1"}`, ""), 400, "CONSENT_REQUIRED")
	renewed := assertLogin(t, post(newPolicy, "/v1/auth/wechat", `{"loginCode":"returning","agreementVersion":"v2","privacyVersion":"v1"}`, ""))
	if renewed.User.UserID != first.User.UserID || store.account.AgreementVersion != "v2" || wechat.phoneRequests != 0 {
		t.Fatal("renewing policy consent should retain the user and require only a new login code")
	}
}

func TestLoginAcceptsOptionalPhoneCode(t *testing.T) {
	store := &testStore{sessions: make(map[[32]byte]auth.Session)}
	wechat := &testWeChat{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(auth.New(store, wechat, "wx-test", "v1", "v1"), logger)
	assertError(t, post(handler, "/v1/auth/wechat", `{"loginCode":"first","phoneCode":"expired","agreementVersion":"v1","privacyVersion":"v1"}`, ""), 401, "WECHAT_CODE_INVALID")
	if store.account.UserID != "" || len(store.sessions) != 0 {
		t.Fatal("an invalid phone code created an account or session")
	}
	first := assertLogin(t, post(handler, "/v1/auth/wechat", `{"loginCode":"first","phoneCode":"phone","agreementVersion":"v1","privacyVersion":"v1"}`, ""))
	second := assertLogin(t, post(handler, "/v1/auth/wechat", `{"loginCode":"returning"}`, ""))
	if first.User.UserID != second.User.UserID || second.User.PhoneMasked == nil || *second.User.PhoneMasked != "138****1234" || wechat.phoneRequests != 2 {
		t.Fatal("phone enrollment should preserve only the masked number for returning users")
	}
}

func TestLoginRejectsMalformedJSON(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(auth.New(nil, nil, "wx-test", "v1", "v1"), logger)
	for _, body := range []string{
		`{`, `null`, `{"loginCode":""}`, `{"loginCode":123}`, `{"loginCode":"x"}{}`,
		`{"loginCode":"` + strings.Repeat("x", maxLoginBody) + `"}`,
	} {
		assertError(t, post(handler, "/v1/auth/wechat", body, ""), 400, "VALIDATION_ERROR")
	}
}

func post(handler http.Handler, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func assertLogin(t *testing.T, res *httptest.ResponseRecorder) auth.LoginResponse {
	t.Helper()
	var result auth.LoginResponse
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &result) != nil || result.AccessToken == "" || result.ExpiresIn != 3600 {
		t.Fatalf("unexpected login response: %d %s", res.Code, res.Body)
	}
	return result
}

func assertError(t *testing.T, res *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var result struct{ Error failure }
	if res.Code != status || json.Unmarshal(res.Body.Bytes(), &result) != nil || result.Error.Code != code ||
		result.Error.RequestID == "" || result.Error.RequestID != res.Header().Get("X-Request-ID") {
		t.Fatalf("want %d %s with request ID, got %d %s", status, code, res.Code, res.Body)
	}
}

type testWeChat struct{ phoneRequests int }

func (w *testWeChat) OpenID(_ context.Context, code string) (string, error) {
	if code == "expired" {
		return "", auth.ErrWeChatCodeInvalid
	}
	return "test-open-id", nil
}

func (w *testWeChat) PhoneNumber(_ context.Context, code, _ string) (string, error) {
	w.phoneRequests++
	if code == "expired" {
		return "", auth.ErrWeChatCodeInvalid
	}
	return "13800001234", nil
}

type testStore struct {
	account  auth.Account
	sessions map[[32]byte]auth.Session
	photo    *avatar.Image
}

func (s *testStore) FindAccount(context.Context, string, string) (auth.Account, error) {
	if s.account.UserID == "" {
		return auth.Account{}, auth.ErrAccountNotFound
	}
	return s.account, nil
}

func (s *testStore) StartSession(_ context.Context, login auth.Login, session auth.Session) (auth.Account, error) {
	if s.account.UserID == "" {
		s.account.UserID = login.NewUserID
		s.account.PhoneMasked = login.PhoneMasked
	}
	if login.AgreementVersion != "" {
		s.account.AgreementVersion = login.AgreementVersion
		s.account.PrivacyVersion = login.PrivacyVersion
	}
	s.sessions[session.TokenHash] = session
	return s.account, nil
}

func (s *testStore) RevokeSession(ctx context.Context, hash [32]byte, now time.Time) error {
	if _, err := s.SessionUser(ctx, hash, now); err != nil {
		return err
	}
	delete(s.sessions, hash)
	return nil
}

func (s *testStore) SessionUser(_ context.Context, hash [32]byte, now time.Time) (string, error) {
	if session, ok := s.sessions[hash]; !ok || !now.Before(session.ExpiresAt) {
		return "", auth.ErrUnauthenticated
	}
	return s.account.UserID, nil
}

func (s *testStore) UpdateProfile(_ context.Context, userID, nickname string, photo *avatar.Image) (auth.Account, error) {
	if s.account.UserID != userID {
		return auth.Account{}, auth.ErrUnauthenticated
	}
	s.account.Nickname = nickname
	if photo != nil {
		path := auth.AccountAvatarPath
		s.account.AvatarURL = &path
		s.photo = photo
	}
	return s.account, nil
}

func (s *testStore) AccountAvatar(_ context.Context, userID string) (avatar.Image, error) {
	if s.account.UserID != userID || s.photo == nil {
		return avatar.Image{}, auth.ErrAvatarNotFound
	}
	return *s.photo, nil
}
