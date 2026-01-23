package httpapi

import (
	"net/http"

	"inspoflow/internal/auth"
	"inspoflow/internal/httpapi/handlers"
	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/service"
)

func NewRouter(svcs *service.Services, jwtSigner *auth.JWTSigner) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", handlers.Healthz)
	mux.HandleFunc("GET /openapi.yaml", handlers.OpenAPIYAML)
	mux.HandleFunc("GET /swagger", handlers.SwaggerUI)
	mux.HandleFunc("GET /swagger/", handlers.SwaggerUI)

	authHandler := handlers.NewAuthHandler(svcs.Auth)
	userHandler := handlers.NewUserHandler(svcs.Users)
	projectHandler := handlers.NewProjectHandler(svcs.Projects)
	configHandler := handlers.NewConfigHandler(svcs.Models)

	mux.HandleFunc("GET /v1/config", configHandler.V1Config)

	// Auth (public)
	// POST /v1/auth/sms-codes: request a verification code (SMS send integration is TODO).
	// POST /v1/auth/tokens: exchange sms_code/password for an access token.
	mux.HandleFunc("POST /v1/auth/sms-codes", authHandler.CreateSMSCode)
	mux.HandleFunc("POST /v1/auth/tokens", authHandler.CreateToken)

	// Users (protected)
	mux.Handle("GET /v1/users/me", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.Me)))
	mux.Handle("PATCH /v1/users/me", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.PatchMe)))
	mux.Handle("PUT /v1/users/me/password", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.PutPassword)))

	// Projects (protected)
	mux.Handle("GET /v1/projects", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.List)))
	mux.Handle("POST /v1/projects", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Create)))
	mux.Handle("GET /v1/projects/{projectId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Get)))
	mux.Handle("PATCH /v1/projects/{projectId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Patch)))
	mux.Handle("DELETE /v1/projects/{projectId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Delete)))
	mux.Handle("GET /v1/projects/{projectId}/team-members", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.ListTeamMembers)))
	mux.Handle("POST /v1/projects/{projectId}/team-members", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.AddTeamMember)))

	// Future REST resources (MVP TODO): align to db/schema.sql
	// - Project uploads:      /v1/projects/{projectId}/source-files
	mux.Handle("GET /v1/projects/{projectId}/source-files", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST /v1/projects/{projectId}/source-files", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("DELETE /v1/projects/{projectId}/source-files/{sourceFileId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Parse jobs:           /v1/projects/{projectId}/parse-jobs
	mux.Handle("POST /v1/projects/{projectId}/parse-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/parse-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/parse-jobs/{jobId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Settings:             /v1/projects/{projectId}/settings
	mux.Handle("GET /v1/projects/{projectId}/settings", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST /v1/projects/{projectId}/settings", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/settings/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PATCH /v1/projects/{projectId}/settings/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("DELETE /v1/projects/{projectId}/settings/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/settings/{settingId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST /v1/projects/{projectId}/settings/{settingId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST /v1/projects/{projectId}/settings/{settingId}/image-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PUT /v1/projects/{projectId}/settings/{settingId}/selected-image", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Episodes:             /v1/projects/{projectId}/episodes
	mux.Handle("GET /v1/projects/{projectId}/episodes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST /v1/projects/{projectId}/episodes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/episodes/{episodeId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PATCH /v1/projects/{projectId}/episodes/{episodeId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("DELETE /v1/projects/{projectId}/episodes/{episodeId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Shots:                nested under episodes for list/create; direct endpoint for detail/update.
	mux.Handle("GET /v1/projects/{projectId}/episodes/{episodeId}/shots", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST /v1/projects/{projectId}/episodes/{episodeId}/shots", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/shots/{shotId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PATCH /v1/projects/{projectId}/shots/{shotId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("DELETE /v1/projects/{projectId}/shots/{shotId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Shot cast/props/scene subresources
	mux.Handle("PUT /v1/projects/{projectId}/shots/{shotId}/characters", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PUT /v1/projects/{projectId}/shots/{shotId}/items", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PUT /v1/projects/{projectId}/shots/{shotId}/scene", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Shot image generation & images
	mux.Handle("POST /v1/projects/{projectId}/shots/{shotId}/image-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/shots/{shotId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST /v1/projects/{projectId}/shots/{shotId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Shot video generation & videos, and adoption
	mux.Handle("POST /v1/projects/{projectId}/shots/{shotId}/video-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/shots/{shotId}/videos", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PUT /v1/projects/{projectId}/shots/{shotId}/adopted-video", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Export jobs:          /v1/projects/{projectId}/export-jobs
	mux.Handle("POST /v1/projects/{projectId}/export-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/export-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET /v1/projects/{projectId}/export-jobs/{jobId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Models: (admin-ish; keep protected for now)
	mux.Handle("GET /v1/models", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	return mux
}
