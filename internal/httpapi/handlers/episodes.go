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

type EpisodeService interface {
	List(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.Episode, error)
	CountByProject(ctx context.Context, userID string, projectID string) (int64, error)
	Delete(ctx context.Context, userID string, projectID string, episodeID string) error
	Create(ctx context.Context, userID string, projectID string, episodeNo int32) (service.Episode, error)
	CreateBatch(ctx context.Context, userID string, projectID string, episodeNos []int32) ([]service.Episode, int64, int64, error)
	LastEpisodeNo(ctx context.Context, userID string, projectID string) (int32, error)
}

type EpisodeHandler struct {
	svc EpisodeService
}

func NewEpisodeHandler(svc EpisodeService) *EpisodeHandler {
	return &EpisodeHandler{svc: svc}
}

type EpisodeDTO struct {
	ID             string       `json:"id"`
	EpisodeNo      int32        `json:"episode_no"`
	Title          *string      `json:"title,omitempty"`
	LatestParseJob *ParseJobDTO `json:"latest_parse_job,omitempty"`
	CreatedAt      string       `json:"created_at"`
}

type CreateEpisodeRequest struct {
	EpisodeNo int32 `json:"episode_no"`
}

type CreateEpisodesBatchRequest struct {
	EpisodeNos []int32 `json:"episode_nos"`
}

type EpisodeBatchResultDTO struct {
	Items        []EpisodeDTO `json:"items"`
	CreatedCount int64        `json:"created_count"`
	SkippedCount int64        `json:"skipped_count"`
}

type EpisodeLastNoDTO struct {
	EpisodeNo int32 `json:"episode_no"`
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

	total, err := h.svc.CountByProject(r.Context(), userID, projectID)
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
		var latest *ParseJobDTO
		if e.LatestParseJob != nil {
			var startedAt, finishedAt, updatedAt *string
			if e.LatestParseJob.StartedAt != nil {
				s := e.LatestParseJob.StartedAt.Format(time.RFC3339)
				startedAt = &s
			}
			if e.LatestParseJob.FinishedAt != nil {
				s := e.LatestParseJob.FinishedAt.Format(time.RFC3339)
				finishedAt = &s
			}
			if e.LatestParseJob.UpdatedAt != nil {
				s := e.LatestParseJob.UpdatedAt.Format(time.RFC3339)
				updatedAt = &s
			}

			latest = &ParseJobDTO{
				ID:           e.LatestParseJob.ID,
				Status:       e.LatestParseJob.Status,
				ScriptURL:    e.LatestParseJob.ScriptURL,
				EpisodeID:    e.LatestParseJob.EpisodeID,
				StyleCode:    e.LatestParseJob.StyleCode,
				ErrorMessage: e.LatestParseJob.ErrorMessage,
				CreatedAt:    e.LatestParseJob.CreatedAt.Format(time.RFC3339),
				StartedAt:    startedAt,
				FinishedAt:   finishedAt,
				UpdatedAt:    updatedAt,
			}
		}

		out = append(out, EpisodeDTO{
			ID:             e.ID,
			EpisodeNo:      e.EpisodeNo,
			Title:          e.Title,
			LatestParseJob: latest,
			CreatedAt:      e.CreatedAt.Format(time.RFC3339),
		})
	}
	response.OK(w, Paginated[EpisodeDTO]{Items: out, Total: total})
}

func (h *EpisodeHandler) LastEpisodeNo(w http.ResponseWriter, r *http.Request) {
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

	lastNo, err := h.svc.LastEpisodeNo(r.Context(), userID, projectID)
	if err != nil {
		switch err.Error() {
		case "project not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, EpisodeLastNoDTO{EpisodeNo: lastNo})
}

func (h *EpisodeHandler) Create(w http.ResponseWriter, r *http.Request) {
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

	var req CreateEpisodeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if req.EpisodeNo <= 0 {
		response.Err(w, http.StatusBadRequest, "bad_request", "episode_no must be > 0")
		return
	}

	item, err := h.svc.Create(r.Context(), userID, projectID, req.EpisodeNo)
	if err != nil {
		switch err.Error() {
		case "project not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "episode_no must be > 0", "invalid project_id", "episode already exists":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := EpisodeDTO{
		ID:        item.ID,
		EpisodeNo: item.EpisodeNo,
		Title:     item.Title,
		CreatedAt: item.CreatedAt.Format(time.RFC3339),
	}
	response.Created(w, out)
}

func (h *EpisodeHandler) CreateBatch(w http.ResponseWriter, r *http.Request) {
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

	var req CreateEpisodesBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if len(req.EpisodeNos) == 0 {
		response.Err(w, http.StatusBadRequest, "bad_request", "episode_nos are required")
		return
	}

	items, createdCount, skippedCount, err := h.svc.CreateBatch(r.Context(), userID, projectID, req.EpisodeNos)
	if err != nil {
		switch err.Error() {
		case "project not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "episode_nos are required", "too many episode_nos (max 100)", "episode_no must be > 0", "invalid project_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	outItems := make([]EpisodeDTO, 0, len(items))
	for _, e := range items {
		outItems = append(outItems, EpisodeDTO{
			ID:        e.ID,
			EpisodeNo: e.EpisodeNo,
			Title:     e.Title,
			CreatedAt: e.CreatedAt.Format(time.RFC3339),
		})
	}

	response.Created(w, EpisodeBatchResultDTO{
		Items:        outItems,
		CreatedCount: createdCount,
		SkippedCount: skippedCount,
	})
}

func (h *EpisodeHandler) Delete(w http.ResponseWriter, r *http.Request) {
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

	if err := h.svc.Delete(r.Context(), userID, projectID, episodeID); err != nil {
		switch err.Error() {
		case "project not found", "episode not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "episode_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}
