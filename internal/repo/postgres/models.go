package postgres

import (
	"context"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ModelRepo struct {
	pool *pgxpool.Pool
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
