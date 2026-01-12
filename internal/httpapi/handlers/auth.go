package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"inspoflow/internal/httpapi/response"
)

type AuthService interface {
	CreateSMSCode(ctx context.Context, phone string) error
	CreateTokenBySMSCode(ctx context.Context, phone string, code string) (token string, userID string, err error)
	CreateTokenByPassword(ctx context.Context, phone string, password string) (token string, userID string, err error)
}

type AuthHandler struct {
	svc AuthService
}

func NewAuthHandler(svc AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

type RequestSMSCodeRequest struct {
	Phone string `json:"phone"`
}

func (h *AuthHandler) CreateSMSCode(w http.ResponseWriter, r *http.Request) {
	var req RequestSMSCodeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if err := h.svc.CreateSMSCode(r.Context(), req.Phone); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	response.Created(w, map[string]any{"ok": true})
}

type VerifySMSCodeResponse struct {
	Token  string `json:"token"`
	UserID string `json:"user_id"`
}

type CreateTokenRequest struct {
	GrantType string `json:"grant_type"`
	Phone     string `json:"phone"`
	Code      string `json:"code,omitempty"`
	Password  string `json:"password,omitempty"`
}

func (h *AuthHandler) CreateToken(w http.ResponseWriter, r *http.Request) {
	var req CreateTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Err(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}

	switch req.GrantType {
	case "", "sms_code":
		token, userID, err := h.svc.CreateTokenBySMSCode(r.Context(), req.Phone, req.Code)
		if err != nil {
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		response.Created(w, VerifySMSCodeResponse{Token: token, UserID: userID})
		return
	case "password":
		token, userID, err := h.svc.CreateTokenByPassword(r.Context(), req.Phone, req.Password)
		if err != nil {
			response.Err(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		response.Created(w, VerifySMSCodeResponse{Token: token, UserID: userID})
		return
	default:
		response.Err(w, http.StatusBadRequest, "bad_request", "unsupported grant_type")
		return
	}
}
