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

type SettingRepo struct {
	pool *pgxpool.Pool
}

func (r *SettingRepo) CreateWithGenerationJob(ctx context.Context, requesterUserID string, projectID string, settingType string, name string, description *string, prompt string, modelID string, outputCount int32, params json.RawMessage) (service.Setting, service.SettingGenerationJob, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.Setting{}, service.SettingGenerationJob{}, false, err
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
	var ok int
	if err := tx.QueryRow(ctx, qProjectOK, requesterUserID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Setting{}, service.SettingGenerationJob{}, false, nil
		}
		return service.Setting{}, service.SettingGenerationJob{}, false, err
	}

	const qModelOK = `
SELECT 1
FROM models m
WHERE m.id = $1::uuid
  AND m.is_active = true
  AND m.type = 'images'::model_type
`
	if err := tx.QueryRow(ctx, qModelOK, modelID).Scan(&ok); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Setting{}, service.SettingGenerationJob{}, true, errors.New("invalid model")
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Setting{}, service.SettingGenerationJob{}, true, errors.New("invalid model")
		}
		return service.Setting{}, service.SettingGenerationJob{}, true, err
	}

	const qInsertSetting = `
INSERT INTO settings (project_id, type, name, description, origin, generation_prompt, preferred_model_id)
VALUES ($1::uuid, $2::setting_type, $3, nullif($4::text, ''), 'manual'::setting_origin, nullif($5::text, ''), $6::uuid)
ON CONFLICT (project_id, type, name) WHERE deleted_at IS NULL DO NOTHING
RETURNING
  id::text,
  type::text,
  name,
  description,
  origin::text,
  generation_prompt,
  preferred_model_id::text,
  created_at,
  updated_at
`
	var s service.Setting
	var createdAt time.Time
	var updatedAt time.Time
	if err := tx.QueryRow(ctx, qInsertSetting, projectID, settingType, name, description, prompt, modelID).Scan(
		&s.ID,
		&s.Type,
		&s.Name,
		&s.Description,
		&s.Origin,
		&s.GenerationPrompt,
		&s.PreferredModelID,
		&createdAt,
		&updatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Setting{}, service.SettingGenerationJob{}, true, errors.New("setting already exists")
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Setting{}, service.SettingGenerationJob{}, true, errors.New("invalid model")
		}
		return service.Setting{}, service.SettingGenerationJob{}, true, err
	}
	s.CreatedAt = createdAt
	s.UpdatedAt = updatedAt

	const qInsertJob = `
INSERT INTO setting_generation_jobs (setting_id, requested_by_user_id, model_id, prompt, output_count, params)
VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, coalesce($6::jsonb, '{}'::jsonb))
RETURNING
  id::text,
  status::text,
  model_id::text,
  prompt,
  output_count,
  created_at
`
	var job service.SettingGenerationJob
	var jobCreatedAt time.Time
	if err := tx.QueryRow(ctx, qInsertJob, s.ID, requesterUserID, modelID, prompt, outputCount, jsonbParam(params)).Scan(
		&job.ID,
		&job.Status,
		&job.ModelID,
		&job.Prompt,
		&job.OutputCount,
		&jobCreatedAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return service.Setting{}, service.SettingGenerationJob{}, true, errors.New("invalid model")
		}
		return service.Setting{}, service.SettingGenerationJob{}, true, err
	}
	job.SettingID = s.ID
	job.CreatedAt = jobCreatedAt

	if err := tx.Commit(ctx); err != nil {
		return service.Setting{}, service.SettingGenerationJob{}, true, err
	}

	return s, job, true, nil
}

func (r *SettingRepo) GetGenerationJobByID(ctx context.Context, requesterUserID string, projectID string, jobID string) (service.SettingGenerationJob, bool, bool, error) {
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
			return service.SettingGenerationJob{}, false, false, nil
		}
		return service.SettingGenerationJob{}, false, false, err
	}

	const q = `
SELECT
  j.id::text,
  j.setting_id::text,
  j.status::text,
  j.model_id::text,
  j.prompt,
  j.output_count,
  j.created_at
FROM setting_generation_jobs j
JOIN settings s ON s.id = j.setting_id
WHERE s.project_id = $1::uuid
  AND j.id = $2::uuid
`
	var job service.SettingGenerationJob
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, q, projectID, jobID).Scan(
		&job.ID,
		&job.SettingID,
		&job.Status,
		&job.ModelID,
		&job.Prompt,
		&job.OutputCount,
		&createdAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SettingGenerationJob{}, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.SettingGenerationJob{}, true, false, errors.New("invalid job_id")
		}
		return service.SettingGenerationJob{}, true, false, err
	}
	job.CreatedAt = createdAt

	return job, true, true, nil
}

