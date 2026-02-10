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

type ProjectRepo struct {
	pool *pgxpool.Pool
}

func (r *ProjectRepo) ListByOwner(ctx context.Context, ownerUserID string, query *string, limit *int32, offset *int32) ([]service.Project, error) {
	var sb strings.Builder
	sb.WriteString(`
SELECT p.id, p.name, p.aspect_ratio::text, coalesce(p.style_code, ''), coalesce(a.url, a.storage_key) AS cover_url, p.created_at, p.updated_at
FROM projects p
LEFT JOIN assets a ON a.id = p.cover_asset_id
WHERE p.deleted_at IS NULL
  AND (
    p.owner_user_id = $1::uuid
    OR EXISTS (
      SELECT 1
      FROM project_members pm
      WHERE pm.project_id = p.id
        AND pm.user_id = $1::uuid
    )
  )
`)

	args := []any{ownerUserID}
	if query != nil {
		args = append(args, *query)
		sb.WriteString(fmt.Sprintf(" AND p.name ILIKE '%%' || $%d || '%%' ESCAPE '\\' ", len(args)))
	}

	sb.WriteString(`
ORDER BY p.updated_at DESC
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

	var out []service.Project
	for rows.Next() {
		var p service.Project
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&p.ID, &p.Name, &p.AspectRatio, &p.StyleCode, &p.CoverURL, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		p.CreatedAt = createdAt
		p.UpdatedAt = updatedAt
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *ProjectRepo) Create(ctx context.Context, ownerUserID string, name string, aspectRatio string, styleCode string, coverURL *string) (service.Project, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.Project{}, err
	}

	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var coverAssetID *string
	if coverURL != nil {
		id, err := getOrCreateProjectCoverAssetID(ctx, tx, ownerUserID, *coverURL)
		if err != nil {
			return service.Project{}, err
		}
		coverAssetID = &id
	}

	const q = `
INSERT INTO projects (owner_user_id, name, cover_asset_id, aspect_ratio, style_code)
VALUES ($1, $2, $3::uuid, $4::project_aspect_ratio, nullif($5, ''))
RETURNING
  id,
  name,
  aspect_ratio::text,
  coalesce(style_code, ''),
  (SELECT coalesce(a.url, a.storage_key) FROM assets a WHERE a.id = cover_asset_id) AS cover_url,
  created_at,
  updated_at
`
	var p service.Project
	var createdAt, updatedAt time.Time
	if err := tx.QueryRow(ctx, q, ownerUserID, name, coverAssetID, aspectRatio, styleCode).Scan(
		&p.ID, &p.Name, &p.AspectRatio, &p.StyleCode, &p.CoverURL, &createdAt, &updatedAt,
	); err != nil {
		return service.Project{}, err
	}

	const qInitTeam = `
INSERT INTO project_members (project_id, user_id, role, added_by_user_id, name)
VALUES (
  $1,
  $2,
  'owner'::project_member_role,
  $2,
  (SELECT COALESCE(nullif(u.nickname, ''), u.phone_e164) FROM users u WHERE u.id = $2)
)
ON CONFLICT (project_id, user_id) DO NOTHING
`
	if _, err := tx.Exec(ctx, qInitTeam, p.ID, ownerUserID); err != nil {
		return service.Project{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return service.Project{}, err
	}

	p.CreatedAt = createdAt
	p.UpdatedAt = updatedAt
	return p, nil
}

func (r *ProjectRepo) GetByIDAndOwner(ctx context.Context, ownerUserID string, projectID string) (service.Project, bool, error) {
	const q = `
SELECT p.id, p.name, p.aspect_ratio::text, coalesce(p.style_code, ''), coalesce(a.url, a.storage_key) AS cover_url, p.created_at, p.updated_at
FROM projects p
LEFT JOIN assets a ON a.id = p.cover_asset_id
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
	var p service.Project
	var createdAt, updatedAt time.Time
	err := r.pool.QueryRow(ctx, q, ownerUserID, projectID).Scan(
		&p.ID, &p.Name, &p.AspectRatio, &p.StyleCode, &p.CoverURL, &createdAt, &updatedAt,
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

func (r *ProjectRepo) Update(ctx context.Context, requesterUserID string, projectID string, name *string, aspectRatio *string, styleCode *string, coverURL *string) (service.Project, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.Project{}, false, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var coverAssetID *string
	if coverURL != nil {
		const qGetProjectOwner = `
SELECT p.owner_user_id::text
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
		var projectOwnerUserID string
		if err := tx.QueryRow(ctx, qGetProjectOwner, requesterUserID, projectID).Scan(&projectOwnerUserID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return service.Project{}, false, nil
			}
			return service.Project{}, false, err
		}

		id, err := getOrCreateProjectCoverAssetID(ctx, tx, projectOwnerUserID, *coverURL)
		if err != nil {
			return service.Project{}, false, err
		}
		coverAssetID = &id
	}

	const q = `
UPDATE projects p
SET
  name = COALESCE($3::text, name),
  aspect_ratio = COALESCE($4::project_aspect_ratio, aspect_ratio),
  style_code = CASE WHEN $5::text IS NULL THEN style_code ELSE NULLIF($5::text, '') END,
  cover_asset_id = COALESCE($6::uuid, cover_asset_id),
  updated_at = now()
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
RETURNING
  id,
  name,
  aspect_ratio::text,
  coalesce(style_code, ''),
  (SELECT coalesce(a.url, a.storage_key) FROM assets a WHERE a.id = cover_asset_id) AS cover_url,
  created_at,
  updated_at
`
	var p service.Project
	var createdAt, updatedAt time.Time
	err = tx.QueryRow(ctx, q, requesterUserID, projectID, name, aspectRatio, styleCode, coverAssetID).Scan(
		&p.ID, &p.Name, &p.AspectRatio, &p.StyleCode, &p.CoverURL, &createdAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Project{}, false, nil
		}
		return service.Project{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return service.Project{}, false, err
	}
	p.CreatedAt = createdAt
	p.UpdatedAt = updatedAt
	return p, true, nil
}

func (r *ProjectRepo) SoftDelete(ctx context.Context, ownerUserID string, projectID string) (bool, error) {
	const q = `
UPDATE projects p
SET deleted_at = now(), updated_at = now()
WHERE p.id = $2
  AND p.deleted_at IS NULL
  AND (
    p.owner_user_id = $1::uuid
    OR EXISTS (
      SELECT 1
      FROM project_members pm
      WHERE pm.project_id = p.id
        AND pm.user_id = $1::uuid
        AND pm.role = 'owner'::project_member_role
    )
  )
RETURNING p.id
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

func getOrCreateProjectCoverAssetID(ctx context.Context, tx pgx.Tx, ownerUserID string, coverURL string) (string, error) {
	const qGet = `
SELECT id::text, kind::text
FROM assets
WHERE storage_key = $1
`
	var id string
	var kind string
	if err := tx.QueryRow(ctx, qGet, coverURL).Scan(&id, &kind); err == nil {
		if kind != "project_cover" {
			return "", fmt.Errorf("cover_url is already used by asset kind %q", kind)
		}
		return id, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	const qInsert = `
INSERT INTO assets (owner_user_id, kind, storage_key, url)
VALUES ($1::uuid, 'project_cover'::asset_kind, $2, $2)
RETURNING id::text
`
	if err := tx.QueryRow(ctx, qInsert, ownerUserID, coverURL).Scan(&id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if err := tx.QueryRow(ctx, qGet, coverURL).Scan(&id, &kind); err != nil {
				return "", err
			}
			if kind != "project_cover" {
				return "", fmt.Errorf("cover_url is already used by asset kind %q", kind)
			}
			return id, nil
		}
		return "", err
	}
	return id, nil
}

func (r *ProjectRepo) ListTeamMembers(ctx context.Context, requesterUserID string, projectID string) ([]service.ProjectTeamMember, bool, error) {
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

	const q = `
SELECT
  u.id::text,
  u.phone_e164,
  pm.role::text,
  coalesce(pm.name, ''),
  coalesce(pm.remark, ''),
  pm.created_at
FROM project_members pm
JOIN users u ON u.id = pm.user_id
WHERE pm.project_id = $1
ORDER BY pm.created_at ASC
`
	rows, err := r.pool.Query(ctx, q, projectID)
	if err != nil {
		return nil, true, err
	}
	defer rows.Close()

	var out []service.ProjectTeamMember
	for rows.Next() {
		var m service.ProjectTeamMember
		var createdAt time.Time
		if err := rows.Scan(&m.UserID, &m.Phone, &m.Role, &m.Name, &m.Remark, &createdAt); err != nil {
			return nil, true, err
		}
		if strings.TrimSpace(m.Name) == "" {
			m.Name = m.Phone
		}
		m.CreatedAt = createdAt
		out = append(out, m)
	}
	return out, true, rows.Err()
}

func (r *ProjectRepo) AddTeamMember(ctx context.Context, requesterUserID string, projectID string, name string, phoneE164 string, remark *string) (service.ProjectTeamMember, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.ProjectTeamMember{}, false, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const qCheckAccess = `
SELECT
  p.owner_user_id::text,
  EXISTS (
    SELECT 1
    FROM project_members pm
    WHERE pm.project_id = p.id
      AND pm.user_id = $1::uuid
  ) AS is_member
FROM projects p
WHERE p.id = $2::uuid
  AND p.deleted_at IS NULL
`
	var projectOwnerUserID string
	var isMember bool
	if err := tx.QueryRow(ctx, qCheckAccess, requesterUserID, projectID).Scan(&projectOwnerUserID, &isMember); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ProjectTeamMember{}, false, nil
		}
		return service.ProjectTeamMember{}, false, err
	}
	isOwner := projectOwnerUserID == requesterUserID
	if !isOwner && !isMember {
		return service.ProjectTeamMember{}, false, nil
	}
	if !isOwner {
		return service.ProjectTeamMember{}, true, service.ErrNotAllowed
	}

	const qUpsertUser = `
INSERT INTO users (phone_e164)
VALUES ($1)
ON CONFLICT (phone_e164) DO UPDATE SET phone_e164 = EXCLUDED.phone_e164
RETURNING id::text, phone_e164
`
	var m service.ProjectTeamMember
	if err := tx.QueryRow(ctx, qUpsertUser, phoneE164).Scan(&m.UserID, &m.Phone); err != nil {
		return service.ProjectTeamMember{}, true, err
	}

	const qInsertMember = `
INSERT INTO project_members (project_id, user_id, name, remark, added_by_user_id)
VALUES ($1, $2, nullif($3::text, ''), nullif($4::text, ''), $5)
ON CONFLICT (project_id, user_id) DO NOTHING
RETURNING role::text, coalesce(name, ''), coalesce(remark, ''), created_at
`
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qInsertMember, projectID, m.UserID, name, remark, requesterUserID).Scan(&m.Role, &m.Name, &m.Remark, &createdAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ProjectTeamMember{}, true, errors.New("member already exists")
		}
		return service.ProjectTeamMember{}, true, err
	}
	m.CreatedAt = createdAt

	if err := tx.Commit(ctx); err != nil {
		return service.ProjectTeamMember{}, true, err
	}
	return m, true, nil
}

func (r *ProjectRepo) DeleteTeamMember(ctx context.Context, requesterUserID string, projectID string, memberUserID string) (bool, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, false, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const qCheckAccess = `
SELECT
  p.owner_user_id::text,
  EXISTS (
    SELECT 1
    FROM project_members pm
    WHERE pm.project_id = p.id
      AND pm.user_id = $1::uuid
  ) AS is_member
FROM projects p
WHERE p.id = $2::uuid
  AND p.deleted_at IS NULL
`
	var projectOwnerUserID string
	var isMember bool
	if err := tx.QueryRow(ctx, qCheckAccess, requesterUserID, projectID).Scan(&projectOwnerUserID, &isMember); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, false, nil
		}
		return false, false, err
	}
	isOwner := projectOwnerUserID == requesterUserID
	if !isOwner && !isMember {
		return false, false, nil
	}
	if !isOwner {
		return true, false, service.ErrNotAllowed
	}

	const qGetRole = `
SELECT pm.role::text
FROM project_members pm
WHERE pm.project_id = $1::uuid
  AND pm.user_id = $2::uuid
`
	var role string
	if err := tx.QueryRow(ctx, qGetRole, projectID, memberUserID).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, nil
		}
		return true, false, err
	}
	if role == "owner" {
		return true, false, errors.New("cannot remove owner")
	}

	const qDelete = `
DELETE FROM project_members
WHERE project_id = $1::uuid
  AND user_id = $2::uuid
`
	tag, err := tx.Exec(ctx, qDelete, projectID, memberUserID)
	if err != nil {
		return true, false, err
	}
	if tag.RowsAffected() == 0 {
		return true, false, nil
	}

	if err := tx.Commit(ctx); err != nil {
		return true, false, err
	}
	return true, true, nil
}

