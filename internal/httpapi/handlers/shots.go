package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type ShotService interface {
	ListByEpisode(ctx context.Context, userID string, projectID string, episodeID string, query *string, limit *int32, offset *int32) ([]service.Shot, error)
	CountByEpisode(ctx context.Context, userID string, projectID string, episodeID string, query *string) (int64, error)
	CreateByEpisode(ctx context.Context, userID string, projectID string, episodeID string, description *string) (service.Shot, error)
	InsertRelativeByEpisode(ctx context.Context, userID string, projectID string, episodeID string, anchorShotID string, position string, description *string) (service.Shot, error)
	ReorderByEpisode(ctx context.Context, userID string, projectID string, episodeID string, shotIDs []string) error
	GetDetail(ctx context.Context, userID string, projectID string, shotID string) (service.ShotDetail, error)
	UpdateDescription(ctx context.Context, userID string, projectID string, shotID string, description *string) (service.Shot, error)
	UpdateCover(ctx context.Context, userID string, projectID string, shotID string, cover *string) (service.Shot, error)
	ListScenes(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.Setting, error)
	ListCharacters(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.Setting, error)
	ListItems(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.Setting, error)
	ReplaceScenes(ctx context.Context, userID string, projectID string, shotID string, sceneSettingIDs []string) error
	ReplaceCharacters(ctx context.Context, userID string, projectID string, shotID string, characterSettingIDs []string) error
	ReplaceItems(ctx context.Context, userID string, projectID string, shotID string, itemSettingIDs []string) error
	Delete(ctx context.Context, userID string, projectID string, shotID string) error
	ListVideos(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotVideo, error)
	CountVideos(ctx context.Context, userID string, projectID string, shotID string) (int64, error)
	ListActiveVideoJobsByShot(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]service.ShotVideoJob, error)
	ListAdoptedVideosByProject(ctx context.Context, userID string, projectID string, query *string, limit *int32, offset *int32) ([]service.AdoptedShotVideo, error)
	CountAdoptedVideosByProject(ctx context.Context, userID string, projectID string, query *string) (int64, error)
	ListImages(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotImage, error)
	CountImages(ctx context.Context, userID string, projectID string, shotID string) (int64, error)
	AttachImageByURL(ctx context.Context, userID string, projectID string, shotID string, url string) (service.ShotImage, error)
	ListActiveImageJobsByShot(ctx context.Context, userID string, projectID string, shotID string, limit *int32) ([]service.ShotImageJob, error)
	ListImagesByJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) ([]service.ShotImage, error)
	CreateImageJob(ctx context.Context, userID string, projectID string, shotID string, modelID string, promptOriginal string, promptPolished *string, outputCount *int32, params json.RawMessage) (service.ShotImageJob, error)
	CreateVideoJob(ctx context.Context, userID string, projectID string, shotID string, mode string, modelID string, durationSeconds *int32, firstFrameImageID *string, lastFrameImageID *string, params json.RawMessage) (service.ShotVideoJob, error)
	GetImageJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotImageJob, error)
	GetVideoJob(ctx context.Context, userID string, projectID string, shotID string, jobID string) (service.ShotVideoJob, error)
	DeleteImage(ctx context.Context, userID string, projectID string, shotID string, shotImageID string) error
	DeleteVideo(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) error
	AdoptVideo(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string, cover *string) (service.ShotVideo, error)
}

type ModelService interface {
	GetByID(ctx context.Context, modelID string) (service.Model, error)
}

type ShotHandler struct {
	svc    ShotService
	models ModelService
}

func NewShotHandler(svc ShotService, models ModelService) *ShotHandler {
	return &ShotHandler{svc: svc, models: models}
}

type ShotDTO struct {
	ID                       string   `json:"id"`
	SortIndex                int32    `json:"sort_index"`
	ShotNo                   *int32   `json:"shot_no,omitempty"`
	Description              *string  `json:"description,omitempty"`
	Cover                    *string  `json:"cover,omitempty"`
	Status                   string   `json:"status"`
	Duration                 *float64 `json:"duration,omitempty"`
	PromptVideo              *string  `json:"prompt_video,omitempty"`
	PromptVideoPolished      *string  `json:"prompt_video_polished,omitempty"`
	PromptFirstFrame         *string  `json:"prompt_first_frame,omitempty"`
	PromptFirstFramePolished *string  `json:"prompt_first_frame_polished,omitempty"`
	PromptLastFrame          *string  `json:"prompt_last_frame,omitempty"`
	ImageCount               *int64   `json:"image_count,omitempty"`
	VideoCount               *int64   `json:"video_count,omitempty"`
	CreatedAt                string   `json:"created_at"`
	UpdatedAt                string   `json:"updated_at"`
}

type CreateShotRequest struct {
	Description  *string `json:"description,omitempty"`
	AnchorShotID *string `json:"anchor_shot_id,omitempty"`
	Position     *string `json:"position,omitempty"`
}

type PatchShotRequest struct {
	Description *string `json:"description"`

	descriptionSet bool
}

func (r *PatchShotRequest) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	if v, ok := raw["description"]; ok {
		r.descriptionSet = true
		if string(v) == "null" {
			r.Description = nil
			return nil
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return err
		}
		r.Description = &s
	}
	return nil
}

