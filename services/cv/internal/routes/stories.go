package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"cv/internal/models"
	"cv/internal/services"
)

// registerStories mounts /stories of docs/api/cv.md.
func registerStories(router chi.Router, cvs *services.CvService) {
	router.Get("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		bank, err := cvs.Stories(r.Context(), requestIdentity(r), r.URL.Query().Get("language"))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, bank)
	}))
	router.Post("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		var body models.StoryRequest
		if err := decodeOptional(r, &body); err != nil {
			return err
		}
		bank, err := cvs.WriteStories(r.Context(), requestIdentity(r), body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusAccepted, bank)
	}))
	router.Put("/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathUUID(r, "id")
		if err != nil {
			return err
		}
		var body models.StoryEdit
		if err := decode(r, &body); err != nil {
			return err
		}
		story, err := cvs.EditStory(r.Context(), requestIdentity(r), id, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, story)
	}))
	router.Delete("/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathUUID(r, "id")
		if err != nil {
			return err
		}
		if err := cvs.DeleteStory(r.Context(), requestIdentity(r), id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
}

// registerRefusedClaims mounts /refused-claims of docs/api/cv.md.
func registerRefusedClaims(router chi.Router, cvs *services.CvService) {
	router.Get("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		claims, err := cvs.RefusedClaims(r.Context(), requestIdentity(r))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, claims)
	}))
	router.Post("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		var body models.RefuseRequest
		if err := decode(r, &body); err != nil {
			return err
		}
		claim, err := cvs.RefuseClaim(r.Context(), requestIdentity(r), body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusCreated, claim)
	}))
	router.Delete("/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathUUID(r, "id")
		if err != nil {
			return err
		}
		if err := cvs.DeleteRefusedClaim(r.Context(), requestIdentity(r), id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
}