func (r *ProjectRepo) UpdateTeamMember(ctx context.Context, requesterUserID string, projectID string, memberUserID string, name *string, remark *string) (service.ProjectTeamMember, bool, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.ProjectTeamMember{}, false, false, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const qCheckAccess = `
SELECT
  p.owner_user_id::text,
  EXISTS (
    SELECT 1
    FROM project_members pm
    WHERE pm.project_id = p.id
      AND pm.user_id = $1::uuid
  ) AS is_member
FROM projects p
WHERE p.id = $2::uuid
  AND p.deleted_at IS NULL
`
	var projectOwnerUserID string
	var isMember bool
	if err := tx.QueryRow(ctx, qCheckAccess, requesterUserID, projectID).Scan(&projectOwnerUserID, &isMember); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ProjectTeamMember{}, false, false, nil
		}
		return service.ProjectTeamMember{}, false, false, err
	}
	isOwner := projectOwnerUserID == requesterUserID
	if !isOwner && !isMember {
		return service.ProjectTeamMember{}, false, false, nil
	}
	if !isOwner {
		return service.ProjectTeamMember{}, true, false, service.ErrNotAllowed
	}

	const q = `
WITH updated AS (
  UPDATE project_members pm
  SET
    name = CASE WHEN $3::text IS NULL THEN pm.name ELSE NULLIF($3::text, '') END,
    remark = CASE WHEN $4::text IS NULL THEN pm.remark ELSE NULLIF($4::text, '') END
  WHERE pm.project_id = $1::uuid
    AND pm.user_id = $2::uuid
  RETURNING pm.user_id, pm.role, coalesce(pm.name, '') AS name, coalesce(pm.remark, '') AS remark, pm.created_at
)
SELECT
  u.id::text,
  u.phone_e164,
  updated.role::text,
  updated.name,
  updated.remark,
  updated.created_at
FROM updated
JOIN users u ON u.id = updated.user_id
`
	var m service.ProjectTeamMember
	var createdAt time.Time
	if err := tx.QueryRow(ctx, q, projectID, memberUserID, name, remark).Scan(
		&m.UserID, &m.Phone, &m.Role, &m.Name, &m.Remark, &createdAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ProjectTeamMember{}, true, false, nil
		}
		return service.ProjectTeamMember{}, true, false, err
	}
	if strings.TrimSpace(m.Name) == "" {
		m.Name = m.Phone
	}
	m.CreatedAt = createdAt

	if err := tx.Commit(ctx); err != nil {
		return service.ProjectTeamMember{}, true, false, err
	}
	return m, true, true, nil
}

