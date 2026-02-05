package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EpisodeRepo struct {
	pool *pgxpool.Pool
}

func (r *EpisodeRepo) ListByProject(ctx context.Context, requesterUserID string, projectID string, limit *int32, offset *int32) ([]service.Episode, bool, error) {
	const qCheck = `
SELECT 1
FROM projects p
WHERE p.id = $2
  AND p.deleted_at IS NULL
  AND (
    p.owner_user_id = $1::uuid
    OR EXISTS (
      SELECT 1
      FROM project_members pm
      WHERE pm.project_id = p.id
        AND pm.user_id = $1::uuid
    )
  )
`
	var ok int
	if err := r.pool.QueryRow(ctx, qCheck, requesterUserID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
SELECT e.id::text, e.episode_no, e.title, e.created_at
FROM episodes e
WHERE e.project_id = $1::uuid
ORDER BY e.episode_no ASC, e.created_at ASC
`)

	args := []any{projectID}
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
		return nil, true, err
	}
	defer rows.Close()

	var out []service.Episode
	for rows.Next() {
		var e service.Episode
		var createdAt time.Time
		if err := rows.Scan(&e.ID, &e.EpisodeNo, &e.Title, &createdAt); err != nil {
			return nil, true, err
		}
		e.CreatedAt = createdAt
		out = append(out, e)
	}

	return out, true, rows.Err()
}

func (r *EpisodeRepo) CountByProject(ctx context.Context, requesterUserID string, projectID string) (int64, bool, error) {
	const qCheck = `
SELECT 1
FROM projects p
WHERE p.id = $2
  AND p.deleted_at IS NULL
  AND (
    p.owner_user_id = $1::uuid
    OR EXISTS (
      SELECT 1
      FROM project_members pm
      WHERE pm.project_id = p.id
        AND pm.user_id = $1::uuid
    )
  )
`
	var ok int
	if err := r.pool.QueryRow(ctx, qCheck, requesterUserID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}

	const q = `
SELECT COUNT(1)
FROM episodes e
WHERE e.project_id = $1::uuid
`
	var total int64
	if err := r.pool.QueryRow(ctx, q, projectID).Scan(&total); err != nil {
		return 0, true, err
	}
	return total, true, nil
}

func (r *EpisodeRepo) Delete(ctx context.Context, requesterUserID string, projectID string, episodeID string) (projectOK bool, episodeOK bool, deleted bool, err error) {
	const qProjectOK = `
SELECT 1
FROM projects p
WHERE p.id = $2
  AND p.deleted_at IS NULL
  AND (
    p.owner_user_id = $1::uuid
    OR EXISTS (
      SELECT 1
      FROM project_members pm
      WHERE pm.project_id = p.id
        AND pm.user_id = $1::uuid
        AND pm.role IN ('owner'::project_member_role, 'editor'::project_member_role)
    )
  )
`
	var ok int
	if err := r.pool.QueryRow(ctx, qProjectOK, requesterUserID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, false, false, nil
		}
		return false, false, false, err
	}

	const qEpisodeOK = `
SELECT 1
FROM episodes e
WHERE e.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qEpisodeOK, episodeID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, false, nil
		}
		return true, false, false, err
	}

	const qDelete = `
DELETE FROM episodes
WHERE id = $1::uuid
  AND project_id = $2::uuid
RETURNING 1
`
	if err := r.pool.QueryRow(ctx, qDelete, episodeID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, true, false, nil
		}
		return true, true, false, err
	}

	return true, true, true, nil
}

func (r *EpisodeRepo) Create(ctx context.Context, projectID string, episodeNo int32, title *string) (service.Episode, error) {
	const qInsert = `
INSERT INTO episodes (project_id, episode_no, title)
VALUES ($1::uuid, $2, nullif($3::text, ''))
RETURNING id::text, episode_no, title, created_at
`
	var e service.Episode
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, qInsert, projectID, episodeNo, title).Scan(
		&e.ID,
		&e.EpisodeNo,
		&e.Title,
		&createdAt,
	); err != nil {
		return service.Episode{}, err
	}
	e.CreatedAt = createdAt
	return e, nil
}

// EnsureCreated creates an episode if it doesn't exist.
func (r *EpisodeRepo) EnsureCreated(ctx context.Context, projectID string, episodeID string) error {
	const qInsert = `
INSERT INTO episodes (id, project_id, episode_no, title)
VALUES ($1::uuid, $2::uuid, 
    (SELECT COALESCE(MAX(episode_no), 0) + 1 FROM episodes WHERE project_id = $2::uuid), 
    'Episode ' || (SELECT COALESCE(MAX(episode_no), 0) + 1 FROM episodes WHERE project_id = $2::uuid)::text
)
ON CONFLICT (id) DO NOTHING
`
	_, err := r.pool.Exec(ctx, qInsert, episodeID, projectID)
	if err != nil {
		return fmt.Errorf("ensure episode created: %w", err)
	}
	return nil
}
