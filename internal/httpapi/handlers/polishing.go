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
}

type PolishStoryboardRequest struct {
	SceneDescription string `json:"scene_description"`
	CharacterAnchor  string `json:"character_anchor"`
}

type PolishVideoRequest struct {
	MotionDescription string `json:"motion_description"`
}

func (h *PolishingHandler) PolishCharacter(w http.ResponseWriter, r *http.Request) {
	var req PolishSimpleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "invalid_request", "Invalid request body")
		return
	}

	res, err := h.svc.PolishCharacter(r.Context(), req.Description)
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

	res, err := h.svc.PolishScene(r.Context(), req.Description)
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

	res, err := h.svc.PolishItem(r.Context(), req.Description)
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

	res, err := h.svc.PolishStoryboardFrames(r.Context(), req.SceneDescription, req.CharacterAnchor)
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

	res, err := h.svc.PolishVideoMotion(r.Context(), req.MotionDescription)
	if err != nil {
		response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	response.OK(w, res)
}