func (r *ProjectRepo) CreateParseJob(ctx context.Context, projectID, scriptURL string, episodeID string, styleCode string) (service.ParseJob, error) {
	sql := `
INSERT INTO project_parse_jobs (project_id, script_url, episode_id, style_code, status)
VALUES ($1, $2, $3, $4, 'queued')
RETURNING id, project_id, script_url, episode_id, style_code, charged_user_id::text, charged_credits, status, created_at
`
	var j service.ParseJob
	var status string
	err := r.pool.QueryRow(ctx, sql, projectID, scriptURL, episodeID, styleCode).Scan(
		&j.ID, &j.ProjectID, &j.ScriptURL, &j.EpisodeID, &j.StyleCode, &j.ChargedUserID, &j.ChargedCredits, &status, &j.CreatedAt,
	)
	if err != nil {
		return service.ParseJob{}, fmt.Errorf("insert parse job: %w", err)
	}
	j.Status = status
	return j, nil
}

func (r *ProjectRepo) CreateParseJobCharged(
	ctx context.Context,
	requesterUserID string,
	projectID string,
	scriptURL string,
	episodeID string,
	styleCode string,
	creditsCost int,
) (service.ParseJob, error) {
	if creditsCost <= 0 {
		return service.ParseJob{}, errors.New("credits_cost must be > 0")
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return service.ParseJob{}, err
	}
	defer tx.Rollback(ctx)

	// 1) Insert the job first (so we can use job_id as idempotency key)
	const qJob = `
INSERT INTO project_parse_jobs (project_id, script_url, episode_id, style_code, status, charged_user_id, charged_credits)
VALUES ($1, $2, $3, $4, 'queued', $5::uuid, $6)
RETURNING id, project_id, script_url, episode_id, style_code, charged_user_id::text, charged_credits, status, created_at
`
	var j service.ParseJob
	var status string
	if err := tx.QueryRow(ctx, qJob, projectID, scriptURL, episodeID, styleCode, requesterUserID, creditsCost).Scan(
		&j.ID, &j.ProjectID, &j.ScriptURL, &j.EpisodeID, &j.StyleCode, &j.ChargedUserID, &j.ChargedCredits, &status, &j.CreatedAt,
	); err != nil {
		return service.ParseJob{}, fmt.Errorf("insert parse job: %w", err)
	}
	j.Status = status

	// 2) Spend credits atomically; if insufficient, rollback (job won't exist)
	// Lock user row
	var balance int
	const qBal = `
SELECT credits_balance
FROM users
WHERE id = $1::uuid
FOR UPDATE
`
	if err := tx.QueryRow(ctx, qBal, requesterUserID).Scan(&balance); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ParseJob{}, errors.New("user not found")
		}
		return service.ParseJob{}, err
	}
	if balance < creditsCost {
		return service.ParseJob{}, &service.InsufficientCreditsError{Need: creditsCost, Balance: balance}
	}

	spendTypeCode := service.CreditLedgerSpendTypeParseJob
	idempotencyKey := fmt.Sprintf("spend:%s:%s", spendTypeCode, j.ID)
	memo := service.CreditLedgerMemoParseJobSpend(creditsCost)
	meta, _ := json.Marshal(map[string]any{
		"project_id":   projectID,
		"parse_job_id": j.ID,
		"episode_id":   episodeID,
		"style_code":   styleCode,
	})

	const qSpend = `
WITH ins AS (
  INSERT INTO credit_ledger (user_id, kind, spend_type_code, delta_credits, idempotency_key, memo, metadata)
  VALUES ($1::uuid, 'spend', $2, $3, $4, $5, $6::jsonb)
  ON CONFLICT (idempotency_key) DO NOTHING
  RETURNING 1
)
UPDATE users
SET credits_balance = credits_balance + $3
WHERE id = $1::uuid AND EXISTS (SELECT 1 FROM ins)
`
	delta := -creditsCost
	if _, err := tx.Exec(ctx, qSpend, requesterUserID, spendTypeCode, delta, idempotencyKey, memo, jsonbBytesParam(meta)); err != nil {
		return service.ParseJob{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return service.ParseJob{}, err
	}
	return j, nil
}

