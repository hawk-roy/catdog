package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/hawk-roy/catdog/server/internal/avatar"
	"github.com/jackc/pgx/v5"
)

func (s *Store) UpdateProfile(ctx context.Context, userID, nickname string, photo *avatar.Image) (auth.Account, error) {
	var account auth.Account
	var avatarURL *string
	if photo != nil {
		path := auth.AccountAvatarPath
		avatarURL = &path
	}

	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		var err error
		account, err = scanAccount(tx.QueryRow(ctx, `UPDATE users
			SET nickname = $2, avatar_url = COALESCE($3, avatar_url)
			WHERE user_id = $1 RETURNING `+accountColumns, userID, nickname, avatarURL))
		if errors.Is(err, auth.ErrAccountNotFound) {
			return auth.ErrUnauthenticated
		}
		if err != nil {
			return err
		}
		if photo == nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO account_avatars (user_id, content_type, image_data)
			VALUES ($1, $2, $3) ON CONFLICT (user_id) DO UPDATE
			SET content_type = EXCLUDED.content_type, image_data = EXCLUDED.image_data`,
			userID, photo.ContentType, photo.Data); err != nil {
			return fmt.Errorf("save account avatar: %w", err)
		}
		return nil
	})
	if err != nil {
		return auth.Account{}, err
	}
	return account, nil
}

func (s *Store) AccountAvatar(ctx context.Context, userID string) (avatar.Image, error) {
	var photo avatar.Image
	err := s.pool.QueryRow(ctx, `SELECT content_type, image_data FROM account_avatars WHERE user_id = $1`,
		userID).Scan(&photo.ContentType, &photo.Data)
	if errors.Is(err, pgx.ErrNoRows) {
		return avatar.Image{}, auth.ErrAvatarNotFound
	}
	if err != nil {
		return avatar.Image{}, fmt.Errorf("read account avatar: %w", err)
	}
	return photo, nil
}
