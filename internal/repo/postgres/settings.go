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

func (r *SettingRepo) GetByID(ctx context.Context, requesterUserID string, projectID string, settingID string) (service.Setting, bool, bool, error) {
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
			return service.Setting{}, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Setting{}, false, false, errors.New("invalid project_id")
		}
		return service.Setting{}, false, false, err
	}

	const qGet = `
SELECT
  s.id::text,
  s.type::text,
  s.name,
  s.description,
  s.origin::text,
  s.generation_prompt,
  s.generation_prompt_polished,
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
WHERE s.id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
`

	var s service.Setting
	var createdAt time.Time
	var updatedAt time.Time
	if err := r.pool.QueryRow(ctx, qGet, settingID, projectID).Scan(
		&s.ID,
		&s.Type,
		&s.Name,
		&s.Description,
		&s.Origin,
		&s.GenerationPrompt,
		&s.GenerationPromptPolished,
		&s.PreferredModelID,
		&createdAt,
		&updatedAt,
		&s.SelectedImageID,
		&s.SelectedImageAssetID,
		&s.SelectedImageURL,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Setting{}, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Setting{}, true, false, errors.New("invalid setting_id")
		}
		return service.Setting{}, true, false, err
	}
	s.CreatedAt = createdAt
	s.UpdatedAt = updatedAt

	const qImages = `
	SELECT
	  si.id::text,
	  si.asset_id::text,
	  a.url,
	  si.source::text,
	  si.is_selected,
	  si.status::text,
	  si.error_message,
	  si.created_at
	FROM setting_images si
	LEFT JOIN assets a ON a.id = si.asset_id
	WHERE si.setting_id = $1::uuid
	ORDER BY si.created_at DESC
	`

	rows, err := r.pool.Query(ctx, qImages, settingID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Setting{}, true, true, errors.New("invalid setting_id")
		}
		return service.Setting{}, true, true, err
	}
	defer rows.Close()

	imgs := make([]service.SettingImage, 0)
	for rows.Next() {
		var img service.SettingImage
		var assetID *string
		var t time.Time
		if err := rows.Scan(&img.ID, &assetID, &img.URL, &img.Source, &img.IsSelected, &img.Status, &img.Error, &t); err != nil {
			return service.Setting{}, true, true, err
		}
		img.AssetID = assetID
		img.CreatedAt = t
		imgs = append(imgs, img)
	}
	if err := rows.Err(); err != nil {
		return service.Setting{}, true, true, err
	}
	if len(imgs) > 0 {
		s.Images = imgs
	}

	return s, true, true, nil
}

func (r *SettingRepo) Create(ctx context.Context, requesterUserID string, projectID string, settingType string, name string, description *string, generationPrompt *string, preferredModelID *string) (service.Setting, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.Setting{}, false, err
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
			return service.Setting{}, false, nil
		}
		return service.Setting{}, false, err
	}

	if preferredModelID != nil {
		const qModelOK = `
SELECT 1
FROM models m
WHERE m.id = $1::uuid
  AND m.is_active = true
  AND m.type = 'images'::model_type
`
		if err := tx.QueryRow(ctx, qModelOK, *preferredModelID).Scan(&ok); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return service.Setting{}, true, errors.New("invalid model")
			}
			if errors.Is(err, pgx.ErrNoRows) {
				return service.Setting{}, true, errors.New("invalid model")
			}
			return service.Setting{}, true, err
		}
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
  generation_prompt_polished,
  preferred_model_id::text,
  created_at,
  updated_at
