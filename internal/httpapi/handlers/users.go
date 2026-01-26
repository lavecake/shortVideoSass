package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/httpapi/response"
	"inspoflow/internal/service"
)

type UserService interface {
	Get(ctx context.Context, userID string) (service.User, error)
	ListCreditLedger(ctx context.Context, userID string, kind *string, limit *int32, offset *int32) ([]service.CreditLedgerEntry, error)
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
	ID             string  `json:"id"`
	Phone          string  `json:"phone"`
	Nickname       string  `json:"nickname,omitempty"`
	AvatarAssetID  *string `json:"avatar_asset_id,omitempty"`
	AvatarURL      *string `json:"avatar_url,omitempty"`
	CreditsBalance int     `json:"credits_balance"`
	CreatedAt      string  `json:"created_at"`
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

type CreditLedgerEntryDTO struct {
	ID            string          `json:"id"`
	Kind          string          `json:"kind"`
	SpendTypeCode *string         `json:"spend_type_code,omitempty"`
	DeltaCredits  int             `json:"delta_credits"`
	Memo          *string         `json:"memo,omitempty"`
	Metadata      json.RawMessage `json:"metadata"`
	CreatedAt     string          `json:"created_at"`
}

func (h *UserHandler) ListCreditLedger(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		response.Err(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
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

	var kind *string
	if raw := strings.TrimSpace(r.URL.Query().Get("kind")); raw != "" {
		switch raw {
		case "earn", "spend", "adjust":
			kind = &raw
		default:
			response.Err(w, http.StatusBadRequest, "bad_request", "invalid kind")
			return
		}
	}

	items, err := h.svc.ListCreditLedger(r.Context(), userID, kind, limit, offset)
	if err != nil {
		response.Err(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}

	out := make([]CreditLedgerEntryDTO, 0, len(items))
	for _, e := range items {
		createdAt := ""
		if !e.CreatedAt.IsZero() {
			createdAt = e.CreatedAt.Format(time.RFC3339)
		}
		out = append(out, CreditLedgerEntryDTO{
			ID:            e.ID,
			Kind:          e.Kind,
			SpendTypeCode: e.SpendTypeCode,
			DeltaCredits:  e.DeltaCredits,
			Memo:          e.Memo,
			Metadata:      e.Metadata,
			CreatedAt:     createdAt,
		})
	}
	response.OK(w, out)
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
		ID:             u.ID,
		Phone:          u.Phone,
		Nickname:       u.Nickname,
		AvatarAssetID:  u.AvatarAssetID,
		AvatarURL:      u.AvatarURL,
		CreditsBalance: u.CreditsBalance,
		CreatedAt:      createdAt,
	}
}