func (r *ProjectRepo) ListParseJobsByProject(ctx context.Context, requesterUserID string, projectID string, limit *int32, offset *int32) ([]service.ParseJob, bool, error) {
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
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, true, errors.New("invalid project_id")
		}
		return nil, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
SELECT
  j.id::text,
  j.project_id::text,
  coalesce(j.script_url, ''),
  coalesce(j.episode_id::text, ''),
  coalesce(j.style_code, ''),
  nullif(j.charged_user_id::text, ''),
  j.charged_credits,
  j.status::text,
  j.error_message,
  j.created_at,
  j.started_at,
  j.finished_at,
  j.updated_at
FROM project_parse_jobs j
WHERE j.project_id = $1::uuid
ORDER BY j.created_at DESC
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

	var out []service.ParseJob
	for rows.Next() {
		var j service.ParseJob
		var createdAt time.Time
		if err := rows.Scan(
			&j.ID,
			&j.ProjectID,
			&j.ScriptURL,
			&j.EpisodeID,
			&j.StyleCode,
			&j.ChargedUserID,
			&j.ChargedCredits,
			&j.Status,
			&j.ErrorMessage,
			&createdAt,
			&j.StartedAt,
			&j.FinishedAt,
			&j.UpdatedAt,
		); err != nil {
			return nil, true, err
		}
		j.CreatedAt = createdAt
		out = append(out, j)
	}
	return out, true, rows.Err()
}

