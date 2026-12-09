// Package services holds the business rules. It depends on the repository
// interface, so any implementation (including in-memory test doubles) fits.
package services

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"applications/internal/apperrors"
	"applications/internal/data/repositories"
	"applications/internal/identity"
	"applications/internal/models"
)

// Statuses are the accepted application statuses, in the order of the flow.
var Statuses = []string{"saved", "cv_ready", "applied", "contacted", "interview", "offer", "closed"}

// The values of the fields that go with a status, and of an interview.
var (
	Outcomes = []string{"accepted", "declined", "rejected", "withdrew", "no_reply"}
	Channels = []string{"email", "phone", "linkedin", "other"}
	Rounds   = []string{"hr", "technical", "manager", "final", "other"}
	Formats  = []string{"video", "phone", "onsite"}
)

// Length limits, in characters.
const (
	MaxNote         = 4000
	MaxContactNote  = 1000
	MaxFollowUpNote = 1000
	MaxShortText    = 300
)

// FollowUpChannels are how a follow-up was sent.
var FollowUpChannels = []string{"email", "linkedin", "phone", "other"}

// A reminder may fall from the day before today to RemindDaysAhead days after it, in UTC, which leaves room for
// every time zone.
const RemindDaysAhead = 366

// earliest is the earliest time a status or interview may carry.
var earliest = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

type ApplicationService struct {
	repo repositories.ApplicationRepository
}

func NewApplicationService(repo repositories.ApplicationRepository) *ApplicationService {
	return &ApplicationService{repo: repo}
}

func (s *ApplicationService) List(ctx context.Context, ident identity.IdentityContext) (*models.ApplicationList, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	items, err := s.repo.List(ctx, ident)
	if err != nil {
		return nil, err
	}
	return &models.ApplicationList{Items: items}, nil
}

// Put creates the application or moves it to status (docs/api/applications.md,
// "Status rules").
func (s *ApplicationService) Put(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, data models.StatusInput) (*models.Application, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	change, err := statusChange(data, time.Now())
	if err != nil {
		return nil, err
	}
	return s.repo.Put(ctx, ident, jobID, change)
}

// statusChange validates a PUT body: the outcome goes only with closed, the channel and its note only with contacted,
// and at is a time from 2000 up to a day after now.
func statusChange(data models.StatusInput, now time.Time) (models.StatusChange, error) {
	change := models.StatusChange{Status: strings.TrimSpace(data.Status), Score: data.Score}
	if !slices.Contains(Statuses, change.Status) {
		return change, invalid("status", "'status' must be one of "+strings.Join(Statuses, ", "))
	}
	if err := checkScore(&change.Score); err != nil {
		return change, err
	}
	closed, contacted := change.Status == "closed", change.Status == "contacted"
	var err error
	if change.Outcome, err = choice("outcome", data.Outcome, Outcomes, closed, "'status' closed"); err != nil {
		return change, err
	}
	if closed && change.Outcome == nil {
		return change, invalid("outcome", "'outcome' is required with 'status' closed")
	}
	if change.Channel, err = choice("channel", data.Channel, Channels, contacted, "'status' contacted"); err != nil {
		return change, err
	}
	if data.ContactNote != nil && !contacted {
		return change, invalid("contact_note", "'contact_note' is only sent with 'status' contacted")
	}
	if change.ContactNote, err = text("contact_note", data.ContactNote, MaxContactNote); err != nil {
		return change, err
	}
	change.At, err = pastTime("at", data.At, now)
	return change, err
}

// pastTime parses an optional RFC 3339 time from 2000 up to a day after now.
func pastTime(field string, value *string, now time.Time) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, *value)
	if err != nil || parsed.Before(earliest) || parsed.After(now.Add(24*time.Hour)) {
		return nil, invalid(field, "'"+field+"' must be an RFC 3339 time from 2000 to a day from now")
	}
	return &parsed, nil
}

// choice trims value and checks it is one of values; it may be sent only when allowed.
func choice(field string, value *string, values []string, allowed bool, with string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	if !allowed {
		return nil, invalid(field, "'"+field+"' is only sent with "+with)
	}
	trimmed := strings.TrimSpace(*value)
	if !slices.Contains(values, trimmed) {
		return nil, invalid(field, "'"+field+"' must be one of "+strings.Join(values, ", "))
	}
	return &trimmed, nil
}

// text trims value; empty is nil, and more than limit characters is refused.
func text(field string, value *string, limit int) (*string, error) {
	if value == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*value)
	if utf8.RuneCountInString(trimmed) > limit {
		return nil, invalid(field, fmt.Sprintf("'%s' must be at most %d characters", field, limit))
	}
	if trimmed == "" {
		return nil, nil
	}
	return &trimmed, nil
}

