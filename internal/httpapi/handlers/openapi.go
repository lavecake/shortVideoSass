package handlers

import (
	"net/http"

	"inspoflow/internal/httpapi/openapi"
)

func OpenAPIYAML(w http.ResponseWriter, _ *http.Request) {
	if len(openapi.SpecYAML) == 0 {
		http.Error(w, "openapi spec not available", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(openapi.SpecYAML)
}

func SwaggerUI(w http.ResponseWriter, _ *http.Request) {
	if len(openapi.SwaggerHTML) == 0 {
		http.Error(w, "swagger ui not available", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(openapi.SwaggerHTML)
}
