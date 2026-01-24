package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type ShotService interface {
	ListByEpisode(ctx context.Context, userID string, projectID string, episodeID string, limit *int32, offset *int32) ([]service.Shot, error)
	GetDetail(ctx context.Context, userID string, projectID string, shotID string) (service.ShotDetail, error)
	ListVideos(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotVideo, error)
	ListImages(ctx context.Context, userID string, projectID string, shotID string, limit *int32, offset *int32) ([]service.ShotImage, error)
	DeleteImage(ctx context.Context, userID string, projectID string, shotID string, shotImageID string) error
	AdoptVideo(ctx context.Context, userID string, projectID string, shotID string, shotVideoID string) (service.ShotVideo, error)
}

type ShotHandler struct {
	svc ShotService
}

func NewShotHandler(svc ShotService) *ShotHandler {
	return &ShotHandler{svc: svc}
}

type ShotDTO struct {
	ID             string  `json:"id"`
	SortIndex      int32   `json:"sort_index"`
	ShotNo         *int32  `json:"shot_no,omitempty"`
	Description    *string `json:"description,omitempty"`
	Status         string  `json:"status"`
	SceneSettingID *string `json:"scene_setting_id,omitempty"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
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

	// Enforce pagination for this endpoint.
	if limit == nil {
		defaultLimit := int32(20)
		limit = &defaultLimit
	}
	if offset == nil {
		defaultOffset := int32(0)
		offset = &defaultOffset
	}

	items, err := h.svc.ListByEpisode(r.Context(), userID, projectID, episodeID, limit, offset)
	if err != nil {
		if err.Error() == "project not found" || err.Error() == "episode not found" {
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}

	out := make([]ShotDTO, 0, len(items))
	for _, s := range items {
		out = append(out, ShotDTO{
			ID:             s.ID,
			SortIndex:      s.SortIndex,
			ShotNo:         s.ShotNo,
			Description:    s.Description,
			Status:         s.Status,
			SceneSettingID: s.SceneSettingID,
			CreatedAt:      s.CreatedAt.Format(time.RFC3339),
			UpdatedAt:      s.UpdatedAt.Format(time.RFC3339),
		})
	}
	response.OK(w, out)
}

type SettingWithModelDTO struct {
	ID                   string    `json:"id"`
	Type                 string    `json:"type"`
	Name                 string    `json:"name"`
	Description          *string   `json:"description,omitempty"`
	Origin               string    `json:"origin"`
	GenerationPrompt     *string   `json:"generation_prompt,omitempty"`
	PreferredModelID     *string   `json:"preferred_model_id,omitempty"`
	PreferredModel       *ModelDTO `json:"preferred_model,omitempty"`
	SelectedImageID      *string   `json:"selected_image_id,omitempty"`
	SelectedImageAssetID *string   `json:"selected_image_asset_id,omitempty"`
	SelectedImageURL     *string   `json:"selected_image_url,omitempty"`
	CreatedAt            string    `json:"created_at"`
	UpdatedAt            string    `json:"updated_at"`
}

type ShotDetailShotDTO struct {
	ID             string  `json:"id"`
	EpisodeID       string  `json:"episode_id"`
	SortIndex       int32   `json:"sort_index"`
	ShotNo          *int32  `json:"shot_no,omitempty"`
	Description     *string `json:"description,omitempty"`
	Status          string  `json:"status"`
	SceneSettingID  *string `json:"scene_setting_id,omitempty"`
	AdoptedVideoID  *string `json:"adopted_video_id,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

type ShotDetailDTO struct {
	Shot       ShotDetailShotDTO     `json:"shot"`
	Scene      *SettingWithModelDTO  `json:"scene,omitempty"`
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

	toSetting := func(s service.Setting) SettingWithModelDTO {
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
			ID:                   s.ID,
			Type:                 s.Type,
			Name:                 s.Name,
			Description:          s.Description,
			Origin:               s.Origin,
			GenerationPrompt:     s.GenerationPrompt,
			PreferredModelID:     s.PreferredModelID,
			PreferredModel:       preferredModel,
			SelectedImageID:      s.SelectedImageID,
			SelectedImageAssetID: s.SelectedImageAssetID,
			SelectedImageURL:     s.SelectedImageURL,
			CreatedAt:            s.CreatedAt.Format(time.RFC3339),
			UpdatedAt:            s.UpdatedAt.Format(time.RFC3339),
		}
	}

	var scene *SettingWithModelDTO
	if item.Scene != nil {
		s := toSetting(*item.Scene)
		scene = &s
	}
	characters := make([]SettingWithModelDTO, 0, len(item.Characters))
	for _, c := range item.Characters {
		characters = append(characters, toSetting(c))
	}
	items := make([]SettingWithModelDTO, 0, len(item.Items))
	for _, it := range item.Items {
		items = append(items, toSetting(it))
	}

	out := ShotDetailDTO{
		Shot: ShotDetailShotDTO{
			ID:            item.Shot.ID,
			EpisodeID:      item.Shot.EpisodeID,
			SortIndex:      item.Shot.SortIndex,
			ShotNo:         item.Shot.ShotNo,
			Description:    item.Shot.Description,
			Status:         item.Shot.Status,
			SceneSettingID: item.Shot.SceneSettingID,
			AdoptedVideoID: item.Shot.AdoptedVideoID,
			CreatedAt:      item.Shot.CreatedAt.Format(time.RFC3339),
			UpdatedAt:      item.Shot.UpdatedAt.Format(time.RFC3339),
		},
		Scene:      scene,
		Characters: characters,
		Items:      items,
	}
	response.OK(w, out)
}

type ShotVideoDTO struct {
	ID        string  `json:"id"`
	AssetID   string  `json:"asset_id"`
	URL       *string `json:"url,omitempty"`
	JobID     *string `json:"job_id,omitempty"`
	CreatedAt string  `json:"created_at"`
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

	out := make([]ShotVideoDTO, 0, len(items))
	for _, v := range items {
		out = append(out, ShotVideoDTO{
			ID:        v.ID,
			AssetID:   v.AssetID,
			URL:       v.URL,
			JobID:     v.JobID,
			CreatedAt: v.CreatedAt.Format(time.RFC3339),
		})
	}
	response.OK(w, out)
}

type ShotImageDTO struct {
	ID        string  `json:"id"`
	AssetID   string  `json:"asset_id"`
	URL       *string `json:"url,omitempty"`
	Source    string  `json:"source"`
	JobID     *string `json:"job_id,omitempty"`
	CreatedAt string  `json:"created_at"`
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

	out := make([]ShotImageDTO, 0, len(items))
	for _, img := range items {
		out = append(out, ShotImageDTO{
			ID:        img.ID,
			AssetID:   img.AssetID,
			URL:       img.URL,
			Source:    img.Source,
			JobID:     img.JobID,
			CreatedAt: img.CreatedAt.Format(time.RFC3339),
		})
	}
	response.OK(w, out)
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

type AdoptShotVideoRequest struct {
	ShotVideoID string `json:"shot_video_id"`
	VideoID     string `json:"video_id"`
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

	video, err := h.svc.AdoptVideo(r.Context(), userID, projectID, shotID, shotVideoID)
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
