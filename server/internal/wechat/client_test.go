package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hawk-roy/catdog/server/internal/auth"
)

func TestClientExchangesCredentialsAndCachesAccessToken(t *testing.T) {
	const (
		appID     = "test-app"
		appSecret = "test-secret+&?"
		loginCode = "login+&?"
		phoneCode = "phone+&?"
		openID    = "test-openid"
		phone     = "13800001234"
		token     = "wechat-token+&?"
	)
	var tokenRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case sessionPath:
			query := r.URL.Query()
			if r.Method != http.MethodGet || query.Get("appid") != appID || query.Get("secret") != appSecret || query.Get("js_code") != loginCode || query.Get("grant_type") != "authorization_code" {
				t.Error("incorrect login credential request")
			}
			fmt.Fprintf(w, `{"openid":%q,"session_key":"unused"}`, openID)
		case stableTokenPath:
			tokenRequests.Add(1)
			var payload struct {
				AppID        string `json:"appid"`
				Secret       string `json:"secret"`
				GrantType    string `json:"grant_type"`
				ForceRefresh bool   `json:"force_refresh"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode access token request: %v", err)
			}
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || payload.AppID != appID || payload.Secret != appSecret || payload.GrantType != "client_credential" || payload.ForceRefresh {
				t.Error("incorrect stable access token request")
			}
			fmt.Fprintf(w, `{"access_token":%q,"expires_in":7200}`, token)
		case phoneNumberPath:
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode phone number request: %v", err)
			}
			if r.Method != http.MethodPost || r.URL.Query().Get("access_token") != token || payload["code"] != phoneCode || payload["openid"] != openID {
				t.Error("incorrect phone number request")
			}
			fmt.Fprintf(w, `{"errcode":0,"phone_info":{"purePhoneNumber":%q,"watermark":{"appid":%q}}}`, phone, appID)
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	client := New(appID, appSecret)
	client.baseURL = server.URL
	ctx := t.Context()
	if got, err := client.OpenID(ctx, loginCode); err != nil || got != openID {
		t.Fatalf("OpenID = %q, %v", got, err)
	}
	for range 2 {
		if got, err := client.PhoneNumber(ctx, phoneCode, openID); err != nil || got != phone {
			t.Fatalf("PhoneNumber = %q, %v", got, err)
		}
	}
	if got := tokenRequests.Load(); got != 1 {
		t.Fatalf("token requests = %d, want 1", got)
	}
	client.tokenRefresh = time.Now().Add(-time.Second)
	if _, err := client.PhoneNumber(ctx, phoneCode, openID); err != nil {
		t.Fatal(err)
	}
	if got := tokenRequests.Load(); got != 2 {
		t.Fatalf("token requests after expiry = %d, want 2", got)
	}
}

func TestPhoneNumberRefreshesRejectedAccessToken(t *testing.T) {
	var tokenRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case stableTokenPath:
			fmt.Fprintf(w, `{"access_token":"token-%d","expires_in":7200}`, tokenRequests.Add(1))
		case phoneNumberPath:
			switch r.URL.Query().Get("access_token") {
			case "token-1":
				io.WriteString(w, `{"errcode":42001}`)
			case "token-2":
				io.WriteString(w, `{"phone_info":{"purePhoneNumber":"13800001234","watermark":{"appid":"test-app"}}}`)
			default:
				t.Error("unexpected access token")
				http.NotFound(w, r)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	client := New("test-app", "secret")
	client.baseURL = server.URL
	if got, err := client.PhoneNumber(t.Context(), "code", "openid"); err != nil || got != "13800001234" {
		t.Fatalf("PhoneNumber = %q, %v", got, err)
	}
	if got := tokenRequests.Load(); got != 2 {
		t.Fatalf("token requests = %d, want 2", got)
	}
}

func TestClientRejectsInvalidCredentialAndMismatchedWatermark(t *testing.T) {
	client := New("test-app", "secret")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case sessionPath:
			io.WriteString(w, `{"errcode":40029,"errmsg":"upstream echo"}`)
		case stableTokenPath:
			io.WriteString(w, `{"access_token":"token","expires_in":7200}`)
		case phoneNumberPath:
			if r.URL.Query().Get("access_token") != "token" {
				t.Error("incorrect access token")
			}
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode phone number request: %v", err)
			}
			if payload["code"] == "used-code" {
				io.WriteString(w, `{"errcode":40163,"errmsg":"upstream echo"}`)
				return
			}
			io.WriteString(w, `{"phone_info":{"purePhoneNumber":"13800001234","watermark":{"appid":"other-app"}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	client.baseURL = server.URL
	if _, err := client.OpenID(t.Context(), "bad-code"); !errors.Is(err, auth.ErrWeChatCodeInvalid) {
		t.Fatalf("OpenID error = %v, want invalid code", err)
	}
	if _, err := client.PhoneNumber(t.Context(), "used-code", "openid"); !errors.Is(err, auth.ErrWeChatCodeInvalid) {
		t.Fatalf("PhoneNumber error = %v, want invalid code", err)
	}
	if got, err := client.PhoneNumber(t.Context(), "another-code", "openid"); err == nil || got != "" {
		t.Fatalf("PhoneNumber = %q, %v, want watermark error", got, err)
	}
}

func TestOpenIDDoesNotFollowRedirectOrExposeRequestSecrets(t *testing.T) {
	const appSecret = "redirect-secret"
	const loginCode = "redirect-login-code"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != sessionPath {
			t.Error("client followed redirect")
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Location", "/redirected?"+r.URL.RawQuery)
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(server.Close)
	client := New("test-app", appSecret)
	client.baseURL = server.URL
	if _, err := client.OpenID(t.Context(), loginCode); err == nil || strings.Contains(err.Error(), appSecret) || strings.Contains(err.Error(), loginCode) {
		t.Fatalf("OpenID error = %v, want sanitized redirect error", err)
	}
	client.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("failed: %s", r.URL)
	})
	if _, err := client.OpenID(context.Background(), loginCode); err == nil || strings.Contains(err.Error(), appSecret) || strings.Contains(err.Error(), loginCode) {
		t.Fatalf("OpenID error = %v, want sanitized transport error", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
