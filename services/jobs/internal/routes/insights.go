package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"jobs/internal/services"
)

// registerInsights mounts GET /insights (docs/api/jobs.md).
func registerInsights(router chi.Router, insights *services.InsightService) {
	router.Get("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		query := r.URL.Query()
		summary, err := insights.Insights(r.Context(), requestIdentity(r), services.InsightQuery{Areas: query["area"], Days: query.Get("days")})
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, summary)
	}))
}
