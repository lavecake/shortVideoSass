package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ShotRepo struct {
	pool *pgxpool.Pool
}

type settingWithModelRow interface {
	Scan(dest ...any) error
}

func scanSettingWithSelectedImageAndModel(row settingWithModelRow) (service.Setting, error) {
	var out service.Setting
	var modelID *string
	var modelType *string
	var modelProvider *string
	var modelCode *string
	var modelDisplayName *string
	var modelIsActive *bool
	var modelCreatedAt *time.Time

	if err := row.Scan(
		&out.ID,
		&out.Type,
		&out.Name,
		&out.Description,
		&out.Origin,
		&out.GenerationPrompt,
		&out.GenerationPromptPolished,
		&out.PreferredModelID,
		&out.CreatedAt,
		&out.UpdatedAt,
		&out.SelectedImageID,
		&out.SelectedImageAssetID,
		&out.SelectedImageURL,
		&modelID,
		&modelType,
		&modelProvider,
		&modelCode,
		&modelDisplayName,
		&modelIsActive,
		&modelCreatedAt,
	); err != nil {
		return service.Setting{}, err
	}

	if modelID != nil {
		var m service.Model
		m.ID = *modelID
		if modelType != nil {
			m.Type = *modelType
		}
		if modelProvider != nil {
			m.Provider = *modelProvider
		}
		if modelCode != nil {
			m.Code = *modelCode
		}
		if modelDisplayName != nil {
			m.DisplayName = *modelDisplayName
		}
		if modelIsActive != nil {
			m.IsActive = *modelIsActive
		}
		if modelCreatedAt != nil {
			m.CreatedAt = *modelCreatedAt
		}
		out.PreferredModel = &m
	}

	return out, nil
}

func scanShotSettingWithSelectedImageAndModel(row settingWithModelRow) (shotID string, out service.Setting, err error) {
	var modelID *string
	var modelType *string
	var modelProvider *string
	var modelCode *string
	var modelDisplayName *string
	var modelIsActive *bool
	var modelCreatedAt *time.Time

	if err := row.Scan(
		&shotID,
		&out.ID,
		&out.Type,
		&out.Name,
		&out.Description,
		&out.Origin,
		&out.GenerationPrompt,
		&out.GenerationPromptPolished,
		&out.PreferredModelID,
		&out.CreatedAt,
		&out.UpdatedAt,
		&out.SelectedImageID,
		&out.SelectedImageAssetID,
		&out.SelectedImageURL,
		&modelID,
		&modelType,
		&modelProvider,
		&modelCode,
		&modelDisplayName,
		&modelIsActive,
		&modelCreatedAt,
	); err != nil {
		return "", service.Setting{}, err
	}

	if modelID != nil {
		var m service.Model
		m.ID = *modelID
		if modelType != nil {
			m.Type = *modelType
		}
		if modelProvider != nil {
			m.Provider = *modelProvider
		}
		if modelCode != nil {
			m.Code = *modelCode
		}
		if modelDisplayName != nil {
			m.DisplayName = *modelDisplayName
		}
		if modelIsActive != nil {
			m.IsActive = *modelIsActive
		}
		if modelCreatedAt != nil {
			m.CreatedAt = *modelCreatedAt
		}
		out.PreferredModel = &m
	}

	return shotID, out, nil
}

func (r *ShotRepo) ListByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, query *string, limit *int32, offset *int32) ([]service.Shot, bool, bool, error) {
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
	WITH paged_shots AS (
	  SELECT
	    s.id,
	    s.sort_index,
	    s.shot_no,
	    s.description,
	    s.cover,
	    s.status::text AS status,
	    s.duration,
	    s.prompt_video,
	    s.prompt_video_polished,
	    s.prompt_first_frame,
	    s.prompt_first_frame_polished,
	    s.prompt_last_frame,
	    s.created_at,
	    s.updated_at
	  FROM shots s
	  WHERE s.episode_id = $1::uuid
	`)

	args := []any{episodeID}
	if query != nil {
		args = append(args, *query)
		sb.WriteString(fmt.Sprintf(`
	  AND (
	    (s.description IS NOT NULL AND s.description ILIKE '%%' || $%d || '%%')
	    OR EXISTS (
	      SELECT 1
	      FROM shot_characters sc
	      JOIN settings st ON st.id = sc.setting_id
	      WHERE sc.shot_id = s.id
	        AND st.deleted_at IS NULL
	        AND st.name ILIKE '%%' || $%d || '%%'
	    )
	    OR EXISTS (
	      SELECT 1
	      FROM shot_scenes ss
	      JOIN settings st ON st.id = ss.setting_id
	      WHERE ss.shot_id = s.id
	        AND st.deleted_at IS NULL
	        AND st.name ILIKE '%%' || $%d || '%%'
	    )
	    OR EXISTS (
	      SELECT 1
	      FROM shot_items si
	      JOIN settings st ON st.id = si.setting_id
	      WHERE si.shot_id = s.id
	        AND st.deleted_at IS NULL
	        AND st.name ILIKE '%%' || $%d || '%%'
	    )
	  )
	`, len(args), len(args), len(args), len(args)))
	}

	sb.WriteString(`
	  ORDER BY s.sort_index ASC, s.created_at ASC
	`)
	if limit != nil {
		args = append(args, *limit)
		sb.WriteString(fmt.Sprintf(" LIMIT $%d", len(args)))
	}
	if offset != nil {
		args = append(args, *offset)
		sb.WriteString(fmt.Sprintf(" OFFSET $%d", len(args)))
	}

	sb.WriteString(`
	),
	image_counts AS (
	  SELECT si.shot_id, COUNT(1)::bigint AS image_count
	  FROM shot_images si
	  JOIN paged_shots ps ON ps.id = si.shot_id
	  WHERE si.status = 'succeeded'::shot_image_status
	  GROUP BY si.shot_id
	),
	video_counts AS (
	  SELECT sv.shot_id, COUNT(1)::bigint AS video_count
	  FROM shot_videos sv
	  JOIN paged_shots ps ON ps.id = sv.shot_id
	  WHERE sv.status = 'succeeded'::shot_video_status
	  GROUP BY sv.shot_id
	)
	SELECT
	  ps.id::text,
	  ps.sort_index,
	  ps.shot_no,
	  ps.description,
	  ps.cover,
	  ps.status,
	  ps.duration,
	  ps.prompt_video,
	  ps.prompt_video_polished,
	  ps.prompt_first_frame,
	  ps.prompt_first_frame_polished,
	  ps.prompt_last_frame,
	  COALESCE(ic.image_count, 0)::bigint AS image_count,
	  COALESCE(vc.video_count, 0)::bigint AS video_count,
	  ps.created_at,
	  ps.updated_at
	FROM paged_shots ps
	LEFT JOIN image_counts ic ON ic.shot_id = ps.id
	LEFT JOIN video_counts vc ON vc.shot_id = ps.id
	ORDER BY ps.sort_index ASC, ps.created_at ASC
	`)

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
			&s.Cover,
			&s.Status,
			&s.Duration,
			&s.PromptVideo,
			&s.PromptVideoPolished,
			&s.PromptFirstFrame,
			&s.PromptFirstFramePolished,
			&s.PromptLastFrame,
			&s.ImageCount,
			&s.VideoCount,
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

func (r *ShotRepo) CountByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, query *string) (int64, bool, bool, error) {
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

	const qEpisodeOK = `
SELECT 1
FROM episodes e
WHERE e.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qEpisodeOK, episodeID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, true, false, nil
		}
		return 0, true, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
SELECT COUNT(1)
FROM shots s
WHERE s.episode_id = $1::uuid
	`)

	args := []any{episodeID}
	if query != nil {
		args = append(args, *query)
		sb.WriteString(fmt.Sprintf(`
	  AND (
	    (s.description IS NOT NULL AND s.description ILIKE '%%' || $%d || '%%')
	    OR EXISTS (
	      SELECT 1
	      FROM shot_characters sc
	      JOIN settings st ON st.id = sc.setting_id
	      WHERE sc.shot_id = s.id
	        AND st.deleted_at IS NULL
	        AND st.name ILIKE '%%' || $%d || '%%'
	    )
	    OR EXISTS (
	      SELECT 1
	      FROM shot_scenes ss
	      JOIN settings st ON st.id = ss.setting_id
	      WHERE ss.shot_id = s.id
	        AND st.deleted_at IS NULL
	        AND st.name ILIKE '%%' || $%d || '%%'
	    )
	    OR EXISTS (
	      SELECT 1
	      FROM shot_items si
	      JOIN settings st ON st.id = si.setting_id
	      WHERE si.shot_id = s.id
	        AND st.deleted_at IS NULL
	        AND st.name ILIKE '%%' || $%d || '%%'
	    )
	  )
	`, len(args), len(args), len(args), len(args)))
	}
	var total int64
	if err := r.pool.QueryRow(ctx, sb.String(), args...).Scan(&total); err != nil {
		return 0, true, true, err
	}
	return total, true, true, nil
}

func (r *ShotRepo) CreateByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, description *string, duration *float64, promptVideo, promptFirstFrame, promptLastFrame *string) (service.Shot, bool, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.Shot{}, false, false, err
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
			return service.Shot{}, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, false, false, errors.New("invalid project_id")
		}
		return service.Shot{}, false, false, err
	}

	const qEpisodeLock = `
SELECT 1
FROM episodes e
WHERE e.id = $1::uuid
  AND e.project_id = $2::uuid
FOR UPDATE
`
	if err := tx.QueryRow(ctx, qEpisodeLock, episodeID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Shot{}, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, true, false, errors.New("invalid episode_id")
		}
		return service.Shot{}, true, false, err
	}

	const qMaxSortIndex = `
SELECT COALESCE(MAX(s.sort_index), 0)
FROM shots s
WHERE s.episode_id = $1::uuid
`
	var maxSortIndex int64
	if err := tx.QueryRow(ctx, qMaxSortIndex, episodeID).Scan(&maxSortIndex); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, true, true, errors.New("invalid episode_id")
		}
		return service.Shot{}, true, true, err
	}

	const maxInt32 = int64(2147483647)
	nextSortIndex := maxSortIndex + 1
	if nextSortIndex <= 0 || nextSortIndex > maxInt32 {
		return service.Shot{}, true, true, errors.New("sort_index overflow")
	}
	next := int32(nextSortIndex)

	shotNo := next
	const qInsert = `
