package handlers

import (
	"context"
	"net/http"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type EpisodeService interface {
	List(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.Episode, error)
}

type EpisodeHandler struct {
	svc EpisodeService
}

func NewEpisodeHandler(svc EpisodeService) *EpisodeHandler {
	return &EpisodeHandler{svc: svc}
}

type EpisodeDTO struct {
	ID        string  `json:"id"`
	EpisodeNo int32   `json:"episode_no"`
	Title     *string `json:"title,omitempty"`
	CreatedAt string  `json:"created_at"`
}

func (h *EpisodeHandler) List(w http.ResponseWriter, r *http.Request) {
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

	items, err := h.svc.List(r.Context(), userID, projectID, limit, offset)
	if err != nil {
		if err.Error() == "project not found" {
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}

	out := make([]EpisodeDTO, 0, len(items))
	for _, e := range items {
		out = append(out, EpisodeDTO{
			ID:        e.ID,
			EpisodeNo: e.EpisodeNo,
			Title:     e.Title,
			CreatedAt: e.CreatedAt.Format(time.RFC3339),
		})
	}
	response.OK(w, out)
}

