package response

import (
	"encoding/json"
	"net/http"
)

const (
	CodeSuccess         = 0
	CodeUnauthenticated = 1
	CodeBusinessError   = 2
	CodeNotAllowed      = 3
	CodeInsufficientCredits = 4
)

type Envelope[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func OK[T any](w http.ResponseWriter, data T) {
	JSON(w, http.StatusOK, Envelope[T]{Code: CodeSuccess, Message: "success", Data: data})
}

func Created[T any](w http.ResponseWriter, data T) {
	JSON(w, http.StatusCreated, Envelope[T]{Code: CodeSuccess, Message: "success", Data: data})
}

func Err(w http.ResponseWriter, status int, code, message string) {
	appCode := CodeBusinessError
	if status == http.StatusUnauthorized || code == "unauthorized" {
		appCode = CodeUnauthenticated
		JSON(w, http.StatusUnauthorized, Envelope[any]{Code: appCode, Message: message, Data: nil})
		return
	}
	if code == "insufficient_credits" {
		appCode = CodeInsufficientCredits
	}
	if status == http.StatusForbidden || code == "not_allowed" {
		appCode = CodeNotAllowed
	}
	// All non-auth errors return HTTP 200; clients should rely on `code`.
	JSON(w, http.StatusOK, Envelope[any]{Code: appCode, Message: message, Data: nil})
}