INSERT INTO shots (episode_id, sort_index, shot_no, description, duration, prompt_video, prompt_first_frame, prompt_last_frame)
VALUES ($1::uuid, $2::int, $3::int, nullif($4::text, ''), $5::numeric, nullif($6::text, ''), nullif($7::text, ''), nullif($8::text, ''))
RETURNING id::text, sort_index, shot_no, description, cover, status, duration, prompt_video, prompt_video_polished, prompt_first_frame, prompt_first_frame_polished, prompt_last_frame, created_at, updated_at
`
	var out service.Shot
	var createdAt, updatedAt time.Time
	if err := tx.QueryRow(ctx, qInsert, episodeID, next, &shotNo, description, duration, promptVideo, promptFirstFrame, promptLastFrame).Scan(
		&out.ID,
		&out.SortIndex,
		&out.ShotNo,
		&out.Description,
		&out.Cover,
		&out.Status,
		&out.Duration,
		&out.PromptVideo,
		&out.PromptVideoPolished,
		&out.PromptFirstFrame,
		&out.PromptFirstFramePolished,
		&out.PromptLastFrame,
		&createdAt,
		&updatedAt,
	); err != nil {
		return service.Shot{}, true, true, err
	}
	out.CreatedAt = createdAt
	out.UpdatedAt = updatedAt

	if err := tx.Commit(ctx); err != nil {
		return service.Shot{}, true, true, err
	}
	return out, true, true, nil
}

func (r *ShotRepo) ReorderByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, shotIDs []string) (projectOK bool, episodeOK bool, err error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, false, err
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
			return false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return false, false, errors.New("invalid project_id")
		}
		return false, false, err
	}

	const qEpisodeOK = `
SELECT 1
FROM episodes e
WHERE e.id = $1::uuid
  AND e.project_id = $2::uuid
FOR UPDATE
`
	if err := tx.QueryRow(ctx, qEpisodeOK, episodeID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, false, errors.New("invalid episode_id")
		}
		return true, false, err
	}

	const qExisting = `
SELECT s.id::text
FROM shots s
WHERE s.episode_id = $1::uuid
ORDER BY s.sort_index ASC
FOR UPDATE
`
	rows, err := tx.Query(ctx, qExisting, episodeID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, true, errors.New("invalid episode_id")
		}
		return true, true, err
	}
	defer rows.Close()

	existingOrdered := make([]string, 0, 64)
	existingIndex := make(map[string]int, 64)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return true, true, err
		}
		if _, ok := existingIndex[id]; ok {
			return true, true, errors.New("shot_ids mismatch")
		}
		existingIndex[id] = len(existingOrdered)
		existingOrdered = append(existingOrdered, id)
	}
	if err := rows.Err(); err != nil {
		return true, true, err
	}

	if len(existingOrdered) == 0 {
		return true, true, errors.New("shot_ids mismatch")
	}

	// Allow partial reorder: the request can contain a subset of shot IDs.
	// We keep all other shots in place and only permute the requested shots
	// within their existing positions (stable for the rest).
	slots := make([]int, 0, len(shotIDs))
	for _, id := range shotIDs {
		idx, ok := existingIndex[id]
		if !ok {
			return true, true, errors.New("shot_ids mismatch")
		}
		slots = append(slots, idx)
	}
	sort.Ints(slots)
	if len(slots) != len(shotIDs) {
		return true, true, errors.New("shot_ids mismatch")
	}

	finalShotIDs := append([]string(nil), existingOrdered...)
	for i, idx := range slots {
		finalShotIDs[idx] = shotIDs[i]
	}

	const qMaxSortIndex = `
SELECT COALESCE(MAX(s.sort_index), 0)
FROM shots s
WHERE s.episode_id = $1::uuid
`
	var maxSortIndex int64
	if err := tx.QueryRow(ctx, qMaxSortIndex, episodeID).Scan(&maxSortIndex); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, true, errors.New("invalid episode_id")
		}
		return true, true, err
	}

	const maxInt32 = int64(2147483647)
	offset := maxSortIndex + 1000
	if offset <= maxSortIndex {
		offset = maxSortIndex + 1
	}
	if offset <= 0 || offset > maxInt32 {
		return true, true, errors.New("sort_index overflow")
	}
	if int64(len(finalShotIDs))+offset > maxInt32 {
		return true, true, errors.New("sort_index overflow")
	}
	offsetInt := int32(offset)

	const qShiftUp = `
UPDATE shots
SET sort_index = sort_index + $2::int,
    shot_no = sort_index + $2::int,
    updated_at = now()
WHERE episode_id = $1::uuid
`
	if _, err := tx.Exec(ctx, qShiftUp, episodeID, offsetInt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, true, errors.New("invalid episode_id")
		}
		return true, true, err
	}

	const qApplyOrder = `
WITH ord AS (
  SELECT (t.shot_id)::uuid AS shot_id, t.ord::int AS ord
  FROM unnest($2::text[]) WITH ORDINALITY AS t(shot_id, ord)
)
UPDATE shots s
SET sort_index = ord.ord,
    updated_at = now()
FROM ord
	WHERE s.id = ord.shot_id
	  AND s.episode_id = $1::uuid
`
	tag, err := tx.Exec(ctx, qApplyOrder, episodeID, finalShotIDs)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, true, errors.New("invalid shot_ids")
		}
		return true, true, err
	}
	if tag.RowsAffected() != int64(len(finalShotIDs)) {
		return true, true, errors.New("shot_ids mismatch")
	}

	const qSyncShotNo = `
UPDATE shots
SET shot_no = sort_index,
    updated_at = now()
WHERE episode_id = $1::uuid
`
	if _, err := tx.Exec(ctx, qSyncShotNo, episodeID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, true, errors.New("invalid episode_id")
		}
		return true, true, err
	}

	if err := tx.Commit(ctx); err != nil {
		return true, true, err
	}

	return true, true, nil
}

func (r *ShotRepo) GetDetail(ctx context.Context, requesterUserID string, projectID string, shotID string) (service.ShotDetail, bool, bool, error) {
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
			return service.ShotDetail{}, false, false, nil
		}
		return service.ShotDetail{}, false, false, err
	}

	const qShot = `
	SELECT
	  s.id::text,
	  s.episode_id::text,
	  s.sort_index,
	  s.shot_no,
	  s.description,
	  s.cover,
	  s.status::text,
	  s.duration,
	  s.prompt_video,
	  s.prompt_video_polished,
	  s.prompt_first_frame,
	  s.prompt_first_frame_polished,
	  s.prompt_last_frame,
	  s.adopted_video_id::text,
	  av.id::text,
	  av.asset_id::text,
	  a.url,
	  av.job_id::text,
	  av.created_at,
	  s.created_at,
	  s.updated_at
	FROM shots s
	JOIN episodes e ON e.id = s.episode_id
	LEFT JOIN shot_videos av ON av.id = s.adopted_video_id
	LEFT JOIN assets a ON a.id = av.asset_id
	WHERE s.id = $1::uuid
	  AND e.project_id = $2::uuid
	`
	var shot service.ShotDetailShot
	var adoptedVideoRowID *string
	var adoptedVideoAssetID *string
	var adoptedVideoURL *string
	var adoptedVideoJobID *string
	var adoptedVideoCreatedAt *time.Time
	if err := r.pool.QueryRow(ctx, qShot, shotID, projectID).Scan(
		&shot.ID,
		&shot.EpisodeID,
		&shot.SortIndex,
		&shot.ShotNo,
		&shot.Description,
		&shot.Cover,
		&shot.Status,
		&shot.Duration,
		&shot.PromptVideo,
		&shot.PromptVideoPolished,
		&shot.PromptFirstFrame,
		&shot.PromptFirstFramePolished,
		&shot.PromptLastFrame,
		&shot.AdoptedVideoID,
		&adoptedVideoRowID,
		&adoptedVideoAssetID,
		&adoptedVideoURL,
		&adoptedVideoJobID,
		&adoptedVideoCreatedAt,
		&shot.CreatedAt,
		&shot.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotDetail{}, true, false, nil
		}
		return service.ShotDetail{}, true, false, err
	}

	if adoptedVideoRowID != nil && adoptedVideoAssetID != nil && adoptedVideoCreatedAt != nil {
		shot.AdoptedVideo = &service.ShotVideo{
			ID:        *adoptedVideoRowID,
			AssetID:   adoptedVideoAssetID,
			URL:       adoptedVideoURL,
			JobID:     adoptedVideoJobID,
			Status:    "succeeded",
			Error:     nil,
			CreatedAt: *adoptedVideoCreatedAt,
		}
	}

	detail := service.ShotDetail{
		Shot:       shot,
		Scenes:     []service.Setting{},
		Characters: []service.Setting{},
		Items:      []service.Setting{},
	}

	const qScenes = `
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
  a.url,
  m.id::text,
  m.type::text,
  m.provider,
  m.code,
  m.display_name,
  m.is_active,
  m.created_at
