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
	// Projects
	projectHandler := handlers.NewProjectHandler(svcs.Projects)
	episodeHandler := handlers.NewEpisodeHandler(svcs.Episodes)
	shotHandler := handlers.NewShotHandler(svcs.Shots, svcs.Models)
	settingHandler := handlers.NewSettingHandler(svcs.Settings)
	configHandler := handlers.NewConfigHandler(svcs.Models)
	creditPackageHandler := handlers.NewCreditPackageHandler(svcs.Credits)
	paymentHandler := handlers.NewPaymentHandler(svcs.Payments)
	polishingHandler := handlers.NewPolishingHandler(svcs.Polishing, svcs.Settings, svcs.Shots)

	mux.HandleFunc("GET "+apiV1Prefix+"/config", configHandler.V1Config)
	mux.HandleFunc("GET "+apiV1Prefix+"/credit-packages", creditPackageHandler.V1ListActive)
	mux.HandleFunc("POST "+apiV1Prefix+"/payments/alipay/notify", paymentHandler.V1AlipayNotify)

	// Auth (public)
	// POST /api/v1/auth/sms-codes: request a verification code (SMS send integration is TODO).
	// POST /api/v1/auth/tokens: exchange sms_code/password for an access token.
	mux.HandleFunc("POST "+apiV1Prefix+"/auth/sms-codes", authHandler.CreateSMSCode)
	mux.HandleFunc("POST "+apiV1Prefix+"/auth/tokens", authHandler.CreateToken)

	// Users (protected)
	mux.Handle("GET "+apiV1Prefix+"/users/me", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.Me)))
	mux.Handle("GET "+apiV1Prefix+"/users/me/credit-ledger", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.ListCreditLedger)))
	mux.Handle("PATCH "+apiV1Prefix+"/users/me", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.PatchMe)))
	mux.Handle("PUT "+apiV1Prefix+"/users/me/password", middleware.RequireAuth(jwtSigner, http.HandlerFunc(userHandler.PutPassword)))

	// Payments (protected)
	mux.Handle("POST "+apiV1Prefix+"/payments/alipay/wap/orders", middleware.RequireAuth(jwtSigner, http.HandlerFunc(paymentHandler.V1CreateAlipayWapOrder)))
	mux.Handle("POST "+apiV1Prefix+"/payments/alipay/page/orders", middleware.RequireAuth(jwtSigner, http.HandlerFunc(paymentHandler.V1CreateAlipayPageOrder)))
	mux.Handle("GET "+apiV1Prefix+"/payments/orders/{outTradeNo}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(paymentHandler.V1GetOrderByOutTradeNo)))

	// Projects (protected)
	mux.Handle("GET "+apiV1Prefix+"/projects", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.List)))
	mux.Handle("POST "+apiV1Prefix+"/projects", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Create)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Get)))
	mux.Handle("PATCH "+apiV1Prefix+"/projects/{projectId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Patch)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Delete)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/team-members", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.ListTeamMembers)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/team-members", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.AddTeamMember)))
	mux.Handle("PATCH "+apiV1Prefix+"/projects/{projectId}/team-members/{memberUserId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.PatchTeamMember)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/team-members/{memberUserId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.DeleteTeamMember)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/parse", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.Parse)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/parse-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.ListParseJobs)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/parse-jobs/{jobId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(projectHandler.GetParseJob)))

	// - Settings:             /api/v1/projects/{projectId}/settings
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/settings", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.List)))
	// Alias paths for more intuitive UI routes.
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/characters", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.ListCharacters)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/scenes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.ListScenes)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/items", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.ListItems)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/characters/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.DeleteCharacter)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/scenes/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.DeleteScene)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/items/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.DeleteItem)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/settings", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.Create)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}/generation-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.CreateGenerationJob)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/setting-generation-jobs/{jobId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.GetGenerationJob)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.Get)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.Delete)))
	mux.Handle("PATCH "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.Patch)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.ListImages)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.PostImage)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}/images/{imageId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.DeleteImage)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/settings/{settingId}/selected-image", middleware.RequireAuth(jwtSigner, http.HandlerFunc(settingHandler.PutSelectedImage)))

	// - Episodes:             /api/v1/projects/{projectId}/episodes
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/episodes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(episodeHandler.List)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/episodes/last", middleware.RequireAuth(jwtSigner, http.HandlerFunc(episodeHandler.LastEpisodeNo)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/episodes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(episodeHandler.Create)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/episodes/batch", middleware.RequireAuth(jwtSigner, http.HandlerFunc(episodeHandler.CreateBatch)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/episodes/{episodeId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(episodeHandler.Delete)))

	// - Shots:                nested under episodes for list/create; direct endpoint for detail/update.
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/episodes/{episodeId}/shots", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListByEpisode)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/episodes/{episodeId}/shots", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.CreateByEpisode)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/episodes/{episodeId}/shots/order", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ReorderByEpisode)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.Get)))
	mux.Handle("PATCH "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.Patch)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/cover", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.PutCover)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/scenes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListScenes)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/characters", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListCharacters)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/items", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListItems)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/scenes", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ReplaceScenes)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/characters", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ReplaceCharacters)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/items", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ReplaceItems)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.Delete)))

	// - Shot image generation & images
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/image-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.CreateImageJob)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/image-jobs/{jobId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.GetImageJob)))
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.PostImage)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/images", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListImages)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/images/{imageId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.DeleteImage)))

	// - Shot video generation & videos, and adoption
	mux.Handle("POST "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/video-jobs", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.CreateVideoJob)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/video-jobs/{jobId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.GetVideoJob)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/videos", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListVideos)))
	mux.Handle("DELETE "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/videos/{videoId}", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.DeleteVideo)))
	mux.Handle("PUT "+apiV1Prefix+"/projects/{projectId}/shots/{shotId}/adopted-video", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.AdoptVideo)))
	mux.Handle("GET "+apiV1Prefix+"/projects/{projectId}/shots/adopted-videos", middleware.RequireAuth(jwtSigner, http.HandlerFunc(shotHandler.ListAdoptedVideosByProject)))

	// - Text Polishing (protected)
	mux.Handle("POST "+apiV1Prefix+"/polish/character", middleware.RequireAuth(jwtSigner, http.HandlerFunc(polishingHandler.PolishCharacter)))
	mux.Handle("POST "+apiV1Prefix+"/polish/scene", middleware.RequireAuth(jwtSigner, http.HandlerFunc(polishingHandler.PolishScene)))
	mux.Handle("POST "+apiV1Prefix+"/polish/item", middleware.RequireAuth(jwtSigner, http.HandlerFunc(polishingHandler.PolishItem)))
	mux.Handle("POST "+apiV1Prefix+"/polish/storyboard", middleware.RequireAuth(jwtSigner, http.HandlerFunc(polishingHandler.PolishStoryboard)))
	mux.Handle("POST "+apiV1Prefix+"/polish/video", middleware.RequireAuth(jwtSigner, http.HandlerFunc(polishingHandler.PolishVideo)))

	handler := http.Handler(mux)
	handler = middleware.Recover(handler)
	handler = middleware.WithRequestID(handler)
	handler = middleware.AccessLog(handler)
	return handler
}
