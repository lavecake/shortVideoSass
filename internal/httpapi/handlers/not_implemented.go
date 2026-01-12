package handlers

import (
	"net/http"

	"inspoflow/internal/httpapi/response"
)

func NotImplemented(w http.ResponseWriter, _ *http.Request) {
	response.Err(w, http.StatusNotImplemented, "not_implemented", "not implemented")
}

