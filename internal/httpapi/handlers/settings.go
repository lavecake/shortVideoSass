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

type SettingService interface {
	List(ctx context.Context, userID string, projectID string, settingType *string, name *string, includeImages bool, selectedImagesOnly bool, selectedSettingsOnly bool, limit *int32, offset *int32) ([]service.Setting, error)
	Get(ctx context.Context, userID string, projectID string, settingID string) (service.Setting, error)
	Create(ctx context.Context, userID string, projectID string, settingType string, name string, description *string, generationPrompt *string, preferredModelID *string) (service.Setting, error)
	CreateGenerationJob(ctx context.Context, userID string, projectID string, settingID string, modelID string, prompt string, outputCount *int32, params json.RawMessage) (service.SettingGenerationJob, error)
	GetGenerationJob(ctx context.Context, userID string, projectID string, jobID string) (service.SettingGenerationJob, error)
	ListImagesByGenerationJob(ctx context.Context, userID string, projectID string, jobID string) ([]service.SettingImage, error)
	ListActiveGenerationJobsBySetting(ctx context.Context, userID string, projectID string, settingID string, limit *int32) ([]service.SettingGenerationJob, error)
	ListImages(ctx context.Context, userID string, projectID string, settingID string, selected *bool, limit *int32, offset *int32) ([]service.SettingImage, error)
	CountImages(ctx context.Context, userID string, projectID string, settingID string, selected *bool) (int64, error)
	AttachUnselectedImage(ctx context.Context, userID string, projectID string, settingID string, assetIDOrURL string, source *string) (service.SettingImage, error)
	Update(ctx context.Context, userID string, projectID string, settingID string, name *string, description *string, generationPrompt *string, generationPromptPolished *string) (service.Setting, error)
	SelectImage(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) (service.SettingImage, error)
	SelectImages(ctx context.Context, userID string, projectID string, settingID string, settingImageIDs []string) ([]service.SettingImage, error)
	DeleteImage(ctx context.Context, userID string, projectID string, settingID string, settingImageID string) error
	Delete(ctx context.Context, userID string, projectID string, settingID string, expectedType *string) error
}

type SettingHandler struct {
	svc SettingService
}

func NewSettingHandler(svc SettingService) *SettingHandler {
	return &SettingHandler{svc: svc}
}

type SettingDTO struct {
	ID                       string            `json:"id"`
	Type                     string            `json:"type"`
	Name                     string            `json:"name"`
	Description              *string           `json:"description,omitempty"`
	Origin                   string            `json:"origin"`
	GenerationPrompt         *string           `json:"generation_prompt,omitempty"`
	GenerationPromptPolished *string           `json:"generation_prompt_polished,omitempty"`
	SelectedImageID          *string           `json:"selected_image_id,omitempty"`
	SelectedImageAssetID     *string           `json:"selected_image_asset_id,omitempty"`
	SelectedImageURL         *string           `json:"selected_image_url,omitempty"`
	Images                   []SettingImageDTO `json:"images,omitempty"`
	CreatedAt                string            `json:"created_at"`
	UpdatedAt                string            `json:"updated_at"`
}

type SettingImageDTO struct {
	ID         string  `json:"id"`
	AssetID    *string `json:"asset_id"`
	URL        *string `json:"url,omitempty"`
	Source     string  `json:"source"`
	IsSelected bool    `json:"is_selected"`
	Status     string  `json:"status"`
	Error      *string `json:"error,omitempty"`
	CreatedAt  string  `json:"created_at"`
}

type SettingGenerationJobDTO struct {
	ID           string   `json:"id"`
	SettingID    string   `json:"setting_id"`
	Status       string   `json:"status"`
	ModelID      *string  `json:"model_id,omitempty"`
	Prompt       string   `json:"prompt"`
	OutputCount  int32    `json:"output_count"`
	ErrorMessage *string  `json:"error_message,omitempty"`
	CreatedAt    string   `json:"created_at"`
	SelfURL      string   `json:"self_url"`
	ImagesURL    []string `json:"images_url"`
}

