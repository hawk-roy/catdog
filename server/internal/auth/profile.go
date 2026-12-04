package auth

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hawk-roy/catdog/server/internal/avatar"
)

const AccountAvatarPath = "/v1/account/avatar"

var (
	ErrInvalidProfile = errors.New("invalid account profile")
	ErrAvatarNotFound = errors.New("account avatar not found")
)

type ProfileUpdate struct {
	Nickname     string `json:"nickname"`
	AvatarUpload []byte `json:"-"`
}

func (s *Service) UpdateProfile(ctx context.Context, userID string, request ProfileUpdate) (User, error) {
	nickname := strings.TrimSpace(request.Nickname)
	if nickname == "" || !utf8.ValidString(nickname) || utf8.RuneCountInString(nickname) > 24 ||
		strings.ContainsFunc(nickname, unicode.IsControl) {
		return User{}, ErrInvalidProfile
	}

	var photo *avatar.Image
	if request.AvatarUpload != nil {
		prepared, err := avatar.Prepare(request.AvatarUpload)
		if err != nil {
			return User{}, err
		}
		photo = &prepared
	}

	account, err := s.store.UpdateProfile(ctx, userID, nickname, photo)
	if err != nil {
		return User{}, err
	}
	return account.user(), nil
}

func (s *Service) AccountAvatar(ctx context.Context, userID string) (avatar.Image, error) {
	return s.store.AccountAvatar(ctx, userID)
}
