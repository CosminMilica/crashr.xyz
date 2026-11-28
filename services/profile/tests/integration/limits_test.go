package integration_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"

	"profile/internal/apperrors"
	"profile/internal/data/repositories"
	"profile/internal/identity"
	"profile/internal/models"
	"profile/tests/testutil"
)

func tooMany(err error, limit int) bool {
	var refused *apperrors.Error
	return errors.As(err, &refused) && refused.Code == apperrors.ConstraintViolation &&
		refused.Context["reason"] == "too_many_entries" && refused.Context["limit"] == limit
}

func TestEachCollectionHoldsAtMostItsLimit(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgProfileRepository(pool).WithScope(bindTenant(pool))
	owner := identity.New(uuid.New(), uuid.NewString())
	for _, collection := range []struct {
		name  string
		limit int
		add   func() error
	}{
		{"experience", repositories.MaxExperience, func() error {
			_, err := repo.AddExperience(ctx, owner, models.ExperienceInput{Role: "Dev"})
			return err
		}},
		{"projects", repositories.MaxProjects, func() error {
			_, err := repo.AddProject(ctx, owner, models.ProjectInput{Name: "Lab"})
			return err
		}},
		{"education", repositories.MaxEducation, func() error {
			_, err := repo.AddEducation(ctx, owner, models.EducationInput{Level: "bachelor"})
			return err
		}},
		{"certifications", repositories.MaxCertifications, func() error {
			_, err := repo.AddCertification(ctx, owner, models.CertificationInput{Name: "CKA"})
			return err
		}},
		{"languages", repositories.MaxLanguages, func() error {
			_, err := repo.AddLanguage(ctx, owner, models.LanguageInput{Name: "English", Level: "C1"})
			return err
		}},
	} {
		for i := range collection.limit {
			if err := collection.add(); err != nil {
				t.Fatalf("%s %d: %v", collection.name, i+1, err)
			}
		}
		if err := collection.add(); !tooMany(err, collection.limit) {
			t.Fatalf("%s over its limit: %v", collection.name, err)
		}
	}
	profile, err := repo.Ensure(ctx, owner)
	if err != nil || len(profile.Experience) != repositories.MaxExperience || len(profile.Languages) != repositories.MaxLanguages {
		t.Fatalf("nothing past the limits was kept: %v", err)
	}
	if removed, err := repo.DeleteLanguage(ctx, owner, profile.Languages[0].ID); err != nil || !removed {
		t.Fatalf("delete: %v %v", removed, err)
	}
	if _, err := repo.AddLanguage(ctx, owner, models.LanguageInput{Name: "French", Level: "B1"}); err != nil {
		t.Fatalf("a freed place takes a new entry: %v", err)
	}
	other := identity.New(uuid.New(), uuid.NewString())
	if _, err := repo.AddLanguage(ctx, other, models.LanguageInput{Name: "English", Level: "C1"}); err != nil {
		t.Fatalf("another person's profile has its own limits: %v", err)
	}
}

func TestEntriesAddedAtOnceStopAtTheLimit(t *testing.T) {
	_, pool := application(t, isolatedSchema(t))
	ctx := context.Background()
	repo := repositories.NewPgProfileRepository(pool)
	owner := identity.New(uuid.New(), uuid.NewString())
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		added   int
		refused int
	)
	for range repositories.MaxEducation + 6 {
		wg.Go(func() {
			_, err := repo.AddEducation(ctx, owner, models.EducationInput{Level: "master"})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				added++
			case tooMany(err, repositories.MaxEducation):
				refused++
			default:
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if added != repositories.MaxEducation || refused != 6 {
		t.Fatalf("added %d, refused %d", added, refused)
	}
}

func TestAnEntryPastTheLimitIsAConflict(t *testing.T) {
	handler, _ := application(t, isolatedSchema(t))
	for i := range repositories.MaxCertifications {
		if status, body := testutil.Do(t, handler, http.MethodPost, mePath+"/certifications", map[string]any{"name": fmt.Sprint("Cert ", i)}); status != http.StatusCreated {
			t.Fatalf("certification %d: %d %v", i, status, body)
		}
	}
	status, body := testutil.Do(t, handler, http.MethodPost, mePath+"/certifications", map[string]any{"name": "One more"})
	envelope, _ := body["error"].(map[string]any)
	if status != http.StatusConflict || testutil.ErrorCode(body) != "CONSTRAINT_VIOLATION" ||
		fmt.Sprint(envelope["context"]) != fmt.Sprintf("map[limit:%d reason:too_many_entries]", repositories.MaxCertifications) {
		t.Fatalf("over the limit: %d %v", status, body)
	}
}
