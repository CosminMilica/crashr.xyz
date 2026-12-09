package routes

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"cv/internal/apperrors"
	"cv/internal/models"
	"cv/internal/services"
)

// registerJobInterview mounts /jobs/{job_id}/interview-prep of docs/api/cv.md.
func registerJobInterview(router chi.Router, cvs *services.CvService) {
	router.Get("/{job_id}/interview-prep", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathUUID(r, "job_id")
		if err != nil {
			return err
		}
		prep, err := cvs.Interview(r.Context(), requestIdentity(r), jobID, r.URL.Query().Get("language"))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, prep)
	}))
	router.Post("/{job_id}/interview-prep", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathUUID(r, "job_id")
		if err != nil {
			return err
		}
		var body models.InterviewRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			return apperrors.NewValidation("invalid JSON body: " + err.Error())
		}
		prep, err := cvs.WriteInterview(r.Context(), requestIdentity(r), jobID, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusAccepted, prep)
	}))
}

// registerInterview mounts /interview-prep of docs/api/cv.md.
func registerInterview(router chi.Router, cvs *services.CvService) {
	router.Put("/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathUUID(r, "id")
		if err != nil {
			return err
		}
		var body models.InterviewPrepEdit
		if err := decode(r, &body); err != nil {
			return err
		}
		prep, err := cvs.EditInterview(r.Context(), requestIdentity(r), id, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, prep)
	}))
	router.Get("/{id}/file", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathUUID(r, "id")
		if err != nil {
			return err
		}
		query := r.URL.Query()
		file, err := cvs.InterviewFile(r.Context(), requestIdentity(r), id, query.Get("format"), query.Get("template"))
		if err != nil {
			return err
		}
		return writeFile(w, file)
	}))
	router.Delete("/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathUUID(r, "id")
		if err != nil {
			return err
		}
		if err := cvs.DeleteInterview(r.Context(), requestIdentity(r), id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
}
