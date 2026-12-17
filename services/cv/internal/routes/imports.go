package routes

import (
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"cv/internal/apperrors"
	"cv/internal/cvimport"
	"cv/internal/services"
)

// registerImports mounts /cv-imports of docs/api/cv.md: the body is the CV's file, a PDF or a DOCX.
func registerImports(router chi.Router, cvs *services.CvService) {
	router.Post("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		file, err := io.ReadAll(io.LimitReader(r.Body, cvimport.MaxFile+1))
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return apperrors.NewValidation(cvimport.TooLarge)
		}
		if err != nil {
			return err
		}
		result, err := cvs.ImportCV(r.Context(), requestIdentity(r), file)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, result)
	}))
}
