package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EpisodeRepo struct {
	pool *pgxpool.Pool
}

func (r *EpisodeRepo) MaxEpisodeNoByProject(ctx context.Context, requesterUserID string, projectID string) (maxEpisodeNo int32, ok bool, err error) {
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
	var check int
	if err := r.pool.QueryRow(ctx, qCheck, requesterUserID, projectID).Scan(&check); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}

	const q = `
SELECT COALESCE(MAX(e.episode_no), 0)
FROM episodes e
WHERE e.project_id = $1::uuid
`
	var maxNo int32
	if err := r.pool.QueryRow(ctx, q, projectID).Scan(&maxNo); err != nil {
		return 0, true, err
	}
	if maxNo < 0 {
		maxNo = 0
	}
	return maxNo, true, nil
}

func (r *EpisodeRepo) CreateBatchByProject(ctx context.Context, requesterUserID string, projectID string, episodeNos []int32) (items []service.Episode, createdCount int64, ok bool, err error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, 0, false, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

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
	var check int
	if err := tx.QueryRow(ctx, qProjectOK, requesterUserID, projectID).Scan(&check); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, 0, false, errors.New("invalid project_id")
		}
		return nil, 0, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
INSERT INTO episodes (project_id, episode_no, title)
VALUES
`)
	args := make([]any, 0, 1+len(episodeNos))
	args = append(args, projectID)
	for i, n := range episodeNos {
		if i > 0 {
			sb.WriteString(",\n")
		}
		args = append(args, n)
		sb.WriteString(fmt.Sprintf("($1::uuid, $%d, NULL)", len(args)))
	}
	sb.WriteString(`
ON CONFLICT (project_id, episode_no) DO NOTHING
`)

	tag, err := tx.Exec(ctx, sb.String(), args...)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, 0, true, errors.New("invalid project_id")
		}
		return nil, 0, true, err
	}
	createdCount = tag.RowsAffected()

	var qList strings.Builder
	qList.WriteString(`
SELECT e.id::text, e.episode_no, e.title, e.created_at
FROM episodes e
WHERE e.project_id = $1::uuid
  AND e.episode_no IN (
`)
	listArgs := make([]any, 0, 1+len(episodeNos))
	listArgs = append(listArgs, projectID)
	for i, n := range episodeNos {
		if i > 0 {
			qList.WriteString(", ")
		}
		listArgs = append(listArgs, n)
		qList.WriteString(fmt.Sprintf("$%d", len(listArgs)))
	}
	qList.WriteString(`
)
ORDER BY e.episode_no ASC, e.created_at ASC
`)

	rows, err := tx.Query(ctx, qList.String(), listArgs...)
	if err != nil {
		return nil, 0, true, err
	}
	defer rows.Close()

	out := make([]service.Episode, 0, len(episodeNos))
	for rows.Next() {
		var e service.Episode
		var createdAt time.Time
		if err := rows.Scan(&e.ID, &e.EpisodeNo, &e.Title, &createdAt); err != nil {
			return nil, 0, true, err
		}
		e.CreatedAt = createdAt
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, true, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, 0, true, err
	}

	return out, createdCount, true, nil
}

func (r *EpisodeRepo) UpsertTitleByProjectEpisodeNo(ctx context.Context, requesterUserID string, projectID string, episodeNo int32, title *string) (service.Episode, bool, error) {
	if title == nil {
		return service.Episode{}, false, errors.New("title is required")
	}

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
			return service.Episode{}, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Episode{}, false, errors.New("invalid project_id")
		}
		return service.Episode{}, false, err
	}

	const qUpsert = `