func (r *ProjectRepo) CountParseJobsByProject(ctx context.Context, requesterUserID string, projectID string) (int64, bool, error) {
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
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return 0, true, errors.New("invalid project_id")
		}
		return 0, false, err
	}

	const q = `
SELECT COUNT(1)
FROM project_parse_jobs j
WHERE j.project_id = $1::uuid
`
	var total int64
	if err := r.pool.QueryRow(ctx, q, projectID).Scan(&total); err != nil {
		return 0, true, err
	}
	if total < 0 {
		total = 0
	}
	return total, true, nil
}

func (r *ProjectRepo) GetParseJobByID(ctx context.Context, requesterUserID string, projectID string, jobID string) (service.ParseJob, bool, bool, error) {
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
			return service.ParseJob{}, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ParseJob{}, true, false, errors.New("invalid project_id")
		}
		return service.ParseJob{}, false, false, err
	}

	const q = `
SELECT
  j.id::text,
  j.project_id::text,
  coalesce(j.script_url, ''),
  coalesce(j.episode_id::text, ''),
  coalesce(j.style_code, ''),
  nullif(j.charged_user_id::text, ''),
  j.charged_credits,
  j.status::text,
  j.error_message,
  j.created_at,
  j.started_at,
  j.finished_at,
  j.updated_at
FROM project_parse_jobs j
WHERE j.project_id = $1::uuid
  AND j.id = $2::uuid
`
	var out service.ParseJob
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, q, projectID, jobID).Scan(
		&out.ID,
		&out.ProjectID,
		&out.ScriptURL,
		&out.EpisodeID,
		&out.StyleCode,
		&out.ChargedUserID,
		&out.ChargedCredits,
		&out.Status,
		&out.ErrorMessage,
		&createdAt,
		&out.StartedAt,
		&out.FinishedAt,
		&out.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ParseJob{}, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ParseJob{}, true, false, errors.New("invalid job_id")
		}
		return service.ParseJob{}, true, false, err
	}
	out.CreatedAt = createdAt
	return out, true, true, nil
}

