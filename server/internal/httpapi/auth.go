package httpapi

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/hawk-roy/catdog/server/internal/auth"
)

const maxLoginBody = 8 << 10

type authHandler struct {
	service *auth.Service
	logger  *slog.Logger
}

func New(service *auth.Service, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	registerAuth(mux, service, logger)
	return mux
}

func registerAuth(mux *http.ServeMux, service *auth.Service, logger *slog.Logger) {
	handler := authHandler{service: service, logger: logger}
	mux.HandleFunc("POST /v1/auth/wechat", handler.login)
	mux.HandleFunc("POST /v1/auth/logout", handler.logout)
	mux.HandleFunc("POST /v1/account/profile", handler.withAccount(handler.updateProfile))
	mux.HandleFunc("GET "+auth.AccountAvatarPath, handler.withAccount(handler.avatar))
}

func (h authHandler) login(w http.ResponseWriter, r *http.Request) {
	requestID := apiResponseHeaders(w)
	var req auth.LoginRequest
	if !decodeJSON(w, r, maxLoginBody, &req) {
		h.writeError(w, requestID, auth.ErrInvalidRequest)
		return
	}
	result, err := h.service.Login(r.Context(), req)
	if err != nil {
		h.writeError(w, requestID, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h authHandler) logout(w http.ResponseWriter, r *http.Request) {
	requestID := apiResponseHeaders(w)
	if err := h.service.Logout(r.Context(), bearerToken(r)); err != nil {
		h.writeError(w, requestID, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func bearerToken(r *http.Request) string {
	fields := strings.Fields(r.Header.Get("Authorization"))
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return ""
	}
	return fields[1]
}

func decodeJSON(w http.ResponseWriter, r *http.Request, maxBody int64, target any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return false
	}
	return decodeStrictJSON(http.MaxBytesReader(w, r.Body, maxBody), target)
}

func decodeStrictJSON(reader io.Reader, target any) bool {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(json.RawMessage)) == io.EOF
}

func apiResponseHeaders(w http.ResponseWriter) string {
	requestID := "req_" + rand.Text()
	w.Header().Set("X-Request-ID", requestID)
	w.Header().Set("Cache-Control", "no-store")
	return requestID
}

type failure struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"requestId"`
}

func (h authHandler) writeError(w http.ResponseWriter, requestID string, err error) {
	var status int
	var code, message string
	switch {
	case errors.Is(err, auth.ErrInvalidRequest):
		status, code, message = http.StatusBadRequest, "VALIDATION_ERROR", "Invalid login request"
	case errors.Is(err, auth.ErrConsentRequired):
		status, code, message = http.StatusBadRequest, "CONSENT_REQUIRED", "Current agreement and privacy consent is required"
	case errors.Is(err, auth.ErrWeChatCodeInvalid):
		status, code, message = http.StatusUnauthorized, "WECHAT_CODE_INVALID", "Invalid or expired WeChat code"
	case errors.Is(err, auth.ErrUnauthenticated):
		writeUnauthenticated(w, requestID)
		return
	default:
		status, code, message = http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE", "Authentication is temporarily unavailable"
		h.logger.Error("authentication failed", "requestId", requestID, "errorType", fmt.Sprintf("%T", err))
	}
	writeFailure(w, status, code, message, requestID)
}

func writeUnauthenticated(w http.ResponseWriter, requestID string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="catdog"`)
	writeFailure(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Invalid or expired session", requestID)
}

func writeFailure(w http.ResponseWriter, status int, code, message, requestID string) {
	writeJSON(w, status, struct {
		Error failure `json:"error"`
	}{Error: failure{Code: code, Message: message, RequestID: requestID}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