INSERT INTO episodes (project_id, episode_no, title)
VALUES ($1::uuid, $2, nullif($3::text, ''))
ON CONFLICT (project_id, episode_no) DO UPDATE
SET title = EXCLUDED.title
RETURNING id::text, episode_no, title, created_at
`
	var e service.Episode
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, qUpsert, projectID, episodeNo, title).Scan(
		&e.ID,
		&e.EpisodeNo,
		&e.Title,
		&createdAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Episode{}, true, errors.New("invalid project_id")
		}
		return service.Episode{}, true, err
	}
	e.CreatedAt = createdAt
	return e, true, nil
}

func (r *EpisodeRepo) CreateByProject(ctx context.Context, requesterUserID string, projectID string, episodeNo int32, title *string) (service.Episode, bool, error) {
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
			return service.Episode{}, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Episode{}, false, errors.New("invalid project_id")
		}
		return service.Episode{}, false, err
	}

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
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return service.Episode{}, true, errors.New("episode already exists")
		}
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Episode{}, true, errors.New("invalid project_id")
		}
		return service.Episode{}, true, err
	}
	e.CreatedAt = createdAt
	return e, true, nil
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
SELECT
  e.id::text,
  e.episode_no,
  e.title,
  e.created_at,
  j.job_id,
  coalesce(j.job_project_id, ''),
  coalesce(j.job_script_url, ''),
  coalesce(j.job_episode_id, ''),
  coalesce(j.job_style_code, ''),
  coalesce(j.job_charged_user_id, ''),
  j.job_charged_credits,
  coalesce(j.job_status, ''),
  j.job_error_message,
  j.job_created_at,
  j.job_started_at,
  j.job_finished_at,
  j.job_updated_at
FROM episodes e
LEFT JOIN LATERAL (
  SELECT
    j.id::text AS job_id,
    j.project_id::text AS job_project_id,
    j.script_url AS job_script_url,
    j.episode_id::text AS job_episode_id,
    j.style_code AS job_style_code,
    coalesce(j.charged_user_id::text, '') AS job_charged_user_id,
    j.charged_credits AS job_charged_credits,
    j.status::text AS job_status,
    j.error_message AS job_error_message,
    j.created_at AS job_created_at,
    j.started_at AS job_started_at,
    j.finished_at AS job_finished_at,
    j.updated_at AS job_updated_at
  FROM project_parse_jobs j
  WHERE j.project_id = e.project_id
    AND j.episode_id = e.id
  ORDER BY j.created_at DESC
  LIMIT 1
) j ON true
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

		var jobID *string
		var jobProjectID string
		var jobScriptURL string
		var jobEpisodeID string
		var jobStyleCode string
		var jobChargedUserID string
		var jobChargedCredits *int
		var jobStatus string
		var jobErrorMessage *string
		var jobCreatedAt *time.Time
		var jobStartedAt *time.Time
		var jobFinishedAt *time.Time
		var jobUpdatedAt *time.Time

		if err := rows.Scan(
			&e.ID,
			&e.EpisodeNo,
			&e.Title,
			&createdAt,
			&jobID,
			&jobProjectID,
			&jobScriptURL,
			&jobEpisodeID,
			&jobStyleCode,
			&jobChargedUserID,
			&jobChargedCredits,
			&jobStatus,
			&jobErrorMessage,
			&jobCreatedAt,
			&jobStartedAt,
			&jobFinishedAt,
			&jobUpdatedAt,
		); err != nil {
			return nil, true, err
		}
		e.CreatedAt = createdAt
		if jobID != nil && jobCreatedAt != nil {
			var chargedUserID *string
			if strings.TrimSpace(jobChargedUserID) != "" {
				chargedUserID = &jobChargedUserID
			}
			e.LatestParseJob = &service.ParseJob{
				ID:           *jobID,
				ProjectID:    jobProjectID,
				ScriptURL:    jobScriptURL,
				EpisodeID:    jobEpisodeID,
				StyleCode:    jobStyleCode,
				ChargedUserID: chargedUserID,
				ChargedCredits: jobChargedCredits,
				Status:       jobStatus,
				ErrorMessage: jobErrorMessage,
				CreatedAt:    *jobCreatedAt,
				StartedAt:    jobStartedAt,
				FinishedAt:   jobFinishedAt,
				UpdatedAt:    jobUpdatedAt,
			}
		}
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
