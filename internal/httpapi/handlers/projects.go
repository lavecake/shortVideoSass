package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/pkg/ai"
	"inspoflow/internal/service"
)

type ProjectService interface {
	List(ctx context.Context, userID string, query *string, limit *int32, offset *int32) ([]service.Project, error)
	Create(ctx context.Context, userID string, name string, aspectRatio string, styleCode string, coverURL *string) (service.Project, error)
	Get(ctx context.Context, userID string, projectID string) (service.Project, error)
	Update(ctx context.Context, userID string, projectID string, name *string, aspectRatio *string, styleCode *string, coverURL *string) (service.Project, error)
	Delete(ctx context.Context, userID string, projectID string) error
	ListTeamMembers(ctx context.Context, userID string, projectID string) ([]service.ProjectTeamMember, error)
	AddTeamMember(ctx context.Context, userID string, projectID string, name string, phone string, remark *string) (service.ProjectTeamMember, error)
	UpdateTeamMember(ctx context.Context, userID string, projectID string, memberUserID string, name *string, remark *string) (service.ProjectTeamMember, error)
	DeleteTeamMember(ctx context.Context, userID string, projectID string, memberUserID string) error

	ParseScript(ctx context.Context, userID string, projectID string, scriptURL string, episodeID string, styleCode string) error
	HandleParseCallback(ctx context.Context, taskID string, status string, errMsg string, result *ai.ProcessResponse) error
}

type ProjectHandler struct {
	svc ProjectService
}

func NewProjectHandler(svc ProjectService) *ProjectHandler {
	return &ProjectHandler{svc: svc}
}

type ProjectDTO struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	AspectRatio string  `json:"aspect_ratio"`
	StyleCode   string  `json:"style_code,omitempty"`
	CoverURL    *string `json:"cover_url,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func (h *ProjectHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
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
	items, err := h.svc.List(r.Context(), userID, query, limit, offset)
	if err != nil {
		if err.Error() == "query must be <= 100 characters" {
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		// Expose the underlying error message to make dev/debug easier.
		// (Non-auth errors still return HTTP 200; clients should rely on `code`.)
		response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	response.OK(w, mapProjects(items))
}

type CreateProjectRequest struct {
	Name        string  `json:"name"`
	AspectRatio string  `json:"aspect_ratio"`
	StyleCode   string  `json:"style_code"`
	CoverURL    *string `json:"cover_url,omitempty"`
}

func (h *ProjectHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	var req CreateProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	item, err := h.svc.Create(r.Context(), userID, req.Name, req.AspectRatio, req.StyleCode, req.CoverURL)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	response.Created(w, mapProject(item))
}

func (h *ProjectHandler) Get(w http.ResponseWriter, r *http.Request) {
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
	item, err := h.svc.Get(r.Context(), userID, projectID)
	if err != nil {
		response.Err(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	response.OK(w, mapProject(item))
}

type UpdateProjectRequest struct {
	Name        *string `json:"name,omitempty"`
	AspectRatio *string `json:"aspect_ratio,omitempty"`
	StyleCode   *string `json:"style_code,omitempty"`
	CoverURL    *string `json:"cover_url,omitempty"`
}

func (h *ProjectHandler) Patch(w http.ResponseWriter, r *http.Request) {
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
	var req UpdateProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	item, err := h.svc.Update(r.Context(), userID, projectID, req.Name, req.AspectRatio, req.StyleCode, req.CoverURL)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	response.OK(w, mapProject(item))
}

func (h *ProjectHandler) Delete(w http.ResponseWriter, r *http.Request) {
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
	if err := h.svc.Delete(r.Context(), userID, projectID); err != nil {
		response.Err(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	response.OK(w, map[string]any{"ok": true})
}

type ProjectTeamMemberDTO struct {
	UserID    string `json:"user_id"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Role      string `json:"role"`
	Remark    string `json:"remark,omitempty"`
	CreatedAt string `json:"created_at"`
}

