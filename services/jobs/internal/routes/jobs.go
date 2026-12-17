package routes

import (
	"net/http"

	platformauth "forge.local/platform-auth-go"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"jobs/internal/apperrors"
	"jobs/internal/identity"
	"jobs/internal/models"
	"jobs/internal/services"
)

// registerJobs mounts the docs/api/jobs.md contract.
func registerJobs(router chi.Router, jobs *services.JobService) {
	router.Get("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		query := r.URL.Query()
		list, err := jobs.List(r.Context(), requestIdentity(r), services.JobQuery{
			Q: query.Get("q"), City: query.Get("city"), Country: query.Get("country"),
			IncludeRemote: query.Get("include_remote"), Areas: query["area"], Domains: query["domain"], Level: query.Get("level"), Romanian: query.Get("romanian"),
			IDs: query.Get("ids"), Limit: query.Get("limit"), Offset: query.Get("offset"), Roles: query["role"],
		})
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, list)
	}))
	router.Post("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		var body models.JobInput
		if err := decode(r, &body); err != nil {
			return err
		}
		job, err := jobs.Create(r.Context(), requestIdentity(r), body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusCreated, job)
	}))
	router.Post("/skills", handle(func(w http.ResponseWriter, r *http.Request) error {
		var body models.SkillsRequest
		if err := decode(r, &body); err != nil {
			return err
		}
		found, err := jobs.FindSkills(requestIdentity(r), body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, found)
	}))
	router.Post("/read", handle(func(w http.ResponseWriter, r *http.Request) error {
		var body models.ReadRequest
		if err := decode(r, &body); err != nil {
			return err
		}
		draft, err := jobs.Read(r.Context(), requestIdentity(r), body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, draft)
	}))
	router.Get("/unread", handle(func(w http.ResponseWriter, r *http.Request) error {
		if err := analysisOnly(r, "lists the jobs to read"); err != nil {
			return err
		}
		list, err := jobs.Unread(r.Context(), requestIdentity(r), r.URL.Query().Get("limit"))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, list)
	}))
	router.Get("/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathID(r)
		if err != nil {
			return err
		}
		job, err := jobs.GetFor(r.Context(), requestIdentity(r), id, r.URL.Query()["role"])
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, job)
	}))
	router.Put("/{id}/requirements", handle(func(w http.ResponseWriter, r *http.Request) error {
		if err := analysisOnly(r, "sets a job's requirements"); err != nil {
			return err
		}
		id, err := pathID(r)
		if err != nil {
			return err
		}
		var body models.RequirementsInput
		if err := decode(r, &body); err != nil {
			return err
		}
		job, err := jobs.SetRequirements(r.Context(), requestIdentity(r), id, body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, job)
	}))
	router.Put("/{id}/read-tried", handle(func(w http.ResponseWriter, r *http.Request) error {
		if err := analysisOnly(r, "records a try to read a job"); err != nil {
			return err
		}
		id, err := pathID(r)
		if err != nil {
			return err
		}
		if err := jobs.ReadTried(r.Context(), requestIdentity(r), id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
	router.Delete("/{id}", handle(func(w http.ResponseWriter, r *http.Request) error {
		id, err := pathID(r)
		if err != nil {
			return err
		}
		if err := jobs.Delete(r.Context(), requestIdentity(r), id); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
}

// analysisOnly refuses a caller with an identity that is not AnalysisClient; one without is left to the service.
func analysisOnly(r *http.Request, what string) error {
	if requestIdentity(r).Subject != "" && !AnalysisCaller(r) {
		return apperrors.New(apperrors.PermissionDenied, "only the CV service's analysis "+what)
	}
	return nil
}

// AnalysisClient is the gatekeeper service client whose analysis sets a job's requirements.
const AnalysisClient = "svc-cv"

// AnalysisCaller reports whether the request carries AnalysisClient's own service token: a client_credentials token
// whose sub and azp name the client, with no act chain, granted jobs:write.
func AnalysisCaller(r *http.Request) bool {
	verified, ok := platformauth.IdentityFromContext(r.Context())
	if !ok {
		return false
	}
	azp, _ := verified.RawClaims["azp"].(string)
	return verified.Subject == AnalysisClient && azp == AnalysisClient && verified.Actor == "" && verified.HasScope("jobs:write")
}

// requestIdentity returns the identity the auth (or dev) middleware bound.
func requestIdentity(r *http.Request) identity.IdentityContext {
	id, _ := identity.FromContext(r.Context())
	return id
}

// pathID parses {id}; an id that is not a UUID cannot exist, so it is 404.
func pathID(r *http.Request) (uuid.UUID, error) {
	raw := chi.URLParam(r, "id")
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, apperrors.NewNotFound("Job", raw)
	}
	return id, nil
}

// registerBoards mounts the job boards people follow (docs/api/jobs.md).
func registerBoards(router chi.Router, boards *services.BoardService) {
	router.Get("/of", handle(func(w http.ResponseWriter, r *http.Request) error {
		of, err := boards.Of(r.Context(), requestIdentity(r), r.URL.Query().Get("url"))
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusOK, of)
	}))
	router.Post("/", handle(func(w http.ResponseWriter, r *http.Request) error {
		var body models.FollowInput
		if err := decode(r, &body); err != nil {
			return err
		}
		board, err := boards.Follow(r.Context(), requestIdentity(r), body)
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusCreated, board)
	}))
}