func (r *ProjectRepo) ListParseJobsByIDs(ctx context.Context, requesterUserID string, projectID string, jobIDs []string) ([]service.ParseJob, bool, error) {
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
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, true, errors.New("invalid project_id")
		}
		return nil, false, err
	}

	const q = `
SELECT
  j.id::text,
  j.project_id::text,
  coalesce(j.script_url, ''),
  coalesce(j.episode_id::text, ''),
  coalesce(j.style_code, ''),
  nullif(j.charged_user_id::text, ''),
  j.charged_credits,
  j.status::text,
  j.error_message,
  j.created_at,
  j.started_at,
  j.finished_at,
  j.updated_at
FROM project_parse_jobs j
WHERE j.project_id = $1::uuid
  AND j.id = ANY($2::uuid[])
`
	rows, err := r.pool.Query(ctx, q, projectID, jobIDs)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, true, errors.New("invalid job_id")
		}
		return nil, true, err
	}
	defer rows.Close()

	var out []service.ParseJob
	for rows.Next() {
		var j service.ParseJob
		var createdAt time.Time
		if err := rows.Scan(
			&j.ID,
			&j.ProjectID,
			&j.ScriptURL,
			&j.EpisodeID,
			&j.StyleCode,
			&j.ChargedUserID,
			&j.ChargedCredits,
			&j.Status,
			&j.ErrorMessage,
			&createdAt,
			&j.StartedAt,
			&j.FinishedAt,
			&j.UpdatedAt,
		); err != nil {
			return nil, true, err
		}
		j.CreatedAt = createdAt
		out = append(out, j)
	}
	return out, true, rows.Err()
}

