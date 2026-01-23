package handlers

import (
	"context"
	"net/http"
	"time"

	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type ConfigService interface {
	ListActive(ctx context.Context) ([]service.Model, error)
}

type ConfigHandler struct {
	svc ConfigService
}

func NewConfigHandler(svc ConfigService) *ConfigHandler {
	return &ConfigHandler{svc: svc}
}

type ConfigOptionDTO struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type ModelDTO struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Provider    string `json:"provider"`
	Code        string `json:"code"`
	DisplayName string `json:"display_name"`
	IsActive    bool   `json:"is_active"`
	CreatedAt   string `json:"created_at"`
}

type V1ConfigDTO struct {
	ProjectAspectRatios []ConfigOptionDTO `json:"project_aspect_ratios"`
	ProjectStyles       []ConfigOptionDTO `json:"project_styles"`
	Models              []ModelDTO        `json:"models"`
}

func (h *ConfigHandler) V1Config(w http.ResponseWriter, r *http.Request) {
	aspectRatios := make([]ConfigOptionDTO, 0, len(service.ProjectAspectRatios))
	for _, code := range service.ProjectAspectRatios {
		label := service.ProjectAspectRatioDisplay[code]
		if label == "" {
			label = code
		}
		aspectRatios = append(aspectRatios, ConfigOptionDTO{Code: code, Label: label})
	}

	styles := make([]ConfigOptionDTO, 0, len(service.ProjectStyleCodes))
	for _, code := range service.ProjectStyleCodes {
		label := service.ProjectStyleDisplay[code]
		if label == "" {
			label = code
		}
		styles = append(styles, ConfigOptionDTO{Code: code, Label: label})
	}

	models, err := h.svc.ListActive(r.Context())
	if err != nil {
		response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	modelDTOs := make([]ModelDTO, 0, len(models))
	for _, m := range models {
		modelDTOs = append(modelDTOs, ModelDTO{
			ID:          m.ID,
			Type:        m.Type,
			Provider:    m.Provider,
			Code:        m.Code,
			DisplayName: m.DisplayName,
			IsActive:    m.IsActive,
			CreatedAt:   m.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	response.OK(w, V1ConfigDTO{
		ProjectAspectRatios: aspectRatios,
		ProjectStyles:       styles,
		Models:              modelDTOs,
	})
}
