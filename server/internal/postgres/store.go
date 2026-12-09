package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/hawk-roy/catdog/server/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/001_auth.sql
var authMigration string

//go:embed migrations/002_optional_phone.sql
var optionalPhoneMigration string

//go:embed migrations/003_pets.sql
var petsMigration string

//go:embed migrations/004_pet_avatars.sql
var petAvatarsMigration string

//go:embed migrations/005_device_binding_history.sql
var deviceBindingHistoryMigration string

//go:embed migrations/006_account_avatars.sql
var accountAvatarsMigration string

//go:embed migrations/007_tracker_latest_reports.sql
var trackerReportsMigration string

//go:embed migrations/008_tracker_emergency_mode.sql
var trackerEmergencyModeMigration string

//go:embed migrations/009_tracker_history.sql
var trackerHistoryMigration string

//go:embed migrations/010_pet_geofences.sql
var petGeofencesMigration string

//go:embed migrations/011_pet_location_shares.sql
var petLocationSharesMigration string

const (
	schemaLock             int64 = 0x434154444f47
	createMigrationHistory       = `CREATE TABLE IF NOT EXISTS schema_migrations (
		version integer PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`
	accountColumns   = `user_id, nickname, avatar_url, phone_masked, agreement_version, privacy_version`
	selectAccountSQL = `SELECT ` + accountColumns + ` FROM users WHERE app_id = $1 AND open_id = $2`
)

type Store struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("configure PostgreSQL: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Migrate(ctx context.Context) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, schemaLock); err != nil {
			return fmt.Errorf("lock schema migrations: %w", err)
		}
		if _, err := tx.Exec(ctx, createMigrationHistory); err != nil {
			return fmt.Errorf("create migration history: %w", err)
		}
		migrations := [...]struct {
			version int
			sql     string
		}{
			{1, authMigration},
			{2, optionalPhoneMigration},
			{3, petsMigration},
			{4, petAvatarsMigration},
			{5, deviceBindingHistoryMigration},
			{6, accountAvatarsMigration},
			{7, trackerReportsMigration},
			{8, trackerEmergencyModeMigration},
			{9, trackerHistoryMigration},
			{10, petGeofencesMigration},
			{11, petLocationSharesMigration},
		}
		for _, migration := range migrations {
			var applied bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, migration.version).Scan(&applied); err != nil {
				return fmt.Errorf("read migration %d status: %w", migration.version, err)
			}
			if applied {
				continue
			}
			if _, err := tx.Exec(ctx, migration.sql); err != nil {
				return fmt.Errorf("apply migration %d: %w", migration.version, err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, migration.version); err != nil {
				return fmt.Errorf("record migration %d: %w", migration.version, err)
			}
		}
		return nil
	})
}

func (s *Store) FindAccount(ctx context.Context, appID, openID string) (auth.Account, error) {
	return scanAccount(s.pool.QueryRow(ctx, selectAccountSQL, appID, openID))
}

func (s *Store) StartSession(ctx context.Context, login auth.Login, session auth.Session) (auth.Account, error) {
	var account auth.Account
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if login.NewUserID != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO users (user_id, app_id, open_id, phone_masked, agreement_version, privacy_version, consented_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (app_id, open_id) DO NOTHING`,
				login.NewUserID, login.AppID, login.OpenID, login.PhoneMasked, login.AgreementVersion, login.PrivacyVersion, session.IssuedAt); err != nil {
				return fmt.Errorf("create account: %w", err)
			}
		}
		if login.AgreementVersion != "" && login.PrivacyVersion != "" {
			if _, err := tx.Exec(ctx, `UPDATE users
				SET agreement_version = $3, privacy_version = $4, consented_at = $5
				WHERE app_id = $1 AND open_id = $2 AND consented_at <= $5
				AND (agreement_version, privacy_version) IS DISTINCT FROM ($3, $4)`,
				login.AppID, login.OpenID, login.AgreementVersion, login.PrivacyVersion, session.IssuedAt); err != nil {
				return fmt.Errorf("update account consent: %w", err)
			}
		}
		var err error
		account, err = scanAccount(tx.QueryRow(ctx, selectAccountSQL, login.AppID, login.OpenID))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_sessions (token_hash, user_id, issued_at, expires_at) VALUES ($1, $2, $3, $4)`,
			session.TokenHash[:], account.UserID, session.IssuedAt, session.ExpiresAt); err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		return nil
	})
	if err != nil {
		return auth.Account{}, err
	}
	return account, nil
}

func (s *Store) RevokeSession(ctx context.Context, tokenHash [32]byte, now time.Time) error {
	result, err := s.pool.Exec(ctx, `UPDATE user_sessions SET revoked_at = $2
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > $2`, tokenHash[:], now)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	if result.RowsAffected() == 0 {
		return auth.ErrUnauthenticated
	}
	return nil
}

func (s *Store) SessionUser(ctx context.Context, tokenHash [32]byte, now time.Time) (string, error) {
	var userID string
	err := s.pool.QueryRow(ctx, `SELECT user_id FROM user_sessions
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > $2`, tokenHash[:], now).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", auth.ErrUnauthenticated
	}
	if err != nil {
		return "", fmt.Errorf("read active session: %w", err)
	}
	return userID, nil
}

func scanAccount(row pgx.Row) (auth.Account, error) {
	var account auth.Account
	err := row.Scan(&account.UserID, &account.Nickname, &account.AvatarURL, &account.PhoneMasked, &account.AgreementVersion, &account.PrivacyVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Account{}, auth.ErrAccountNotFound
	}
	if err != nil {
		return auth.Account{}, fmt.Errorf("read account: %w", err)
	}
	return account, nil
}