`
	var s service.Setting
	var createdAt time.Time
	var updatedAt time.Time

	var modelIDArg any
	if preferredModelID != nil {
		modelIDArg = *preferredModelID
	} else {
		modelIDArg = nil
	}
	var promptArg any
	if generationPrompt != nil {
		promptArg = *generationPrompt
	} else {
		promptArg = nil
	}

	if err := tx.QueryRow(ctx, qInsertSetting, projectID, settingType, name, description, promptArg, modelIDArg).Scan(
		&s.ID,
		&s.Type,
		&s.Name,
		&s.Description,
		&s.Origin,
		&s.GenerationPrompt,
		&s.GenerationPromptPolished,
		&s.PreferredModelID,
		&createdAt,
		&updatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Setting{}, true, errors.New("setting already exists")
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Setting{}, true, errors.New("invalid model")
		}
		return service.Setting{}, true, err
	}
	s.CreatedAt = createdAt
	s.UpdatedAt = updatedAt

	if err := tx.Commit(ctx); err != nil {
		return service.Setting{}, true, err
	}

	return s, true, nil
}

func (r *SettingRepo) CreateGenerationJob(ctx context.Context, requesterUserID string, projectID string, settingID string, modelID string, prompt string, outputCount int32, params json.RawMessage) (service.SettingGenerationJob, bool, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.SettingGenerationJob{}, false, false, err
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
			return service.SettingGenerationJob{}, false, false, nil
		}
		return service.SettingGenerationJob{}, false, false, err
	}

	const qSettingOK = `
SELECT 1
FROM settings s
WHERE s.id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
`
	if err := tx.QueryRow(ctx, qSettingOK, settingID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SettingGenerationJob{}, true, false, nil
		}
		return service.SettingGenerationJob{}, true, false, err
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
			return service.SettingGenerationJob{}, true, true, errors.New("invalid model")
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SettingGenerationJob{}, true, true, errors.New("invalid model")
		}
		return service.SettingGenerationJob{}, true, true, err
	}

	const qInsert = `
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
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qInsert, settingID, requesterUserID, modelID, prompt, outputCount, jsonbParam(params)).Scan(
		&job.ID,
		&job.Status,
		&job.ModelID,
		&job.Prompt,
		&job.OutputCount,
		&createdAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return service.SettingGenerationJob{}, true, true, errors.New("invalid model")
		}
		return service.SettingGenerationJob{}, true, true, err
	}
	job.SettingID = settingID
	job.CreatedAt = createdAt

	if err := tx.Commit(ctx); err != nil {
		return service.SettingGenerationJob{}, true, true, err
	}

	return job, true, true, nil
}

func (r *SettingRepo) CreateGenerationJobCharged(ctx context.Context, requesterUserID string, projectID string, settingID string, modelID string, prompt string, outputCount int32, params json.RawMessage, creditsCost int) (service.SettingGenerationJob, bool, bool, error) {
	if creditsCost <= 0 {
		return service.SettingGenerationJob{}, false, false, errors.New("credits_cost must be > 0")
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.SettingGenerationJob{}, false, false, err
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
			return service.SettingGenerationJob{}, false, false, nil
		}
		return service.SettingGenerationJob{}, false, false, err
	}

	const qSettingOK = `
SELECT 1
FROM settings s
WHERE s.id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
`
	if err := tx.QueryRow(ctx, qSettingOK, settingID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SettingGenerationJob{}, true, false, nil
		}
		return service.SettingGenerationJob{}, true, false, err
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
			return service.SettingGenerationJob{}, true, true, errors.New("invalid model")
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return service.SettingGenerationJob{}, true, true, errors.New("invalid model")
		}
		return service.SettingGenerationJob{}, true, true, err
	}

	// 1) Insert the job first (so we can use job_id as idempotency key)
	const qInsert = `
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
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qInsert, settingID, requesterUserID, modelID, prompt, outputCount, jsonbParam(params)).Scan(
		&job.ID,
		&job.Status,
		&job.ModelID,
		&job.Prompt,
		&job.OutputCount,
		&createdAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return service.SettingGenerationJob{}, true, true, errors.New("invalid model")
		}
		return service.SettingGenerationJob{}, true, true, err
	}
	job.SettingID = settingID
	job.CreatedAt = createdAt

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
			return service.SettingGenerationJob{}, true, true, errors.New("user not found")
		}
		return service.SettingGenerationJob{}, true, true, err
	}
	if balance < creditsCost {
		return service.SettingGenerationJob{}, true, true, &service.InsufficientCreditsError{Need: creditsCost, Balance: balance}
	}

	spendTypeCode := service.CreditLedgerSpendTypeSettingGenerationJob
	idempotencyKey := fmt.Sprintf("spend:%s:%s", spendTypeCode, job.ID)
	memo := service.CreditLedgerMemoSettingGenerationJobSpend(creditsCost)
	meta, _ := json.Marshal(map[string]any{
		"project_id":                projectID,
		"setting_id":                settingID,
		"setting_generation_job_id": job.ID,
		"model_id":                  modelID,
		"output_count":              outputCount,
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
		return service.SettingGenerationJob{}, true, true, err
	}

	if err := tx.Commit(ctx); err != nil {
		return service.SettingGenerationJob{}, true, true, err
	}

	return job, true, true, nil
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
  generation_prompt_polished,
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
		&s.GenerationPromptPolished,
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
  j.error_message,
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
		&job.ErrorMessage,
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

func (r *SettingRepo) ListActiveGenerationJobsBySettingID(ctx context.Context, requesterUserID string, projectID string, settingID string, limit *int32) ([]service.SettingGenerationJob, bool, bool, error) {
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

	const qSettingOK = `