FROM shot_scenes ss
JOIN settings s ON s.id = ss.setting_id
LEFT JOIN LATERAL (
  SELECT si.id, si.asset_id
  FROM setting_images si
  WHERE si.setting_id = s.id
    AND si.is_selected = true
  ORDER BY si.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
LEFT JOIN models m ON m.id = s.preferred_model_id
WHERE ss.shot_id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'scene'::setting_type
ORDER BY ss.created_at ASC, s.name ASC
`
	sceneRows, err := r.pool.Query(ctx, qScenes, shotID, projectID)
	if err != nil {
		return service.ShotDetail{}, true, true, err
	}
	defer sceneRows.Close()

	for sceneRows.Next() {
		sc, err := scanSettingWithSelectedImageAndModel(sceneRows)
		if err != nil {
			return service.ShotDetail{}, true, true, err
		}
		detail.Scenes = append(detail.Scenes, sc)
	}
	if err := sceneRows.Err(); err != nil {
		return service.ShotDetail{}, true, true, err
	}

	const qCharacters = `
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
  a.url,
  m.id::text,
  m.type::text,
  m.provider,
  m.code,
  m.display_name,
  m.is_active,
  m.created_at
FROM shot_characters sc
JOIN settings s ON s.id = sc.setting_id
LEFT JOIN LATERAL (
  SELECT si.id, si.asset_id
  FROM setting_images si
  WHERE si.setting_id = s.id
    AND si.is_selected = true
  ORDER BY si.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
LEFT JOIN models m ON m.id = s.preferred_model_id
WHERE sc.shot_id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'character'::setting_type
ORDER BY sc.created_at ASC, s.name ASC
`
	rows, err := r.pool.Query(ctx, qCharacters, shotID, projectID)
	if err != nil {
		return service.ShotDetail{}, true, true, err
	}
	defer rows.Close()

	for rows.Next() {
		ch, err := scanSettingWithSelectedImageAndModel(rows)
		if err != nil {
			return service.ShotDetail{}, true, true, err
		}
		detail.Characters = append(detail.Characters, ch)
	}
	if err := rows.Err(); err != nil {
		return service.ShotDetail{}, true, true, err
	}

	const qItems = `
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
  a.url,
  m.id::text,
  m.type::text,
  m.provider,
  m.code,
  m.display_name,
  m.is_active,
  m.created_at
FROM shot_items si
JOIN settings s ON s.id = si.setting_id
LEFT JOIN LATERAL (
  SELECT ssi.id, ssi.asset_id
  FROM setting_images ssi
  WHERE ssi.setting_id = s.id
    AND ssi.is_selected = true
  ORDER BY ssi.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
LEFT JOIN models m ON m.id = s.preferred_model_id
WHERE si.shot_id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'item'::setting_type
ORDER BY si.created_at ASC, s.name ASC
`
	itemRows, err := r.pool.Query(ctx, qItems, shotID, projectID)
	if err != nil {
		return service.ShotDetail{}, true, true, err
	}
	defer itemRows.Close()

	for itemRows.Next() {
		it, err := scanSettingWithSelectedImageAndModel(itemRows)
		if err != nil {
			return service.ShotDetail{}, true, true, err
		}
		detail.Items = append(detail.Items, it)
	}
	if err := itemRows.Err(); err != nil {
		return service.ShotDetail{}, true, true, err
	}

	return detail, true, true, nil
}

func (r *ShotRepo) UpdateDescription(ctx context.Context, requesterUserID string, projectID string, shotID string, description *string) (service.Shot, bool, bool, error) {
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
			return service.Shot{}, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, false, false, errors.New("invalid project_id")
		}
		return service.Shot{}, false, false, err
	}

	const q = `
UPDATE shots s
SET description = NULLIF($3::text, ''),
    updated_at = now()
FROM episodes e
WHERE s.id = $1::uuid
  AND s.episode_id = e.id
  AND e.project_id = $2::uuid
RETURNING
  s.id::text,
  s.sort_index,
  s.shot_no,
  s.description,
  s.cover,
  s.status::text,
  s.duration,
  s.prompt_video,
  s.prompt_video_polished,
  s.prompt_first_frame,
  s.prompt_first_frame_polished,
  s.prompt_last_frame,
  s.created_at,
  s.updated_at
`
	var out service.Shot
	var createdAt time.Time
	var updatedAt time.Time
	if err := r.pool.QueryRow(ctx, q, shotID, projectID, description).Scan(
		&out.ID,
		&out.SortIndex,
		&out.ShotNo,
		&out.Description,
		&out.Cover,
		&out.Status,
		&out.Duration,
		&out.PromptVideo,
		&out.PromptVideoPolished,
		&out.PromptFirstFrame,
		&out.PromptFirstFramePolished,
		&out.PromptLastFrame,
		&createdAt,
		&updatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Shot{}, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, true, false, errors.New("invalid shot_id")
		}
		return service.Shot{}, true, false, err
	}
	out.CreatedAt = createdAt
	out.UpdatedAt = updatedAt
	return out, true, true, nil
}

func (r *ShotRepo) UpdateCover(ctx context.Context, requesterUserID string, projectID string, shotID string, cover *string) (service.Shot, bool, bool, error) {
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
			return service.Shot{}, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, false, false, errors.New("invalid project_id")
		}
		return service.Shot{}, false, false, err
	}

	const q = `
UPDATE shots s
SET cover = $3::text,
    updated_at = now()
FROM episodes e
WHERE s.id = $1::uuid
  AND s.episode_id = e.id
  AND e.project_id = $2::uuid
RETURNING
  s.id::text,
  s.sort_index,
  s.shot_no,
  s.description,
  s.cover,
  s.status::text,
  s.duration,
  s.prompt_video,
  s.prompt_video_polished,
  s.prompt_first_frame,
  s.prompt_first_frame_polished,
  s.prompt_last_frame,
  s.created_at,
  s.updated_at
`
	var out service.Shot
	var createdAt time.Time
	var updatedAt time.Time
	if err := r.pool.QueryRow(ctx, q, shotID, projectID, cover).Scan(
		&out.ID,
		&out.SortIndex,
		&out.ShotNo,
		&out.Description,
		&out.Cover,
		&out.Status,
		&out.Duration,
		&out.PromptVideo,
		&out.PromptVideoPolished,
		&out.PromptFirstFrame,
		&out.PromptFirstFramePolished,
		&out.PromptLastFrame,
		&createdAt,
		&updatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Shot{}, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, true, false, errors.New("invalid shot_id")
		}
		return service.Shot{}, true, false, err
	}
	out.CreatedAt = createdAt
	out.UpdatedAt = updatedAt
	return out, true, true, nil
}

func (r *ShotRepo) UpdatePolishedPrompts(ctx context.Context, requesterUserID string, projectID string, shotID string, promptVideoPolished *string, promptFirstFramePolished *string) (service.Shot, bool, bool, error) {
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
			return service.Shot{}, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, false, false, errors.New("invalid project_id")
		}
		return service.Shot{}, false, false, err
	}

	const q = `
UPDATE shots s
SET
  prompt_video_polished = CASE WHEN $3::text IS NULL THEN s.prompt_video_polished ELSE NULLIF($3::text, '') END,
  prompt_first_frame_polished = CASE WHEN $4::text IS NULL THEN s.prompt_first_frame_polished ELSE NULLIF($4::text, '') END,
  updated_at = now()
FROM episodes e
WHERE s.id = $1::uuid
  AND s.episode_id = e.id
  AND e.project_id = $2::uuid
RETURNING
  s.id::text,
  s.sort_index,
  s.shot_no,
  s.description,
  s.cover,
  s.status::text,
  s.duration,
  s.prompt_video,
  s.prompt_video_polished,
  s.prompt_first_frame,
  s.prompt_first_frame_polished,
  s.prompt_last_frame,
  s.created_at,
  s.updated_at
`
	var out service.Shot
	var createdAt time.Time
	var updatedAt time.Time
	if err := r.pool.QueryRow(ctx, q, shotID, projectID, promptVideoPolished, promptFirstFramePolished).Scan(
		&out.ID,
		&out.SortIndex,
		&out.ShotNo,
		&out.Description,
		&out.Cover,
		&out.Status,
		&out.Duration,
		&out.PromptVideo,
		&out.PromptVideoPolished,
		&out.PromptFirstFrame,
		&out.PromptFirstFramePolished,
		&out.PromptLastFrame,
		&createdAt,
		&updatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Shot{}, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, true, false, errors.New("invalid shot_id")
		}
		return service.Shot{}, true, false, err
	}
	out.CreatedAt = createdAt
	out.UpdatedAt = updatedAt
	return out, true, true, nil
}

func (r *ShotRepo) ListScenes(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.Setting, bool, bool, error) {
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

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, true, false, nil
		}
		return nil, true, false, err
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
  a.url,
  m.id::text,
  m.type::text,
  m.provider,
  m.code,
  m.display_name,
  m.is_active,
  m.created_at
FROM shot_scenes ss
JOIN settings s ON s.id = ss.setting_id
LEFT JOIN LATERAL (
  SELECT si.id, si.asset_id
  FROM setting_images si
  WHERE si.setting_id = s.id
    AND si.is_selected = true
  ORDER BY si.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
LEFT JOIN models m ON m.id = s.preferred_model_id
WHERE ss.shot_id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'scene'::setting_type
ORDER BY ss.created_at ASC, s.name ASC
`)

	args := []any{shotID, projectID}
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

	out := make([]service.Setting, 0)
	for rows.Next() {
		sc, err := scanSettingWithSelectedImageAndModel(rows)
		if err != nil {
			return nil, true, true, err
		}
		out = append(out, sc)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, err
	}

	return out, true, true, nil
}

func (r *ShotRepo) ListCharacters(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.Setting, bool, bool, error) {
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

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, true, false, nil
		}
		return nil, true, false, err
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
  a.url,
  m.id::text,
  m.type::text,
  m.provider,
  m.code,
  m.display_name,
  m.is_active,
  m.created_at
FROM shot_characters sc
JOIN settings s ON s.id = sc.setting_id
LEFT JOIN LATERAL (
  SELECT si.id, si.asset_id
  FROM setting_images si
  WHERE si.setting_id = s.id
    AND si.is_selected = true
  ORDER BY si.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
LEFT JOIN models m ON m.id = s.preferred_model_id
WHERE sc.shot_id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'character'::setting_type
ORDER BY sc.created_at ASC, s.name ASC
`)

	args := []any{shotID, projectID}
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

	out := make([]service.Setting, 0)
	for rows.Next() {
		ch, err := scanSettingWithSelectedImageAndModel(rows)
		if err != nil {
			return nil, true, true, err
		}
		out = append(out, ch)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, err
	}
	return out, true, true, nil
}

func (r *ShotRepo) ListItems(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.Setting, bool, bool, error) {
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

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, true, false, nil
		}
		return nil, true, false, err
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
  a.url,
  m.id::text,
  m.type::text,
  m.provider,
  m.code,
  m.display_name,
  m.is_active,
  m.created_at
FROM shot_items si
JOIN settings s ON s.id = si.setting_id
LEFT JOIN LATERAL (
  SELECT ssi.id, ssi.asset_id
  FROM setting_images ssi
  WHERE ssi.setting_id = s.id
    AND ssi.is_selected = true
  ORDER BY ssi.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
LEFT JOIN models m ON m.id = s.preferred_model_id
WHERE si.shot_id = $1::uuid
  AND s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'item'::setting_type
ORDER BY si.created_at ASC, s.name ASC
`)

	args := []any{shotID, projectID}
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

	out := make([]service.Setting, 0)
	for rows.Next() {
		it, err := scanSettingWithSelectedImageAndModel(rows)
		if err != nil {
			return nil, true, true, err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, err
	}
	return out, true, true, nil
}

func (r *ShotRepo) ReplaceScenes(ctx context.Context, requesterUserID string, projectID string, shotID string, sceneSettingIDs []string) (projectOK bool, shotOK bool, err error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, false, err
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
			return false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return false, false, errors.New("invalid project_id")
		}
		return false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
FOR UPDATE
`
	if err := tx.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, false, errors.New("invalid shot_id")
		}
		return true, false, err
	}

	// Validate all setting ids (scene type, same project, not soft-deleted).
	if len(sceneSettingIDs) > 0 {
		const qValidate = `
WITH input AS (
  SELECT (x)::uuid AS id
  FROM unnest($1::text[]) AS x
)
SELECT COUNT(*)
FROM input i
JOIN settings s ON s.id = i.id
WHERE s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'scene'::setting_type
`
		var cnt int64
		if err := tx.QueryRow(ctx, qValidate, sceneSettingIDs, projectID).Scan(&cnt); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return true, true, errors.New("invalid setting_ids")
			}
			return true, true, err
		}
		if cnt != int64(len(sceneSettingIDs)) {
			return true, true, errors.New("scene setting not found")
		}
	}

	// Clear old links.
	const qDeleteLinks = `
DELETE FROM shot_scenes
WHERE shot_id = $1::uuid
`
	if _, err := tx.Exec(ctx, qDeleteLinks, shotID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, true, errors.New("invalid shot_id")
		}
		return true, true, err
	}

	// Insert new links.
	if len(sceneSettingIDs) > 0 {
		const qInsert = `
INSERT INTO shot_scenes (shot_id, setting_id)
SELECT $1::uuid, (x)::uuid
FROM unnest($2::text[]) AS x
`
		if _, err := tx.Exec(ctx, qInsert, shotID, sceneSettingIDs); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return true, true, errors.New("invalid setting_ids")
			}
			return true, true, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return true, true, err
	}
	return true, true, nil
}

func (r *ShotRepo) ReplaceCharacters(ctx context.Context, requesterUserID string, projectID string, shotID string, characterSettingIDs []string) (projectOK bool, shotOK bool, err error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, false, err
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
			return false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return false, false, errors.New("invalid project_id")
		}
		return false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
FOR UPDATE
`
	if err := tx.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, false, errors.New("invalid shot_id")
		}
		return true, false, err
	}

	if len(characterSettingIDs) > 0 {
		const qValidate = `
WITH input AS (
  SELECT (x)::uuid AS id
  FROM unnest($1::text[]) AS x
)
SELECT COUNT(*)
FROM input i
JOIN settings s ON s.id = i.id
WHERE s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'character'::setting_type
`
		var cnt int64
		if err := tx.QueryRow(ctx, qValidate, characterSettingIDs, projectID).Scan(&cnt); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return true, true, errors.New("invalid setting_ids")
			}
			return true, true, err
		}
		if cnt != int64(len(characterSettingIDs)) {
			return true, true, errors.New("character setting not found")
		}
	}

	const qDeleteLinks = `
DELETE FROM shot_characters
WHERE shot_id = $1::uuid
`
	if _, err := tx.Exec(ctx, qDeleteLinks, shotID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, true, errors.New("invalid shot_id")
		}
		return true, true, err
	}

	if len(characterSettingIDs) > 0 {
		const qInsert = `
INSERT INTO shot_characters (shot_id, setting_id)
SELECT $1::uuid, (x)::uuid
FROM unnest($2::text[]) AS x
`
		if _, err := tx.Exec(ctx, qInsert, shotID, characterSettingIDs); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return true, true, errors.New("invalid setting_ids")
			}
			return true, true, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return true, true, err
	}
	return true, true, nil
}