// SetNote replaces the application's note; the status stays.
func (s *ApplicationService) SetNote(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, data models.NoteInput) (*models.Application, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	note, err := text("note", data.Note, MaxNote)
	if err != nil {
		return nil, err
	}
	application, err := s.repo.SetNote(ctx, ident, jobID, note)
	if err != nil {
		return nil, err
	}
	if application == nil {
		return nil, apperrors.NewNotFound("Application", jobID.String())
	}
	return application, nil
}

// AddInterview adds an interview to the application; one that has not reached interview moves to it.
func (s *ApplicationService) AddInterview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, data models.InterviewInput) (*models.Interview, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	fields, err := interviewFields(data)
	if err != nil {
		return nil, err
	}
	interview, err := s.repo.AddInterview(ctx, ident, jobID, fields)
	if err != nil {
		return nil, err
	}
	if interview == nil {
		return nil, apperrors.NewNotFound("Application", jobID.String())
	}
	return interview, nil
}

func (s *ApplicationService) UpdateInterview(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID, data models.InterviewInput) (*models.Interview, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	fields, err := interviewFields(data)
	if err != nil {
		return nil, err
	}
	interview, err := s.repo.UpdateInterview(ctx, ident, jobID, id, fields)
	if err != nil {
		return nil, err
	}
	if interview == nil {
		return nil, apperrors.NewNotFound("Interview", id.String())
	}
	return interview, nil
}

func (s *ApplicationService) DeleteInterview(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	removed, err := s.repo.DeleteInterview(ctx, ident, jobID, id)
	if err != nil {
		return err
	}
	if !removed {
		return apperrors.NewNotFound("Interview", id.String())
	}
	return nil
}

// AddFollowUp records a follow-up sent on the application; the status stays and the reminder is cleared.
func (s *ApplicationService) AddFollowUp(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, data models.FollowUpInput) (*models.FollowUp, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	fields, err := followUpFields(data, time.Now())
	if err != nil {
		return nil, err
	}
	followUp, err := s.repo.AddFollowUp(ctx, ident, jobID, fields)
	if err != nil {
		return nil, err
	}
	if followUp == nil {
		return nil, apperrors.NewNotFound("Application", jobID.String())
	}
	return followUp, nil
}

func followUpFields(data models.FollowUpInput, now time.Time) (models.FollowUpFields, error) {
	fields := models.FollowUpFields{Channel: strings.TrimSpace(data.Channel)}
	if !slices.Contains(FollowUpChannels, fields.Channel) {
		return fields, invalid("channel", "'channel' must be one of "+strings.Join(FollowUpChannels, ", "))
	}
	var err error
	if fields.SentAt, err = pastTime("sent_at", data.SentAt, now); err != nil {
		return fields, err
	}
	fields.Note, err = text("note", data.Note, MaxFollowUpNote)
	return fields, err
}

func (s *ApplicationService) DeleteFollowUp(ctx context.Context, ident identity.IdentityContext, jobID, id uuid.UUID) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	removed, err := s.repo.DeleteFollowUp(ctx, ident, jobID, id)
	if err != nil {
		return err
	}
	if !removed {
		return apperrors.NewNotFound("FollowUp", id.String())
	}
	return nil
}

// SetRemindOn sets the day to follow up on the application, or clears it with null.
func (s *ApplicationService) SetRemindOn(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, data models.RemindInput) (*models.Application, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	day, err := remindOn(data.RemindOn, time.Now())
	if err != nil {
		return nil, err
	}
	application, err := s.repo.SetRemindOn(ctx, ident, jobID, day)
	if err != nil {
		return nil, err
	}
	if application == nil {
		return nil, apperrors.NewNotFound("Application", jobID.String())
	}
	return application, nil
}

// remindOn parses an optional "YYYY-MM-DD" day from yesterday to RemindDaysAhead days from today, in UTC.
func remindOn(value *string, now time.Time) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	year, month, day := now.UTC().Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	parsed, err := time.Parse(time.DateOnly, *value)
	if err != nil || parsed.Before(today.AddDate(0, 0, -1)) || parsed.After(today.AddDate(0, 0, RemindDaysAhead)) {
		return nil, invalid("remind_on", fmt.Sprintf("'remind_on' must be a YYYY-MM-DD day from yesterday to %d days from today", RemindDaysAhead))
	}
	return &parsed, nil
}