func (h *ProjectHandler) ListTeamMembers(w http.ResponseWriter, r *http.Request) {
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
	items, err := h.svc.ListTeamMembers(r.Context(), userID, projectID)
	if err != nil {
		if err.Error() == "project not found" {
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	out := make([]ProjectTeamMemberDTO, 0, len(items))
	for _, m := range items {
		out = append(out, mapProjectTeamMember(m))
	}
	response.OK(w, out)
}

type AddProjectTeamMemberRequest struct {
	Name   string  `json:"name"`
	Phone  string  `json:"phone"`
	Remark *string `json:"remark,omitempty"`
}

func (h *ProjectHandler) AddTeamMember(w http.ResponseWriter, r *http.Request) {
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

	var req AddProjectTeamMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	item, err := h.svc.AddTeamMember(r.Context(), userID, projectID, req.Name, req.Phone, req.Remark)
	if err != nil {
		if errors.Is(err, service.ErrNotAllowed) {
			response.Err(w, http.StatusForbidden, "not_allowed", "not allowed")
			return
		}
		if err.Error() == "project not found" {
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	response.Created(w, mapProjectTeamMember(item))
}

func (h *ProjectHandler) DeleteTeamMember(w http.ResponseWriter, r *http.Request) {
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
	memberUserID := r.PathValue("memberUserId")
	if memberUserID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing memberUserId")
		return
	}

	if err := h.svc.DeleteTeamMember(r.Context(), userID, projectID, memberUserID); err != nil {
		if errors.Is(err, service.ErrNotAllowed) {
			response.Err(w, http.StatusForbidden, "not_allowed", "not allowed")
			return
		}
		if err.Error() == "project not found" || err.Error() == "member not found" {
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	response.OK(w, map[string]any{"ok": true})
}

type UpdateProjectTeamMemberRequest struct {
	Name   *string `json:"name,omitempty"`
	Remark *string `json:"remark,omitempty"`
}

func (h *ProjectHandler) PatchTeamMember(w http.ResponseWriter, r *http.Request) {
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
	memberUserID := r.PathValue("memberUserId")
	if memberUserID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing memberUserId")
		return
	}

	var req UpdateProjectTeamMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	item, err := h.svc.UpdateTeamMember(r.Context(), userID, projectID, memberUserID, req.Name, req.Remark)
	if err != nil {
		if errors.Is(err, service.ErrNotAllowed) {
			response.Err(w, http.StatusForbidden, "not_allowed", "not allowed")
			return
		}
		if err.Error() == "project not found" || err.Error() == "member not found" {
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	response.OK(w, mapProjectTeamMember(item))
}

type ParseScriptItem struct {
	URL       string `json:"url"`
	EpisodeID string `json:"episode_id"`
	StyleCode string `json:"style_code"`
}

type ParseScriptRequest []ParseScriptItem

func (h *ProjectHandler) Parse(w http.ResponseWriter, r *http.Request) {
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

	var req ParseScriptRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	if len(req) == 0 {
		response.Err(w, http.StatusBadRequest, "bad_request", "empty request list")
		return
	}

	// Loop process
	for i, item := range req {
		if item.URL == "" {
			response.Err(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("index %d: url is required", i))
			return
		}
		if item.EpisodeID == "" {
			response.Err(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("index %d: episode_id is required", i))
			return
		}

		if err := h.svc.ParseScript(r.Context(), userID, projectID, item.URL, item.EpisodeID, item.StyleCode); err != nil {
			response.Err(w, http.StatusInternalServerError, "internal_error", fmt.Sprintf("index %d: %v", i, err))
			return
		}
	}
	response.OK(w, map[string]any{"ok": true})
}

func mapProjectTeamMember(m service.ProjectTeamMember) ProjectTeamMemberDTO {
	dto := ProjectTeamMemberDTO{
		UserID:    m.UserID,
		Name:      m.Name,
		Phone:     m.Phone,
		Role:      m.Role,
		CreatedAt: m.CreatedAt.Format(time.RFC3339),
	}
	if m.Remark != "" {
		dto.Remark = m.Remark
	}
	return dto
}

func mapProjects(items []service.Project) []ProjectDTO {
	out := make([]ProjectDTO, 0, len(items))
	for _, p := range items {
		out = append(out, mapProject(p))
	}
	return out
}

func mapProject(p service.Project) ProjectDTO {
	return ProjectDTO{
		ID:          p.ID,
		Name:        p.Name,
		AspectRatio: p.AspectRatio,
		StyleCode:   p.StyleCode,
		CoverURL:    p.CoverURL,
		CreatedAt:   p.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   p.UpdatedAt.Format(time.RFC3339),
	}
}

func parseLimitOffset(r *http.Request) (limit *int32, offset *int32, err error) {
	const maxLimit = int64(20)

	q := r.URL.Query()

	if raw := q.Get("limit"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid limit")
		}
		if v <= 0 {
			return nil, nil, fmt.Errorf("limit must be > 0")
		}
		if v > maxLimit {
			return nil, nil, fmt.Errorf("limit must be <= %d", maxLimit)
		}
		limit32 := int32(v)
		limit = &limit32
	}

	if raw := q.Get("offset"); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid offset")
		}
		if v < 0 {
			return nil, nil, fmt.Errorf("offset must be >= 0")
		}
		offset32 := int32(v)
		offset = &offset32
	}

	return limit, offset, nil
}

type ParseCallbackRequest struct {
	TaskID string              `json:"task_id"`
	Status string              `json:"status"`
	Error  string              `json:"error"`
	Result *ai.ProcessResponse `json:"result"`
}

func (h *ProjectHandler) ParseCallback(w http.ResponseWriter, r *http.Request) {
	var req ParseCallbackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "invalid_json", "Invalid JSON body")
		return
	}

	if req.TaskID == "" {
		response.Err(w, http.StatusBadRequest, "invalid_request", "task_id is required")
		return
	}

	if err := h.svc.HandleParseCallback(r.Context(), req.TaskID, req.Status, req.Error, req.Result); err != nil {
		slog.Error("parse callback failed", "task_id", req.TaskID, "err", err)
		response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	response.OK(w, map[string]string{"status": "received"})
}
