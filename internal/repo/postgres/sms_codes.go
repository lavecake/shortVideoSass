package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SMSCodeRepo struct {
	pool *pgxpool.Pool
}

func (r *SMSCodeRepo) Create(ctx context.Context, phoneE164 string, codeHash string, expiresAt time.Time) error {
	const q = `
INSERT INTO auth_sms_codes (phone_e164, purpose, code_hash, expires_at)
VALUES ($1, 'login', $2, $3)
`
	_, err := r.pool.Exec(ctx, q, phoneE164, codeHash, expiresAt)
	return err
}

func (r *SMSCodeRepo) ConsumeIfValid(ctx context.Context, phoneE164 string, codeHash string, now time.Time) (bool, error) {
	const q = `
WITH candidate AS (
  SELECT id
  FROM auth_sms_codes
  WHERE phone_e164 = $1
    AND purpose = 'login'
    AND code_hash = $2
    AND consumed_at IS NULL
    AND expires_at > $3
  ORDER BY created_at DESC
  LIMIT 1
)
UPDATE auth_sms_codes
SET consumed_at = $3
WHERE id IN (SELECT id FROM candidate)
RETURNING id
`
	var id string
	err := r.pool.QueryRow(ctx, q, phoneE164, codeHash, now).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
