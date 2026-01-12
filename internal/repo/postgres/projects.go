package postgres

import (
	"context"
	"errors"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ProjectRepo struct {
	pool *pgxpool.Pool
}

func (r *ProjectRepo) ListByOwner(ctx context.Context, ownerUserID string) ([]service.Project, error) {
	const q = `
SELECT id, name, aspect_ratio::text, coalesce(style_code, ''), created_at, updated_at
FROM projects
WHERE owner_user_id = $1
  AND deleted_at IS NULL
ORDER BY updated_at DESC
`
	rows, err := r.pool.Query(ctx, q, ownerUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []service.Project
	for rows.Next() {
		var p service.Project
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&p.ID, &p.Name, &p.AspectRatio, &p.StyleCode, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		p.CreatedAt = createdAt
		p.UpdatedAt = updatedAt
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *ProjectRepo) Create(ctx context.Context, ownerUserID string, name string, aspectRatio string, styleCode string) (service.Project, error) {
	const q = `
INSERT INTO projects (owner_user_id, name, aspect_ratio, style_code)
VALUES ($1, $2, $3::project_aspect_ratio, nullif($4, ''))
RETURNING id, name, aspect_ratio::text, coalesce(style_code, ''), created_at, updated_at
`
	var p service.Project
	var createdAt, updatedAt time.Time
	if err := r.pool.QueryRow(ctx, q, ownerUserID, name, aspectRatio, styleCode).Scan(
		&p.ID, &p.Name, &p.AspectRatio, &p.StyleCode, &createdAt, &updatedAt,
	); err != nil {
		return service.Project{}, err
	}
	p.CreatedAt = createdAt
	p.UpdatedAt = updatedAt
	return p, nil
}

func (r *ProjectRepo) GetByIDAndOwner(ctx context.Context, ownerUserID string, projectID string) (service.Project, bool, error) {
	const q = `
SELECT id, name, aspect_ratio::text, coalesce(style_code, ''), created_at, updated_at
FROM projects
WHERE owner_user_id = $1
  AND id = $2
  AND deleted_at IS NULL
`
	var p service.Project
	var createdAt, updatedAt time.Time
	err := r.pool.QueryRow(ctx, q, ownerUserID, projectID).Scan(
		&p.ID, &p.Name, &p.AspectRatio, &p.StyleCode, &createdAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Project{}, false, nil
		}
		return service.Project{}, false, err
	}
	p.CreatedAt = createdAt
	p.UpdatedAt = updatedAt
	return p, true, nil
}

func (r *ProjectRepo) Update(ctx context.Context, ownerUserID string, projectID string, name *string, aspectRatio *string, styleCode *string) (service.Project, bool, error) {
	const q = `
UPDATE projects
SET
  name = COALESCE($3::text, name),
  aspect_ratio = COALESCE($4::project_aspect_ratio, aspect_ratio),
  style_code = CASE WHEN $5::text IS NULL THEN style_code ELSE NULLIF($5::text, '') END,
  updated_at = now()
WHERE owner_user_id = $1
  AND id = $2
  AND deleted_at IS NULL
RETURNING id, name, aspect_ratio::text, coalesce(style_code, ''), created_at, updated_at
`
	var p service.Project
	var createdAt, updatedAt time.Time
	err := r.pool.QueryRow(ctx, q, ownerUserID, projectID, name, aspectRatio, styleCode).Scan(
		&p.ID, &p.Name, &p.AspectRatio, &p.StyleCode, &createdAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Project{}, false, nil
		}
		return service.Project{}, false, err
	}
	p.CreatedAt = createdAt
	p.UpdatedAt = updatedAt
	return p, true, nil
}

func (r *ProjectRepo) SoftDelete(ctx context.Context, ownerUserID string, projectID string) (bool, error) {
	const q = `
UPDATE projects
SET deleted_at = now(), updated_at = now()
WHERE owner_user_id = $1
  AND id = $2
  AND deleted_at IS NULL
RETURNING id
`
	var id string
	if err := r.pool.QueryRow(ctx, q, ownerUserID, projectID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
