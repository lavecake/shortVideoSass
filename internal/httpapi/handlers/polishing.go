package handlers

import (
	"encoding/json"
	"net/http"

	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type PolishingHandler struct {
	svc *service.PolishingService
}

func NewPolishingHandler(svc *service.PolishingService) *PolishingHandler {
	return &PolishingHandler{svc: svc}
}

type PolishSimpleRequest struct {
	Description string `json:"description"`
	StyleCode   string `json:"style_code,omitempty"`
}

type PolishStoryboardRequest struct {
	SceneDescription string `json:"scene_description"`
	StyleCode        string `json:"style_code,omitempty"`
}

type PolishVideoRequest struct {
	MotionDescription string `json:"motion_description"`
	StyleCode         string `json:"style_code,omitempty"`
}

func (h *PolishingHandler) PolishCharacter(w http.ResponseWriter, r *http.Request) {
	var req PolishSimpleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "invalid_request", "Invalid request body")
		return
	}

	styleCode := req.StyleCode
	if styleCode == "" {
		styleCode = "anime"
	}
	res, err := h.svc.PolishCharacter(r.Context(), req.Description, styleCode)
	if err != nil {
		response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	response.OK(w, res)
}

func (h *PolishingHandler) PolishScene(w http.ResponseWriter, r *http.Request) {
	var req PolishSimpleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "invalid_request", "Invalid request body")
		return
	}

	styleCode := req.StyleCode
	if styleCode == "" {
		styleCode = "anime"
	}
	res, err := h.svc.PolishScene(r.Context(), req.Description, styleCode)
	if err != nil {
		response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	response.OK(w, res)
}

func (h *PolishingHandler) PolishItem(w http.ResponseWriter, r *http.Request) {
	var req PolishSimpleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "invalid_request", "Invalid request body")
		return
	}

	styleCode := req.StyleCode
	if styleCode == "" {
		styleCode = "anime"
	}
	res, err := h.svc.PolishItem(r.Context(), req.Description, styleCode)
	if err != nil {
		response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	response.OK(w, res)
}

func (h *PolishingHandler) PolishStoryboard(w http.ResponseWriter, r *http.Request) {
	var req PolishStoryboardRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "invalid_request", "Invalid request body")
		return
	}

	styleCode := req.StyleCode
	if styleCode == "" {
		styleCode = "anime"
	}
	res, err := h.svc.PolishStoryboard(r.Context(), req.SceneDescription, styleCode)
	if err != nil {
		response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	response.OK(w, res)
}

func (h *PolishingHandler) PolishVideo(w http.ResponseWriter, r *http.Request) {
	var req PolishVideoRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "invalid_request", "Invalid request body")
		return
	}

	styleCode := req.StyleCode
	if styleCode == "" {
		styleCode = "anime"
	}
	res, err := h.svc.PolishVideoMotion(r.Context(), req.MotionDescription, styleCode)
	if err != nil {
		response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	response.OK(w, res)
}