func (h *SettingHandler) List(w http.ResponseWriter, r *http.Request) {
	var settingType *string
	if raw := r.URL.Query().Get("type"); raw != "" {
		settingType = &raw
	}
	h.listWithType(w, r, settingType)
}

func (h *SettingHandler) ListCharacters(w http.ResponseWriter, r *http.Request) {
	t := service.SettingTypeCharacter
	h.listWithType(w, r, &t)
}

func (h *SettingHandler) ListScenes(w http.ResponseWriter, r *http.Request) {
	t := service.SettingTypeScene
	h.listWithType(w, r, &t)
}

func (h *SettingHandler) ListItems(w http.ResponseWriter, r *http.Request) {
	t := service.SettingTypeItem
	h.listWithType(w, r, &t)
}

func (h *SettingHandler) listWithType(w http.ResponseWriter, r *http.Request, settingType *string) {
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

	var name *string
	if raw := strings.TrimSpace(r.URL.Query().Get("name")); raw != "" {
		name = &raw
	}

	includeImages := false
	selectedImagesOnly := false
	selectedSettingsOnly := false
	switch r.URL.Query().Get("images") {
	case "":
		includeImages = false
	case "all":
		includeImages = true
	case "selected":
		includeImages = true
		selectedImagesOnly = true
		selectedSettingsOnly = true
	default:
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid images (must be selected|all)")
		return
	}

	items, err := h.svc.List(r.Context(), userID, projectID, settingType, name, includeImages, selectedImagesOnly, selectedSettingsOnly, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "invalid setting type", "name is too long":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}

	out := make([]SettingDTO, 0, len(items))
	for _, s := range items {
		dto := SettingDTO{
			ID:                       s.ID,
			Type:                     s.Type,
			Name:                     s.Name,
			Description:              s.Description,
			Origin:                   s.Origin,
			GenerationPrompt:         s.GenerationPrompt,
			GenerationPromptPolished: s.GenerationPromptPolished,
			SelectedImageID:          s.SelectedImageID,
			SelectedImageAssetID:     s.SelectedImageAssetID,
			SelectedImageURL:         s.SelectedImageURL,
			CreatedAt:                s.CreatedAt.Format(time.RFC3339),
			UpdatedAt:                s.UpdatedAt.Format(time.RFC3339),
		}
		if includeImages && len(s.Images) > 0 {
			dto.Images = make([]SettingImageDTO, 0, len(s.Images))
			for _, img := range s.Images {
				dto.Images = append(dto.Images, SettingImageDTO{
					ID:         img.ID,
					AssetID:    img.AssetID,
					URL:        img.URL,
					Source:     img.Source,
					IsSelected: img.IsSelected,
					Status:     img.Status,
					Error:      img.Error,
					CreatedAt:  img.CreatedAt.Format(time.RFC3339),
				})
			}
		}
		out = append(out, dto)
	}
	response.OK(w, out)
}

func (h *SettingHandler) Get(w http.ResponseWriter, r *http.Request) {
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
	settingID := r.PathValue("settingId")
	if settingID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing settingId")
		return
	}

	item, err := h.svc.Get(r.Context(), userID, projectID, settingID)
	if err != nil {
		switch err.Error() {
		case "project not found", "setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required", "invalid project_id", "invalid setting_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := SettingDTO{
		ID:                       item.ID,
		Type:                     item.Type,
		Name:                     item.Name,
		Description:              item.Description,
		Origin:                   item.Origin,
		GenerationPrompt:         item.GenerationPrompt,
		GenerationPromptPolished: item.GenerationPromptPolished,
		SelectedImageID:          item.SelectedImageID,
		SelectedImageAssetID:     item.SelectedImageAssetID,
		SelectedImageURL:         item.SelectedImageURL,
		CreatedAt:                item.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                item.UpdatedAt.Format(time.RFC3339),
	}
	if len(item.Images) > 0 {
		out.Images = make([]SettingImageDTO, 0, len(item.Images))
		for _, img := range item.Images {
			out.Images = append(out.Images, SettingImageDTO{
				ID:         img.ID,
				AssetID:    img.AssetID,
				URL:        img.URL,
				Source:     img.Source,
				IsSelected: img.IsSelected,
				Status:     img.Status,
				Error:      img.Error,
				CreatedAt:  img.CreatedAt.Format(time.RFC3339),
			})
		}
	}

	response.OK(w, out)
}