SELECT 1
FROM settings s
WHERE s.id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
`
	if err := r.pool.QueryRow(ctx, qSettingOK, settingID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, true, false, nil
		}
		return nil, true, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
	SELECT
	  j.id::text,
	  j.status::text,
	  j.model_id::text,
	  j.prompt,
	  j.output_count,
	  j.error_message,
	  j.created_at
	FROM setting_generation_jobs j
	WHERE j.setting_id = $1::uuid
	  AND j.status IN ('queued'::job_status, 'running'::job_status)
	ORDER BY j.created_at DESC, j.id ASC
	`)

	args := []any{settingID}
	if limit != nil {
		args = append(args, *limit)
		sb.WriteString(fmt.Sprintf(" LIMIT $%d", len(args)))
	}

	rows, err := r.pool.Query(ctx, sb.String(), args...)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, true, true, errors.New("invalid setting_id")
		}
		return nil, true, true, err
	}
	defer rows.Close()

	out := make([]service.SettingGenerationJob, 0)
	for rows.Next() {
		var job service.SettingGenerationJob
		var createdAt time.Time
		if err := rows.Scan(
			&job.ID,
			&job.Status,
			&job.ModelID,
			&job.Prompt,
			&job.OutputCount,
			&job.ErrorMessage,
			&createdAt,
		); err != nil {
			return nil, true, true, err
		}
		job.SettingID = settingID
		job.CreatedAt = createdAt
		out = append(out, job)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, err
	}

	return out, true, true, nil
}

