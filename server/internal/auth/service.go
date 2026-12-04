package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hawk-roy/catdog/server/internal/avatar"
)

var (
	ErrInvalidRequest    = errors.New("invalid login request")
	ErrConsentRequired   = errors.New("current consent required")
	ErrWeChatCodeInvalid = errors.New("invalid WeChat code")
	ErrAccountNotFound   = errors.New("account not found")
	ErrUnauthenticated   = errors.New("invalid session")
)

const sessionLifetime = time.Hour

type Account struct {
	UserID, Nickname                 string
	AvatarURL                        *string
	PhoneMasked                      *string
	AgreementVersion, PrivacyVersion string
}

type Login struct {
	AppID, OpenID, NewUserID         string
	PhoneMasked                      *string
	AgreementVersion, PrivacyVersion string
}

type Session struct {
	TokenHash           [32]byte
	IssuedAt, ExpiresAt time.Time
}

type Store interface {
	FindAccount(ctx context.Context, appID, openID string) (Account, error)
	StartSession(ctx context.Context, login Login, session Session) (Account, error)
	RevokeSession(ctx context.Context, tokenHash [32]byte, now time.Time) error
	SessionUser(ctx context.Context, tokenHash [32]byte, now time.Time) (string, error)
	UpdateProfile(ctx context.Context, userID, nickname string, photo *avatar.Image) (Account, error)
	AccountAvatar(ctx context.Context, userID string) (avatar.Image, error)
}

type WeChat interface {
	OpenID(ctx context.Context, loginCode string) (string, error)
	PhoneNumber(ctx context.Context, code, openID string) (string, error)
}

type LoginRequest struct {
	LoginCode        string `json:"loginCode"`
	PhoneCode        string `json:"phoneCode"`
	AgreementVersion string `json:"agreementVersion"`
	PrivacyVersion   string `json:"privacyVersion"`
}

type User struct {
	UserID      string  `json:"userId"`
	Nickname    string  `json:"nickname"`
	AvatarURL   *string `json:"avatarUrl"`
	PhoneMasked *string `json:"phoneMasked"`
}

func (account Account) user() User {
	return User{
		UserID: account.UserID, Nickname: account.Nickname,
		AvatarURL: account.AvatarURL, PhoneMasked: account.PhoneMasked,
	}
}

type LoginResponse struct {
	AccessToken string `json:"accessToken"`
	ExpiresIn   int    `json:"expiresIn"`
	User        User   `json:"user"`
}

type Service struct {
	store            Store
	wechat           WeChat
	appID            string
	agreementVersion string
	privacyVersion   string
	now              func() time.Time
}

func New(store Store, wechat WeChat, appID, agreementVersion, privacyVersion string) *Service {
	return &Service{
		store: store, wechat: wechat, appID: appID,
		agreementVersion: agreementVersion, privacyVersion: privacyVersion,
		now: time.Now,
	}
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (LoginResponse, error) {
	if strings.TrimSpace(req.LoginCode) == "" {
		return LoginResponse{}, ErrInvalidRequest
	}
	openid, err := s.wechat.OpenID(ctx, req.LoginCode)
	if err != nil {
		return LoginResponse{}, err
	}
	account, err := s.store.FindAccount(ctx, s.appID, openid)
	firstLogin := errors.Is(err, ErrAccountNotFound)
	if err != nil && !firstLogin {
		return LoginResponse{}, err
	}
	login := Login{AppID: s.appID, OpenID: openid}
	if firstLogin || account.AgreementVersion != s.agreementVersion || account.PrivacyVersion != s.privacyVersion {
		if req.AgreementVersion != s.agreementVersion || req.PrivacyVersion != s.privacyVersion {
			return LoginResponse{}, ErrConsentRequired
		}
		login.AgreementVersion = req.AgreementVersion
		login.PrivacyVersion = req.PrivacyVersion
	}
	if firstLogin {
		login.NewUserID = "u_" + rand.Text()
		if strings.TrimSpace(req.PhoneCode) != "" {
			phone, err := s.wechat.PhoneNumber(ctx, req.PhoneCode, openid)
			if err != nil {
				return LoginResponse{}, err
			}
			masked, err := maskPhone(phone)
			if err != nil {
				return LoginResponse{}, err
			}
			login.PhoneMasked = &masked
		}
	}

	token := rand.Text()
	now := s.now().UTC()
	account, err = s.store.StartSession(ctx, login, Session{
		TokenHash: sha256.Sum256([]byte(token)), IssuedAt: now, ExpiresAt: now.Add(sessionLifetime),
	})
	if err != nil {
		return LoginResponse{}, err
	}
	return LoginResponse{
		AccessToken: token,
		ExpiresIn:   int(sessionLifetime / time.Second),
		User:        account.user(),
	}, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return ErrUnauthenticated
	}
	return s.store.RevokeSession(ctx, sha256.Sum256([]byte(token)), s.now().UTC())
}

func (s *Service) Authenticate(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", ErrUnauthenticated
	}
	return s.store.SessionUser(ctx, sha256.Sum256([]byte(token)), s.now().UTC())
}

func maskPhone(phone string) (string, error) {
	if len(phone) < 4 || len(phone) > 15 {
		return "", fmt.Errorf("unexpected WeChat phone number length")
	}
	for _, digit := range phone {
		if digit < '0' || digit > '9' {
			return "", fmt.Errorf("unexpected WeChat phone number format")
		}
	}
	if len(phone) < 8 {
		return strings.Repeat("*", len(phone)-2) + phone[len(phone)-2:], nil
	}
	return phone[:3] + strings.Repeat("*", len(phone)-7) + phone[len(phone)-4:], nil
}