type CreateSettingRequest struct {
	Type             string  `json:"type"`
	Name             string  `json:"name"`
	Description      *string `json:"description,omitempty"`
	GenerationPrompt string  `json:"generation_prompt"`
	Prompt           string  `json:"prompt"`
	PreferredModelID string  `json:"preferred_model_id"`
	ModelID          string  `json:"model_id"`
}

type CreateSettingGenerationJobRequest struct {
	ModelID          string          `json:"model_id"`
	PreferredModelID string          `json:"preferred_model_id"`
	Prompt           string          `json:"prompt"`
	GenerationPrompt string          `json:"generation_prompt"`
	OutputCount      *int32          `json:"output_count,omitempty"`
	Params           json.RawMessage `json:"params,omitempty"`
}

type UpdateSettingRequest struct {
	Name                     *string `json:"name,omitempty"`
	Description              *string `json:"description,omitempty"`
	GenerationPrompt         *string `json:"generation_prompt,omitempty"`
	GenerationPromptPolished *string `json:"generation_prompt_polished,omitempty"`
	Prompt                   *string `json:"prompt,omitempty"`
}

func (h *SettingHandler) Create(w http.ResponseWriter, r *http.Request) {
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

	var req CreateSettingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	rawPrompt := strings.TrimSpace(req.GenerationPrompt)
	if rawPrompt == "" {
		rawPrompt = strings.TrimSpace(req.Prompt)
	}
	var generationPrompt *string
	if rawPrompt != "" {
		generationPrompt = &rawPrompt
	}

	rawPreferredModelID := strings.TrimSpace(req.PreferredModelID)
	if rawPreferredModelID == "" {
		rawPreferredModelID = strings.TrimSpace(req.ModelID)
	}
	var preferredModelID *string
	if rawPreferredModelID != "" {
		preferredModelID = &rawPreferredModelID
	}

	item, err := h.svc.Create(r.Context(), userID, projectID, req.Type, req.Name, req.Description, generationPrompt, preferredModelID)
	if err != nil {
		switch err.Error() {
		case "project not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "invalid setting type", "name is required", "setting already exists", "invalid model":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	outSetting := SettingDTO{
		ID:                       item.ID,
		Type:                     item.Type,
		Name:                     item.Name,
		Description:              item.Description,
		Origin:                   item.Origin,
		GenerationPrompt:         item.GenerationPrompt,
		GenerationPromptPolished: item.GenerationPromptPolished,
		CreatedAt:                item.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                item.UpdatedAt.Format(time.RFC3339),
	}
	response.Created(w, outSetting)
}

func (h *SettingHandler) CreateGenerationJob(w http.ResponseWriter, r *http.Request) {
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
	settingID := r.PathValue("settingId")
	if settingID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing settingId")
		return
	}

	var req CreateSettingGenerationJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	modelID := strings.TrimSpace(req.PreferredModelID)
	if modelID == "" {
		modelID = strings.TrimSpace(req.ModelID)
	}

	prompt := strings.TrimSpace(req.GenerationPrompt)
	if prompt == "" {
		prompt = strings.TrimSpace(req.Prompt)
	}

	params := req.Params
	if len(params) == 0 {
		params = nil
	}

	job, err := h.svc.CreateGenerationJob(r.Context(), userID, projectID, settingID, modelID, prompt, req.OutputCount, params)
	if err != nil {
		var icErr *service.InsufficientCreditsError
		if errors.As(err, &icErr) {
			response.Err(w, http.StatusBadRequest, "insufficient_credits", "insufficient credits")
			return
		}

		switch err.Error() {
		case "project not found", "setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required", "model_id is required", "prompt is required", "output_count must be > 0", "invalid model":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := SettingGenerationJobDTO{
		ID:           job.ID,
		SettingID:    job.SettingID,
		Status:       job.Status,
		ModelID:      job.ModelID,
		Prompt:       job.Prompt,
		OutputCount:  job.OutputCount,
		ErrorMessage: job.ErrorMessage,
		CreatedAt:    job.CreatedAt.Format(time.RFC3339),
		SelfURL:      fmt.Sprintf("/api/v1/projects/%s/setting-generation-jobs/%s", projectID, job.ID),
		ImagesURL:    []string{},
	}
	response.Created(w, out)
}

func (h *SettingHandler) Patch(w http.ResponseWriter, r *http.Request) {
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
	settingID := r.PathValue("settingId")
	if settingID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing settingId")
		return
	}

	var req UpdateSettingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	generationPrompt := req.GenerationPrompt
	if generationPrompt == nil {
		generationPrompt = req.Prompt
	}

	item, err := h.svc.Update(r.Context(), userID, projectID, settingID, req.Name, req.Description, generationPrompt, req.GenerationPromptPolished)
	if err != nil {
		switch err.Error() {
		case "project not found", "setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required", "no fields to update", "name cannot be empty", "name is too long", "setting already exists":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := SettingDTO{
		ID:                       item.ID,
		Type:                     item.Type,
		Name:                     item.Name,
		Description:              item.Description,
		Origin:                   item.Origin,
		GenerationPrompt:         item.GenerationPrompt,
		GenerationPromptPolished: item.GenerationPromptPolished,
		SelectedImageID:          item.SelectedImageID,
		SelectedImageAssetID:     item.SelectedImageAssetID,
		SelectedImageURL:         item.SelectedImageURL,
		CreatedAt:                item.CreatedAt.Format(time.RFC3339),
		UpdatedAt:                item.UpdatedAt.Format(time.RFC3339),
	}
	response.OK(w, out)
}

func (h *SettingHandler) GetGenerationJob(w http.ResponseWriter, r *http.Request) {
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
	rawJobID := r.PathValue("jobId")
	if rawJobID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing jobId")
		return
	}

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

	out := make([]SettingGenerationJobDTO, 0, len(jobIDs))
	for _, jobID := range jobIDs {
		job, err := h.svc.GetGenerationJob(r.Context(), userID, projectID, jobID)
		if err != nil {
			switch err.Error() {
			case "project not found", "setting generation job not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
				return
			case "project_id is required", "job_id is required", "invalid job_id":
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
				return
			default:
				response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
				return
			}
		}

		imgs, err := h.svc.ListImagesByGenerationJob(r.Context(), userID, projectID, job.ID)
		if err != nil {
			switch err.Error() {
			case "project not found", "setting generation job not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
				return
			case "project_id is required", "job_id is required", "invalid job_id":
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

		out = append(out, SettingGenerationJobDTO{
			ID:           job.ID,
			SettingID:    job.SettingID,
			Status:       job.Status,
			ModelID:      job.ModelID,
			Prompt:       job.Prompt,
			OutputCount:  job.OutputCount,
			ErrorMessage: job.ErrorMessage,
			CreatedAt:    job.CreatedAt.Format(time.RFC3339),
			SelfURL:      fmt.Sprintf("/api/v1/projects/%s/setting-generation-jobs/%s", projectID, job.ID),
			ImagesURL:    imageURLs,
		})
	}

	response.OK(w, out)
}

type SelectSettingImagesRequest struct {
	SettingImageIDs []string `json:"setting_image_ids"`
}

type AttachSettingImageRequest struct {
	AssetID  string  `json:"asset_id"`
	URL      string  `json:"url"`
	ImageURL string  `json:"image_url"`
	Source   *string `json:"source,omitempty"`
}

type SettingImagesAllDTO struct {
	Items          []SettingImageDTO         `json:"items"`
	Total          int64                     `json:"total"`
	GeneratingJobs []SettingGenerationJobDTO `json:"generating_jobs"`
}

func (h *SettingHandler) ListImages(w http.ResponseWriter, r *http.Request) {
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
	settingID := r.PathValue("settingId")
	if settingID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing settingId")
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

	var selected *bool
	switch strings.TrimSpace(r.URL.Query().Get("selected")) {
	case "":
		selected = nil
	case "true", "1":
		v := true
		selected = &v
	case "false", "0":
		v := false
		selected = &v
	default:
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid selected (must be true|false)")
		return
	}

	items, err := h.svc.ListImages(r.Context(), userID, projectID, settingID, selected, limit, offset)
	if err != nil {
		switch err.Error() {
		case "project not found", "setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	total, err := h.svc.CountImages(r.Context(), userID, projectID, settingID, selected)
	if err != nil {
		switch err.Error() {
		case "project not found", "setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := make([]SettingImageDTO, 0, len(items))
	for _, img := range items {
		out = append(out, SettingImageDTO{
			ID:         img.ID,
			AssetID:    img.AssetID,
			URL:        img.URL,
			Source:     img.Source,
			IsSelected: img.IsSelected,
			Status:     img.Status,
			Error:      img.Error,
			CreatedAt:  img.CreatedAt.Format(time.RFC3339),
		})
	}

	if all == nil || !*all {
		response.OK(w, Paginated[SettingImageDTO]{Items: out, Total: total})
		return
	}

	// `all=true`: include queued/running generation jobs so the client can recover job IDs after refresh.
	jobs, err := h.svc.ListActiveGenerationJobsBySetting(r.Context(), userID, projectID, settingID, limit)
	if err != nil {
		switch err.Error() {
		case "project not found", "setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	outJobs := make([]SettingGenerationJobDTO, 0, len(jobs))
	for _, job := range jobs {
		imgs, err := h.svc.ListImagesByGenerationJob(r.Context(), userID, projectID, job.ID)
		if err != nil {
			switch err.Error() {
			case "project not found", "setting generation job not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
				return
			case "project_id is required", "job_id is required", "invalid job_id":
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

		outJobs = append(outJobs, SettingGenerationJobDTO{
			ID:           job.ID,
			SettingID:    job.SettingID,
			Status:       job.Status,
			ModelID:      job.ModelID,
			Prompt:       job.Prompt,
			OutputCount:  job.OutputCount,
			ErrorMessage: job.ErrorMessage,
			CreatedAt:    job.CreatedAt.Format(time.RFC3339),
			SelfURL:      fmt.Sprintf("/api/v1/projects/%s/setting-generation-jobs/%s", projectID, job.ID),
			ImagesURL:    imageURLs,
		})
	}

	response.OK(w, SettingImagesAllDTO{Items: out, Total: total, GeneratingJobs: outJobs})
}

func (h *SettingHandler) PostImage(w http.ResponseWriter, r *http.Request) {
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
	settingID := r.PathValue("settingId")
	if settingID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing settingId")
		return
	}

	var req AttachSettingImageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	assetIDOrURL := strings.TrimSpace(req.AssetID)
	if assetIDOrURL == "" {
		assetIDOrURL = strings.TrimSpace(req.URL)
	}
	if assetIDOrURL == "" {
		assetIDOrURL = strings.TrimSpace(req.ImageURL)
	}
	if assetIDOrURL == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "asset_id is required")
		return
	}

	img, err := h.svc.AttachUnselectedImage(r.Context(), userID, projectID, settingID, assetIDOrURL, req.Source)
	if err != nil {
		switch err.Error() {
		case "project not found", "setting not found", "asset not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required", "asset_id is required", "invalid source", "invalid asset_id", "invalid asset kind":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := SettingImageDTO{
		ID:         img.ID,
		AssetID:    img.AssetID,
		URL:        img.URL,
		Source:     img.Source,
		IsSelected: img.IsSelected,
		Status:     img.Status,
		Error:      img.Error,
		CreatedAt:  img.CreatedAt.Format(time.RFC3339),
	}
	response.Created(w, out)
}

func (h *SettingHandler) DeleteImage(w http.ResponseWriter, r *http.Request) {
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
	settingID := r.PathValue("settingId")
	if settingID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing settingId")
		return
	}
	settingImageID := r.PathValue("imageId")
	if settingImageID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing imageId")
		return
	}

	if err := h.svc.DeleteImage(r.Context(), userID, projectID, settingID, settingImageID); err != nil {
		if errors.Is(err, service.ErrDeleteSelectedSettingImageNotAllowed) {
			response.Err(w, http.StatusForbidden, "not_allowed", err.Error())
			return
		}
		switch err.Error() {
		case "project not found", "setting not found", "setting image not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required", "setting_image_id is required":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}

func (h *SettingHandler) PutSelectedImage(w http.ResponseWriter, r *http.Request) {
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
	settingID := r.PathValue("settingId")
	if settingID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing settingId")
		return
	}

	var req SelectSettingImagesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	if len(req.SettingImageIDs) == 0 {
		response.Err(w, http.StatusBadRequest, "bad_request", "setting_image_ids are required")
		return
	}

	imgs, err := h.svc.SelectImages(r.Context(), userID, projectID, settingID, req.SettingImageIDs)
	if err != nil {
		switch err.Error() {
		case "project not found", "setting not found", "setting image not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required", "setting_image_ids are required", "invalid setting_image_ids", "duplicate setting_image_id":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	out := make([]SettingImageDTO, 0, len(imgs))
	for _, img := range imgs {
		out = append(out, SettingImageDTO{
			ID:         img.ID,
			AssetID:    img.AssetID,
			URL:        img.URL,
			Source:     img.Source,
			IsSelected: img.IsSelected,
			CreatedAt:  img.CreatedAt.Format(time.RFC3339),
		})
	}
	response.OK(w, out)
}

func (h *SettingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	h.deleteWithType(w, r, nil)
}

func (h *SettingHandler) DeleteCharacter(w http.ResponseWriter, r *http.Request) {
	t := service.SettingTypeCharacter
	h.deleteWithType(w, r, &t)
}

func (h *SettingHandler) DeleteScene(w http.ResponseWriter, r *http.Request) {
	t := service.SettingTypeScene
	h.deleteWithType(w, r, &t)
}

func (h *SettingHandler) DeleteItem(w http.ResponseWriter, r *http.Request) {
	t := service.SettingTypeItem
	h.deleteWithType(w, r, &t)
}

func (h *SettingHandler) deleteWithType(w http.ResponseWriter, r *http.Request, expectedType *string) {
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
	settingID := r.PathValue("settingId")
	if settingID == "" {
		response.Err(w, http.StatusBadRequest, "bad_request", "missing settingId")
		return
	}

	if err := h.svc.Delete(r.Context(), userID, projectID, settingID, expectedType); err != nil {
		switch err.Error() {
		case "project not found", "setting not found":
			response.Err(w, http.StatusNotFound, "not_found", err.Error())
			return
		case "project_id is required", "setting_id is required", "invalid setting type":
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		default:
			response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
	}

	response.OK(w, map[string]any{"ok": true})
}
