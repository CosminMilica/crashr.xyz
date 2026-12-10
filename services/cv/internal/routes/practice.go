package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"cv/internal/a2ui"
	"cv/internal/models"
	"cv/internal/services"
)

// registerJobPractice mounts /jobs/{job_id}/practice of docs/api/cv.md.
func registerJobPractice(router chi.Router, cvs *services.CvService) {
	router.Get("/{job_id}/practice", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathUUID(r, "job_id")
		if err != nil {
			return err
		}
		session, err := cvs.Practice(r.Context(), requestIdentity(r), jobID, r.URL.Query().Get("language"), r.URL.Query().Get("round"))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, session)
	}))
	router.Post("/{job_id}/practice", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathUUID(r, "job_id")
		if err != nil {
			return err
		}
		var body models.PracticeRequest
		if err := decodeOptional(r, &body); err != nil {
			return err
		}
		session, err := cvs.StartPractice(r.Context(), requestIdentity(r), jobID, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusCreated, session)
	}))
}

// registerPractice mounts /practice of docs/api/cv.md.
func registerPractice(router chi.Router, cvs *services.CvService) {
	router.Get("/{id}/messages", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathUUID(r, "id")
		if err != nil {
			return err
		}
		messages, err := cvs.PracticeMessages(r.Context(), requestIdentity(r), id, r.URL.Query().Get("after"))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, messages)
	}))
	router.Post("/{id}/actions", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathUUID(r, "id")
		if err != nil {
			return err
		}
		var body a2ui.ClientMessage
		if err := decode(r, &body); err != nil {
			return err
		}
		acted, err := cvs.PracticeAct(r.Context(), requestIdentity(r), id, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusAccepted, acted)
	}))
}