func (r *ShotRepo) ReplaceItems(ctx context.Context, requesterUserID string, projectID string, shotID string, itemSettingIDs []string) (projectOK bool, shotOK bool, err error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, false, err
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
			return false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return false, false, errors.New("invalid project_id")
		}
		return false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
FOR UPDATE
`
	if err := tx.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, false, errors.New("invalid shot_id")
		}
		return true, false, err
	}

	if len(itemSettingIDs) > 0 {
		const qValidate = `
WITH input AS (
  SELECT (x)::uuid AS id
  FROM unnest($1::text[]) AS x
)
SELECT COUNT(*)
FROM input i
JOIN settings s ON s.id = i.id
WHERE s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'item'::setting_type
`
		var cnt int64
		if err := tx.QueryRow(ctx, qValidate, itemSettingIDs, projectID).Scan(&cnt); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return true, true, errors.New("invalid setting_ids")
			}
			return true, true, err
		}
		if cnt != int64(len(itemSettingIDs)) {
			return true, true, errors.New("item setting not found")
		}
	}

	const qDeleteLinks = `
DELETE FROM shot_items
WHERE shot_id = $1::uuid
`
	if _, err := tx.Exec(ctx, qDeleteLinks, shotID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return true, true, errors.New("invalid shot_id")
		}
		return true, true, err
	}

	if len(itemSettingIDs) > 0 {
		const qInsert = `
INSERT INTO shot_items (shot_id, setting_id)
SELECT $1::uuid, (x)::uuid
FROM unnest($2::text[]) AS x
`
		if _, err := tx.Exec(ctx, qInsert, shotID, itemSettingIDs); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
				return true, true, errors.New("invalid setting_ids")
			}
			return true, true, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return true, true, err
	}
	return true, true, nil
}

func (r *ShotRepo) ListVideos(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotVideo, bool, bool, error) {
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

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, true, false, nil
		}
		return nil, true, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
SELECT
  sv.id::text,
  sv.asset_id::text,
  a.url,
  sv.job_id::text,
  sv.status::text,
  sv.error_message,
  sv.created_at
FROM shot_videos sv
LEFT JOIN assets a ON a.id = sv.asset_id
WHERE sv.shot_id = $1::uuid
ORDER BY sv.created_at DESC, sv.id ASC
`)

	args := []any{shotID}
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

	out := make([]service.ShotVideo, 0)
	for rows.Next() {
		var v service.ShotVideo
		var assetID *string
		var createdAt time.Time
		if err := rows.Scan(
			&v.ID,
			&assetID,
			&v.URL,
			&v.JobID,
			&v.Status,
			&v.Error,
			&createdAt,
		); err != nil {
			return nil, true, true, err
		}
		v.AssetID = assetID
		v.CreatedAt = createdAt
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, err
	}
	return out, true, true, nil
}

func (r *ShotRepo) CountVideos(ctx context.Context, requesterUserID string, projectID string, shotID string) (int64, bool, bool, error) {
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

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, true, false, nil
		}
		return 0, true, false, err
	}

	const q = `
SELECT COUNT(1)
FROM shot_videos sv
WHERE sv.shot_id = $1::uuid
`
	var total int64
	if err := r.pool.QueryRow(ctx, q, shotID).Scan(&total); err != nil {
		return 0, true, true, err
	}
	return total, true, true, nil
}

func (r *ShotRepo) ListAdoptedVideosByProject(ctx context.Context, requesterUserID string, projectID string, query *string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, bool, error) {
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
			return nil, false, nil
		}
		return nil, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
SELECT
  e.id::text,
  e.episode_no,
  s.id::text,
  s.sort_index,
  s.shot_no,
  s.description,
  sv.id::text,
  sv.asset_id::text,
  a.url,
  sv.job_id::text,
  sv.status::text,
  sv.error_message,
  sv.created_at
FROM shots s
JOIN episodes e ON e.id = s.episode_id
JOIN shot_videos sv ON sv.id = s.adopted_video_id
LEFT JOIN assets a ON a.id = sv.asset_id
WHERE e.project_id = $1::uuid
`)

	args := []any{projectID}
	if query != nil {
		args = append(args, *query)
		sb.WriteString(fmt.Sprintf(`
  AND (
    s.description ILIKE '%%' || $%d || '%%' ESCAPE '\\'
    OR EXISTS (
      SELECT 1
      FROM shot_scenes ss
      JOIN settings st ON st.id = ss.setting_id
      WHERE ss.shot_id = s.id
        AND st.deleted_at IS NULL
        AND st.project_id = $1::uuid
        AND st.name ILIKE '%%' || $%d || '%%' ESCAPE '\\'
    )
    OR EXISTS (
      SELECT 1
      FROM shot_characters sc
      JOIN settings st ON st.id = sc.setting_id
      WHERE sc.shot_id = s.id
        AND st.deleted_at IS NULL
        AND st.project_id = $1::uuid
        AND st.name ILIKE '%%' || $%d || '%%' ESCAPE '\\'
    )
    OR EXISTS (
      SELECT 1
      FROM shot_items si
      JOIN settings st ON st.id = si.setting_id
      WHERE si.shot_id = s.id
        AND st.deleted_at IS NULL
        AND st.project_id = $1::uuid
        AND st.name ILIKE '%%' || $%d || '%%' ESCAPE '\\'
    )
  )
`, len(args), len(args), len(args), len(args)))
	}

	sb.WriteString(`
ORDER BY e.episode_no ASC, s.sort_index ASC, sv.id ASC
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

	out := make([]service.AdoptedShotVideo, 0)
	for rows.Next() {
		var item service.AdoptedShotVideo
		var v service.ShotVideo
		var assetID *string
		var createdAt time.Time
		if err := rows.Scan(
			&item.EpisodeID,
			&item.EpisodeNo,
			&item.ShotID,
			&item.ShotSortIndex,
			&item.ShotNo,
			&item.ShotDescription,
			&v.ID,
			&assetID,
			&v.URL,
			&v.JobID,
			&v.Status,
			&v.Error,
			&createdAt,
		); err != nil {
			return nil, true, err
		}
		v.AssetID = assetID
		v.CreatedAt = createdAt
		item.Video = v
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, true, err
	}

	if len(out) == 0 {
		return out, true, nil
	}

	shotIDs := make([]string, 0, len(out))
	for _, it := range out {
		shotIDs = append(shotIDs, it.ShotID)
	}

	scenesByShotID, err := r.listScenesByShotIDs(ctx, projectID, shotIDs)
	if err != nil {
		return nil, true, err
	}
	charactersByShotID, err := r.listCharactersByShotIDs(ctx, projectID, shotIDs)
	if err != nil {
		return nil, true, err
	}
	itemsByShotID, err := r.listItemsByShotIDs(ctx, projectID, shotIDs)
	if err != nil {
		return nil, true, err
	}

	for i := range out {
		out[i].Scenes = scenesByShotID[out[i].ShotID]
		out[i].Characters = charactersByShotID[out[i].ShotID]
		out[i].Items = itemsByShotID[out[i].ShotID]
	}

	return out, true, nil
}

func (r *ShotRepo) CountAdoptedVideosByProject(ctx context.Context, requesterUserID string, projectID string, query *string) (int64, bool, error) {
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
			return 0, false, nil
		}
		return 0, false, err
	}

	var sb strings.Builder
	sb.WriteString(`
SELECT COUNT(1)
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE e.project_id = $1::uuid
  AND s.adopted_video_id IS NOT NULL
`)

	args := []any{projectID}
	if query != nil {
		args = append(args, *query)
		sb.WriteString(fmt.Sprintf(`
  AND (
    s.description ILIKE '%%' || $%d || '%%' ESCAPE '\\'
    OR EXISTS (
      SELECT 1
      FROM shot_scenes ss
      JOIN settings st ON st.id = ss.setting_id
      WHERE ss.shot_id = s.id
        AND st.deleted_at IS NULL
        AND st.project_id = $1::uuid
        AND st.name ILIKE '%%' || $%d || '%%' ESCAPE '\\'
    )
    OR EXISTS (
      SELECT 1
      FROM shot_characters sc
      JOIN settings st ON st.id = sc.setting_id
      WHERE sc.shot_id = s.id
        AND st.deleted_at IS NULL
        AND st.project_id = $1::uuid
        AND st.name ILIKE '%%' || $%d || '%%' ESCAPE '\\'
    )
    OR EXISTS (
      SELECT 1
      FROM shot_items si
      JOIN settings st ON st.id = si.setting_id
      WHERE si.shot_id = s.id
        AND st.deleted_at IS NULL
        AND st.project_id = $1::uuid
        AND st.name ILIKE '%%' || $%d || '%%' ESCAPE '\\'
    )
  )
`, len(args), len(args), len(args), len(args)))
	}

	var total int64
	if err := r.pool.QueryRow(ctx, sb.String(), args...).Scan(&total); err != nil {
		return 0, true, err
	}
	return total, true, nil
}

