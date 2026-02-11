package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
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

	ParseScript(ctx context.Context, userID string, projectID string, scriptURL string, episodeNo int32, title *string, styleCode string) (service.ParseJob, error)
	ListParseJobs(ctx context.Context, userID string, projectID string, limit *int32, offset *int32) ([]service.ParseJob, error)
	CountParseJobs(ctx context.Context, userID string, projectID string) (int64, error)
	GetParseJobs(ctx context.Context, userID string, projectID string, jobIDs []string) ([]service.ParseJob, error)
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
	URL       string  `json:"url"`
	EpisodeNo int32   `json:"episode_no"`
	Title     *string `json:"title,omitempty"`
	StyleCode string  `json:"style_code"`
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

	// Validate first to reduce partial enqueue.
	for i := range req {
		item := &req[i]
		if item.URL == "" {
			response.Err(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("index %d: url is required", i))
			return
		}
		if item.EpisodeNo <= 0 {
			response.Err(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("index %d: episode_no must be > 0", i))
			return
		}
		if item.Title != nil {
			t := strings.TrimSpace(*item.Title)
			if t == "" {
				item.Title = nil
			} else {
				item.Title = &t
			}
		}
	}

	type JobResult struct {
		Index     int    `json:"index"`
		JobID     string `json:"job_id"`
		Status    string `json:"status"`
		EpisodeID string `json:"episode_id"`
		EpisodeNo int32  `json:"episode_no"`
	}
	out := make([]JobResult, 0, len(req))

	for i, item := range req {
		job, err := h.svc.ParseScript(r.Context(), userID, projectID, item.URL, item.EpisodeNo, item.Title, item.StyleCode)
		if err != nil {
			var icErr *service.InsufficientCreditsError
			if errors.As(err, &icErr) {
				response.Err(w, http.StatusBadRequest, "insufficient_credits", "insufficient credits")
				return
			}
			response.Err(w, http.StatusInternalServerError, "internal_error", fmt.Sprintf("index %d: %v", i, err))
			return
		}
		out = append(out, JobResult{
			Index:     i,
			JobID:     job.ID,
			Status:    job.Status,
			EpisodeID: job.EpisodeID,
			EpisodeNo: item.EpisodeNo,
		})
	}

	response.OK(w, map[string]any{
		"ok":   true,
		"jobs": out,
	})
}

type ParseJobDTO struct {
	ID           string  `json:"id"`
	Status       string  `json:"status"`
	ScriptURL    string  `json:"script_url,omitempty"`
	EpisodeID    string  `json:"episode_id,omitempty"`
	StyleCode    string  `json:"style_code,omitempty"`
	ErrorMessage *string `json:"error_message,omitempty"`
	CreatedAt    string  `json:"created_at"`
	StartedAt    *string `json:"started_at,omitempty"`
	FinishedAt   *string `json:"finished_at,omitempty"`
	UpdatedAt    *string `json:"updated_at,omitempty"`
}

func (h *ProjectHandler) ListParseJobs(w http.ResponseWriter, r *http.Request) {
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

	if limit == nil {
		defaultLimit := int32(20)
		limit = &defaultLimit
	}
	if offset == nil {
		defaultOffset := int32(0)
		offset = &defaultOffset
	}

	items, err := h.svc.ListParseJobs(r.Context(), userID, projectID, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "limit must be <= 20", "limit must be > 0", "offset must be >= 0", "invalid project_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	total, err := h.svc.CountParseJobs(r.Context(), userID, projectID)
	if err != nil {
		if err.Error() == "project not found" {
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		if err.Error() == "invalid project_id" || err.Error() == "project_id is required" {
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}

	out := make([]ParseJobDTO, 0, len(items))
	for _, j := range items {
		var startedAt, finishedAt, updatedAt *string
		if j.StartedAt != nil {
			s := j.StartedAt.Format(time.RFC3339)
			startedAt = &s
		}
		if j.FinishedAt != nil {
			s := j.FinishedAt.Format(time.RFC3339)
			finishedAt = &s
		}
		if j.UpdatedAt != nil {
			s := j.UpdatedAt.Format(time.RFC3339)
			updatedAt = &s
		}

		out = append(out, ParseJobDTO{
			ID:           j.ID,
			Status:       j.Status,
			ScriptURL:    j.ScriptURL,
			EpisodeID:    j.EpisodeID,
			StyleCode:    j.StyleCode,
			ErrorMessage: j.ErrorMessage,
			CreatedAt:    j.CreatedAt.Format(time.RFC3339),
			StartedAt:    startedAt,
			FinishedAt:   finishedAt,
			UpdatedAt:    updatedAt,
		})
	}
	response.OK(w, Paginated[ParseJobDTO]{Items: out, Total: total})
}

func (h *ProjectHandler) GetParseJob(w http.ResponseWriter, r *http.Request) {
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
	rawJobIDs := strings.TrimSpace(r.PathValue("jobId"))
	if rawJobIDs == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing jobId")
		return
	}

	parts := strings.Split(rawJobIDs, ",")
	jobIDs := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		id := strings.TrimSpace(p)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		jobIDs = append(jobIDs, id)
	}
	if len(jobIDs) == 0 {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing jobId")
		return
	}

	items, err := h.svc.GetParseJobs(r.Context(), userID, projectID, jobIDs)
	if err != nil {
		switch err.Error() {
		case "project not found", "job not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "job_id is required", "job_ids are required", "too many job_ids (max 100)", "invalid project_id", "invalid job_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	byID := make(map[string]service.ParseJob, len(items))
	for _, j := range items {
		byID[j.ID] = j
	}
	out := make([]ParseJobDTO, 0, len(jobIDs))
	for _, id := range jobIDs {
		j, ok := byID[id]
		if !ok {
			// Service already enforces all IDs found, but keep it defensive.
			continue
		}
		var startedAt, finishedAt, updatedAt *string
		if j.StartedAt != nil {
			s := j.StartedAt.Format(time.RFC3339)
			startedAt = &s
		}
		if j.FinishedAt != nil {
			s := j.FinishedAt.Format(time.RFC3339)
			finishedAt = &s
		}
		if j.UpdatedAt != nil {
			s := j.UpdatedAt.Format(time.RFC3339)
			updatedAt = &s
		}
		out = append(out, ParseJobDTO{
			ID:           j.ID,
			Status:       j.Status,
			ScriptURL:    j.ScriptURL,
			EpisodeID:    j.EpisodeID,
			StyleCode:    j.StyleCode,
			ErrorMessage: j.ErrorMessage,
			CreatedAt:    j.CreatedAt.Format(time.RFC3339),
			StartedAt:    startedAt,
			FinishedAt:   finishedAt,
			UpdatedAt:    updatedAt,
		})
	}
	response.OK(w, out)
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
