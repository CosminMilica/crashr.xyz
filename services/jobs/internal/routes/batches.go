package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"jobs/internal/models"
	"jobs/internal/services"
)

// registerBatches mounts /jobs/batch of docs/api/jobs.md; without a batch service there is none.
func registerBatches(router chi.Router, batches *services.BatchService) {
	if batches == nil {
		return
	}
	router.Post("/batch", handle(func(w http.ResponseWriter, r *http.Request) error {
		var body models.BatchRequest
		if err := decode(r, &body); err != nil {
			return err
		}
		batch, err := batches.Start(r.Context(), requestIdentity(r), body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusAccepted, batch)
	}))
	router.Get("/batch", handle(func(w http.ResponseWriter, r *http.Request) error {
		batch, err := batches.Latest(r.Context(), requestIdentity(r))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, batch)
	}))
	router.Delete("/batch", handle(func(w http.ResponseWriter, r *http.Request) error {
		if err := batches.Clear(r.Context(), requestIdentity(r)); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
}