func (r *SettingRepo) ListByProject(ctx context.Context, requesterUserID string, projectID string, settingType *string, name *string, includeImages bool, limit *int32, offset *int32) ([]service.Setting, bool, error) {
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
  s.id::text,
  s.type::text,
  s.name,
  s.description,
  s.origin::text,
  s.generation_prompt,
  s.preferred_model_id::text,
  s.created_at,
  s.updated_at,
  sel.id::text,
  a.id::text,
  a.url
FROM settings s
LEFT JOIN LATERAL (
  SELECT si.id, si.asset_id
  FROM setting_images si
  WHERE si.setting_id = s.id
    AND si.is_selected = true
  ORDER BY si.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
WHERE s.project_id = $1::uuid
  AND s.deleted_at IS NULL
`)

	args := []any{projectID}
	if settingType != nil {
		args = append(args, *settingType)
		sb.WriteString(fmt.Sprintf(" AND s.type = $%d::setting_type", len(args)))
	}
	if name != nil {
		args = append(args, *name)
		sb.WriteString(fmt.Sprintf(" AND s.name ILIKE '%%' || $%d || '%%'", len(args)))
	}

	sb.WriteString(`
ORDER BY s.type ASC, s.created_at DESC, s.name ASC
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
		return nil, true, err
	}
	defer rows.Close()

	var out []service.Setting
	for rows.Next() {
		var s service.Setting
		var createdAt time.Time
		var updatedAt time.Time
		if err := rows.Scan(
			&s.ID,
			&s.Type,
			&s.Name,
			&s.Description,
			&s.Origin,
			&s.GenerationPrompt,
			&s.PreferredModelID,
			&createdAt,
			&updatedAt,
			&s.SelectedImageID,
			&s.SelectedImageAssetID,
			&s.SelectedImageURL,
		); err != nil {
			return nil, true, err
		}
		s.CreatedAt = createdAt
		s.UpdatedAt = updatedAt
		out = append(out, s)
	}

	if err := rows.Err(); err != nil {
		return nil, true, err
	}

	if !includeImages || len(out) == 0 {
		return out, true, nil
	}

	settingIDs := make([]string, 0, len(out))
	for i := range out {
		settingIDs = append(settingIDs, out[i].ID)
	}

	const qImages = `
SELECT
  si.id::text,
  si.setting_id::text,
  si.asset_id::text,
  a.url,
  si.source::text,
  si.is_selected,
  si.created_at
FROM setting_images si
JOIN assets a ON a.id = si.asset_id
WHERE si.setting_id::text = ANY($1::text[])
ORDER BY si.setting_id ASC, si.created_at DESC
`
	imgRows, err := r.pool.Query(ctx, qImages, settingIDs)
	if err != nil {
		return nil, true, err
	}
	defer imgRows.Close()

	imagesBySettingID := make(map[string][]service.SettingImage, len(out))
	for imgRows.Next() {
		var img service.SettingImage
		var sid string
		var createdAt time.Time
		if err := imgRows.Scan(
			&img.ID,
			&sid,
			&img.AssetID,
			&img.URL,
			&img.Source,
			&img.IsSelected,
			&createdAt,
		); err != nil {
			return nil, true, err
		}
		img.CreatedAt = createdAt
		imagesBySettingID[sid] = append(imagesBySettingID[sid], img)
	}
	if err := imgRows.Err(); err != nil {
		return nil, true, err
	}

	for i := range out {
		out[i].Images = imagesBySettingID[out[i].ID]
	}

	return out, true, nil
}