func (h *ShotHandler) ListByEpisode(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	episodeID := r.PathValue("episodeId")
	if episodeID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing episodeId")
		return
	}

	limit, offset, err := parseLimitOffset(r)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	var query *string
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		query = &q
	}

	// Enforce pagination for this endpoint.
	if limit == nil {
		defaultLimit := int32(20)
		limit = &defaultLimit
	}
	if offset == nil {
		defaultOffset := int32(0)
		offset = &defaultOffset
	}

	items, err := h.svc.ListByEpisode(r.Context(), userID, projectID, episodeID, query, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found", "episode not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "episode_id is required", "query must be <= 100 characters":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	total, err := h.svc.CountByEpisode(r.Context(), userID, projectID, episodeID, query)
	if err != nil {
		switch err.Error() {
		case "project not found", "episode not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "episode_id is required", "query must be <= 100 characters":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := make([]ShotDTO, 0, len(items))
	for _, s := range items {
		imageCount := s.ImageCount
		videoCount := s.VideoCount
		out = append(out, ShotDTO{
			ID:                       s.ID,
			SortIndex:                s.SortIndex,
			ShotNo:                   s.ShotNo,
			Description:              s.Description,
			Cover:                    s.Cover,
			Status:                   s.Status,
			Duration:                 s.Duration,
			PromptVideo:              s.PromptVideo,
			PromptVideoPolished:      s.PromptVideoPolished,
			PromptFirstFrame:         s.PromptFirstFrame,
			PromptFirstFramePolished: s.PromptFirstFramePolished,
			PromptLastFrame:          s.PromptLastFrame,
			ImageCount:               &imageCount,
			VideoCount:               &videoCount,
			CreatedAt:                s.CreatedAt.Format(time.RFC3339),
			UpdatedAt:                s.UpdatedAt.Format(time.RFC3339),
		})
	}
	response.OK(w, Paginated[ShotDTO]{Items: out, Total: total})
}

func (h *ShotHandler) CreateByEpisode(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	episodeID := r.PathValue("episodeId")
	if episodeID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing episodeId")
		return
	}

	var req CreateShotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	var item service.Shot
	var err error
	if req.AnchorShotID == nil || strings.TrimSpace(*req.AnchorShotID) == "" {
		item, err = h.svc.CreateByEpisode(r.Context(), userID, projectID, episodeID, req.Description)
	} else {
		if req.Position == nil || strings.TrimSpace(*req.Position) == "" {
			response.Err(w, http.StatusBadRequest, "bad_request", "position is required when anchor_shot_id is provided")
			return
		}
		item, err = h.svc.InsertRelativeByEpisode(r.Context(), userID, projectID, episodeID, strings.TrimSpace(*req.AnchorShotID), *req.Position, req.Description)
	}
	if err != nil {
		switch err.Error() {
		case "project not found", "episode not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "episode_id is required", "shot_id is required", "invalid position", "invalid project_id", "invalid episode_id", "invalid shot_id", "sort_index overflow":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := ShotDTO{
		ID:                       item.ID,
		SortIndex:                item.SortIndex,
		ShotNo:                   item.ShotNo,
		Description:              item.Description,
		Cover:                    item.Cover,
		Status:                   item.Status,
		Duration:                 item.Duration,
		PromptVideo:              item.PromptVideo,
		PromptVideoPolished:      item.PromptVideoPolished,
		PromptFirstFrame:         item.PromptFirstFrame,
		PromptFirstFramePolished: item.PromptFirstFramePolished,
		PromptLastFrame:          item.PromptLastFrame,
		CreatedAt:                item.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                item.UpdatedAt.Format(time.RFC3339),
	}
	response.Created(w, out)
}

type ReorderShotsRequest struct {
	ShotIDs []string `json:"shot_ids"`
}

func (h *ShotHandler) ReorderByEpisode(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	episodeID := r.PathValue("episodeId")
	if episodeID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing episodeId")
		return
	}

	var req ReorderShotsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	if err := h.svc.ReorderByEpisode(r.Context(), userID, projectID, episodeID, req.ShotIDs); err != nil {
		switch err.Error() {
		case "project not found", "episode not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "episode_id is required", "shot_ids are required", "duplicate shot_id", "shot_ids mismatch", "invalid project_id", "invalid episode_id", "invalid shot_ids", "sort_index overflow":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}

type SettingWithModelDTO struct {
	ID                       string    `json:"id"`
	Type                     string    `json:"type"`
	Name                     string    `json:"name"`
	Description              *string   `json:"description,omitempty"`
	Origin                   string    `json:"origin"`
	GenerationPrompt         *string   `json:"generation_prompt,omitempty"`
	GenerationPromptPolished *string   `json:"generation_prompt_polished,omitempty"`
	PreferredModelID         *string   `json:"preferred_model_id,omitempty"`
	PreferredModel           *ModelDTO `json:"preferred_model,omitempty"`
	SelectedImageID          *string   `json:"selected_image_id,omitempty"`
	SelectedImageAssetID     *string   `json:"selected_image_asset_id,omitempty"`
	SelectedImageURL         *string   `json:"selected_image_url,omitempty"`
	CreatedAt                string    `json:"created_at"`
	UpdatedAt                string    `json:"updated_at"`
}

func toSettingWithModelDTO(s service.Setting) SettingWithModelDTO {
	var preferredModel *ModelDTO
	if s.PreferredModel != nil {
		preferredModel = &ModelDTO{
			ID:          s.PreferredModel.ID,
			Type:        s.PreferredModel.Type,
			Provider:    s.PreferredModel.Provider,
			Code:        s.PreferredModel.Code,
			DisplayName: s.PreferredModel.DisplayName,
			IsActive:    s.PreferredModel.IsActive,
			CreatedAt:   s.PreferredModel.CreatedAt.UTC().Format(time.RFC3339),
		}
	}

	return SettingWithModelDTO{
		ID:                       s.ID,
		Type:                     s.Type,
		Name:                     s.Name,
		Description:              s.Description,
		Origin:                   s.Origin,
		GenerationPrompt:         s.GenerationPrompt,
		GenerationPromptPolished: s.GenerationPromptPolished,
		PreferredModelID:         s.PreferredModelID,
		PreferredModel:           preferredModel,
		SelectedImageID:          s.SelectedImageID,
		SelectedImageAssetID:     s.SelectedImageAssetID,
		SelectedImageURL:         s.SelectedImageURL,
		CreatedAt:                s.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                s.UpdatedAt.Format(time.RFC3339),
	}
}

type ShotDetailShotDTO struct {
	ID                       string           `json:"id"`
	EpisodeID                string           `json:"episode_id"`
	SortIndex                int32            `json:"sort_index"`
	ShotNo                   *int32           `json:"shot_no,omitempty"`
	Description              *string          `json:"description,omitempty"`
	Cover                    *string          `json:"cover,omitempty"`
	Status                   string           `json:"status"`
	Duration                 *float64         `json:"duration,omitempty"`
	PromptVideo              *string          `json:"prompt_video,omitempty"`
	PromptVideoPolished      *string          `json:"prompt_video_polished,omitempty"`
	PromptFirstFrame         *string          `json:"prompt_first_frame,omitempty"`
	PromptFirstFramePolished *string          `json:"prompt_first_frame_polished,omitempty"`
	PromptLastFrame          *string          `json:"prompt_last_frame,omitempty"`
	AdoptedVideoID           *string          `json:"adopted_video_id,omitempty"`
	AdoptedVideo             *ShotVideoDTO    `json:"adopted_video,omitempty"`
	AdoptedVideoJob          *ShotVideoJobDTO `json:"adopted_video_job,omitempty"`
	CreatedAt                string           `json:"created_at"`
	UpdatedAt                string           `json:"updated_at"`
}

type ShotDetailDTO struct {
	Shot       ShotDetailShotDTO     `json:"shot"`
	Scenes     []SettingWithModelDTO `json:"scenes"`
	Characters []SettingWithModelDTO `json:"characters"`
	Items      []SettingWithModelDTO `json:"items"`
}

func (h *ShotHandler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	item, err := h.svc.GetDetail(r.Context(), userID, projectID, shotID)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	scenes := make([]SettingWithModelDTO, 0, len(item.Scenes))
	for _, sc := range item.Scenes {
		scenes = append(scenes, toSettingWithModelDTO(sc))
	}
	characters := make([]SettingWithModelDTO, 0, len(item.Characters))
	for _, c := range item.Characters {
		characters = append(characters, toSettingWithModelDTO(c))
	}
	items := make([]SettingWithModelDTO, 0, len(item.Items))
	for _, it := range item.Items {
		items = append(items, toSettingWithModelDTO(it))
	}

	var adoptedVideo *ShotVideoDTO
	if item.Shot.AdoptedVideo != nil {
		adoptedVideo = &ShotVideoDTO{
			ID:        item.Shot.AdoptedVideo.ID,
			AssetID:   item.Shot.AdoptedVideo.AssetID,
			URL:       item.Shot.AdoptedVideo.URL,
			JobID:     item.Shot.AdoptedVideo.JobID,
			CreatedAt: item.Shot.AdoptedVideo.CreatedAt.Format(time.RFC3339),
		}
	}

	var adoptedVideoJob *ShotVideoJobDTO
	if item.Shot.AdoptedVideo != nil && item.Shot.AdoptedVideo.JobID != nil {
		jobID := strings.TrimSpace(*item.Shot.AdoptedVideo.JobID)
		if jobID != "" {
			job, err := h.svc.GetVideoJob(r.Context(), userID, projectID, shotID, jobID)
			if err != nil {
				// The adopted video is already present; job is an optional enrichment.
				// Avoid failing the whole endpoint if the job record is gone/corrupt.
				switch err.Error() {
				case "shot video job not found", "invalid job_id":
					// noop
				default:
					response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
					return
				}
			} else {
				var modelDTO *ModelDTO
				if h.models != nil && job.ModelID != nil {
					modelID := strings.TrimSpace(*job.ModelID)
					if modelID != "" {
						m, err := h.models.GetByID(r.Context(), modelID)
						if err == nil {
							modelDTO = &ModelDTO{
								ID:          m.ID,
								Type:        m.Type,
								Provider:    m.Provider,
								Code:        m.Code,
								DisplayName: m.DisplayName,
								IsActive:    m.IsActive,
								CreatedAt:   m.CreatedAt.UTC().Format(time.RFC3339),
							}
						}
					}
				}

				adoptedVideoJob = &ShotVideoJobDTO{
					ID:                job.ID,
					Status:            job.Status,
					Mode:              job.Mode,
					ModelID:           job.ModelID,
					Model:             modelDTO,
					DurationSeconds:   job.DurationSeconds,
					FirstFrameImageID: job.FirstFrameImageID,
					LastFrameImageID:  job.LastFrameImageID,
					ErrorMessage:      job.ErrorMessage,
					CreatedAt:         job.CreatedAt.Format(time.RFC3339),
					SelfURL:           fmt.Sprintf("/api/v1/projects/%s/shots/%s/video-jobs/%s", projectID, shotID, job.ID),
					VideosURL:         fmt.Sprintf("/api/v1/projects/%s/shots/%s/videos", projectID, shotID),
				}
			}
		}
	}

	out := ShotDetailDTO{
		Shot: ShotDetailShotDTO{
			ID:                       item.Shot.ID,
			EpisodeID:                item.Shot.EpisodeID,
			SortIndex:                item.Shot.SortIndex,
			ShotNo:                   item.Shot.ShotNo,
			Description:              item.Shot.Description,
			Cover:                    item.Shot.Cover,
			Status:                   item.Shot.Status,
			Duration:                 item.Shot.Duration,
			PromptVideo:              item.Shot.PromptVideo,
			PromptVideoPolished:      item.Shot.PromptVideoPolished,
			PromptFirstFrame:         item.Shot.PromptFirstFrame,
			PromptFirstFramePolished: item.Shot.PromptFirstFramePolished,
			PromptLastFrame:          item.Shot.PromptLastFrame,
			AdoptedVideoID:           item.Shot.AdoptedVideoID,
			AdoptedVideo:             adoptedVideo,
			AdoptedVideoJob:          adoptedVideoJob,
			CreatedAt:                item.Shot.CreatedAt.Format(time.RFC3339),
			UpdatedAt:                item.Shot.UpdatedAt.Format(time.RFC3339),
		},
		Scenes:     scenes,
		Characters: characters,
		Items:      items,
	}
	response.OK(w, out)
}

func (h *ShotHandler) Patch(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	var req PatchShotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if !req.descriptionSet {
		response.Err(w, http.StatusBadRequest, "bad_request", "description is required")
		return
	}

	item, err := h.svc.UpdateDescription(r.Context(), userID, projectID, shotID, req.Description)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "invalid project_id", "invalid shot_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := ShotDTO{
		ID:                       item.ID,
		SortIndex:                item.SortIndex,
		ShotNo:                   item.ShotNo,
		Description:              item.Description,
		Cover:                    item.Cover,
		Status:                   item.Status,
		Duration:                 item.Duration,
		PromptVideo:              item.PromptVideo,
		PromptVideoPolished:      item.PromptVideoPolished,
		PromptFirstFrame:         item.PromptFirstFrame,
		PromptFirstFramePolished: item.PromptFirstFramePolished,
		PromptLastFrame:          item.PromptLastFrame,
		CreatedAt:                item.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                item.UpdatedAt.Format(time.RFC3339),
	}
	response.OK(w, out)
}

type PutShotCoverRequest struct {
	Cover    *string `json:"cover,omitempty"`
	URL      *string `json:"url,omitempty"`
	ImageURL *string `json:"image_url,omitempty"`

	coverSet    bool
	urlSet      bool
	imageURLSet bool
}

func (r *PutShotCoverRequest) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	if v, ok := raw["cover"]; ok {
		r.coverSet = true
		if string(v) == "null" {
			r.Cover = nil
		} else {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return err
			}
			r.Cover = &s
		}
	}
	if v, ok := raw["url"]; ok {
		r.urlSet = true
		if string(v) == "null" {
			r.URL = nil
		} else {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return err
			}
			r.URL = &s
		}
	}
	if v, ok := raw["image_url"]; ok {
		r.imageURLSet = true
		if string(v) == "null" {
			r.ImageURL = nil
		} else {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return err
			}
			r.ImageURL = &s
		}
	}
	return nil
}

