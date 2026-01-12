package response

import (
	"encoding/json"
	"net/http"
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Envelope[T any] struct {
	Data  T      `json:"data,omitempty"`
	Error *Error `json:"error,omitempty"`
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func OK[T any](w http.ResponseWriter, data T) {
	JSON(w, http.StatusOK, Envelope[T]{Data: data})
}

func Created[T any](w http.ResponseWriter, data T) {
	JSON(w, http.StatusCreated, Envelope[T]{Data: data})
}

func Err(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, Envelope[any]{Error: &Error{Code: code, Message: message}})
}

