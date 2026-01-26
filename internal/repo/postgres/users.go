package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
SELECT
  u.id,
  u.phone_e164,
  coalesce(u.nickname, ''),
  u.avatar_asset_id::text,
  coalesce(a.url, a.storage_key) AS avatar_url,
  u.credits_balance,
  u.created_at
FROM users u
LEFT JOIN assets a ON a.id = u.avatar_asset_id
WHERE u.id = $1
`
	var u service.User
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, q, userID).Scan(&u.ID, &u.Phone, &u.Nickname, &u.AvatarAssetID, &u.AvatarURL, &u.CreditsBalance, &createdAt); err != nil {
		return service.User{}, err
	}
	u.CreatedAt = createdAt
	return u, nil
}

func (r *UserRepo) UpdateProfile(ctx context.Context, userID string, nickname *string, avatarAssetID *string) (service.User, error) {
	if avatarAssetID != nil {
		v := strings.TrimSpace(*avatarAssetID)
		*avatarAssetID = v
	}
	if avatarAssetID != nil && *avatarAssetID != "" && strings.HasPrefix(*avatarAssetID, "https://") {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return service.User{}, err
		}
		defer tx.Rollback(ctx)

		id, err := getOrCreateUserAvatarAssetID(ctx, tx, userID, *avatarAssetID)
		if err != nil {
			return service.User{}, err
		}
		avatarAssetID = &id

		u, err := updateUserProfileTx(ctx, tx, userID, nickname, avatarAssetID)
		if err != nil {
			return service.User{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return service.User{}, err
		}
		return u, nil
	}
	return updateUserProfileTx(ctx, r.pool, userID, nickname, avatarAssetID)
}

type userProfileUpdater interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func updateUserProfileTx(ctx context.Context, querier userProfileUpdater, userID string, nickname *string, avatarAssetID *string) (service.User, error) {
	const sql = `
UPDATE users
SET
  nickname = COALESCE($2::text, nickname),
  avatar_asset_id = CASE
    WHEN $3::text IS NULL THEN avatar_asset_id
    WHEN $3::text = '' THEN NULL::uuid
    ELSE $3::uuid
  END
WHERE id = $1
RETURNING
  id,
  phone_e164,
  coalesce(nickname, ''),
  avatar_asset_id::text,
  (SELECT coalesce(a.url, a.storage_key) FROM assets a WHERE a.id = avatar_asset_id) AS avatar_url,
  created_at
`
	var u service.User
	var createdAt time.Time
	if err := querier.QueryRow(ctx, sql, userID, nickname, avatarAssetID).Scan(&u.ID, &u.Phone, &u.Nickname, &u.AvatarAssetID, &u.AvatarURL, &createdAt); err != nil {
		return service.User{}, err
	}
	u.CreatedAt = createdAt
	return u, nil
}

func (r *UserRepo) ListCreditLedger(ctx context.Context, userID string, kind *string, limit *int32, offset *int32) ([]service.CreditLedgerEntry, error) {
	var sb strings.Builder
	sb.WriteString(`
SELECT
  cl.id::text,
  cl.kind,
  cl.spend_type_code,
  cl.delta_credits,
  cl.memo,
  cl.metadata,
  cl.created_at
FROM credit_ledger cl
WHERE cl.user_id = $1::uuid
`)

	args := []any{userID}
	if kind != nil {
		args = append(args, *kind)
		sb.WriteString(fmt.Sprintf(" AND cl.kind = $%d", len(args)))
	}
	sb.WriteString(`
ORDER BY cl.created_at DESC, cl.id DESC
`)

	if limit != nil {
		args = append(args, *limit)
		sb.WriteString(fmt.Sprintf(" LIMIT $%d", len(args)))
	}
	if offset != nil {
		args = append(args, *offset)
		sb.WriteString(fmt.Sprintf(" OFFSET $%d", len(args)))
	}

	rows, err := r.pool.Query(ctx, sb.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]service.CreditLedgerEntry, 0, 16)
	for rows.Next() {
		var e service.CreditLedgerEntry
		var meta json.RawMessage
		var createdAt time.Time
		if err := rows.Scan(
			&e.ID,
			&e.Kind,
			&e.SpendTypeCode,
			&e.DeltaCredits,
			&e.Memo,
			&meta,
			&createdAt,
		); err != nil {
			return nil, err
		}
		e.Metadata = meta
		e.CreatedAt = createdAt
		out = append(out, e)
	}
	return out, rows.Err()
}

func getOrCreateUserAvatarAssetID(ctx context.Context, tx pgx.Tx, ownerUserID string, avatarURL string) (string, error) {
	const qGet = `
SELECT id::text, kind::text
FROM assets
WHERE storage_key = $1
`
	var id string
	var kind string
	if err := tx.QueryRow(ctx, qGet, avatarURL).Scan(&id, &kind); err == nil {
		if kind != "user_avatar" {
			return "", fmt.Errorf("avatar_asset_id is already used by asset kind %q", kind)
		}
		return id, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	const qInsert = `
INSERT INTO assets (owner_user_id, kind, storage_key, url)
VALUES ($1::uuid, 'user_avatar'::asset_kind, $2, $2)
RETURNING id::text
`
	if err := tx.QueryRow(ctx, qInsert, ownerUserID, avatarURL).Scan(&id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if err := tx.QueryRow(ctx, qGet, avatarURL).Scan(&id, &kind); err != nil {
				return "", err
			}
			if kind != "user_avatar" {
				return "", fmt.Errorf("avatar_asset_id is already used by asset kind %q", kind)
			}
			return id, nil
		}
		return "", err
	}
	return id, nil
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
