// Package app is the composition root: it wires the repositories, services,
// routes and middleware into one http.Handler.
package app

import (
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"jobs/internal/config"
	"jobs/internal/data/repositories"
	"jobs/internal/fetch"
	"jobs/internal/fit"
	"jobs/internal/importer"
	"jobs/internal/localread"
	"jobs/internal/middleware"
	"jobs/internal/routes"
	"jobs/internal/services"
	// FORGE:MIDDLEWARE_IMPORTS
)

// Description is served on GET /api/v1/info.
const Description = "crashr: job search with a CV tailored to each job"

// New builds the HTTP handler without an importer: following a board stores
// it until an importer runs (see Build).
func New(cfg *config.Config, pool *pgxpool.Pool) http.Handler {
	handler, _ := newHandler(cfg, pool, nil, nil)
	return handler
}

// Service is the HTTP API and the importer JOBS_IMPORT asks for; Importer is
// nil without it, and runs every Interval once its Run is called. Batches reads
// the batches of links; its Resume picks up the ones a stopped service left.
type Service struct {
	Handler  http.Handler
	Importer *importer.Importer
	Interval time.Duration
	Batches  *services.BatchService
}

// Build wires the API and the importer.
func Build(cfg *config.Config, pool *pgxpool.Pool) (Service, error) {
	im, interval, err := importer.FromEnv(repositories.NewPgJobRepository(pool), repositories.NewPgBoardRepository(pool), pool)
	if err != nil {
		return Service{}, err
	}
	var boards services.BoardImporter
	// The insights are kept in memory only where the importer that changes the jobs runs, so its writes drop them.
	var insights *services.InsightCache
	if im != nil {
		boards = im
		insights = services.NewInsightCache()
		im.WithChanged(insights.Invalidate)
	}
	handler, batches := newHandler(cfg, pool, boards, insights)
	return Service{Handler: handler, Importer: im, Interval: interval, Batches: batches}, nil
}

// newHandler builds the HTTP handler. Middlewares run in list order: the
// first entry is the outermost.
func newHandler(cfg *config.Config, pool *pgxpool.Pool, boards services.BoardImporter, cache *services.InsightCache) (http.Handler, *services.BatchService) {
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
	// items is the repository forge's REPOSITORY_SCOPE block binds to the caller's tenant.
	items := repositories.NewPgJobRepository(pool)
	// FORGE:BEGIN multitenancy_rls_go:REPOSITORY_SCOPE fp:32f68c55
	items = items.WithScope(tenantScope(pool))
	// FORGE:END multitenancy_rls_go:REPOSITORY_SCOPE
	// FORGE:REPOSITORY_SCOPE
	insights := repositories.NewPgInsightRepository(pool).WithScope(consistentScope(repositories.ConsistentReads{Pool: pool}))
	jobs := services.NewJobService(items, fetch.New(fetch.Options{}))
	if fitter := newFit(repositories.NewPgEmbeddingRepository(pool).WithScope(tenantScope(pool))); fitter != nil {
		jobs.WithFit(fitter)
	}
	batches := services.NewBatchService(repositories.NewPgBatchRepository(pool).WithScope(tenantScope(pool)), jobs)
	routes.Register(router, routes.Deps{
		Pool:     pool,
		DB:       pool,
		Jobs:     jobs,
		Batches:  batches,
		Boards:   services.NewBoardService(repositories.NewPgBoardRepository(pool), boards),
		Insights: services.NewInsightService(insights).WithCache(cache),
		Info:     routes.Info{Title: cfg.App.Name, Version: cfg.App.Version, Description: Description},
	})
	return router, batches
}

// newFit reads ads against roles with the local embedding model through the agents service when AGENTS_SERVICE_URL
// names one (and GATEKEEPER_* give the service's credentials); without it a request that names roles gets no
// role_similarity.
func newFit(store repositories.EmbeddingRepository) *fit.Service {
	if strings.TrimSpace(os.Getenv("AGENTS_SERVICE_URL")) == "" {
		return nil
	}
	cfg, err := localread.AgentsConfigFromEnv()
	if err != nil {
		slog.Warn("role similarity is off: the agents service credentials are unusable", "error", err)
		return nil
	}
	return fit.New(localread.NewAgents(cfg), store)
}