func (r *ShotRepo) listScenesByShotIDs(ctx context.Context, projectID string, shotIDs []string) (map[string][]service.Setting, error) {
	if len(shotIDs) == 0 {
		return map[string][]service.Setting{}, nil
	}

	const q = `
WITH input AS (
  SELECT (x)::uuid AS shot_id
  FROM unnest($1::text[]) AS x
)
SELECT
  ss.shot_id::text,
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
  a.url,
  m.id::text,
  m.type::text,
  m.provider,
  m.code,
  m.display_name,
  m.is_active,
  m.created_at
FROM input i
JOIN shot_scenes ss ON ss.shot_id = i.shot_id
JOIN settings s ON s.id = ss.setting_id
LEFT JOIN LATERAL (
  SELECT si.id, si.asset_id
  FROM setting_images si
  WHERE si.setting_id = s.id
    AND si.is_selected = true
  ORDER BY si.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
LEFT JOIN models m ON m.id = s.preferred_model_id
WHERE s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'scene'::setting_type
ORDER BY ss.created_at ASC, s.name ASC
`

	rows, err := r.pool.Query(ctx, q, shotIDs, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string][]service.Setting)
	for rows.Next() {
		shotID, setting, err := scanShotSettingWithSelectedImageAndModel(rows)
		if err != nil {
			return nil, err
		}
		out[shotID] = append(out[shotID], setting)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *ShotRepo) listCharactersByShotIDs(ctx context.Context, projectID string, shotIDs []string) (map[string][]service.Setting, error) {
	if len(shotIDs) == 0 {
		return map[string][]service.Setting{}, nil
	}

	const q = `
WITH input AS (
  SELECT (x)::uuid AS shot_id
  FROM unnest($1::text[]) AS x
)
SELECT
  sc.shot_id::text,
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
  a.url,
  m.id::text,
  m.type::text,
  m.provider,
  m.code,
  m.display_name,
  m.is_active,
  m.created_at
FROM input i
JOIN shot_characters sc ON sc.shot_id = i.shot_id
JOIN settings s ON s.id = sc.setting_id
LEFT JOIN LATERAL (
  SELECT si.id, si.asset_id
  FROM setting_images si
  WHERE si.setting_id = s.id
    AND si.is_selected = true
  ORDER BY si.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
LEFT JOIN models m ON m.id = s.preferred_model_id
WHERE s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'character'::setting_type
ORDER BY sc.created_at ASC, s.name ASC
`

	rows, err := r.pool.Query(ctx, q, shotIDs, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string][]service.Setting)
	for rows.Next() {
		shotID, setting, err := scanShotSettingWithSelectedImageAndModel(rows)
		if err != nil {
			return nil, err
		}
		out[shotID] = append(out[shotID], setting)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *ShotRepo) listItemsByShotIDs(ctx context.Context, projectID string, shotIDs []string) (map[string][]service.Setting, error) {
	if len(shotIDs) == 0 {
		return map[string][]service.Setting{}, nil
	}

	const q = `
WITH input AS (
  SELECT (x)::uuid AS shot_id
  FROM unnest($1::text[]) AS x
)
SELECT
  si.shot_id::text,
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
  a.url,
  m.id::text,
  m.type::text,
  m.provider,
  m.code,
  m.display_name,
  m.is_active,
  m.created_at
FROM input i
JOIN shot_items si ON si.shot_id = i.shot_id
JOIN settings s ON s.id = si.setting_id
LEFT JOIN LATERAL (
  SELECT ssi.id, ssi.asset_id
  FROM setting_images ssi
  WHERE ssi.setting_id = s.id
    AND ssi.is_selected = true
  ORDER BY ssi.created_at DESC
  LIMIT 1
) sel ON true
LEFT JOIN assets a ON a.id = sel.asset_id
LEFT JOIN models m ON m.id = s.preferred_model_id
WHERE s.project_id = $2::uuid
  AND s.deleted_at IS NULL
  AND s.type = 'item'::setting_type
ORDER BY si.created_at ASC, s.name ASC
`

	rows, err := r.pool.Query(ctx, q, shotIDs, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string][]service.Setting)
	for rows.Next() {
		shotID, setting, err := scanShotSettingWithSelectedImageAndModel(rows)
		if err != nil {
			return nil, err
		}
		out[shotID] = append(out[shotID], setting)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *ShotRepo) ListImages(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotImage, bool, bool, error) {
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

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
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
  si.job_id::text,
  si.status::text,
  si.error_message,
  si.created_at
FROM shot_images si
LEFT JOIN assets a ON a.id = si.asset_id
WHERE si.shot_id = $1::uuid
ORDER BY si.created_at DESC, si.id ASC
`)

	args := []any{shotID}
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

	out := make([]service.ShotImage, 0)
	for rows.Next() {
		var img service.ShotImage
		var assetID *string
		var createdAt time.Time
		if err := rows.Scan(
			&img.ID,
			&assetID,
			&img.URL,
			&img.Source,
			&img.JobID,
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

func (r *ShotRepo) CountImages(ctx context.Context, requesterUserID string, projectID string, shotID string) (int64, bool, bool, error) {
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

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, true, false, nil
		}
		return 0, true, false, err
	}

	const q = `
SELECT COUNT(1)
FROM shot_images si
WHERE si.shot_id = $1::uuid
`
	var total int64
	if err := r.pool.QueryRow(ctx, q, shotID).Scan(&total); err != nil {
		return 0, true, true, err
	}
	return total, true, true, nil
}

func getOrCreateShotUploadedImageAssetID(ctx context.Context, tx pgx.Tx, ownerUserID string, url string) (string, error) {
	storageKey := "shot_uploaded_image:" + url

	const qGet = `
SELECT id::text, kind::text
FROM assets
WHERE storage_key = $1
`
	var id string
	var kind string
	if err := tx.QueryRow(ctx, qGet, storageKey).Scan(&id, &kind); err == nil {
		if kind != "shot_uploaded_image" {
			return "", errors.New("invalid asset kind")
		}
		return id, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	const qInsert = `
INSERT INTO assets (owner_user_id, kind, storage_key, url)
VALUES ($1::uuid, 'shot_uploaded_image'::asset_kind, $2, $3)
RETURNING id::text
`
	if err := tx.QueryRow(ctx, qInsert, ownerUserID, storageKey, url).Scan(&id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if err := tx.QueryRow(ctx, qGet, storageKey).Scan(&id, &kind); err != nil {
				return "", err
			}
			if kind != "shot_uploaded_image" {
				return "", errors.New("invalid asset kind")
			}
			return id, nil
		}
		return "", err
	}
	return id, nil
}

func (r *ShotRepo) AttachUploadedImageByURL(ctx context.Context, requesterUserID string, projectID string, shotID string, url string) (service.ShotImage, bool, bool, error) {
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
			return service.ShotImage{}, false, false, nil
		}
		return service.ShotImage{}, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotImage{}, true, false, nil
		}
		return service.ShotImage{}, true, false, err
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.ShotImage{}, true, true, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	assetID, err := getOrCreateShotUploadedImageAssetID(ctx, tx, requesterUserID, url)
	if err != nil {
		return service.ShotImage{}, true, true, err
	}

	const qExisting = `
SELECT
  si.id::text,
  si.asset_id::text,
  a.url,
  si.source::text,
  si.job_id::text,
  si.status::text,
  si.error_message,
  si.created_at
FROM shot_images si
LEFT JOIN assets a ON a.id = si.asset_id
WHERE si.shot_id = $1::uuid
  AND si.asset_id = $2::uuid
  AND si.status = 'succeeded'::shot_image_status
ORDER BY si.created_at DESC
LIMIT 1
`
	var img service.ShotImage
	var existingAssetID *string
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qExisting, shotID, assetID).Scan(
		&img.ID,
		&existingAssetID,
		&img.URL,
		&img.Source,
		&img.JobID,
		&img.Status,
		&img.Error,
		&createdAt,
	); err == nil {
		img.AssetID = existingAssetID
		img.CreatedAt = createdAt
		if err := tx.Commit(ctx); err != nil {
			return service.ShotImage{}, true, true, err
		}
		return img, true, true, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return service.ShotImage{}, true, true, err
	}

	const qInsert = `
INSERT INTO shot_images (shot_id, asset_id, source)
VALUES ($1::uuid, $2::uuid, 'uploaded'::image_source)
RETURNING id::text, created_at
`
	if err := tx.QueryRow(ctx, qInsert, shotID, assetID).Scan(&img.ID, &createdAt); err != nil {
		return service.ShotImage{}, true, true, err
	}
	img.AssetID = &assetID
	img.Source = "uploaded"
	img.Status = "succeeded"
	img.CreatedAt = createdAt

	const qURL = `
SELECT url
FROM assets
WHERE id = $1::uuid
`
	if err := tx.QueryRow(ctx, qURL, assetID).Scan(&img.URL); err != nil {
		return service.ShotImage{}, true, true, err
	}

	if err := tx.Commit(ctx); err != nil {
		return service.ShotImage{}, true, true, err
	}
	return img, true, true, nil
}

func (r *ShotRepo) ListActiveImageJobsByShotID(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32) ([]service.ShotImageJob, bool, bool, error) {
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

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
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
  j.prompt_original,
  j.prompt_polished,
  j.output_count,
  j.error_message,
  j.created_at
FROM shot_image_jobs j
WHERE j.shot_id = $1::uuid
  AND j.status IN ('queued'::job_status, 'running'::job_status)
ORDER BY j.created_at DESC, j.id ASC
`)

	args := []any{shotID}
	if limit != nil {
		args = append(args, *limit)
		sb.WriteString(fmt.Sprintf(" LIMIT $%d", len(args)))
	}

	rows, err := r.pool.Query(ctx, sb.String(), args...)
	if err != nil {
		return nil, true, true, err
	}
	defer rows.Close()

	out := make([]service.ShotImageJob, 0)
	for rows.Next() {
		var job service.ShotImageJob
		var createdAt time.Time
		if err := rows.Scan(
			&job.ID,
			&job.Status,
			&job.ModelID,
			&job.PromptOriginal,
			&job.PromptPolished,
			&job.OutputCount,
			&job.ErrorMessage,
			&createdAt,
		); err != nil {
			return nil, true, true, err
		}
		job.CreatedAt = createdAt
		out = append(out, job)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, err
	}

	return out, true, true, nil
}