func (h *ShotHandler) PutCover(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	var req PutShotCoverRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if !req.coverSet && !req.urlSet && !req.imageURLSet {
		response.Err(w, http.StatusBadRequest, "bad_request", "cover is required")
		return
	}

	cover := req.Cover
	if cover == nil && req.urlSet {
		cover = req.URL
	}
	if cover == nil && req.imageURLSet {
		cover = req.ImageURL
	}

	item, err := h.svc.UpdateCover(r.Context(), userID, projectID, shotID, cover)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "cover must be a valid URL", "cover must use https", "cover must include host", "cover is too long", "invalid project_id", "invalid shot_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := ShotDTO{
		ID:                       item.ID,
		SortIndex:                item.SortIndex,
		ShotNo:                   item.ShotNo,
		Description:              item.Description,
		Cover:                    item.Cover,
		Status:                   item.Status,
		Duration:                 item.Duration,
		PromptVideo:              item.PromptVideo,
		PromptVideoPolished:      item.PromptVideoPolished,
		PromptFirstFrame:         item.PromptFirstFrame,
		PromptFirstFramePolished: item.PromptFirstFramePolished,
		PromptLastFrame:          item.PromptLastFrame,
		CreatedAt:                item.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                item.UpdatedAt.Format(time.RFC3339),
	}
	response.OK(w, out)
}

