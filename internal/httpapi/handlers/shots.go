package handlers

import (
	"context"
	"net/http"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type ShotService interface {
	ListByEpisode(ctx context.Context, userID string, projectID string, episodeID string, limit *int32, offset *int32) ([]service.Shot, error)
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
