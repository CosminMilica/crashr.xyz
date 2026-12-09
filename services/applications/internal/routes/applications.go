package routes

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"applications/internal/apperrors"
	"applications/internal/identity"
	"applications/internal/models"
	"applications/internal/services"
)

// registerApplications mounts /applications of docs/api/applications.md.
func registerApplications(router chi.Router, applications *services.ApplicationService) {
	router.Get("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		list, err := applications.List(r.Context(), requestIdentity(r))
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
		var body models.StatusInput
		if err := decode(r, &body); err != nil {
			return err
		}
		application, err := applications.Put(r.Context(), requestIdentity(r), jobID, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, application)
	}))
	router.Delete("/{job_id}", noContent(applications.Delete))
	router.Put("/{job_id}/note", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathJobID(r)
		if err != nil {
			return err
		}
		var body models.NoteInput
		if err := decode(r, &body); err != nil {
			return err
		}
		application, err := applications.SetNote(r.Context(), requestIdentity(r), jobID, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, application)
	}))
	router.Post("/{job_id}/interviews", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathJobID(r)
		if err != nil {
			return err
		}
		var body models.InterviewInput
		if err := decode(r, &body); err != nil {
			return err
		}
		interview, err := applications.AddInterview(r.Context(), requestIdentity(r), jobID, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusCreated, interview)
	}))
	router.Put("/{job_id}/interviews/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, id, err := pathEntry(r)
		if err != nil {
			return err
		}
		var body models.InterviewInput
		if err := decode(r, &body); err != nil {
			return err
		}
		interview, err := applications.UpdateInterview(r.Context(), requestIdentity(r), jobID, id, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, interview)
	}))
	router.Delete("/{job_id}/interviews/{id}", entryNoContent(applications.DeleteInterview))
	router.Post("/{job_id}/follow-ups", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathJobID(r)
		if err != nil {
			return err
		}
		var body models.FollowUpInput
		if err := decode(r, &body); err != nil {
			return err
		}
		followUp, err := applications.AddFollowUp(r.Context(), requestIdentity(r), jobID, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusCreated, followUp)
	}))
	router.Delete("/{job_id}/follow-ups/{id}", entryNoContent(applications.DeleteFollowUp))
	router.Put("/{job_id}/remind", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathJobID(r)
		if err != nil {
			return err
		}
		var body models.RemindInput
		if err := decode(r, &body); err != nil {
			return err
		}
		application, err := applications.SetRemindOn(r.Context(), requestIdentity(r), jobID, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, application)
	}))
}

// registerSkips mounts /skips of docs/api/applications.md.
func registerSkips(router chi.Router, applications *services.ApplicationService) {
	router.Get("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		list, err := applications.Skips(r.Context(), requestIdentity(r))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, list)
	}))
	router.Delete("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		if err := applications.ClearSkips(r.Context(), requestIdentity(r)); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
	router.Put("/{job_id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathJobID(r)
		if err != nil {
			return err
		}
		var score models.Score
		if r.ContentLength != 0 {
			if err := decode(r, &score); err != nil {
				return err
			}
		}
		if err := applications.Skip(r.Context(), requestIdentity(r), jobID, score); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
	router.Delete("/{job_id}", noContent(applications.Unskip))
}

// noContent answers 204 after fn succeeds for the {job_id} in the path.
func noContent(fn func(context.Context, identity.IdentityContext, uuid.UUID) error) http.HandlerFunc {
	return handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, err := pathJobID(r)
		if err != nil {
			return err
		}
		if err := fn(r.Context(), requestIdentity(r), jobID); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// entryNoContent answers 204 after fn succeeds for the {job_id} and the entry's {id} in the path.
func entryNoContent(fn func(context.Context, identity.IdentityContext, uuid.UUID, uuid.UUID) error) http.HandlerFunc {
	return handle(func(w http.ResponseWriter, r *http.Request) error {
		jobID, id, err := pathEntry(r)
		if err != nil {
			return err
		}
		if err := fn(r.Context(), requestIdentity(r), jobID, id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	})
}

// requestIdentity returns the identity the auth (or dev) middleware bound.
func requestIdentity(r *http.Request) identity.IdentityContext {
	id, _ := identity.FromContext(r.Context())
	return id
}

// pathJobID parses {job_id}; anything but a UUID is 422 on job_id.
func pathJobID(r *http.Request) (uuid.UUID, error) {
	return pathUUID(r, "job_id")
}

// pathEntry parses {job_id} and the {id} of an interview or follow-up.
func pathEntry(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	jobID, err := pathJobID(r)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	id, err := pathUUID(r, "id")
	return jobID, id, err
}

// pathUUID parses the path parameter name; anything but a UUID is 422 on name.
func pathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		invalid := apperrors.NewValidation("'" + name + "' must be a UUID")
		invalid.Context = map[string]any{"field": name}
		return uuid.Nil, invalid
	}
	return id, nil
}