func (r *SettingRepo) ListImagesByGenerationJobID(ctx context.Context, requesterUserID string, projectID string, jobID string) ([]service.SettingImage, bool, bool, error) {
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

	const qJobOK = `
SELECT 1
FROM setting_generation_jobs j
JOIN settings s ON s.id = j.setting_id
WHERE s.project_id = $1::uuid
  AND j.id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qJobOK, projectID, jobID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []service.SettingImage{}, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, true, false, errors.New("invalid job_id")
		}
		return nil, true, false, err
	}

	const q = `
SELECT
  si.id::text,
  si.asset_id::text,
  a.url,
  si.source::text,
  si.is_selected,
  si.status::text,
  si.error_message,
  si.created_at
FROM setting_images si
LEFT JOIN assets a ON a.id = si.asset_id
WHERE si.job_id = $1::uuid
ORDER BY si.created_at ASC, si.id ASC
`
	rows, err := r.pool.Query(ctx, q, jobID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, true, true, errors.New("invalid job_id")
		}
		return nil, true, true, err
	}
	defer rows.Close()

	out := make([]service.SettingImage, 0)
	for rows.Next() {
		var img service.SettingImage
		var assetID *string
		var createdAt time.Time
		if err := rows.Scan(
			&img.ID,
			&assetID,
			&img.URL,
			&img.Source,
			&img.IsSelected,
			&img.Status,
			&img.Error,
			&createdAt,
		); err != nil {
			return nil, true, true, err
		}
		img.AssetID = assetID
		img.CreatedAt = createdAt
		out = append(out, img)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, err
	}
	return out, true, true, nil
}

func (r *SettingRepo) ListByProject(ctx context.Context, requesterUserID string, projectID string, settingType *string, name *string, includeImages bool, selectedImagesOnly bool, selectedSettingsOnly bool, limit *int32, offset *int32) ([]service.Setting, bool, error) {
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
  s.generation_prompt_polished,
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
	if selectedSettingsOnly {
		sb.WriteString("  AND sel.id IS NOT NULL\n")
	}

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
			&s.GenerationPromptPolished,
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

	var sbImages strings.Builder
	sbImages.WriteString(`
	SELECT
	  si.id::text,
	  si.setting_id::text,
	  si.asset_id::text,
	  a.url,
	  si.source::text,
	  si.is_selected,
	  si.status::text,
	  si.error_message,
	  si.created_at
	FROM setting_images si
	LEFT JOIN assets a ON a.id = si.asset_id
	WHERE si.setting_id::text = ANY($1::text[])
	`)
	if selectedImagesOnly {
		sbImages.WriteString("  AND si.is_selected = true\n")
	}
	sbImages.WriteString(`
ORDER BY si.setting_id ASC, si.created_at DESC
`)
	imgRows, err := r.pool.Query(ctx, sbImages.String(), settingIDs)
	if err != nil {
		return nil, true, err
	}
	defer imgRows.Close()

	imagesBySettingID := make(map[string][]service.SettingImage, len(out))
	for imgRows.Next() {
		var img service.SettingImage
		var sid string
		var assetID *string
		var createdAt time.Time
		if err := imgRows.Scan(
			&img.ID,
			&sid,
			&assetID,
			&img.URL,
			&img.Source,
			&img.IsSelected,
			&img.Status,
			&img.Error,
			&createdAt,
		); err != nil {
			return nil, true, err
		}
		img.AssetID = assetID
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
	imgs, projectOK, settingOK, imagesOK, err := r.SelectImages(ctx, requesterUserID, projectID, settingID, []string{settingImageID})
	if err != nil || !projectOK || !settingOK || !imagesOK {
		return service.SettingImage{}, projectOK, settingOK, imagesOK, err
	}
	return imgs[0], true, true, true, nil
}

func (r *SettingRepo) SelectImages(ctx context.Context, requesterUserID string, projectID string, settingID string, settingImageIDs []string) ([]service.SettingImage, bool, bool, bool, error) {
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
			return nil, false, false, false, nil
		}
		return nil, false, false, false, err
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
			return nil, true, false, false, nil
		}
		return nil, true, false, false, err
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, true, true, false, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const qCountImages = `
SELECT COUNT(1)
FROM setting_images si
WHERE si.setting_id = $1::uuid
  AND si.id::text = ANY($2::text[])
  AND si.status = 'succeeded'::shot_image_status
`
	var foundCount int
	if err := tx.QueryRow(ctx, qCountImages, settingID, settingImageIDs).Scan(&foundCount); err != nil {
		return nil, true, true, false, err
	}
	if foundCount != len(settingImageIDs) {
		return nil, true, true, false, nil
	}

	const qClear = `
UPDATE setting_images
SET is_selected = false
WHERE setting_id = $1::uuid
	  AND status = 'succeeded'::shot_image_status
`
	if _, err := tx.Exec(ctx, qClear, settingID); err != nil {
		return nil, true, true, true, err
	}

	const qSelect = `
UPDATE setting_images
SET is_selected = true
WHERE setting_id = $1::uuid
  AND id::text = ANY($2::text[])
	  AND status = 'succeeded'::shot_image_status
`
	if _, err := tx.Exec(ctx, qSelect, settingID, settingImageIDs); err != nil {
		return nil, true, true, true, err
	}

	const qImages = `
	SELECT
	  si.id::text,
	  si.asset_id::text,
	  a.url,
	  si.source::text,
	  si.is_selected,
	  si.status::text,
	  si.error_message,
	  si.created_at
	FROM setting_images si
	LEFT JOIN assets a ON a.id = si.asset_id
	WHERE si.setting_id = $1::uuid
	  AND si.id::text = ANY($2::text[])
	  AND si.status = 'succeeded'::shot_image_status
	ORDER BY si.created_at DESC, si.id ASC
	`
	rows, err := tx.Query(ctx, qImages, settingID, settingImageIDs)
	if err != nil {
		return nil, true, true, true, err
	}
	defer rows.Close()

	out := make([]service.SettingImage, 0, len(settingImageIDs))
	for rows.Next() {
		var img service.SettingImage
		var assetID *string
		var createdAt time.Time
		if err := rows.Scan(
			&img.ID,
			&assetID,
			&img.URL,
			&img.Source,
			&img.IsSelected,
			&img.Status,
			&img.Error,
			&createdAt,
		); err != nil {
			return nil, true, true, true, err
		}
		img.AssetID = assetID
		img.CreatedAt = createdAt
		out = append(out, img)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, true, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, true, true, true, err
	}

	return out, true, true, true, nil
}

func (r *SettingRepo) ListImages(ctx context.Context, requesterUserID string, projectID string, settingID string, selected *bool, limit *int32, offset *int32) ([]service.SettingImage, bool, bool, error) {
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

	const qSettingOK = `
SELECT 1
FROM settings s
WHERE s.id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
`
	if err := r.pool.QueryRow(ctx, qSettingOK, settingID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, true, false, nil
		}
		return nil, true, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
	SELECT
	  si.id::text,
	  si.asset_id::text,
	  a.url,
	  si.source::text,
	  si.is_selected,
	  si.status::text,
	  si.error_message,
	  si.created_at
	FROM setting_images si
	LEFT JOIN assets a ON a.id = si.asset_id
	WHERE si.setting_id = $1::uuid
	`)

	args := []any{settingID}
	if selected != nil {
		args = append(args, *selected)
		sb.WriteString(fmt.Sprintf(" AND si.is_selected = $%d", len(args)))
	}

	sb.WriteString(`
ORDER BY si.created_at DESC, si.id ASC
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
		return nil, true, true, err
	}
	defer rows.Close()

	out := make([]service.SettingImage, 0)
	for rows.Next() {
		var img service.SettingImage
		var assetID *string
		var createdAt time.Time
		if err := rows.Scan(
			&img.ID,
			&assetID,
			&img.URL,
			&img.Source,
			&img.IsSelected,
			&img.Status,
			&img.Error,
			&createdAt,
		); err != nil {
			return nil, true, true, err
		}
		img.AssetID = assetID
		img.CreatedAt = createdAt
		out = append(out, img)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, err
	}

	return out, true, true, nil
}

func (r *SettingRepo) CountImages(ctx context.Context, requesterUserID string, projectID string, settingID string, selected *bool) (int64, bool, bool, error) {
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
			return 0, false, false, nil
		}
		return 0, false, false, err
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
			return 0, true, false, nil
		}
		return 0, true, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
SELECT COUNT(1)
FROM setting_images si
WHERE si.setting_id = $1::uuid
`)

	args := []any{settingID}
	if selected != nil {
		args = append(args, *selected)
		sb.WriteString(fmt.Sprintf(" AND si.is_selected = $%d", len(args)))
	}

	var total int64
	if err := r.pool.QueryRow(ctx, sb.String(), args...).Scan(&total); err != nil {
		return 0, true, true, err
	}
	return total, true, true, nil
}