func interviewFields(data models.InterviewInput) (models.InterviewFields, error) {
	fields := models.InterviewFields{Round: strings.TrimSpace(data.Round), Format: strings.TrimSpace(data.Format)}
	if !slices.Contains(Rounds, fields.Round) {
		return fields, invalid("round", "'round' must be one of "+strings.Join(Rounds, ", "))
	}
	if !slices.Contains(Formats, fields.Format) {
		return fields, invalid("format", "'format' must be one of "+strings.Join(Formats, ", "))
	}
	startsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(data.StartsAt))
	if year := startsAt.UTC().Year(); err != nil || year < 2000 || year > 2100 {
		return fields, invalid("starts_at", "'starts_at' must be an RFC 3339 time from 2000 to 2100")
	}
	fields.StartsAt = startsAt
	if data.Minutes == nil || *data.Minutes < 5 || *data.Minutes > 600 {
		return fields, invalid("minutes", "'minutes' must be 5 to 600")
	}
	fields.Minutes = *data.Minutes
	if fields.Place, err = text("place", data.Place, MaxShortText); err != nil {
		return fields, err
	}
	if fields.WithWhom, err = text("with_whom", data.WithWhom, MaxShortText); err != nil {
		return fields, err
	}
	fields.Notes, err = text("notes", data.Notes, MaxNote)
	return fields, err
}

func (s *ApplicationService) Delete(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	removed, err := s.repo.Delete(ctx, ident, jobID)
	if err != nil {
		return err
	}
	if !removed {
		return apperrors.NewNotFound("Application", jobID.String())
	}
	return nil
}

func (s *ApplicationService) Skips(ctx context.Context, ident identity.IdentityContext) (*models.SkipList, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	ids, err := s.repo.Skips(ctx, ident)
	if err != nil {
		return nil, err
	}
	return &models.SkipList{JobIDs: ids}, nil
}

func (s *ApplicationService) Skip(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, score models.Score) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	if err := checkScore(&score); err != nil {
		return err
	}
	return s.repo.Skip(ctx, ident, jobID, score)
}

// checkScore accepts no score, or a score of 0 to 100 with the version of the formula that gave it, and a fit
// beside them.
func checkScore(score *models.Score) error {
	switch {
	case score.Score == nil && score.ScoreVersion == nil:
		if score.Fit != nil {
			return invalid("fit", "'fit' is only sent with 'score' and 'score_version'")
		}
		return nil
	case score.Score == nil || *score.Score < 0 || *score.Score > 100:
		return invalid("score", "'score' must be 0 to 100, sent with 'score_version'")
	case !validScoreVersion(score.ScoreVersion):
		return invalid("score_version", "'score_version' must be a positive number, sent with 'score'")
	}
	if score.Fit == nil {
		return nil
	}
	return checkFit(score.Fit)
}

func validScoreVersion(version *int) bool {
	return version != nil && *version >= 1 && *version <= math.MaxInt16
}

// The fit score's scale.
const (
	MinFit = 1.0
	MaxFit = 5.0
)

// checkFit accepts a fit from MinFit to MaxFit with at most one decimal, and rounds it to that decimal.
func checkFit(fit *float64) error {
	tenths := math.Round(*fit * 10)
	if *fit < MinFit || *fit > MaxFit || math.Abs(*fit*10-tenths) > 1e-9 {
		return invalid("fit", fmt.Sprintf("'fit' must be a number from %.1f to %.1f with at most one decimal", MinFit, MaxFit))
	}
	*fit = tenths / 10
	return nil
}

func (s *ApplicationService) FitOverrides(ctx context.Context, ident identity.IdentityContext) (*models.FitOverrideList, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	items, err := s.repo.FitOverrides(ctx, ident)
	if err != nil {
		return nil, err
	}
	return &models.FitOverrideList{Items: items}, nil
}

// PutFitOverride keeps the job anyway with the fit and score version shown; keeping it again replaces both.
func (s *ApplicationService) PutFitOverride(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, data models.FitOverrideInput) (*models.FitOverride, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	if data.Fit == nil {
		return nil, invalid("fit", "'fit' is required")
	}
	if err := checkFit(data.Fit); err != nil {
		return nil, err
	}
	if !validScoreVersion(data.ScoreVersion) {
		return nil, invalid("score_version", "'score_version' must be a positive number")
	}
	return s.repo.PutFitOverride(ctx, ident, jobID, *data.Fit, *data.ScoreVersion)
}

func (s *ApplicationService) DeleteFitOverride(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	return s.repo.DeleteFitOverride(ctx, ident, jobID)
}

func (s *ApplicationService) Unskip(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	return s.repo.Unskip(ctx, ident, jobID)
}

func (s *ApplicationService) ClearSkips(ctx context.Context, ident identity.IdentityContext) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	return s.repo.ClearSkips(ctx, ident)
}

func requireSubject(ident identity.IdentityContext) error {
	if ident.Subject == "" {
		return apperrors.New(apperrors.AuthRequired, "authentication required")
	}
	return nil
}

func invalid(field, message string) error {
	err := apperrors.NewValidation(message)
	err.Context = map[string]any{"field": field}
	return err
}
