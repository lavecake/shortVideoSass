package httpapi

import (
	"net/http"

	"inspoflow/internal/auth"
	"inspoflow/internal/httpapi/handlers"
	"inspoflow/internal/httpapi/middleware"
	"inspoflow/internal/service"
)

func NewRouter(svcs *service.Services, jwtSigner *auth.JWTSigner) http.Handler {
	const apiV1Prefix = "/api/v1"

	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", handlers.Healthz)
	mux.HandleFunc("GET /openapi.yaml", handlers.OpenAPIYAML)
	mux.HandleFunc("GET /swagger", handlers.SwaggerUI)
	mux.HandleFunc("GET /swagger/", handlers.SwaggerUI)

	authHandler := handlers.NewAuthHandler(svcs.Auth)
	userHandler := handlers.NewUserHandler(svcs.Users)
	projectHandler := handlers.NewProjectHandler(svcs.Projects)
	episodeHandler := handlers.NewEpisodeHandler(svcs.Episodes)
	shotHandler := handlers.NewShotHandler(svcs.Shots)
	settingHandler := handlers.NewSettingHandler(svcs.Settings)
	configHandler := handlers.NewConfigHandler(svcs.Models)

	mux.HandleFunc("GET "+apiV1Prefix+"/config", configHandler.V1Config)

	// Auth (public)
	// POST /api/v1/auth/sms-codes: request a verification code (SMS send integration is TODO).
	// POST /api/v1/auth/tokens: exchange sms_code/password for an access token.
	mux.HandleFunc("POST "+apiV1Prefix+"/auth/sms-codes", authHandler.CreateSMSCode)
	mux.HandleFunc("POST "+apiV1Prefix+"/auth/tokens", authHandler.CreateToken)

	// Users (protected)
	mux.Handle("GET "+apiV1Prefix+"/users/me", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.Me)))
	mux.Handle("PATCH "+apiV1Prefix+"/users/me", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.PatchMe)))
	mux.Handle("PUT "+apiV1Prefix+"/users/me/password", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.PutPassword)))

	// Projects (protected)
	mux.Handle("GET "+apiV1Prefix+"/projects", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.List)))
	mux.Handle("POST "+apiV1Prefix+"/projects", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Create)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Get)))
	mux.Handle("PATCH "+apiV1Prefix+"/projects/{projectId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Patch)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Delete)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/team-members", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.ListTeamMembers)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/team-members", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.AddTeamMember)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/team-members/{memberUserId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.DeleteTeamMember)))

	// Future REST resources (MVP TODO): align to db/schema.sql
	// - Project uploads:      /api/v1/projects/{projectId}/source-files
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/source-files", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/source-files", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/source-files/{sourceFileId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Parse jobs:           /api/v1/projects/{projectId}/parse-jobs
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/parse-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/parse-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/parse-jobs/{jobId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Settings:             /api/v1/projects/{projectId}/settings
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/settings", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.List)))
	// Alias paths for more intuitive UI routes.
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/characters", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.ListCharacters)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/scenes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.ListScenes)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/items", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.ListItems)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/characters/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.DeleteCharacter)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/scenes/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.DeleteScene)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/items/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.DeleteItem)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/settings", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PATCH "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.Delete)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}/image-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}/selected-image", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.PutSelectedImage)))

	// - Episodes:             /api/v1/projects/{projectId}/episodes
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/episodes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(episodeHandler.List)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/episodes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/episodes/{episodeId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PATCH "+apiV1Prefix+"/projects/{projectId}/episodes/{episodeId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/episodes/{episodeId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Shots:                nested under episodes for list/create; direct endpoint for detail/update.
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/episodes/{episodeId}/shots", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListByEpisode)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/episodes/{episodeId}/shots", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.Get)))
	mux.Handle("PATCH "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Shot cast/props/scene subresources
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/characters", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/items", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/scene", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Shot image generation & images
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/image-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListImages)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/images/{imageId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.DeleteImage)))

	// - Shot video generation & videos, and adoption
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/video-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/videos", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListVideos)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/adopted-video", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.AdoptVideo)))

	// - Export jobs:          /api/v1/projects/{projectId}/export-jobs
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/export-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/export-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/export-jobs/{jobId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	// - Models: (admin-ish; keep protected for now)
	mux.Handle("GET "+apiV1Prefix+"/models", middleware.RequireAuth(jwtSigner, http.HandlerFunc(handlers.NotImplemented)))

	return mux
}
