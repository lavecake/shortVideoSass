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

type ShotRepo struct {
	pool *pgxpool.Pool
}

func (r *ShotRepo) ListByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, limit *int32, offset *int32) ([]service.Shot, bool, bool, error) {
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
    )
  )
`
	var ok int
	if err := r.pool.QueryRow(ctx, qProjectOK, requesterUserID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, false, nil
		}
		return nil, false, false, err
	}

	const qEpisodeOK = `
SELECT 1
FROM episodes e
WHERE e.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qEpisodeOK, episodeID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, true, false, nil
		}
		return nil, true, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
SELECT
  s.id::text,
  s.sort_index,
  s.shot_no,
  s.description,
  s.status::text,
  s.scene_setting_id::text,
  s.created_at,
  s.updated_at
FROM shots s
WHERE s.episode_id = $1::uuid
ORDER BY s.sort_index ASC, s.created_at ASC
`)

	args := []any{episodeID}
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
		return nil, true, true, err
	}
	defer rows.Close()

	var out []service.Shot
	for rows.Next() {
		var s service.Shot
		var createdAt time.Time
		var updatedAt time.Time
		if err := rows.Scan(
			&s.ID,
			&s.SortIndex,
			&s.ShotNo,
			&s.Description,
			&s.Status,
			&s.SceneSettingID,
			&createdAt,
			&updatedAt,
		); err != nil {
			return nil, true, true, err
		}
		s.CreatedAt = createdAt
		s.UpdatedAt = updatedAt
		out = append(out, s)
	}

	return out, true, true, rows.Err()
}
