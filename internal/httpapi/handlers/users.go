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

type UserService interface {
	Get(ctx context.Context, userID string) (service.User, error)
	Update(ctx context.Context, userID string, nickname *string, avatarAssetID *string) (service.User, error)
	SetPassword(ctx context.Context, userID string, password string) error
}

type UserHandler struct {
	svc UserService
}

func NewUserHandler(svc UserService) *UserHandler {
	return &UserHandler{svc: svc}
}

type UserDTO struct {
	ID            string  `json:"id"`
	Phone         string  `json:"phone"`
	Nickname      string  `json:"nickname,omitempty"`
	AvatarAssetID *string `json:"avatar_asset_id,omitempty"`
	AvatarURL     *string `json:"avatar_url,omitempty"`
	CreatedAt     string  `json:"created_at"`
}

func (h *UserHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	u, err := h.svc.Get(r.Context(), userID)
	if err != nil {
		response.Err(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	response.OK(w, mapUser(u))
}

type UpdateMeRequest struct {
	Nickname      *string `json:"nickname,omitempty"`
	AvatarAssetID *string `json:"avatar_asset_id,omitempty"`
}

func (h *UserHandler) PatchMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	var req UpdateMeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	u, err := h.svc.Update(r.Context(), userID, req.Nickname, req.AvatarAssetID)
	if err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	response.OK(w, mapUser(u))
}

type SetPasswordRequest struct {
	Password string `json:"password"`
}

func (h *UserHandler) PutPassword(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
		return
	}
	var req SetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if err := h.svc.SetPassword(r.Context(), userID, req.Password); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	response.OK(w, map[string]any{"ok": true})
}

func mapUser(u service.User) UserDTO {
	createdAt := ""
	if !u.CreatedAt.IsZero() {
		createdAt = u.CreatedAt.Format(time.RFC3339)
	}
	return UserDTO{
		ID:            u.ID,
		Phone:         u.Phone,
		Nickname:      u.Nickname,
		AvatarAssetID: u.AvatarAssetID,
		AvatarURL:     u.AvatarURL,
		CreatedAt:     createdAt,
	}
}
