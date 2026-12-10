package services

import (
	"context"
	"fmt"
	"slices"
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
	MaxEditEntries    = 30
	MaxEditContact    = 5
	MaxEditContactLen = 200
)

// EditTailored keeps the person's own wording of a ready CV: its headline, summary, skills, the bullets of each role
// and project, its additional lines, the order of its sections, and its roles, projects and schools, kept, moved,
// left out or added from the current profile. The name and each entry's title and dates stay as written. The ATS check is
// made again on the new text, except whether the job's responsibilities are mirrored, which rests on the facts each
// sentence cited and keeps its result.
func (s *CvService) EditTailored(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, edit models.TailoredEdit) (*models.Cv, error) {
	cv, err := s.editable(ctx, ident, id)
	if err != nil {
		return nil, err
	}
	document, err := edited(*cv.Tailored, edit, func() (models.Profile, error) {
		profile, _, err := s.sources.Profile(ctx)
		return profile, err
	})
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

// ProfileEntries are the roles, projects and schools of the person's current profile, as a ready CV would print them.
func (s *CvService) ProfileEntries(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.ProfileEntries, error) {
	cv, err := s.editable(ctx, ident, id)
	if err != nil {
		return nil, err
	}
	language := cv.Tailored.Language
	profile, _, err := s.sources.Profile(ctx)
	if err != nil {
		return nil, err
	}
	entries := &models.ProfileEntries{Experience: []models.ProfileRole{}, Projects: []models.ProfileProject{}, Education: []models.ProfileEducation{}}
	for _, role := range profile.Experience {
		entries.Experience = append(entries.Experience, models.ProfileRole{ID: role.ID, RoleSection: cvdoc.RoleEntry(role, language)})
	}
	for _, project := range profile.Projects {
		entries.Projects = append(entries.Projects, models.ProfileProject{ID: project.ID, ProjectSection: cvdoc.ProjectEntry(project, language)})
	}
	for _, item := range profile.Education {
		entries.Education = append(entries.Education, models.ProfileEducation{ID: item.ID, EducationLine: cvdoc.EducationEntry(item, language)})
	}
	return entries, nil
}

// editable is the caller's CV when it is ready to edit.
func (s *CvService) editable(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.Cv, error) {
	cv, err := s.Get(ctx, ident, id)
	if err != nil {
		return nil, err
	}
	if cv.Status != models.StatusReady || cv.Tailored == nil || cv.Ats == nil {
		return nil, apperrors.New(apperrors.ConstraintViolation, "the CV is not ready yet")
	}
	return cv, nil
}

// edited is the written document with the person's text in place, checked and trimmed. profile reads the person's
// current profile, only when an entry is added from it.
func edited(document models.CvDocument, edit models.TailoredEdit, profile func() (models.Profile, error)) (models.CvDocument, error) {
	if edit.ExperienceEntries == nil && len(edit.Experience) != len(document.Experience) ||
		edit.ProjectEntries == nil && len(edit.Projects) != len(document.Projects) {
		return document, invalid("experience", "an edit keeps every role and project of the CV, in its order")
	}
	var current *models.Profile
	read := func() (models.Profile, error) {
		if current == nil {
			loaded, err := profile()
			if err != nil {
				return models.Profile{}, err
			}
			current = &loaded
		}
		return *current, nil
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
	if edit.Contact != nil {
		if document.Contact, err = list("contact", edit.Contact, MaxEditContact, MaxEditContactLen); err != nil {
			return document, err
		}
	}
	if edit.Links != nil {
		if document.Links, err = list("links", edit.Links, MaxEditContact, MaxEditContactLen); err != nil {
			return document, err
		}
	}
	experience := append([]models.RoleSection{}, document.Experience...)
	if edit.ExperienceEntries != nil {
		experience, err = entries("experience_entries", document.Experience, edit.ExperienceEntries,
			func(id string) (models.RoleSection, bool, error) {
				current, err := read()
				if err != nil {
					return models.RoleSection{}, false, err
				}
				for _, role := range current.Experience {
					if role.ID == id {
						return cvdoc.RoleEntry(role, document.Language), true, nil
					}
				}
				return models.RoleSection{}, false, nil
			},
			func(role *models.RoleSection, bullets []string) (err error) {
				role.Bullets, err = list("experience_entries", bullets, MaxEditBullets, MaxEditBullet)
				return err
			})
	} else {
		for i := range experience {
			if experience[i].Bullets, err = list("experience", edit.Experience[i], MaxEditBullets, MaxEditBullet); err != nil {
				return document, err
			}
		}
		experience, err = reorder("experience_order", experience, edit.ExperienceOrder)
	}
	if err != nil {
		return document, err
	}
	projects := append([]models.ProjectSection{}, document.Projects...)
	if edit.ProjectEntries != nil {
		projects, err = entries("project_entries", document.Projects, edit.ProjectEntries,
			func(id string) (models.ProjectSection, bool, error) {
				current, err := read()
				if err != nil {
					return models.ProjectSection{}, false, err
				}
				for _, project := range current.Projects {
					if project.ID == id {
						return cvdoc.ProjectEntry(project, document.Language), true, nil
					}
				}
				return models.ProjectSection{}, false, nil
			},
			func(project *models.ProjectSection, bullets []string) (err error) {
				project.Bullets, err = list("project_entries", bullets, MaxEditBullets, MaxEditBullet)
				return err
			})
	} else {
		for i := range projects {
			if projects[i].Bullets, err = list("projects", edit.Projects[i], MaxEditBullets, MaxEditBullet); err != nil {
				return document, err
			}
		}
		projects, err = reorder("projects_order", projects, edit.ProjectsOrder)
	}
	if err != nil {
		return document, err
	}
	education := document.Education
	if edit.EducationEntries != nil {
		education, err = entries("education_entries", document.Education, edit.EducationEntries,
			func(id string) (models.EducationLine, bool, error) {
				current, err := read()
				if err != nil {
					return models.EducationLine{}, false, err
				}
				for _, item := range current.Education {
					if item.ID == id {
						return cvdoc.EducationEntry(item, document.Language), true, nil
					}
				}
				return models.EducationLine{}, false, nil
			}, nil)
		if err != nil {
			return document, err
		}
	}
	document.Experience, document.Projects, document.Education = experience, projects, education
	if edit.Photo != nil {
		document.Photo = *edit.Photo
	}
	if len(edit.Sections) > 0 {
		seen := map[string]bool{}
		for _, name := range edit.Sections {
			if !slices.Contains(cvdoc.Sections, name) || seen[name] {
				return document, invalid("sections", "'sections' names each of "+strings.Join(cvdoc.Sections, ", ")+" at most once")
			}
			seen[name] = true
		}
		document.Sections = cvdoc.SectionOrder(models.CvDocument{Sections: edit.Sections})
	}
	return document, nil
}

// entries is a section's list as the person set it: each entry the CV's own by its index or the profile's by its id,
// at most once, with its bullets set when the section has them.
func entries[T any](field string, items []T, edits []models.EntryEdit, added func(id string) (T, bool, error),
	bullets func(*T, []string) error) ([]T, error) {
	if len(edits) > MaxEditEntries {
		return nil, invalid(field, fmt.Sprintf("'%s' must have at most %d entries", field, MaxEditEntries))
	}
	once := fmt.Sprintf("each entry of '%s' names either a CV index or a profile id, each at most once", field)
	kept := make([]T, 0, len(edits))
	fromCv, fromProfile := map[int]bool{}, map[string]bool{}
	for _, edit := range edits {
		var item T
		id := strings.TrimSpace(edit.Profile)
		switch {
		case edit.CV != nil && id == "":
			index := *edit.CV
			if index < 0 || index >= len(items) || fromCv[index] {
				return nil, invalid(field, once)
			}
			fromCv[index], item = true, items[index]
		case edit.CV == nil && id != "":
			if fromProfile[id] {
				return nil, invalid(field, once)
			}
			found, ok, err := added(id)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, invalid(field, fmt.Sprintf("'%s' names %q, which the profile does not have", field, id))
			}
			fromProfile[id], item = true, found
		default:
			return nil, invalid(field, once)
		}
		if bullets != nil {
			if err := bullets(&item, edit.Bullets); err != nil {
				return nil, err
			}
		}
		kept = append(kept, item)
	}
	return kept, nil
}

// reorder puts items in order, given as their indexes, each once; an empty order keeps them as they are.
func reorder[T any](field string, items []T, order []int) ([]T, error) {
	if len(order) == 0 {
		return items, nil
	}
	if len(order) != len(items) {
		return nil, invalid(field, fmt.Sprintf("'%s' must list each of the %d entries once", field, len(items)))
	}
	seen := make([]bool, len(items))
	ordered := make([]T, 0, len(items))
	for _, index := range order {
		if index < 0 || index >= len(items) || seen[index] {
			return nil, invalid(field, fmt.Sprintf("'%s' must list each of the %d entries once", field, len(items)))
		}
		seen[index] = true
		ordered = append(ordered, items[index])
	}
	return ordered, nil
}