func (r *ShotRepo) ListActiveVideoJobsByShotID(ctx context.Context, requesterUserID string, projectID string, shotID string, limit *int32) ([]service.ShotVideoJob, bool, bool, error) {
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

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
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
  j.mode::text,
  j.model_id::text,
  j.duration_seconds,
  j.first_frame_image_id::text,
  j.last_frame_image_id::text,
  j.error_message,
  j.created_at
FROM shot_video_jobs j
WHERE j.shot_id = $1::uuid
  AND j.status IN ('queued'::job_status, 'running'::job_status)
ORDER BY j.created_at DESC, j.id ASC
`)

	args := []any{shotID}
	if limit != nil {
		args = append(args, *limit)
		sb.WriteString(fmt.Sprintf(" LIMIT $%d", len(args)))
	}

	rows, err := r.pool.Query(ctx, sb.String(), args...)
	if err != nil {
		return nil, true, true, err
	}
	defer rows.Close()

	out := make([]service.ShotVideoJob, 0)
	for rows.Next() {
		var job service.ShotVideoJob
		var createdAt time.Time
		if err := rows.Scan(
			&job.ID,
			&job.Status,
			&job.Mode,
			&job.ModelID,
			&job.DurationSeconds,
			&job.FirstFrameImageID,
			&job.LastFrameImageID,
			&job.ErrorMessage,
			&createdAt,
		); err != nil {
			return nil, true, true, err
		}
		job.CreatedAt = createdAt
		out = append(out, job)
	}
	if err := rows.Err(); err != nil {
		return nil, true, true, err
	}

	return out, true, true, nil
}

func (r *ShotRepo) ListImagesByJobID(ctx context.Context, requesterUserID string, projectID string, shotID string, jobID string) ([]service.ShotImage, bool, bool, error) {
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
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, false, false, errors.New("invalid project_id")
		}
		return nil, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, true, false, errors.New("invalid shot_id")
		}
		return nil, true, false, err
	}

	const q = `
SELECT
  si.id::text,
  si.asset_id::text,
  a.url,
  si.source::text,
  si.job_id::text,
  si.status::text,
  si.error_message,
  si.created_at
FROM shot_images si
LEFT JOIN assets a ON a.id = si.asset_id
WHERE si.shot_id = $1::uuid
  AND si.job_id = $2::uuid
ORDER BY si.created_at ASC, si.id ASC
`
	rows, err := r.pool.Query(ctx, q, shotID, jobID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, true, true, errors.New("invalid job_id")
		}
		return nil, true, true, err
	}
	defer rows.Close()

	out := make([]service.ShotImage, 0)
	for rows.Next() {
		var img service.ShotImage
		var assetID *string
		var createdAt time.Time
		if err := rows.Scan(
			&img.ID,
			&assetID,
			&img.URL,
			&img.Source,
			&img.JobID,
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

func (r *ShotRepo) Delete(ctx context.Context, requesterUserID string, projectID string, shotID string) (projectOK bool, shotOK bool, deleted bool, err error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, false, false, err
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
			return false, false, false, nil
		}
		return false, false, false, err
	}

	const qShot = `
SELECT s.episode_id::text
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
FOR UPDATE
`
	var episodeID string
	if err := tx.QueryRow(ctx, qShot, shotID, projectID).Scan(&episodeID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, false, nil
		}
		return true, false, false, err
	}

	const qEpisodeLock = `
SELECT 1
FROM episodes e
WHERE e.id = $1::uuid
FOR UPDATE
`
	if err := tx.QueryRow(ctx, qEpisodeLock, episodeID).Scan(&ok); err != nil {
		return true, true, false, err
	}

	const qDelete = `
DELETE FROM shots s
USING episodes e
WHERE s.id = $1::uuid
  AND s.episode_id = e.id
  AND e.project_id = $2::uuid
RETURNING 1
`
	if err := tx.QueryRow(ctx, qDelete, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, true, false, nil
		}
		return true, true, false, err
	}

	// Keep sort_index continuous after deletion (1..N within the episode), while preserving
	// the existing order (sort_index, created_at).
	//
	// Note: UNIQUE (episode_id, sort_index) is enforced immediately, so we first shift all
	// existing sort_index values by a large offset to avoid transient uniqueness violations.
	const qMaxSortIndex = `
SELECT COALESCE(MAX(s.sort_index), 0)
FROM shots s
WHERE s.episode_id = $1::uuid
`
	var maxSortIndex int64
	if err := tx.QueryRow(ctx, qMaxSortIndex, episodeID).Scan(&maxSortIndex); err != nil {
		return true, true, true, err
	}

	const maxInt32 = int64(2147483647)
	offset := maxSortIndex + 1000
	if offset <= maxSortIndex {
		offset = maxSortIndex + 1
	}
	if offset <= 0 || offset > maxInt32 {
		return true, true, true, errors.New("sort_index overflow")
	}
	offsetInt := int32(offset)

	const qShiftUp = `
UPDATE shots
SET sort_index = sort_index + $2::int,
    shot_no = sort_index + $2::int,
    updated_at = now()
WHERE episode_id = $1::uuid
`
	if _, err := tx.Exec(ctx, qShiftUp, episodeID, offsetInt); err != nil {
		return true, true, true, err
	}

	const qCompress = `
WITH ord AS (
  SELECT
    s.id,
    row_number() OVER (ORDER BY s.sort_index ASC, s.created_at ASC) AS ord
  FROM shots s
  WHERE s.episode_id = $1::uuid
)
UPDATE shots s
SET sort_index = ord.ord::int,
    shot_no = ord.ord::int,
    updated_at = now()
FROM ord
WHERE s.id = ord.id
`
	if _, err := tx.Exec(ctx, qCompress, episodeID); err != nil {
		return true, true, true, err
	}

	if err := tx.Commit(ctx); err != nil {
		return true, true, true, err
	}

	return true, true, true, nil
}

func (r *ShotRepo) InsertRelativeByEpisode(ctx context.Context, requesterUserID string, projectID string, episodeID string, anchorShotID string, position string, description *string) (service.Shot, bool, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.Shot{}, false, false, err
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
			return service.Shot{}, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, false, false, errors.New("invalid project_id")
		}
		return service.Shot{}, false, false, err
	}

	const qAnchor = `
SELECT s.sort_index
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
  AND s.episode_id = $3::uuid
FOR UPDATE
`
	var anchorSortIndex int32
	if err := tx.QueryRow(ctx, qAnchor, anchorShotID, projectID, episodeID).Scan(&anchorSortIndex); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.Shot{}, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.Shot{}, true, false, errors.New("invalid shot_id")
		}
		return service.Shot{}, true, false, err
	}

	// Ensure the episode maintains the invariant shot_no == sort_index.
	const qBackfillShotNo = `
UPDATE shots
SET shot_no = sort_index,
    updated_at = now()
WHERE episode_id = $1::uuid
  AND shot_no IS DISTINCT FROM sort_index
`
	if _, err := tx.Exec(ctx, qBackfillShotNo, episodeID); err != nil {
		return service.Shot{}, true, true, err
	}

	var targetSortIndex int32
	switch position {
	case "before":
		targetSortIndex = anchorSortIndex
	case "after":
		targetSortIndex = anchorSortIndex + 1
	default:
		return service.Shot{}, true, true, errors.New("invalid position")
	}

	const qMaxSortIndex = `
SELECT COALESCE(MAX(s.sort_index), 0)
FROM shots s
WHERE s.episode_id = $1::uuid
`
	var maxSortIndex int64
	if err := tx.QueryRow(ctx, qMaxSortIndex, episodeID).Scan(&maxSortIndex); err != nil {
		return service.Shot{}, true, true, err
	}

	// Use a "large jump then settle" strategy to avoid violating the UNIQUE (episode_id, sort_index)
	// constraint during the shift.
	//
	// OFFSET must be > maxSortIndex so that (sort_index + OFFSET) doesn't overlap with any existing
	// sort_index values within this episode.
	const maxInt32 = int64(2147483647)
	offset := maxSortIndex + 1000
	if offset <= maxSortIndex {
		offset = maxSortIndex + 1
	}
	if offset <= 0 || offset > maxInt32 {
		return service.Shot{}, true, true, errors.New("sort_index overflow")
	}
	if int64(targetSortIndex)+offset > maxInt32 {
		return service.Shot{}, true, true, errors.New("sort_index overflow")
	}
	offsetInt := int32(offset)

	const qShiftUp = `
UPDATE shots
SET sort_index = sort_index + $2::int,
    shot_no = sort_index + $2::int,
    updated_at = now()
WHERE episode_id = $1::uuid
  AND sort_index >= $3::int
`
	if _, err := tx.Exec(ctx, qShiftUp, episodeID, offsetInt, targetSortIndex); err != nil {
		return service.Shot{}, true, true, err
	}

	const qShiftDown = `
UPDATE shots
SET sort_index = sort_index - ($2::int - 1),
    shot_no = sort_index - ($2::int - 1),
    updated_at = now()
WHERE episode_id = $1::uuid
  AND sort_index >= ($3::int + $2::int)
`
	if _, err := tx.Exec(ctx, qShiftDown, episodeID, offsetInt, targetSortIndex); err != nil {
		return service.Shot{}, true, true, err
	}

	shotNo := targetSortIndex

	const qInsert = `
INSERT INTO shots (episode_id, sort_index, shot_no, description)
VALUES ($1::uuid, $2, $3, nullif($4::text, ''))
RETURNING id::text, sort_index, shot_no, description, cover, status, created_at, updated_at
`
	var out service.Shot
	var createdAt, updatedAt time.Time
	if err := tx.QueryRow(ctx, qInsert, episodeID, targetSortIndex, &shotNo, description).Scan(
		&out.ID,
		&out.SortIndex,
		&out.ShotNo,
		&out.Description,
		&out.Cover,
		&out.Status,
		&createdAt,
		&updatedAt,
	); err != nil {
		return service.Shot{}, true, true, err
	}
	out.CreatedAt = createdAt
	out.UpdatedAt = updatedAt

	if err := tx.Commit(ctx); err != nil {
		return service.Shot{}, true, true, err
	}

	return out, true, true, nil
}

func (r *ShotRepo) DeleteImage(ctx context.Context, requesterUserID string, projectID string, shotID string, shotImageID string) (projectOK bool, shotOK bool, imageOK bool, err error) {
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
			return false, false, false, nil
		}
		return false, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, false, nil
		}
		return true, false, false, err
	}

	const qDelete = `
DELETE FROM shot_images
WHERE id = $1::uuid
  AND shot_id = $2::uuid
RETURNING 1
`
	if err := r.pool.QueryRow(ctx, qDelete, shotImageID, shotID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, true, false, nil
		}
		return true, true, false, err
	}

	return true, true, true, nil
}

func (r *ShotRepo) DeleteVideo(ctx context.Context, requesterUserID string, projectID string, shotID string, shotVideoID string) (projectOK bool, shotOK bool, videoOK bool, err error) {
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
			return false, false, false, nil
		}
		return false, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, false, false, nil
		}
		return true, false, false, err
	}

	const qAdopted = `
SELECT 1
FROM shots s
WHERE s.id = $1::uuid
  AND s.adopted_video_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qAdopted, shotID, shotVideoID).Scan(&ok); err == nil {
		return true, true, true, service.ErrDeleteAdoptedShotVideoNotAllowed
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return true, true, false, err
	}

	const qDelete = `
	DELETE FROM shot_videos
	WHERE id = $1::uuid
	  AND shot_id = $2::uuid
	RETURNING 1
	`
	if err := r.pool.QueryRow(ctx, qDelete, shotVideoID, shotID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return true, true, false, nil
		}
		return true, true, false, err
	}

	return true, true, true, nil
}