func (r *SettingRepo) DeleteImage(ctx context.Context, requesterUserID string, projectID string, settingID string, settingImageID string) (projectOK bool, settingOK bool, imageOK bool, err error) {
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

	const qSettingOK = `
SELECT 1
FROM settings s
WHERE s.id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
`
	if err := r.pool.QueryRow(ctx, qSettingOK, settingID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, false, nil
		}
		return true, false, false, err
	}

	const qSelected = `
SELECT 1
FROM setting_images si
WHERE si.id = $1::uuid
  AND si.setting_id = $2::uuid
  AND si.is_selected = true
`
	if err := r.pool.QueryRow(ctx, qSelected, settingImageID, settingID).Scan(&ok); err == nil {
		return true, true, true, service.ErrDeleteSelectedSettingImageNotAllowed
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return true, true, false, err
	}

	const qDelete = `
	DELETE FROM setting_images
	WHERE id = $1::uuid
	  AND setting_id = $2::uuid
	RETURNING 1
	`
	if err := r.pool.QueryRow(ctx, qDelete, settingImageID, settingID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, true, false, nil
		}
		return true, true, false, err
	}

	return true, true, true, nil
}

func (r *SettingRepo) AttachImage(ctx context.Context, requesterUserID string, projectID string, settingID string, assetIDOrURL string, source string, selected bool) (service.SettingImage, bool, bool, bool, error) {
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

	assetID := strings.TrimSpace(assetIDOrURL)
	if strings.HasPrefix(assetID, "https://") {
		id, err := getOrCreateSettingImageAssetID(ctx, tx, requesterUserID, assetID)
		if err != nil {
			return service.SettingImage{}, true, true, false, err
		}
		assetID = id
	} else {
		const qAssetOK = `
SELECT kind::text
FROM assets
WHERE id = $1::uuid
`
		var kind string
		if err := tx.QueryRow(ctx, qAssetOK, assetID).Scan(&kind); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return service.SettingImage{}, true, true, false, errors.New("invalid asset_id")
			}
			if errors.Is(err, pgx.ErrNoRows) {
				return service.SettingImage{}, true, true, false, nil
			}
			return service.SettingImage{}, true, true, false, err
		}
		if kind != "setting_image" && kind != "setting_reference_image" {
			return service.SettingImage{}, true, true, false, errors.New("invalid asset kind")
		}
	}

	// Idempotent attach: if already linked, return that row.
	const qExisting = `
	SELECT
	  si.id::text,
	  si.asset_id::text,
	  a.url,
	  si.source::text,
	  si.is_selected,
	  si.status::text,
	  si.error_message,
	  si.created_at
	FROM setting_images si
	LEFT JOIN assets a ON a.id = si.asset_id
	WHERE si.setting_id = $1::uuid
	  AND si.asset_id = $2::uuid
	  AND si.status = 'succeeded'::shot_image_status
	ORDER BY si.created_at DESC
	LIMIT 1
	`
	var img service.SettingImage
	var existingAssetID *string
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qExisting, settingID, assetID).Scan(
		&img.ID,
		&existingAssetID,
		&img.URL,
		&img.Source,
		&img.IsSelected,
		&img.Status,
		&img.Error,
		&createdAt,
	); err == nil {
		img.AssetID = existingAssetID
		img.CreatedAt = createdAt
		if err := tx.Commit(ctx); err != nil {
			return service.SettingImage{}, true, true, true, err
		}
		return img, true, true, true, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return service.SettingImage{}, true, true, true, err
	}

	const qInsert = `
INSERT INTO setting_images (setting_id, asset_id, source, is_selected)
VALUES ($1::uuid, $2::uuid, $3::image_source, $4)
RETURNING id::text, created_at
`
	if err := tx.QueryRow(ctx, qInsert, settingID, assetID, source, selected).Scan(&img.ID, &createdAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.SettingImage{}, true, true, true, errors.New("invalid source")
		}
		return service.SettingImage{}, true, true, true, err
	}
	img.AssetID = &assetID
	img.Source = source
	img.IsSelected = selected
	img.Status = "succeeded"
	img.CreatedAt = createdAt

	const qURL = `
SELECT url
FROM assets
WHERE id = $1::uuid
`
	if err := tx.QueryRow(ctx, qURL, assetID).Scan(&img.URL); err != nil {
		return service.SettingImage{}, true, true, true, err
	}

	if err := tx.Commit(ctx); err != nil {
		return service.SettingImage{}, true, true, true, err
	}
	return img, true, true, true, nil
}