func (r *SettingRepo) SelectImage(ctx context.Context, requesterUserID string, projectID string, settingID string, settingImageID string) (service.SettingImage, bool, bool, bool, error) {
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
			return service.SettingImage{}, false, false, false, nil
		}
		return service.SettingImage{}, false, false, false, err
	}

	const qSettingOK = `
SELECT 1
FROM settings s
WHERE s.id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
`
	if err := r.pool.QueryRow(ctx, qSettingOK, settingID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SettingImage{}, true, false, false, nil
		}
		return service.SettingImage{}, true, false, false, err
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.SettingImage{}, true, true, false, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const qImage = `
SELECT
  si.id::text,
  si.asset_id::text,
  a.url,
  si.source::text,
  si.is_selected,
  si.created_at
FROM setting_images si
JOIN assets a ON a.id = si.asset_id
WHERE si.id = $1::uuid
  AND si.setting_id = $2::uuid
`
	var img service.SettingImage
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qImage, settingImageID, settingID).Scan(
		&img.ID,
		&img.AssetID,
		&img.URL,
		&img.Source,
		&img.IsSelected,
		&createdAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SettingImage{}, true, true, false, nil
		}
		return service.SettingImage{}, true, true, false, err
	}
	img.CreatedAt = createdAt

	const qClear = `
UPDATE setting_images
SET is_selected = false
WHERE setting_id = $1::uuid
`
	if _, err := tx.Exec(ctx, qClear, settingID); err != nil {
		return service.SettingImage{}, true, true, true, err
	}

	const qSelect = `
UPDATE setting_images
SET is_selected = true
WHERE id = $1::uuid
  AND setting_id = $2::uuid
`
	if _, err := tx.Exec(ctx, qSelect, settingImageID, settingID); err != nil {
		return service.SettingImage{}, true, true, true, err
	}

	img.IsSelected = true

	if err := tx.Commit(ctx); err != nil {
		return service.SettingImage{}, true, true, true, err
	}

	return img, true, true, true, nil
}

func (r *SettingRepo) Delete(ctx context.Context, requesterUserID string, projectID string, settingID string, expectedType *string) (projectOK bool, settingOK bool, deleted bool, err error) {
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

	var qSettingOK strings.Builder
	qSettingOK.WriteString(`
SELECT 1
FROM settings s
WHERE s.id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
`)
	args := []any{settingID, projectID}
	if expectedType != nil {
		args = append(args, *expectedType)
		qSettingOK.WriteString(fmt.Sprintf(" AND s.type = $%d::setting_type", len(args)))
	}
	if err := r.pool.QueryRow(ctx, qSettingOK.String(), args...).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, false, nil
		}
		return true, false, false, err
	}

	const qDelete = `
UPDATE settings
SET deleted_at = now(),
    updated_at = now()
WHERE id = $1::uuid
  AND project_id = $2::uuid
  AND deleted_at IS NULL
`
	tag, err := r.pool.Exec(ctx, qDelete, settingID, projectID)
	if err != nil {
		return true, true, false, err
	}
	if tag.RowsAffected() == 0 {
		return true, true, false, nil
	}
	return true, true, true, nil
}

func (r *SettingRepo) Upsert(ctx context.Context, projectID string, settingType string, name string, description *string, prompt *string) (service.Setting, error) {
	const qUpsert = `
INSERT INTO settings (project_id, type, name, description, origin, generation_prompt)
VALUES ($1::uuid, $2::setting_type, $3, nullif($4::text, ''), 'manual'::setting_origin, nullif($5::text, ''))
ON CONFLICT (project_id, type, name) WHERE deleted_at IS NULL
DO UPDATE SET
  description = COALESCE(EXCLUDED.description, settings.description),
  generation_prompt = COALESCE(EXCLUDED.generation_prompt, settings.generation_prompt),
  updated_at = now()
RETURNING
  id::text,
  type::text,
  name,
  description,
  origin::text,
  generation_prompt,
  preferred_model_id::text,
  created_at,
  updated_at
`
	var s service.Setting
	var createdAt, updatedAt time.Time
	if err := r.pool.QueryRow(ctx, qUpsert, projectID, settingType, name, description, prompt).Scan(
		&s.ID,
		&s.Type,
		&s.Name,
		&s.Description,
		&s.Origin,
		&s.GenerationPrompt,
		&s.PreferredModelID,
		&createdAt,
		&updatedAt,
	); err != nil {
		return service.Setting{}, err
	}
	s.CreatedAt = createdAt
	s.UpdatedAt = updatedAt
	return s, nil
}
