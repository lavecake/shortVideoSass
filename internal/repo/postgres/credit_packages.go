package postgres

import (
	"context"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

type CreditPackageRepo struct {
	pool *pgxpool.Pool
}

func (r *CreditPackageRepo) ListActive(ctx context.Context) ([]service.CreditPackage, error) {
	const q = `
SELECT id, credits, price_yuan, sort_index, is_active, created_at, updated_at
FROM credit_packages
WHERE is_active = true
ORDER BY sort_index ASC, credits ASC
`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]service.CreditPackage, 0, 16)
	for rows.Next() {
		var p service.CreditPackage
		var createdAt time.Time
		var updatedAt time.Time
		if err := rows.Scan(
			&p.ID,
			&p.Credits,
			&p.PriceYuan,
			&p.SortIndex,
			&p.IsActive,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, err
		}
		p.CreatedAt = createdAt
		p.UpdatedAt = updatedAt
		out = append(out, p)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	return out, nil
}

