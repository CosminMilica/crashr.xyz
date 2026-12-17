package app

import (
	"net/http"

	"cv/internal/cvimport"
	"cv/internal/middleware"
)

// UploadPath is the one route whose body is a file, the CV of an import.
const UploadPath = "/api/v1/cv-imports"

// bodyLimit caps request bodies at 1 MB, and an upload at cvimport.MaxFile.
func bodyLimit() middleware.Middleware {
	small, upload := middleware.BodyLimit(1<<20), middleware.BodyLimit(cvimport.MaxFile)
	return func(next http.Handler) http.Handler {
		smallNext, uploadNext := small(next), upload(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == UploadPath {
				uploadNext.ServeHTTP(w, r)
				return
			}
			smallNext.ServeHTTP(w, r)
		})
	}
}
