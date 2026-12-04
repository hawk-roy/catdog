package postgres

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/avatar"
)

func TestPostgresAccountProfile(t *testing.T) {
	ctx, _, handler := petIntegrationHandler(t)
	const profilePath = "/v1/account/profile"
	const loginPath = "/v1/auth/wechat"
	login := readLogin(t, testPost(ctx, handler, loginPath, `{"loginCode":"first","agreementVersion":"v1","privacyVersion":"v1"}`, ""))
	token := login.AccessToken

	send := func(method, path, token, contentType string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, method, path, bytes.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	updateNickname := func(nickname string) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]string{"nickname": nickname})
		if err != nil {
			t.Fatal(err)
		}
		return send(http.MethodPost, profilePath, token, "application/json", body)
	}
	upload := func(nickname string, data []byte) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("avatar", "photo.dat")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := form.WriteField("nickname", nickname); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		return send(http.MethodPost, profilePath, token, form.FormDataContentType(), body.Bytes())
	}
	assertUser := func(res *httptest.ResponseRecorder, nickname string, uploaded bool) {
		t.Helper()
		var user auth.User
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &user) != nil ||
			user.UserID != login.User.UserID || user.Nickname != nickname {
			t.Fatalf("invalid profile response: %d %s", res.Code, res.Body)
		}
		if uploaded && (user.AvatarURL == nil || *user.AvatarURL != auth.AccountAvatarPath) ||
			!uploaded && user.AvatarURL != nil {
			t.Fatalf("unexpected avatar in profile: %s", res.Body)
		}
	}
	readAvatar := func(token string) *httptest.ResponseRecorder {
		return send(http.MethodGet, auth.AccountAvatarPath, token, "", nil)
	}

	assertPetError(t, send(http.MethodPost, profilePath, "", "application/json", []byte(`{"nickname":"小猫"}`)), 401, "UNAUTHENTICATED")
	assertPetError(t, readAvatar(token), 404, "NOT_FOUND")
	assertPetError(t, updateNickname(strings.Repeat("猫", 25)), 400, "VALIDATION_ERROR")
	assertPetError(t, updateNickname("小\n猫"), 400, "VALIDATION_ERROR")
	assertUser(updateNickname("  豆豆的家长  "), "豆豆的家长", false)
	assertPetError(t, upload("不应被保存", []byte("not an image")), 400, "INVALID_AVATAR")
	assertPetError(t, upload("不应被保存", make([]byte, avatar.MaxBytes+1)), 413, "AVATAR_TOO_LARGE")
	returning := readLogin(t, testPost(ctx, handler, loginPath, `{"loginCode":"second"}`, ""))
	if returning.User.Nickname != "豆豆的家长" || returning.User.AvatarURL != nil {
		t.Fatal("failed upload modified the profile")
	}

	photo := image.NewRGBA(image.Rect(0, 0, 16, 16))
	photo.Set(3, 3, color.RGBA{R: 255, A: 255})
	var raw bytes.Buffer
	if err := png.Encode(&raw, photo); err != nil {
		t.Fatal(err)
	}
	assertUser(upload("豆豆的家长", raw.Bytes()), "豆豆的家长", true)
	download := readAvatar(token)
	if download.Code != http.StatusOK || download.Header().Get("Content-Type") != "image/png" ||
		download.Header().Get("Cache-Control") != "private, no-store" || len(download.Body.Bytes()) == 0 {
		t.Fatalf("invalid avatar response: %d %v", download.Code, download.Header())
	}
	assertPetError(t, readAvatar("bob"), 404, "NOT_FOUND")
	assertPetError(t, readAvatar(""), 401, "UNAUTHENTICATED")

	assertUser(updateNickname("团子的家长"), "团子的家长", true)
	returning = readLogin(t, testPost(ctx, handler, loginPath, `{"loginCode":"third"}`, ""))
	if returning.User.UserID != login.User.UserID || returning.User.Nickname != "团子的家长" ||
		returning.User.AvatarURL == nil || *returning.User.AvatarURL != auth.AccountAvatarPath {
		t.Fatal("relogin did not return the saved nickname and avatar reference")
	}
	if refreshed := readAvatar(returning.AccessToken); refreshed.Code != http.StatusOK ||
		!bytes.Equal(download.Body.Bytes(), refreshed.Body.Bytes()) {
		t.Fatal("saving only a nickname modified the stored avatar")
	}
}