func (r *SettingRepo) Update(ctx context.Context, requesterUserID string, projectID string, settingID string, name *string, description *string, generationPrompt *string, generationPromptPolished *string) (service.Setting, bool, bool, bool, error) {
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
			return service.Setting{}, false, false, false, nil
		}
		return service.Setting{}, false, false, false, err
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
			return service.Setting{}, true, false, false, nil
		}
		return service.Setting{}, true, false, false, err
	}

	const q = `
WITH updated AS (
  UPDATE settings s
  SET
    name = CASE WHEN $3::text IS NULL THEN s.name ELSE $3::text END,
    description = CASE WHEN $4::text IS NULL THEN s.description ELSE NULLIF($4::text, '') END,
    generation_prompt = CASE WHEN $5::text IS NULL THEN s.generation_prompt ELSE NULLIF($5::text, '') END,
    generation_prompt_polished = CASE WHEN $6::text IS NULL THEN s.generation_prompt_polished ELSE NULLIF($6::text, '') END,
    updated_at = now()
  WHERE s.id = $1::uuid
    AND s.project_id = $2::uuid
    AND s.deleted_at IS NULL
  RETURNING
    s.id,
    s.type,
    s.name,
    s.description,
    s.origin,
    s.generation_prompt,
    s.generation_prompt_polished,
    s.preferred_model_id,
    s.created_at,
    s.updated_at
)
SELECT
  updated.id::text,
  updated.type::text,
  updated.name,
  updated.description,
  updated.origin::text,
  updated.generation_prompt,
  updated.generation_prompt_polished,
  updated.preferred_model_id::text,
  updated.created_at,
  updated.updated_at,
  sel.id::text,
  a.id::text,
  a.url
FROM updated
LEFT JOIN LATERAL (
  SELECT si.id, si.asset_id
  FROM setting_images si
  WHERE si.setting_id = updated.id
    AND si.is_selected = true
  ORDER BY si.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
`
	var s service.Setting
	var createdAt time.Time
	var updatedAt time.Time
	if err := r.pool.QueryRow(ctx, q, settingID, projectID, name, description, generationPrompt, generationPromptPolished).Scan(
		&s.ID,
		&s.Type,
		&s.Name,
		&s.Description,
		&s.Origin,
		&s.GenerationPrompt,
		&s.GenerationPromptPolished,
		&s.PreferredModelID,
		&createdAt,
		&updatedAt,
		&s.SelectedImageID,
		&s.SelectedImageAssetID,
		&s.SelectedImageURL,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Setting{}, true, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return service.Setting{}, true, true, false, errors.New("setting already exists")
		}
		return service.Setting{}, true, true, false, err
	}
	s.CreatedAt = createdAt
	s.UpdatedAt = updatedAt
	return s, true, true, true, nil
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
  generation_prompt_polished,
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
		&s.GenerationPromptPolished,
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

func getOrCreateSettingImageAssetID(ctx context.Context, tx pgx.Tx, ownerUserID string, url string) (string, error) {
	const qGet = `
SELECT id::text, kind::text
FROM assets
WHERE storage_key = $1
`
	var id string
	var kind string
	if err := tx.QueryRow(ctx, qGet, url).Scan(&id, &kind); err == nil {
		if kind != "setting_image" {
			return "", errors.New("invalid asset kind")
		}
		return id, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	const qInsert = `
INSERT INTO assets (owner_user_id, kind, storage_key, url)
VALUES ($1::uuid, 'setting_image'::asset_kind, $2, $2)
RETURNING id::text
`
	if err := tx.QueryRow(ctx, qInsert, ownerUserID, url).Scan(&id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if err := tx.QueryRow(ctx, qGet, url).Scan(&id, &kind); err != nil {
				return "", err
			}
			if kind != "setting_image" {
				return "", errors.New("invalid asset kind")
			}
			return id, nil
		}
		return "", err
	}
	return id, nil
}
