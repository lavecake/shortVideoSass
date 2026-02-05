package postgres

import (
	"context"
	"errors"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ModelRepo struct {
	pool *pgxpool.Pool
}

func (r *ModelRepo) GetByID(ctx context.Context, id string) (service.Model, bool, error) {
	// IMPORTANT: do NOT select models.token (API secret).
	const q = `
SELECT id::text, type::text, provider, code, display_name, is_active, created_at
FROM models
WHERE id = $1::uuid
`
	var m service.Model
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, q, id).Scan(
		&m.ID,
		&m.Type,
		&m.Provider,
		&m.Code,
		&m.DisplayName,
		&m.IsActive,
		&createdAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Model{}, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Model{}, false, errors.New("invalid model_id")
		}
		return service.Model{}, false, err
	}
	m.CreatedAt = createdAt
	return m, true, nil
}

func (r *ModelRepo) ListActive(ctx context.Context) ([]service.Model, error) {
	// IMPORTANT: do NOT select models.token (API secret).
	const q = `
SELECT id, type::text, provider, code, display_name, is_active, created_at
FROM models
WHERE is_active = true
ORDER BY type, provider, code
`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]service.Model, 0, 16)
	for rows.Next() {
		var m service.Model
		var createdAt time.Time
		if err := rows.Scan(
			&m.ID,
			&m.Type,
			&m.Provider,
			&m.Code,
			&m.DisplayName,
			&m.IsActive,
			&createdAt,
		); err != nil {
			return nil, err
		}
		m.CreatedAt = createdAt
		out = append(out, m)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	return out, nil
}
