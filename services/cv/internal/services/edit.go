package services

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"cv/internal/apperrors"
	"cv/internal/cvdoc"
	"cv/internal/identity"
	"cv/internal/models"
)

// Limits of a hand-edited CV.
const (
	MaxEditHeadline   = 160
	MaxEditSummary    = 1200
	MaxEditBullet     = 400
	MaxEditBullets    = 12
	MaxEditSkills     = 40
	MaxEditSkill      = 60
	MaxEditAdditional = 10
	MaxEditLine       = 300
)

// EditTailored keeps the person's own wording of a ready CV: its headline, summary, skills, the bullets of each role
// and project and its additional lines. Names, contact, roles, dates and education stay as written. The ATS check is
// made again on the new text, except whether the job's responsibilities are mirrored, which rests on the facts each
// sentence cited and keeps its result.
func (s *CvService) EditTailored(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, edit models.TailoredEdit) (*models.Cv, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	cv, err := s.Get(ctx, ident, id)
	if err != nil {
		return nil, err
	}
	if cv.Status != models.StatusReady || cv.Tailored == nil || cv.Ats == nil {
		return nil, apperrors.New(apperrors.ConstraintViolation, "the CV is not ready yet")
	}
	document, err := edited(*cv.Tailored, edit)
	if err != nil {
		return nil, err
	}
	task, err := s.repo.Source(ctx, ident, id)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, apperrors.NewNotFound("CV", id.String())
	}
	checks := cvdoc.AtsChecks(document, cvdoc.ReadJob(task.Job), task.Profile, task.Request, task.CreatedAt)
	for i, check := range checks {
		for _, kept := range cv.Ats.Checks {
			if check.ID == "responsibilities" && kept.ID == check.ID {
				checks[i] = kept
			}
		}
	}
	saved, err := s.repo.SaveTailored(ctx, ident, id, document, cvdoc.Score(checks))
	if err != nil {
		return nil, err
	}
	if saved == nil {
		return nil, apperrors.NewNotFound("CV", id.String())
	}
	return saved, nil
}

// edited is the written document with the person's text in place, checked and trimmed.
func edited(document models.CvDocument, edit models.TailoredEdit) (models.CvDocument, error) {
	if len(edit.Experience) != len(document.Experience) || len(edit.Projects) != len(document.Projects) {
		return document, invalid("experience", "an edit keeps every role and project of the CV, in its order")
	}
	text := func(field, value string, limit int) (string, error) {
		value = strings.TrimSpace(value)
		if utf8.RuneCountInString(value) > limit {
			return "", invalid(field, fmt.Sprintf("'%s' must be at most %d characters", field, limit))
		}
		return value, nil
	}
	list := func(field string, values []string, most, limit int) ([]string, error) {
		kept := []string{}
		for _, value := range values {
			value, err := text(field, value, limit)
			if err != nil {
				return nil, err
			}
			if value != "" {
				kept = append(kept, value)
			}
		}
		if len(kept) > most {
			return nil, invalid(field, fmt.Sprintf("'%s' must have at most %d entries", field, most))
		}
		return kept, nil
	}
	var err error
	if document.Headline, err = text("headline", edit.Headline, MaxEditHeadline); err != nil {
		return document, err
	}
	if document.Summary, err = text("summary", edit.Summary, MaxEditSummary); err != nil {
		return document, err
	}
	if document.Skills, err = list("skills", edit.Skills, MaxEditSkills, MaxEditSkill); err != nil {
		return document, err
	}
	if document.Additional, err = list("additional", edit.Additional, MaxEditAdditional, MaxEditLine); err != nil {
		return document, err
	}
	experience := append([]models.RoleSection{}, document.Experience...)
	for i := range experience {
		if experience[i].Bullets, err = list("experience", edit.Experience[i], MaxEditBullets, MaxEditBullet); err != nil {
			return document, err
		}
	}
	projects := append([]models.ProjectSection{}, document.Projects...)
	for i := range projects {
		if projects[i].Bullets, err = list("projects", edit.Projects[i], MaxEditBullets, MaxEditBullet); err != nil {
			return document, err
		}
	}
	document.Experience, document.Projects = experience, projects
	return document, nil
}
