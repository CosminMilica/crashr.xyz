package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"applications/internal/models"
	"applications/internal/services"
)

// registerFitOverrides mounts /fit-overrides of docs/api/applications.md.
func registerFitOverrides(router chi.Router, applications *services.ApplicationService) {
	router.Get("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		list, err := applications.FitOverrides(r.Context(), requestIdentity(r))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, list)
	}))
	router.Put("/{job_id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathJobID(r)
		if err != nil {
			return err
		}
		var body models.FitOverrideInput
		if err := decode(r, &body); err != nil {
			return err
		}
		kept, err := applications.PutFitOverride(r.Context(), requestIdentity(r), jobID, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, kept)
	}))
	router.Delete("/{job_id}", noContent(applications.DeleteFitOverride))
}