func (r *ProjectRepo) GetQueuedParseJobs(ctx context.Context, limit int) ([]service.ParseJob, error) {
	sql := `
SELECT id, project_id, script_url, episode_id, style_code, charged_user_id::text, charged_credits, status, created_at
FROM project_parse_jobs
WHERE status = 'queued'
ORDER BY created_at ASC
LIMIT $1
`
	rows, err := r.pool.Query(ctx, sql, limit)
	if err != nil {
		return nil, fmt.Errorf("query queued parse jobs: %w", err)
	}
	defer rows.Close()

	var jobs []service.ParseJob
	for rows.Next() {
		var j service.ParseJob
		var status string
		if err := rows.Scan(&j.ID, &j.ProjectID, &j.ScriptURL, &j.EpisodeID, &j.StyleCode, &j.ChargedUserID, &j.ChargedCredits, &status, &j.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan parse job: %w", err)
		}
		j.Status = status
		jobs = append(jobs, j)
	}
	return jobs, nil
}

func (r *ProjectRepo) GetParseJob(ctx context.Context, jobID string) (service.ParseJob, bool, error) {
	sql := `
SELECT id, project_id, script_url, episode_id, style_code, status, created_at
FROM project_parse_jobs
WHERE id = $1
`
	var j service.ParseJob
	var status string
	err := r.pool.QueryRow(ctx, sql, jobID).Scan(
		&j.ID, &j.ProjectID, &j.ScriptURL, &j.EpisodeID, &j.StyleCode, &status, &j.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ParseJob{}, false, nil
		}
		return service.ParseJob{}, false, fmt.Errorf("get parse job: %w", err)
	}
	j.Status = status
	return j, true, nil
}

func (r *ProjectRepo) GetProjectOwnerID(ctx context.Context, projectID string) (string, error) {
	sql := `SELECT owner_user_id::text FROM projects WHERE id = $1`
	var ownerID string
	err := r.pool.QueryRow(ctx, sql, projectID).Scan(&ownerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errors.New("project not found")
		}
		return "", fmt.Errorf("get project owner: %w", err)
	}
	return ownerID, nil
}
