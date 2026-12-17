// Package app is the composition root: it wires the repositories, services,
// routes and middleware into one http.Handler.
package app

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"cv/internal/config"
	"cv/internal/data/repositories"
	"cv/internal/middleware"
	"cv/internal/render"
	"cv/internal/routes"
	"cv/internal/services"
	"cv/internal/upstream"
	"cv/internal/worker"
	"cv/internal/writer"
	// FORGE:MIDDLEWARE_IMPORTS
)

// Description is served on GET /api/v1/info.
const Description = "crashr: job search with a CV tailored to each job"

// New builds the HTTP handler without starting a worker: CVs it queues stay
// queued until a worker runs (see Build).
func New(cfg *config.Config, pool *pgxpool.Pool) http.Handler {
	service, err := Build(cfg, pool)
	if err != nil {
		panic(err)
	}
	return service.Handler
}

// newHandler builds the HTTP handler. Middlewares run in list order: the
// first entry is the outermost. queued is called after a CV is queued.
// Author asks Claude for the questions, the job analyses, the letters and the interview preps; *writer.Writer is one.
type Author interface {
	services.Prober
	services.LetterWriter
	services.InterviewWriter
	services.PracticeWriter
	services.CvReader
}

func newHandler(cfg *config.Config, pool *pgxpool.Pool, sources services.Sources, cvWriter routes.WriterStatus, printer services.Printer,
	queued func(), author Author) (http.Handler, *services.CvService) {
	useErrorPort()
	router := chi.NewRouter()
	middlewares := []middleware.Middleware{
		bodyLimit(),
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
	items := repositories.NewPgCvRepository(pool)
	// FORGE:BEGIN multitenancy_rls_go:REPOSITORY_SCOPE fp:32f68c55
	items = items.WithScope(tenantScope(pool))
	// FORGE:END multitenancy_rls_go:REPOSITORY_SCOPE
	// FORGE:REPOSITORY_SCOPE
	cvs := services.NewCvService(items, sources, printer, queued).WithProbes(items, author).WithLetters(items, author).
		WithInterviews(items, author).WithStories(items, items).WithPractice(items, author).WithAnalysisRequests(items).
		WithCvReader(author)
	routes.Register(router, routes.Deps{
		Pool:   pool,
		DB:     pool,
		Cvs:    cvs,
		Writer: cvWriter,
		Info:   routes.Info{Title: cfg.App.Name, Version: cfg.App.Version, Description: Description},
	})
	return router, cvs
}

// Service is the HTTP API, the worker that writes the queued CVs and the reader of catalog job ads; each runs once its
// Run is called. Catalog is nil when the sources cannot list catalog jobs.
type Service struct {
	Handler http.Handler
	Worker  *worker.Worker
	Catalog *worker.CatalogReader
}

// Build wires the API and the worker, reading the profile and the jobs from
// the services PROFILE_SERVICE_URL and JOBS_SERVICE_URL name, and writing as
// CV_WRITER says (writer.FromEnv).
func Build(cfg *config.Config, pool *pgxpool.Pool) (Service, error) {
	sources, err := upstream.FromEnv()
	if err != nil {
		return Service{}, err
	}
	cvWriter, err := writer.FromEnv()
	if err != nil {
		return Service{}, err
	}
	return BuildWith(cfg, pool, sources, cvWriter.KeepRequirements(sources), render.GotenbergFromEnv()), nil
}

// BuildWith wires the service on the given sources, writer and PDF printer.
func BuildWith(cfg *config.Config, pool *pgxpool.Pool, sources services.Sources, cvWriter *writer.Writer, printer services.Printer) Service {
	store := repositories.NewPgCvRepository(pool)
	queue := worker.New(store, cvWriter.KeepAnalyses(store), WorkerPoll)
	handler, cvs := newHandler(cfg, pool, sources, cvWriter, printer, queue.Wake, cvWriter)
	service := Service{Handler: handler, Worker: queue}
	if jobs, ok := sources.(worker.CatalogJobs); ok {
		service.Catalog = worker.NewCatalogReader(jobs, cvWriter, cvs, store, worker.CatalogReadsPerDay(), worker.CatalogEvery)
	}
	return service
}

// WorkerPoll is how often the worker looks at the queue when nothing woke it: a fallback, since a queued CV wakes it.
const WorkerPoll = 30 * time.Second

// StopTimeout is how long Start's stop waits for the worker and the catalog reader to return.
const StopTimeout = 15 * time.Second

// Start runs the worker and the catalog reader until ctx ends or stop is called. stop ends them and waits at most
// timeout for them to return, so the CV being written is queued again before the pool closes; it reports whether
// they returned.
func (s Service) Start(ctx context.Context) (stop func(timeout time.Duration) bool) {
	ctx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	if s.Worker != nil {
		running.Go(func() { s.Worker.Run(ctx) })
	}
	if s.Catalog != nil {
		running.Go(func() { s.Catalog.Run(ctx) })
	}
	return func(timeout time.Duration) bool {
		cancel()
		stopped := make(chan struct{})
		go func() {
			running.Wait()
			close(stopped)
		}()
		select {
		case <-stopped:
			return true
		case <-time.After(timeout):
			return false
		}
	}
}