func (h *ShotHandler) ListScenes(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	limit, offset, err := parseLimitOffset(r)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	// Enforce pagination for this endpoint.
	if limit == nil {
		defaultLimit := int32(20)
		limit = &defaultLimit
	}
	if offset == nil {
		defaultOffset := int32(0)
		offset = &defaultOffset
	}

	items, err := h.svc.ListScenes(r.Context(), userID, projectID, shotID, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := make([]SettingWithModelDTO, 0, len(items))
	for _, s := range items {
		out = append(out, toSettingWithModelDTO(s))
	}
	response.OK(w, out)
}

func (h *ShotHandler) ListCharacters(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	limit, offset, err := parseLimitOffset(r)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	// Enforce pagination for this endpoint.
	if limit == nil {
		defaultLimit := int32(20)
		limit = &defaultLimit
	}
	if offset == nil {
		defaultOffset := int32(0)
		offset = &defaultOffset
	}

	items, err := h.svc.ListCharacters(r.Context(), userID, projectID, shotID, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := make([]SettingWithModelDTO, 0, len(items))
	for _, s := range items {
		out = append(out, toSettingWithModelDTO(s))
	}
	response.OK(w, out)
}

func (h *ShotHandler) ListItems(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	limit, offset, err := parseLimitOffset(r)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	// Enforce pagination for this endpoint.
	if limit == nil {
		defaultLimit := int32(20)
		limit = &defaultLimit
	}
	if offset == nil {
		defaultOffset := int32(0)
		offset = &defaultOffset
	}

	items, err := h.svc.ListItems(r.Context(), userID, projectID, shotID, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := make([]SettingWithModelDTO, 0, len(items))
	for _, s := range items {
		out = append(out, toSettingWithModelDTO(s))
	}
	response.OK(w, out)
}

type ReplaceShotSettingIDsRequest struct {
	SettingIDs []string `json:"setting_ids"`
	IDs        []string `json:"ids"`
}

func (h *ShotHandler) ReplaceScenes(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	var req ReplaceShotSettingIDsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	ids := req.SettingIDs
	if ids == nil {
		ids = req.IDs
	}
	if ids == nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "setting_ids are required")
		return
	}

	if err := h.svc.ReplaceScenes(r.Context(), userID, projectID, shotID, ids); err != nil {
		switch err.Error() {
		case "project not found", "shot not found", "scene setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "invalid setting_ids", "duplicate setting_id", "invalid project_id", "invalid shot_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}

func (h *ShotHandler) ReplaceCharacters(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	var req ReplaceShotSettingIDsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	ids := req.SettingIDs
	if ids == nil {
		ids = req.IDs
	}
	if ids == nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "setting_ids are required")
		return
	}

	if err := h.svc.ReplaceCharacters(r.Context(), userID, projectID, shotID, ids); err != nil {
		switch err.Error() {
		case "project not found", "shot not found", "character setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "invalid setting_ids", "duplicate setting_id", "invalid project_id", "invalid shot_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}

func (h *ShotHandler) ReplaceItems(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	var req ReplaceShotSettingIDsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	ids := req.SettingIDs
	if ids == nil {
		ids = req.IDs
	}
	if ids == nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "setting_ids are required")
		return
	}

	if err := h.svc.ReplaceItems(r.Context(), userID, projectID, shotID, ids); err != nil {
		switch err.Error() {
		case "project not found", "shot not found", "item setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "invalid setting_ids", "duplicate setting_id", "invalid project_id", "invalid shot_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}

func (h *ShotHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	if err := h.svc.Delete(r.Context(), userID, projectID, shotID); err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}

type ShotVideoDTO struct {
	ID        string  `json:"id"`
	AssetID   *string `json:"asset_id"`
	URL       *string `json:"url,omitempty"`
	JobID     *string `json:"job_id,omitempty"`
	Status    string  `json:"status"`
	Error     *string `json:"error,omitempty"`
	CreatedAt string  `json:"created_at"`
}

type ShotVideosAllDTO struct {
	Items          []ShotVideoDTO    `json:"items"`
	Total          int64             `json:"total"`
	GeneratingJobs []ShotVideoJobDTO `json:"generating_jobs"`
}

func (h *ShotHandler) ListVideos(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	limit, offset, err := parseLimitOffset(r)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	// Enforce pagination for this endpoint.
	if limit == nil {
		defaultLimit := int32(20)
		limit = &defaultLimit
	}
	if offset == nil {
		defaultOffset := int32(0)
		offset = &defaultOffset
	}

	var all *bool
	switch strings.TrimSpace(r.URL.Query().Get("all")) {
	case "":
		all = nil
	case "true", "1":
		v := true
		all = &v
	case "false", "0":
		v := false
		all = &v
	default:
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid all (must be true|false)")
		return
	}

	items, err := h.svc.ListVideos(r.Context(), userID, projectID, shotID, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	total, err := h.svc.CountVideos(r.Context(), userID, projectID, shotID)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := make([]ShotVideoDTO, 0, len(items))
	for _, v := range items {
		out = append(out, ShotVideoDTO{
			ID:        v.ID,
			AssetID:   v.AssetID,
			URL:       v.URL,
			JobID:     v.JobID,
			Status:    v.Status,
			Error:     v.Error,
			CreatedAt: v.CreatedAt.Format(time.RFC3339),
		})
	}

	if all == nil || !*all {
		response.OK(w, Paginated[ShotVideoDTO]{Items: out, Total: total})
		return
	}

	// `all=true`: include queued/running video generation jobs so the client can recover job IDs after refresh.
	jobs, err := h.svc.ListActiveVideoJobsByShot(r.Context(), userID, projectID, shotID, limit)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	outJobs := make([]ShotVideoJobDTO, 0, len(jobs))
	for _, job := range jobs {
		outJobs = append(outJobs, ShotVideoJobDTO{
			ID:                job.ID,
			Status:            job.Status,
			Mode:              job.Mode,
			ModelID:           job.ModelID,
			DurationSeconds:   job.DurationSeconds,
			FirstFrameImageID: job.FirstFrameImageID,
			LastFrameImageID:  job.LastFrameImageID,
			ErrorMessage:      job.ErrorMessage,
			CreatedAt:         job.CreatedAt.Format(time.RFC3339),
			SelfURL:           fmt.Sprintf("/api/v1/projects/%s/shots/%s/video-jobs/%s", projectID, shotID, job.ID),
			VideosURL:         fmt.Sprintf("/api/v1/projects/%s/shots/%s/videos", projectID, shotID),
		})
	}

	response.OK(w, ShotVideosAllDTO{Items: out, Total: total, GeneratingJobs: outJobs})
}

type AdoptedShotVideoDTO struct {
	EpisodeID       string                `json:"episode_id"`
	EpisodeNo       int32                 `json:"episode_no"`
	ShotID          string                `json:"shot_id"`
	ShotSortIndex   int32                 `json:"shot_sort_index"`
	ShotNo          *int32                `json:"shot_no,omitempty"`
	ShotDescription *string               `json:"shot_description,omitempty"`
	Scenes          []SettingWithModelDTO `json:"scenes"`
	Characters      []SettingWithModelDTO `json:"characters"`
	Items           []SettingWithModelDTO `json:"items"`
	Video           ShotVideoDTO          `json:"video"`
	VideoJob        *ShotVideoJobDTO      `json:"video_job,omitempty"`
}

func (h *ShotHandler) ListAdoptedVideosByProject(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}

	var query *string
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		query = &q
	}

	limit, offset, err := parseLimitOffset(r)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if limit == nil {
		defaultLimit := int32(20)
		limit = &defaultLimit
	}
	if offset == nil {
		defaultOffset := int32(0)
		offset = &defaultOffset
	}

	items, err := h.svc.ListAdoptedVideosByProject(r.Context(), userID, projectID, query, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		case "query must be <= 100 characters":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	total, err := h.svc.CountAdoptedVideosByProject(r.Context(), userID, projectID, query)
	if err != nil {
		switch err.Error() {
		case "project not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		case "query must be <= 100 characters":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := make([]AdoptedShotVideoDTO, 0, len(items))
	for _, it := range items {
		scenes := make([]SettingWithModelDTO, 0, len(it.Scenes))
		for _, sc := range it.Scenes {
			scenes = append(scenes, toSettingWithModelDTO(sc))
		}
		characters := make([]SettingWithModelDTO, 0, len(it.Characters))
		for _, ch := range it.Characters {
			characters = append(characters, toSettingWithModelDTO(ch))
		}
		shotItems := make([]SettingWithModelDTO, 0, len(it.Items))
		for _, si := range it.Items {
			shotItems = append(shotItems, toSettingWithModelDTO(si))
		}

		var videoJob *ShotVideoJobDTO
		if it.Video.JobID != nil {
			jobID := strings.TrimSpace(*it.Video.JobID)
			if jobID != "" {
				job, err := h.svc.GetVideoJob(r.Context(), userID, projectID, it.ShotID, jobID)
				if err != nil {
					// The adopted video is already present; job is an optional enrichment.
					// Avoid failing the whole endpoint if the job record is gone/corrupt.
					switch err.Error() {
					case "shot video job not found", "invalid job_id":
						// noop
					default:
						response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
						return
					}
				} else {
					var modelDTO *ModelDTO
					if h.models != nil && job.ModelID != nil {
						modelID := strings.TrimSpace(*job.ModelID)
						if modelID != "" {
							m, err := h.models.GetByID(r.Context(), modelID)
							if err == nil {
								modelDTO = &ModelDTO{
									ID:          m.ID,
									Type:        m.Type,
									Provider:    m.Provider,
									Code:        m.Code,
									DisplayName: m.DisplayName,
									IsActive:    m.IsActive,
									CreatedAt:   m.CreatedAt.UTC().Format(time.RFC3339),
								}
							}
						}
					}

					videoJob = &ShotVideoJobDTO{
						ID:                job.ID,
						Status:            job.Status,
						Mode:              job.Mode,
						ModelID:           job.ModelID,
						Model:             modelDTO,
						DurationSeconds:   job.DurationSeconds,
						FirstFrameImageID: job.FirstFrameImageID,
						LastFrameImageID:  job.LastFrameImageID,
						ErrorMessage:      job.ErrorMessage,
						CreatedAt:         job.CreatedAt.Format(time.RFC3339),
						SelfURL:           fmt.Sprintf("/api/v1/projects/%s/shots/%s/video-jobs/%s", projectID, it.ShotID, job.ID),
						VideosURL:         fmt.Sprintf("/api/v1/projects/%s/shots/%s/videos", projectID, it.ShotID),
					}
				}
			}
		}

		out = append(out, AdoptedShotVideoDTO{
			EpisodeID:       it.EpisodeID,
			EpisodeNo:       it.EpisodeNo,
			ShotID:          it.ShotID,
			ShotSortIndex:   it.ShotSortIndex,
			ShotNo:          it.ShotNo,
			ShotDescription: it.ShotDescription,
			Scenes:          scenes,
			Characters:      characters,
			Items:           shotItems,
			Video: ShotVideoDTO{
				ID:        it.Video.ID,
				AssetID:   it.Video.AssetID,
				URL:       it.Video.URL,
				JobID:     it.Video.JobID,
				CreatedAt: it.Video.CreatedAt.Format(time.RFC3339),
			},
			VideoJob: videoJob,
		})
	}
	response.OK(w, Paginated[AdoptedShotVideoDTO]{Items: out, Total: total})
}

type CreateShotImageJobRequest struct {
	ModelID          string          `json:"model_id"`
	PreferredModelID string          `json:"preferred_model_id"`
	Prompt           string          `json:"prompt"`
	PromptOriginal   string          `json:"prompt_original"`
	PromptPolished   *string         `json:"prompt_polished,omitempty"`
	OutputCount      *int32          `json:"output_count,omitempty"`
	Params           json.RawMessage `json:"params,omitempty"`
}

type ShotImageJobDTO struct {
	ID             string   `json:"id"`
	Status         string   `json:"status"`
	ModelID        *string  `json:"model_id,omitempty"`
	PromptOriginal string   `json:"prompt_original"`
	PromptPolished *string  `json:"prompt_polished,omitempty"`
	OutputCount    int32    `json:"output_count"`
	ErrorMessage   *string  `json:"error_message,omitempty"`
	CreatedAt      string   `json:"created_at"`
	SelfURL        string   `json:"self_url"`
	ImagesURL      []string `json:"images_url"`
}

func (h *ShotHandler) CreateImageJob(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	var req CreateShotImageJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	modelID := req.PreferredModelID
	if modelID == "" {
		modelID = req.ModelID
	}
	promptOriginal := req.PromptOriginal
	if promptOriginal == "" {
		promptOriginal = req.Prompt
	}
	params := req.Params
	if len(params) == 0 {
		params = nil
	}

	job, err := h.svc.CreateImageJob(r.Context(), userID, projectID, shotID, modelID, promptOriginal, req.PromptPolished, req.OutputCount, params)
	if err != nil {
		var icErr *service.InsufficientCreditsError
		if errors.As(err, &icErr) {
			response.Err(w, http.StatusBadRequest, "insufficient_credits", "insufficient credits")
			return
		}

		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "model_id is required", "prompt is required", "output_count must be > 0", "invalid model":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := ShotImageJobDTO{
		ID:             job.ID,
		Status:         job.Status,
		ModelID:        job.ModelID,
		PromptOriginal: job.PromptOriginal,
		PromptPolished: job.PromptPolished,
		OutputCount:    job.OutputCount,
		ErrorMessage:   job.ErrorMessage,
		CreatedAt:      job.CreatedAt.Format(time.RFC3339),
		SelfURL:        fmt.Sprintf("/api/v1/projects/%s/shots/%s/image-jobs/%s", projectID, shotID, job.ID),
		ImagesURL:      []string{},
	}
	response.Created(w, out)
}

func (h *ShotHandler) GetImageJob(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}
	rawJobID := r.PathValue("jobId")
	if rawJobID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing jobId")
		return
	}

	// Allow passing multiple job ids via comma-separated path segment:
	// GET /.../image-jobs/{jobId} where {jobId} = "id1,id2,id3".
	jobIDs, err := parseCommaSeparatedPathIDs(rawJobID, 50)
	if err != nil {
		if err.Error() == "missing id" {
			response.Err(w, http.StatusBadRequest, "bad_request", "missing jobId")
			return
		}
		if strings.HasPrefix(err.Error(), "too many ids") {
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid job_id")
		return
	}

	out := make([]ShotImageJobDTO, 0, len(jobIDs))
	for _, jobID := range jobIDs {
		job, err := h.svc.GetImageJob(r.Context(), userID, projectID, shotID, jobID)
		if err != nil {
			switch err.Error() {
			case "project not found", "shot not found", "shot image job not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
				return
			case "project_id is required", "shot_id is required", "job_id is required", "invalid project_id", "invalid shot_id", "invalid job_id":
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
				return
			default:
				response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
				return
			}
		}

		imgs, err := h.svc.ListImagesByJob(r.Context(), userID, projectID, shotID, job.ID)
		if err != nil {
			switch err.Error() {
			case "project not found", "shot not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
				return
			case "project_id is required", "shot_id is required", "job_id is required", "invalid project_id", "invalid shot_id", "invalid job_id":
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
				return
			default:
				response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
				return
			}
		}

		imageURLs := make([]string, 0, len(imgs))
		for _, img := range imgs {
			if img.URL == nil {
				continue
			}
			imageURLs = append(imageURLs, *img.URL)
		}

		out = append(out, ShotImageJobDTO{
			ID:             job.ID,
			Status:         job.Status,
			ModelID:        job.ModelID,
			PromptOriginal: job.PromptOriginal,
			PromptPolished: job.PromptPolished,
			OutputCount:    job.OutputCount,
			ErrorMessage:   job.ErrorMessage,
			CreatedAt:      job.CreatedAt.Format(time.RFC3339),
			SelfURL:        fmt.Sprintf("/api/v1/projects/%s/shots/%s/image-jobs/%s", projectID, shotID, job.ID),
			ImagesURL:      imageURLs,
		})
	}

	response.OK(w, out)
}

type ShotImageDTO struct {
	ID        string  `json:"id"`
	AssetID   *string `json:"asset_id"`
	URL       *string `json:"url,omitempty"`
	Source    string  `json:"source"`
	JobID     *string `json:"job_id,omitempty"`
	Status    string  `json:"status"`
	Error     *string `json:"error,omitempty"`
	CreatedAt string  `json:"created_at"`
}

type ShotImagesAllDTO struct {
	Items          []ShotImageDTO    `json:"items"`
	Total          int64             `json:"total"`
	GeneratingJobs []ShotImageJobDTO `json:"generating_jobs"`
}

type AttachShotImageRequest struct {
	URL      string `json:"url"`
	ImageURL string `json:"image_url"`
}

func (h *ShotHandler) PostImage(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	var req AttachShotImageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	url := strings.TrimSpace(req.URL)
	if url == "" {
		url = strings.TrimSpace(req.ImageURL)
	}
	if url == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "url is required")
		return
	}

	img, err := h.svc.AttachImageByURL(r.Context(), userID, projectID, shotID, url)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "url is required", "invalid url":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := ShotImageDTO{
		ID:        img.ID,
		AssetID:   img.AssetID,
		URL:       img.URL,
		Source:    img.Source,
		JobID:     img.JobID,
		Status:    img.Status,
		Error:     img.Error,
		CreatedAt: img.CreatedAt.Format(time.RFC3339),
	}
	response.Created(w, out)
}

func (h *ShotHandler) ListImages(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	limit, offset, err := parseLimitOffset(r)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	// Enforce pagination for this endpoint.
	if limit == nil {
		defaultLimit := int32(20)
		limit = &defaultLimit
	}
	if offset == nil {
		defaultOffset := int32(0)
		offset = &defaultOffset
	}

	var all *bool
	switch strings.TrimSpace(r.URL.Query().Get("all")) {
	case "":
		all = nil
	case "true", "1":
		v := true
		all = &v
	case "false", "0":
		v := false
		all = &v
	default:
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid all (must be true|false)")
		return
	}

	items, err := h.svc.ListImages(r.Context(), userID, projectID, shotID, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	total, err := h.svc.CountImages(r.Context(), userID, projectID, shotID)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := make([]ShotImageDTO, 0, len(items))
	for _, img := range items {
		out = append(out, ShotImageDTO{
			ID:        img.ID,
			AssetID:   img.AssetID,
			URL:       img.URL,
			Source:    img.Source,
			JobID:     img.JobID,
			Status:    img.Status,
			Error:     img.Error,
			CreatedAt: img.CreatedAt.Format(time.RFC3339),
		})
	}

	if all == nil || !*all {
		response.OK(w, Paginated[ShotImageDTO]{Items: out, Total: total})
		return
	}

	// `all=true`: include queued/running image generation jobs so the client can recover job IDs after refresh.
	jobs, err := h.svc.ListActiveImageJobsByShot(r.Context(), userID, projectID, shotID, limit)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	outJobs := make([]ShotImageJobDTO, 0, len(jobs))
	for _, job := range jobs {
		imgs, err := h.svc.ListImagesByJob(r.Context(), userID, projectID, shotID, job.ID)
		if err != nil {
			switch err.Error() {
			case "project not found", "shot not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
				return
			case "project_id is required", "shot_id is required", "job_id is required", "invalid project_id", "invalid shot_id", "invalid job_id":
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
				return
			default:
				response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
				return
			}
		}

		imageURLs := make([]string, 0, len(imgs))
		for _, img := range imgs {
			if img.URL == nil {
				continue
			}
			imageURLs = append(imageURLs, *img.URL)
		}

		outJobs = append(outJobs, ShotImageJobDTO{
			ID:             job.ID,
			Status:         job.Status,
			ModelID:        job.ModelID,
			PromptOriginal: job.PromptOriginal,
			PromptPolished: job.PromptPolished,
			OutputCount:    job.OutputCount,
			ErrorMessage:   job.ErrorMessage,
			CreatedAt:      job.CreatedAt.Format(time.RFC3339),
			SelfURL:        fmt.Sprintf("/api/v1/projects/%s/shots/%s/image-jobs/%s", projectID, shotID, job.ID),
			ImagesURL:      imageURLs,
		})
	}

	response.OK(w, ShotImagesAllDTO{Items: out, Total: total, GeneratingJobs: outJobs})
}

func (h *ShotHandler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}
	shotImageID := r.PathValue("imageId")
	if shotImageID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing imageId")
		return
	}

	if err := h.svc.DeleteImage(r.Context(), userID, projectID, shotID, shotImageID); err != nil {
		switch err.Error() {
		case "project not found", "shot not found", "shot image not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "shot_image_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}

func (h *ShotHandler) DeleteVideo(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}
	shotVideoID := r.PathValue("videoId")
	if shotVideoID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing videoId")
		return
	}

	if err := h.svc.DeleteVideo(r.Context(), userID, projectID, shotID, shotVideoID); err != nil {
		if errors.Is(err, service.ErrDeleteAdoptedShotVideoNotAllowed) {
			response.Err(w, http.StatusForbidden, "not_allowed", err.Error())
			return
		}
		switch err.Error() {
		case "project not found", "shot not found", "shot video not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "shot_video_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}

type CreateShotVideoJobRequest struct {
	Mode              string          `json:"mode"`
	ModelID           string          `json:"model_id"`
	DurationSeconds   *int32          `json:"duration_seconds,omitempty"`
	FirstFrameImageID string          `json:"first_frame_image_id"`
	LastFrameImageID  string          `json:"last_frame_image_id"`
	Params            json.RawMessage `json:"params,omitempty"`
}

type ShotVideoJobDTO struct {
	ID                string    `json:"id"`
	Status            string    `json:"status"`
	Mode              string    `json:"mode"`
	ModelID           *string   `json:"model_id,omitempty"`
	Model             *ModelDTO `json:"model,omitempty"`
	DurationSeconds   *int32    `json:"duration_seconds,omitempty"`
	FirstFrameImageID *string   `json:"first_frame_image_id,omitempty"`
	LastFrameImageID  *string   `json:"last_frame_image_id,omitempty"`
	ErrorMessage      *string   `json:"error_message,omitempty"`
	CreatedAt         string    `json:"created_at"`
	SelfURL           string    `json:"self_url"`
	VideosURL         string    `json:"videos_url"`
}

func (h *ShotHandler) CreateVideoJob(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	var req CreateShotVideoJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	modelID := req.ModelID

	var firstFrameImageID *string
	first := req.FirstFrameImageID
	if first != "" {
		firstFrameImageID = &first
	}

	var lastFrameImageID *string
	last := req.LastFrameImageID
	if last != "" {
		lastFrameImageID = &last
	}

	params := req.Params
	if len(params) == 0 {
		params = nil
	}

	job, err := h.svc.CreateVideoJob(r.Context(), userID, projectID, shotID, req.Mode, modelID, req.DurationSeconds, firstFrameImageID, lastFrameImageID, params)
	if err != nil {
		var icErr *service.InsufficientCreditsError
		if errors.As(err, &icErr) {
			response.Err(w, http.StatusBadRequest, "insufficient_credits", "insufficient credits")
			return
		}

		switch err.Error() {
		case "project not found", "shot not found", "first frame image not found", "last frame image not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "mode is required", "invalid mode", "model_id is required", "duration_seconds must be > 0", "first_frame_image_id is required", "last_frame_image_id is required", "invalid model":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := ShotVideoJobDTO{
		ID:                job.ID,
		Status:            job.Status,
		Mode:              job.Mode,
		ModelID:           job.ModelID,
		DurationSeconds:   job.DurationSeconds,
		FirstFrameImageID: job.FirstFrameImageID,
		LastFrameImageID:  job.LastFrameImageID,
		ErrorMessage:      job.ErrorMessage,
		CreatedAt:         job.CreatedAt.Format(time.RFC3339),
	}
	response.Created(w, out)
}

func (h *ShotHandler) GetVideoJob(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}
	rawJobID := r.PathValue("jobId")
	if rawJobID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing jobId")
		return
	}

	// Allow passing multiple job ids via comma-separated path segment:
	// GET /.../video-jobs/{jobId} where {jobId} = "id1,id2,id3".
	jobIDs, err := parseCommaSeparatedPathIDs(rawJobID, 50)
	if err != nil {
		if err.Error() == "missing id" {
			response.Err(w, http.StatusBadRequest, "bad_request", "missing jobId")
			return
		}
		if strings.HasPrefix(err.Error(), "too many ids") {
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid job_id")
		return
	}

	out := make([]ShotVideoJobDTO, 0, len(jobIDs))
	for _, jobID := range jobIDs {
		job, err := h.svc.GetVideoJob(r.Context(), userID, projectID, shotID, jobID)
		if err != nil {
			switch err.Error() {
			case "project not found", "shot not found", "shot video job not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
				return
			case "project_id is required", "shot_id is required", "job_id is required", "invalid project_id", "invalid shot_id", "invalid job_id":
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
				return
			default:
				response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
				return
			}
		}

		out = append(out, ShotVideoJobDTO{
			ID:                job.ID,
			Status:            job.Status,
			Mode:              job.Mode,
			ModelID:           job.ModelID,
			DurationSeconds:   job.DurationSeconds,
			FirstFrameImageID: job.FirstFrameImageID,
			LastFrameImageID:  job.LastFrameImageID,
			ErrorMessage:      job.ErrorMessage,
			CreatedAt:         job.CreatedAt.Format(time.RFC3339),
			SelfURL:           fmt.Sprintf("/api/v1/projects/%s/shots/%s/video-jobs/%s", projectID, shotID, job.ID),
			VideosURL:         fmt.Sprintf("/api/v1/projects/%s/shots/%s/videos", projectID, shotID),
		})
	}

	response.OK(w, out)
}

type AdoptShotVideoRequest struct {
	ShotVideoID string  `json:"shot_video_id"`
	VideoID     string  `json:"video_id"`
	Cover       *string `json:"cover,omitempty"`
}

func (h *ShotHandler) AdoptVideo(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing projectId")
		return
	}
	shotID := r.PathValue("shotId")
	if shotID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing shotId")
		return
	}

	var req AdoptShotVideoRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	shotVideoID := req.ShotVideoID
	if shotVideoID == "" {
		shotVideoID = req.VideoID
	}
	if shotVideoID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "shot_video_id is required")
		return
	}

	var cover *string
	if req.Cover != nil {
		c := strings.TrimSpace(*req.Cover)
		cover = &c
	}

	video, err := h.svc.AdoptVideo(r.Context(), userID, projectID, shotID, shotVideoID, cover)
	if err != nil {
		switch err.Error() {
		case "project not found", "shot not found", "shot video not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "shot_id is required", "shot_video_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, ShotVideoDTO{
		ID:        video.ID,
		AssetID:   video.AssetID,
		URL:       video.URL,
		JobID:     video.JobID,
		CreatedAt: video.CreatedAt.Format(time.RFC3339),
	})
}