func (r *ShotRepo) AdoptVideo(ctx context.Context, requesterUserID string, projectID string, shotID string, shotVideoID string, cover *string) (service.ShotVideo, bool, bool, bool, error) {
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
			return service.ShotVideo{}, false, false, false, nil
		}
		return service.ShotVideo{}, false, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotVideo{}, true, false, false, nil
		}
		return service.ShotVideo{}, true, false, false, err
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.ShotVideo{}, true, true, false, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const qVideo = `
	SELECT
	  sv.id::text,
	  sv.asset_id::text,
	  a.url,
	  sv.job_id::text,
	  sv.status::text,
	  sv.error_message,
	  sv.created_at,
	  a.duration_ms,
	  j.duration_seconds
	FROM shot_videos sv
	LEFT JOIN assets a ON a.id = sv.asset_id
	LEFT JOIN shot_video_jobs j ON j.id = sv.job_id
	WHERE sv.id = $1::uuid
	  AND sv.shot_id = $2::uuid
	  AND sv.status = 'succeeded'::shot_video_status
	`
	var video service.ShotVideo
	var assetID *string
	var createdAt time.Time
	var assetDurationMS *int32
	var jobDurationSeconds *int32
	if err := tx.QueryRow(ctx, qVideo, shotVideoID, shotID).Scan(
		&video.ID,
		&assetID,
		&video.URL,
		&video.JobID,
		&video.Status,
		&video.Error,
		&createdAt,
		&assetDurationMS,
		&jobDurationSeconds,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotVideo{}, true, true, false, nil
		}
		return service.ShotVideo{}, true, true, false, err
	}
	video.AssetID = assetID
	video.CreatedAt = createdAt
	// status is already filtered to succeeded in the query.

	const qUpdate = `
	UPDATE shots
	SET adopted_video_id = $1::uuid,
	    status = 'done'::shot_status,
	    duration = COALESCE(
	      CASE
	        WHEN $4::int IS NOT NULL THEN round(($4::numeric / 1000), 2)
	        WHEN $5::int IS NOT NULL THEN round(($5::numeric), 2)
	        ELSE NULL
	      END,
	      duration
	    ),
	    cover = CASE
	      WHEN $3::text IS NULL THEN cover
	      ELSE nullif($3::text, '')
	    END,
	    updated_at = now()
	WHERE id = $2::uuid
	RETURNING 1
	`
	if err := tx.QueryRow(ctx, qUpdate, shotVideoID, shotID, cover, assetDurationMS, jobDurationSeconds).Scan(&ok); err != nil {
		return service.ShotVideo{}, true, true, false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return service.ShotVideo{}, true, true, false, err
	}

	return video, true, true, true, nil
}

func (r *ShotRepo) CreateImageJob(ctx context.Context, requesterUserID string, projectID string, shotID string, modelID string, promptOriginal string, promptPolished *string, outputCount int32, params json.RawMessage) (service.ShotImageJob, bool, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.ShotImageJob{}, false, false, err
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
			return service.ShotImageJob{}, false, false, nil
		}
		return service.ShotImageJob{}, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := tx.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotImageJob{}, true, false, nil
		}
		return service.ShotImageJob{}, true, false, err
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
			return service.ShotImageJob{}, true, true, errors.New("invalid model")
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotImageJob{}, true, true, errors.New("invalid model")
		}
		return service.ShotImageJob{}, true, true, err
	}

	// Mark shot as started once we accept a generation job.
	// Keep `done` untouched so adopted shots stay `done` even if users generate again.
	const qMarkShotInProgress = `
UPDATE shots
SET status = 'in_progress'::shot_status,
    updated_at = now()
WHERE id = $1::uuid
  AND status = 'not_started'::shot_status
`
	if _, err := tx.Exec(ctx, qMarkShotInProgress, shotID); err != nil {
		return service.ShotImageJob{}, true, true, err
	}

	const qInsert = `
INSERT INTO shot_image_jobs (shot_id, requested_by_user_id, model_id, prompt_original, prompt_polished, output_count, params)
VALUES ($1::uuid, $2::uuid, $3::uuid, $4, nullif($5::text, ''), $6, coalesce($7::jsonb, '{}'::jsonb))
RETURNING
  id::text,
  status::text,
  model_id::text,
  prompt_original,
  prompt_polished,
  output_count,
  created_at
`
	var job service.ShotImageJob
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qInsert, shotID, requesterUserID, modelID, promptOriginal, promptPolished, outputCount, jsonbParam(params)).Scan(
		&job.ID,
		&job.Status,
		&job.ModelID,
		&job.PromptOriginal,
		&job.PromptPolished,
		&job.OutputCount,
		&createdAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return service.ShotImageJob{}, true, true, errors.New("invalid model")
		}
		return service.ShotImageJob{}, true, true, err
	}
	job.CreatedAt = createdAt

	if err := tx.Commit(ctx); err != nil {
		return service.ShotImageJob{}, true, true, err
	}

	return job, true, true, nil
}

func (r *ShotRepo) CreateImageJobCharged(ctx context.Context, requesterUserID string, projectID string, shotID string, modelID string, promptOriginal string, promptPolished *string, outputCount int32, params json.RawMessage, creditsCost int) (service.ShotImageJob, bool, bool, error) {
	if creditsCost <= 0 {
		return service.ShotImageJob{}, false, false, errors.New("credits_cost must be > 0")
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.ShotImageJob{}, false, false, err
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
			return service.ShotImageJob{}, false, false, nil
		}
		return service.ShotImageJob{}, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := tx.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotImageJob{}, true, false, nil
		}
		return service.ShotImageJob{}, true, false, err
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
			return service.ShotImageJob{}, true, true, errors.New("invalid model")
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotImageJob{}, true, true, errors.New("invalid model")
		}
		return service.ShotImageJob{}, true, true, err
	}

	// Mark shot as started once we accept a generation job.
	// Keep `done` untouched so adopted shots stay `done` even if users generate again.
	const qMarkShotInProgress = `
UPDATE shots
SET status = 'in_progress'::shot_status,
    updated_at = now()
WHERE id = $1::uuid
  AND status = 'not_started'::shot_status
`
	if _, err := tx.Exec(ctx, qMarkShotInProgress, shotID); err != nil {
		return service.ShotImageJob{}, true, true, err
	}

	// 1) Insert the job first (so we can use job_id as idempotency key)
	const qInsert = `
INSERT INTO shot_image_jobs (shot_id, requested_by_user_id, model_id, prompt_original, prompt_polished, output_count, params)
VALUES ($1::uuid, $2::uuid, $3::uuid, $4, nullif($5::text, ''), $6, coalesce($7::jsonb, '{}'::jsonb))
RETURNING
  id::text,
  status::text,
  model_id::text,
  prompt_original,
  prompt_polished,
  output_count,
  created_at
`
	var job service.ShotImageJob
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qInsert, shotID, requesterUserID, modelID, promptOriginal, promptPolished, outputCount, jsonbParam(params)).Scan(
		&job.ID,
		&job.Status,
		&job.ModelID,
		&job.PromptOriginal,
		&job.PromptPolished,
		&job.OutputCount,
		&createdAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return service.ShotImageJob{}, true, true, errors.New("invalid model")
		}
		return service.ShotImageJob{}, true, true, err
	}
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
			return service.ShotImageJob{}, true, true, errors.New("user not found")
		}
		return service.ShotImageJob{}, true, true, err
	}
	if balance < creditsCost {
		return service.ShotImageJob{}, true, true, &service.InsufficientCreditsError{Need: creditsCost, Balance: balance}
	}

	spendTypeCode := service.CreditLedgerSpendTypeShotImageJob
	idempotencyKey := fmt.Sprintf("spend:%s:%s", spendTypeCode, job.ID)
	memo := service.CreditLedgerMemoShotImageJobSpend(creditsCost)
	meta, _ := json.Marshal(map[string]any{
		"project_id":        projectID,
		"shot_id":           shotID,
		"shot_image_job_id": job.ID,
		"model_id":          modelID,
		"output_count":      outputCount,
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
		return service.ShotImageJob{}, true, true, err
	}

	if err := tx.Commit(ctx); err != nil {
		return service.ShotImageJob{}, true, true, err
	}

	return job, true, true, nil
}

func (r *ShotRepo) CreateVideoJob(ctx context.Context, requesterUserID string, projectID string, shotID string, mode string, modelID string, durationSeconds *int32, firstFrameImageID *string, lastFrameImageID *string, params json.RawMessage) (service.ShotVideoJob, bool, bool, bool, bool, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.ShotVideoJob{}, false, false, false, false, err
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
			return service.ShotVideoJob{}, false, false, false, false, nil
		}
		return service.ShotVideoJob{}, false, false, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := tx.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotVideoJob{}, true, false, false, false, nil
		}
		return service.ShotVideoJob{}, true, false, false, false, err
	}

	const qModelOK = `
SELECT 1
FROM models m
WHERE m.id = $1::uuid
  AND m.is_active = true
  AND m.type = 'videos'::model_type
`
	if err := tx.QueryRow(ctx, qModelOK, modelID).Scan(&ok); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ShotVideoJob{}, true, true, false, false, errors.New("invalid model")
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotVideoJob{}, true, true, false, false, errors.New("invalid model")
		}
		return service.ShotVideoJob{}, true, true, false, false, err
	}

	firstOK := true
	if firstFrameImageID != nil {
		const qFirstOK = `
SELECT 1
FROM shot_images si
WHERE si.id = $1::uuid
  AND si.shot_id = $2::uuid
  AND si.status = 'succeeded'::shot_image_status
`
		if err := tx.QueryRow(ctx, qFirstOK, *firstFrameImageID, shotID).Scan(&ok); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return service.ShotVideoJob{}, true, true, false, true, nil
			}
			return service.ShotVideoJob{}, true, true, false, true, err
		}
	}

	lastOK := true
	if lastFrameImageID != nil {
		const qLastOK = `
SELECT 1
FROM shot_images si
WHERE si.id = $1::uuid
  AND si.shot_id = $2::uuid
  AND si.status = 'succeeded'::shot_image_status
`
		if err := tx.QueryRow(ctx, qLastOK, *lastFrameImageID, shotID).Scan(&ok); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return service.ShotVideoJob{}, true, true, true, false, nil
			}
			return service.ShotVideoJob{}, true, true, true, false, err
		}
	}

	// Mark shot as started once we accept a generation job.
	// Keep `done` untouched so adopted shots stay `done` even if users generate again.
	const qMarkShotInProgress = `
UPDATE shots
SET status = 'in_progress'::shot_status,
    updated_at = now()
WHERE id = $1::uuid
  AND status = 'not_started'::shot_status
`
	if _, err := tx.Exec(ctx, qMarkShotInProgress, shotID); err != nil {
		return service.ShotVideoJob{}, true, true, firstOK, lastOK, err
	}

	const qInsert = `
INSERT INTO shot_video_jobs (shot_id, requested_by_user_id, mode, model_id, duration_seconds, first_frame_image_id, last_frame_image_id, params)
VALUES ($1::uuid, $2::uuid, $3::video_mode, $4::uuid, $5, $6::uuid, $7::uuid, coalesce($8::jsonb, '{}'::jsonb))
RETURNING
  id::text,
  status::text,
  mode::text,
  model_id::text,
  duration_seconds,
  first_frame_image_id::text,
  last_frame_image_id::text,
  created_at
`
	var job service.ShotVideoJob
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qInsert, shotID, requesterUserID, mode, modelID, durationSeconds, firstFrameImageID, lastFrameImageID, jsonbParam(params)).Scan(
		&job.ID,
		&job.Status,
		&job.Mode,
		&job.ModelID,
		&job.DurationSeconds,
		&job.FirstFrameImageID,
		&job.LastFrameImageID,
		&createdAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return service.ShotVideoJob{}, true, true, firstOK, lastOK, errors.New("invalid model")
		}
		return service.ShotVideoJob{}, true, true, firstOK, lastOK, err
	}
	job.CreatedAt = createdAt

	if err := tx.Commit(ctx); err != nil {
		return service.ShotVideoJob{}, true, true, firstOK, lastOK, err
	}

	return job, true, true, firstOK, lastOK, nil
}

