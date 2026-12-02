// Package app is the composition root: it wires the repositories, services,
// routes and middleware into one http.Handler.
package app

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"agents/internal/claude"
	"agents/internal/config"
	"agents/internal/data/repositories"
	"agents/internal/local"
	"agents/internal/middleware"
	"agents/internal/routes"
	"agents/internal/services"
	// FORGE:MIDDLEWARE_IMPORTS
)

// Description is served on GET /api/v1/info.
const Description = "crashr: job search with a CV tailored to each job"

// New builds the HTTP handler. Middlewares run in list order: the first entry
// is the outermost.
func New(cfg *config.Config, pool *pgxpool.Pool) http.Handler {
	useErrorPort()
	router := chi.NewRouter()
	middlewares := []middleware.Middleware{
		middleware.BodyLimit(1 << 20),
		middleware.Correlation,
		middleware.Recover,
		middleware.CORS(middleware.CORSOptions{
			Enabled:          cfg.Server.CORS.Enabled,
			AllowOrigins:     cfg.Server.CORS.AllowOrigins,
			AllowCredentials: cfg.Server.CORS.AllowCredentials,
			MaxAge:           cfg.Server.CORS.MaxAge,
		}),
		// FORGE:BEGIN security_headers:MIDDLEWARE_REGISTRATION fp:444d5d13
		middleware.SecurityHeaders,
		// FORGE:END security_headers:MIDDLEWARE_REGISTRATION
		// FORGE:BEGIN platform_auth_go_middleware:MIDDLEWARE_REGISTRATION fp:fff440ab
		platformAuth(cfg),
		// FORGE:END platform_auth_go_middleware:MIDDLEWARE_REGISTRATION
		// FORGE:BEGIN multitenancy_rls_go:MIDDLEWARE_REGISTRATION fp:05e38cea
		tenantRLS(),
		// FORGE:END multitenancy_rls_go:MIDDLEWARE_REGISTRATION
		// FORGE:MIDDLEWARE_REGISTRATION
		// FORGE:BEGIN rate_limit:MIDDLEWARE_REGISTRATION fp:56d180cc
		middleware.RateLimit(middleware.RateLimitOptions{RequestsPerMinute: 120}),
		// FORGE:END rate_limit:MIDDLEWARE_REGISTRATION
	}
	for _, m := range middlewares {
		router.Use(m)
	}
	items := repositories.NewPgRunRepository(pool)
	// FORGE:BEGIN multitenancy_rls_go:REPOSITORY_SCOPE fp:32f68c55
	items = items.WithScope(tenantScope(pool))
	// FORGE:END multitenancy_rls_go:REPOSITORY_SCOPE
	// FORGE:REPOSITORY_SCOPE
	routes.Register(router, routes.Deps{
		Pool: pool,
		DB:   pool,
		Runs: newRunService(items),
		Info: routes.Info{Title: cfg.App.Name, Version: cfg.App.Version, Description: Description},
	})
	return router
}

// newRunService runs requests on Claude and, when LOCAL_LLM_URL names a gateway, on the local model; AGENTS_PROVIDERS
// sets the provider of each task that names none.
func newRunService(items repositories.RunRepository) *services.RunService {
	providers, rejected := services.ParseProviders(os.Getenv("AGENTS_PROVIDERS"))
	for _, entry := range rejected {
		slog.Warn("AGENTS_PROVIDERS entry ignored", "entry", entry)
	}
	return services.NewRunService(claude.New(claude.ConfigFromEnv()), items).WithLocal(local.New(local.ConfigFromEnv()), providers)
}
