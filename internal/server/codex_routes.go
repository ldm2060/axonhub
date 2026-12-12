package server

import (
	"github.com/gin-gonic/gin"

	"github.com/ldm2060/axonhub/internal/ent/request"
	"github.com/ldm2060/axonhub/internal/server/middleware"
)

func registerCodexRoutes(server *Server, handlers Handlers, services Services) {
	common := []gin.HandlerFunc{
		middleware.WithStreamIdleTimeout(server.Config.LLMStreamIdleTimeout),
		middleware.WithIPBlocklist(services.SystemService),
		handlers.CodexCompatibility.Enabled,
		middleware.WithStrictAPIKeyConfig(services.AuthService, nil),
		middleware.WithServerPluginMiddleware(services.PluginManager),
		middleware.WithSource(request.SourceAPI),
		middleware.WithThread(server.Config.Trace, services.ThreadService),
		middleware.WithTrace(server.Config.Trace, services.TraceService),
	}
	// Codex clients append endpoint paths to their configured base URL. Keep
	// both the native /codex base and the /v1/codex alias used by clients that
	// treat AxonHub as an OpenAI-compatible /v1 gateway.
	for _, basePath := range []string{"/codex", "/v1/codex"} {
		httpGroup := server.Group(basePath, append(common, middleware.WithLLMTimeout(server.Config.LLMRequestTimeout, server.Config.LLMStreamRequestTimeout))...)
		httpGroup.GET("/v1/user-auth-credential/whoami", handlers.CodexCompatibility.Whoami)
		httpGroup.GET("/api/codex/accounts/check", handlers.CodexCompatibility.AccountsCheck)
		httpGroup.GET("/models", handlers.CodexCompatibility.ListModels)
		httpGroup.POST("/images/generations", handlers.OpenAI.CreateImage)
		httpGroup.POST("/images/edits", handlers.OpenAI.CreateImageEdit)
		httpGroup.POST("/responses", handlers.OpenAI.CreateResponse)
		websocketGroup := server.Group(basePath, common...)
		websocketGroup.GET("/responses", handlers.OpenAI.CreateResponseWebSocket(server.Config.LLMStreamRequestTimeout))
	}
}