func (r *ShotRepo) CreateVideoJobCharged(ctx context.Context, requesterUserID string, projectID string, shotID string, mode string, modelID string, durationSeconds *int32, firstFrameImageID *string, lastFrameImageID *string, params json.RawMessage, creditsCost int) (service.ShotVideoJob, bool, bool, bool, bool, error) {
	if creditsCost <= 0 {
		return service.ShotVideoJob{}, false, false, false, false, errors.New("credits_cost must be > 0")
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return service.ShotVideoJob{}, false, false, false, false, err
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
			return service.ShotVideoJob{}, false, false, false, false, nil
		}
		return service.ShotVideoJob{}, false, false, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := tx.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotVideoJob{}, true, false, false, false, nil
		}
		return service.ShotVideoJob{}, true, false, false, false, err
	}

	const qModelOK = `
SELECT 1
FROM models m
WHERE m.id = $1::uuid
  AND m.is_active = true
  AND m.type = 'videos'::model_type
`
	if err := tx.QueryRow(ctx, qModelOK, modelID).Scan(&ok); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ShotVideoJob{}, true, true, false, false, errors.New("invalid model")
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotVideoJob{}, true, true, false, false, errors.New("invalid model")
		}
		return service.ShotVideoJob{}, true, true, false, false, err
	}

	firstOK := true
	if firstFrameImageID != nil {
		const qFirstOK = `
SELECT 1
FROM shot_images si
WHERE si.id = $1::uuid
  AND si.shot_id = $2::uuid
  AND si.status = 'succeeded'::shot_image_status
`
		if err := tx.QueryRow(ctx, qFirstOK, *firstFrameImageID, shotID).Scan(&ok); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return service.ShotVideoJob{}, true, true, false, true, nil
			}
			return service.ShotVideoJob{}, true, true, false, true, err
		}
	}

	lastOK := true
	if lastFrameImageID != nil {
		const qLastOK = `
SELECT 1
FROM shot_images si
WHERE si.id = $1::uuid
  AND si.shot_id = $2::uuid
  AND si.status = 'succeeded'::shot_image_status
`
		if err := tx.QueryRow(ctx, qLastOK, *lastFrameImageID, shotID).Scan(&ok); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return service.ShotVideoJob{}, true, true, true, false, nil
			}
			return service.ShotVideoJob{}, true, true, true, false, err
		}
	}

	// Mark shot as started once we accept a generation job.
	// Keep `done` untouched so adopted shots stay `done` even if users generate again.
	const qMarkShotInProgress = `
UPDATE shots
SET status = 'in_progress'::shot_status,
    updated_at = now()
WHERE id = $1::uuid
  AND status = 'not_started'::shot_status
`
	if _, err := tx.Exec(ctx, qMarkShotInProgress, shotID); err != nil {
		return service.ShotVideoJob{}, true, true, firstOK, lastOK, err
	}

	// 1) Insert the job first (so we can use job_id as idempotency key)
	const qInsert = `
INSERT INTO shot_video_jobs (shot_id, requested_by_user_id, mode, model_id, duration_seconds, first_frame_image_id, last_frame_image_id, params)
VALUES ($1::uuid, $2::uuid, $3::video_mode, $4::uuid, $5, $6::uuid, $7::uuid, coalesce($8::jsonb, '{}'::jsonb))
RETURNING
  id::text,
  status::text,
  mode::text,
  model_id::text,
  duration_seconds,
  first_frame_image_id::text,
  last_frame_image_id::text,
  created_at
`
	var job service.ShotVideoJob
	var createdAt time.Time
	if err := tx.QueryRow(ctx, qInsert, shotID, requesterUserID, mode, modelID, durationSeconds, firstFrameImageID, lastFrameImageID, jsonbParam(params)).Scan(
		&job.ID,
		&job.Status,
		&job.Mode,
		&job.ModelID,
		&job.DurationSeconds,
		&job.FirstFrameImageID,
		&job.LastFrameImageID,
		&createdAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return service.ShotVideoJob{}, true, true, firstOK, lastOK, errors.New("invalid model")
		}
		return service.ShotVideoJob{}, true, true, firstOK, lastOK, err
	}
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
			return service.ShotVideoJob{}, true, true, firstOK, lastOK, errors.New("user not found")
		}
		return service.ShotVideoJob{}, true, true, firstOK, lastOK, err
	}
	if balance < creditsCost {
		return service.ShotVideoJob{}, true, true, firstOK, lastOK, &service.InsufficientCreditsError{Need: creditsCost, Balance: balance}
	}

	spendTypeCode := service.CreditLedgerSpendTypeShotVideoJob
	idempotencyKey := fmt.Sprintf("spend:%s:%s", spendTypeCode, job.ID)
	memo := service.CreditLedgerMemoShotVideoJobSpend(creditsCost)
	meta, _ := json.Marshal(map[string]any{
		"project_id":           projectID,
		"shot_id":              shotID,
		"shot_video_job_id":    job.ID,
		"mode":                 mode,
		"model_id":             modelID,
		"duration_seconds":     durationSeconds,
		"first_frame_image_id": firstFrameImageID,
		"last_frame_image_id":  lastFrameImageID,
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
		return service.ShotVideoJob{}, true, true, firstOK, lastOK, err
	}

	if err := tx.Commit(ctx); err != nil {
		return service.ShotVideoJob{}, true, true, firstOK, lastOK, err
	}

	return job, true, true, firstOK, lastOK, nil
}

func (r *ShotRepo) GetImageJobByID(ctx context.Context, requesterUserID string, projectID string, shotID string, jobID string) (service.ShotImageJob, bool, bool, bool, error) {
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
			return service.ShotImageJob{}, false, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ShotImageJob{}, false, false, false, errors.New("invalid project_id")
		}
		return service.ShotImageJob{}, false, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotImageJob{}, true, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ShotImageJob{}, true, false, false, errors.New("invalid shot_id")
		}
		return service.ShotImageJob{}, true, false, false, err
	}

	const q = `
SELECT
  j.id::text,
  j.status::text,
  j.model_id::text,
  j.prompt_original,
  j.prompt_polished,
  j.output_count,
  j.error_message,
  j.created_at
FROM shot_image_jobs j
WHERE j.id = $1::uuid
  AND j.shot_id = $2::uuid
`
	var job service.ShotImageJob
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, q, jobID, shotID).Scan(
		&job.ID,
		&job.Status,
		&job.ModelID,
		&job.PromptOriginal,
		&job.PromptPolished,
		&job.OutputCount,
		&job.ErrorMessage,
		&createdAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotImageJob{}, true, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ShotImageJob{}, true, true, false, errors.New("invalid job_id")
		}
		return service.ShotImageJob{}, true, true, false, err
	}
	job.CreatedAt = createdAt

	return job, true, true, true, nil
}

func (r *ShotRepo) GetVideoJobByID(ctx context.Context, requesterUserID string, projectID string, shotID string, jobID string) (service.ShotVideoJob, bool, bool, bool, error) {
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
			return service.ShotVideoJob{}, false, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ShotVideoJob{}, false, false, false, errors.New("invalid project_id")
		}
		return service.ShotVideoJob{}, false, false, false, err
	}

	const qShotOK = `
SELECT 1
FROM shots s
JOIN episodes e ON e.id = s.episode_id
WHERE s.id = $1::uuid
  AND e.project_id = $2::uuid
`
	if err := r.pool.QueryRow(ctx, qShotOK, shotID, projectID).Scan(&ok); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotVideoJob{}, true, false, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ShotVideoJob{}, true, false, false, errors.New("invalid shot_id")
		}
		return service.ShotVideoJob{}, true, false, false, err
	}

	const q = `
SELECT
  j.id::text,
  j.status::text,
  j.mode::text,
  j.model_id::text,
  j.duration_seconds,
  j.first_frame_image_id::text,
  j.last_frame_image_id::text,
  j.error_message,
  j.created_at
FROM shot_video_jobs j
WHERE j.id = $1::uuid
  AND j.shot_id = $2::uuid
`
	var job service.ShotVideoJob
	var createdAt time.Time
	if err := r.pool.QueryRow(ctx, q, jobID, shotID).Scan(
		&job.ID,
		&job.Status,
		&job.Mode,
		&job.ModelID,
		&job.DurationSeconds,
		&job.FirstFrameImageID,
		&job.LastFrameImageID,
		&job.ErrorMessage,
		&createdAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return service.ShotVideoJob{}, true, true, false, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return service.ShotVideoJob{}, true, true, false, errors.New("invalid job_id")
		}
		return service.ShotVideoJob{}, true, true, false, err
	}
	job.CreatedAt = createdAt

	return job, true, true, true, nil
}

func (r *ShotRepo) Create(ctx context.Context, episodeID string, sortIndex int32, shotNo *int32, description *string, duration *float64, promptVideo, promptFirstFrame, promptLastFrame *string) (service.Shot, error) {
	const qInsert = `
INSERT INTO shots (episode_id, sort_index, shot_no, description, duration, prompt_video, prompt_first_frame, prompt_last_frame)
VALUES ($1::uuid, $2, $3, nullif($4::text, ''), $5::numeric, nullif($6::text, ''), nullif($7::text, ''), nullif($8::text, ''))
RETURNING id::text, sort_index, shot_no, description, cover, status, duration, prompt_video, prompt_video_polished, prompt_first_frame, prompt_first_frame_polished, prompt_last_frame, created_at, updated_at
`
	var s service.Shot
	var createdAt, updatedAt time.Time
	if err := r.pool.QueryRow(ctx, qInsert, episodeID, sortIndex, shotNo, description, duration, promptVideo, promptFirstFrame, promptLastFrame).Scan(
		&s.ID,
		&s.SortIndex,
		&s.ShotNo,
		&s.Description,
		&s.Cover,
		&s.Status,
		&s.Duration,
		&s.PromptVideo,
		&s.PromptVideoPolished,
		&s.PromptFirstFrame,
		&s.PromptFirstFramePolished,
		&s.PromptLastFrame,
		&createdAt,
		&updatedAt,
	); err != nil {
		return service.Shot{}, err
	}
	s.CreatedAt = createdAt
	s.UpdatedAt = updatedAt
	return s, nil
}

func (r *ShotRepo) DeleteByEpisodeID(ctx context.Context, projectID string, episodeID string) error {
	const qDelete = `
DELETE FROM shots
USING episodes e
WHERE shots.episode_id = e.id
  AND e.project_id = $1::uuid
  AND shots.episode_id = $2::uuid
`
	_, err := r.pool.Exec(ctx, qDelete, projectID, episodeID)
	if err != nil {
		return fmt.Errorf("delete shots by episode: %w", err)
	}
	return nil
}
