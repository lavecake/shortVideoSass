package postgres

import (
	"context"
	"errors"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepo struct {
	pool *pgxpool.Pool
}

func (r *UserRepo) GetOrCreateByPhone(ctx context.Context, phoneE164 string) (service.User, error) {
	// PostgreSQL 15+ supports MERGE, but INSERT...ON CONFLICT is enough here.
	const q = `
INSERT INTO users (phone_e164)
VALUES ($1)
ON CONFLICT (phone_e164) DO UPDATE SET phone_e164 = EXCLUDED.phone_e164
RETURNING id, phone_e164
`
	var u service.User
	if err := r.pool.QueryRow(ctx, q, phoneE164).Scan(&u.ID, &u.Phone); err != nil {
		return service.User{}, err
	}
	return u, nil
}

func (r *UserRepo) GetByID(ctx context.Context, userID string) (service.User, error) {
	const q = `
SELECT id, phone_e164, coalesce(nickname, ''), avatar_asset_id::text, created_at
FROM users
WHERE id = $1
`
	var u service.User
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, q, userID).Scan(&u.ID, &u.Phone, &u.Nickname, &u.AvatarAssetID, &createdAt); err != nil {
		return service.User{}, err
	}
	u.CreatedAt = createdAt
	return u, nil
}

func (r *UserRepo) UpdateProfile(ctx context.Context, userID string, nickname *string, avatarAssetID *string) (service.User, error) {
	const q = `
UPDATE users
SET
  nickname = COALESCE($2::text, nickname),
  avatar_asset_id = CASE
    WHEN $3::text IS NULL THEN avatar_asset_id
    WHEN $3::text = '' THEN NULL::uuid
    ELSE $3::uuid
  END
WHERE id = $1
RETURNING id, phone_e164, coalesce(nickname, ''), avatar_asset_id::text, created_at
`
	var u service.User
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, q, userID, nickname, avatarAssetID).Scan(&u.ID, &u.Phone, &u.Nickname, &u.AvatarAssetID, &createdAt); err != nil {
		return service.User{}, err
	}
	u.CreatedAt = createdAt
	return u, nil
}

func (r *UserRepo) SetPasswordHash(ctx context.Context, userID string, passwordHash string) error {
	const q = `
UPDATE users
SET password_hash = $2
WHERE id = $1
`
	_, err := r.pool.Exec(ctx, q, userID, passwordHash)
	return err
}

func (r *UserRepo) GetPasswordHashByPhone(ctx context.Context, phoneE164 string) (userID string, passwordHash string, ok bool, err error) {
	const q = `
SELECT id, coalesce(password_hash, '')
FROM users
WHERE phone_e164 = $1
`
	if err := r.pool.QueryRow(ctx, q, phoneE164).Scan(&userID, &passwordHash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", false, nil
		}
		return "", "", false, err
	}
	return userID, passwordHash, true, nil
}
