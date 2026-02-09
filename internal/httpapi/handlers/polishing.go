package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type Polisher interface {
	PolishCharacter(ctx context.Context, description string, styleCode string) (*service.AssetResponse, error)
	PolishScene(ctx context.Context, description string, styleCode string) (*service.AssetResponse, error)
	PolishItem(ctx context.Context, description string, styleCode string) (*service.AssetResponse, error)
	PolishStoryboard(ctx context.Context, sceneDesc string, styleCode string) (*service.AssetResponse, error)
	PolishVideoMotion(ctx context.Context, motionDesc string, styleCode string) (*service.VideoResponse, error)
}

type PolishingSettingUpdater interface {
	Update(ctx context.Context, userID string, projectID string, settingID string, name *string, description *string, generationPrompt *string, generationPromptPolished *string) (service.Setting, error)
}

type PolishingShotUpdater interface {
	UpdatePolishedPrompts(ctx context.Context, userID string, projectID string, shotID string, promptVideoPolished *string, promptFirstFramePolished *string) (service.Shot, error)
}

type PolishingHandler struct {
	svc      Polisher
	settings PolishingSettingUpdater
	shots    PolishingShotUpdater
}

func NewPolishingHandler(svc Polisher, settings PolishingSettingUpdater, shots PolishingShotUpdater) *PolishingHandler {
	return &PolishingHandler{svc: svc, settings: settings, shots: shots}
}

type PolishSimpleRequest struct {
	Description string  `json:"description"`
	StyleCode   string  `json:"style_code,omitempty"`
	ProjectID   *string `json:"project_id,omitempty"`
	SettingID   *string `json:"setting_id,omitempty"`
}

type PolishStoryboardRequest struct {
	SceneDescription string  `json:"scene_description"`
	StyleCode        string  `json:"style_code,omitempty"`
	ProjectID        *string `json:"project_id,omitempty"`
	ShotID           *string `json:"shot_id,omitempty"`
}

type PolishVideoRequest struct {
	MotionDescription string  `json:"motion_description"`
	StyleCode         string  `json:"style_code,omitempty"`
	ProjectID         *string `json:"project_id,omitempty"`
	ShotID            *string `json:"shot_id,omitempty"`
}

func (h *PolishingHandler) maybeUpdateSettingGenerationPromptPolished(ctx context.Context, requesterUserID string, projectID *string, settingID *string, prompt string) error {
	if projectID == nil && settingID == nil {
		return nil
	}
	if projectID == nil || strings.TrimSpace(*projectID) == "" {
		return &badRequestError{msg: "project_id is required when setting_id is provided"}
	}
	if settingID == nil || strings.TrimSpace(*settingID) == "" {
		return &badRequestError{msg: "setting_id is required when project_id is provided"}
	}
	if h.settings == nil {
		return &internalError{msg: "settings service is not configured"}
	}

	p := strings.TrimSpace(prompt)
	if p == "" {
		return &badRequestError{msg: "polished prompt is empty"}
	}

	_, err := h.settings.Update(ctx, requesterUserID, strings.TrimSpace(*projectID), strings.TrimSpace(*settingID), nil, nil, nil, &p)
	return err
}

func (h *PolishingHandler) maybeUpdateShotPolishedPrompts(ctx context.Context, requesterUserID string, projectID *string, shotID *string, promptVideoPolished *string, promptFirstFramePolished *string) error {
	if projectID == nil && shotID == nil {
		return nil
	}
	if projectID == nil || strings.TrimSpace(*projectID) == "" {
		return &badRequestError{msg: "project_id is required when shot_id is provided"}
	}
	if shotID == nil || strings.TrimSpace(*shotID) == "" {
		return &badRequestError{msg: "shot_id is required when project_id is provided"}
	}
	if promptVideoPolished == nil && promptFirstFramePolished == nil {
		return &badRequestError{msg: "polished prompt is empty"}
	}
	if h.shots == nil {
		return &internalError{msg: "shots service is not configured"}
	}

	_, err := h.shots.UpdatePolishedPrompts(ctx, requesterUserID, strings.TrimSpace(*projectID), strings.TrimSpace(*shotID), promptVideoPolished, promptFirstFramePolished)
	return err
}

func (h *PolishingHandler) PolishCharacter(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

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

	if err := h.maybeUpdateSettingGenerationPromptPolished(r.Context(), userID, req.ProjectID, req.SettingID, res.AssetPrompt); err != nil {
		switch err.(type) {
		case *badRequestError:
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		case *internalError:
			response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		default:
			switch err.Error() {
			case "project not found", "setting not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
			case "project_id is required", "setting_id is required", "no fields to update":
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			default:
				response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			}
		}
		return
	}

	response.OK(w, res)
}

func (h *PolishingHandler) PolishScene(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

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

	if err := h.maybeUpdateSettingGenerationPromptPolished(r.Context(), userID, req.ProjectID, req.SettingID, res.AssetPrompt); err != nil {
		switch err.(type) {
		case *badRequestError:
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		case *internalError:
			response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		default:
			switch err.Error() {
			case "project not found", "setting not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
			case "project_id is required", "setting_id is required", "no fields to update":
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			default:
				response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			}
		}
		return
	}

	response.OK(w, res)
}

func (h *PolishingHandler) PolishItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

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

	if err := h.maybeUpdateSettingGenerationPromptPolished(r.Context(), userID, req.ProjectID, req.SettingID, res.AssetPrompt); err != nil {
		switch err.(type) {
		case *badRequestError:
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		case *internalError:
			response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
		default:
			switch err.Error() {
			case "project not found", "setting not found":
				response.Err(w, http.StatusNotFound, "not_found", err.Error())
			case "project_id is required", "setting_id is required", "no fields to update":
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			default:
				response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
			}
		}
		return
	}

	response.OK(w, res)
}

func (h *PolishingHandler) PolishStoryboard(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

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

	p := strings.TrimSpace(res.AssetPrompt)
	if p != "" {
		if err := h.maybeUpdateShotPolishedPrompts(r.Context(), userID, req.ProjectID, req.ShotID, nil, &p); err != nil {
			switch err.(type) {
			case *badRequestError:
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			case *internalError:
				response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
			default:
				switch err.Error() {
				case "project not found", "shot not found":
					response.Err(w, http.StatusNotFound, "not_found", err.Error())
				case "project_id is required", "shot_id is required", "no fields to update", "invalid project_id", "invalid shot_id":
					response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
				default:
					response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
				}
			}
			return
		}
	}

	response.OK(w, res)
}

func (h *PolishingHandler) PolishVideo(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}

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

	vp := strings.TrimSpace(res.VideoPrompt)
	if vp != "" {
		if err := h.maybeUpdateShotPolishedPrompts(r.Context(), userID, req.ProjectID, req.ShotID, &vp, nil); err != nil {
			switch err.(type) {
			case *badRequestError:
				response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			case *internalError:
				response.Err(w, http.StatusInternalServerError, "internal_error", err.Error())
			default:
				switch err.Error() {
				case "project not found", "shot not found":
					response.Err(w, http.StatusNotFound, "not_found", err.Error())
				case "project_id is required", "shot_id is required", "no fields to update", "invalid project_id", "invalid shot_id":
					response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
				default:
					response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
				}
			}
			return
		}
	}

	response.OK(w, res)
}

type badRequestError struct {
	msg string
}

func (e *badRequestError) Error() string {
	return e.msg
}

type internalError struct {
	msg string
}

func (e *internalError) Error() string {
	return e.msg
}
