package services

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"cv/internal/apperrors"
	"cv/internal/cvdoc"
	"cv/internal/data/repositories"
	"cv/internal/grounding"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/render"
)

// InterviewWriter writes a job's interview prep and says whether Claude can be asked now; *writer.Writer is one.
type InterviewWriter interface {
	Interview(ctx context.Context, source models.InterviewSource) models.InterviewPrep
	Status() models.WriterStatus
}

// InterviewTimeout is the longest writing one prep may take: the job's analysis and two attempts, each up to Claude's
// 3-minute deadline, plus a margin. A prep left writing longer by a service that stopped is failed.
const InterviewTimeout = 10 * time.Minute

// WithInterviews lets the service write each job's interview prep and keep it.
func (s *CvService) WithInterviews(store repositories.Interviews, author InterviewWriter) *CvService {
	s.interviews, s.interviewWriter = store, author
	if s.asking == nil {
		s.asking = map[string]bool{}
	}
	return s
}

func interviewLanguage(value string) (string, error) {
	switch value {
	case "":
		return cvdoc.English, nil
	case cvdoc.English, cvdoc.Romanian:
		return value, nil
	}
	return "", invalid("language", "'language' must be en or ro")
}

func interviewKey(ident identity.IdentityContext, jobID uuid.UUID, language string) string {
	return "interview/" + ident.TenantID.String() + "/" + jobID.String() + "/" + language
}

func noInterview(jobID uuid.UUID, language, status, reason string, until *time.Time) *models.InterviewPrep {
	return (&models.InterviewPrep{JobID: jobID, Language: language, Status: status, Reason: reason, LimitUntil: until}).Show()
}

// Interview is the job's prep in language: none until asked for, writing, ready or failed.
func (s *CvService) Interview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, language string) (*models.InterviewPrep, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	language, err := interviewLanguage(language)
	if err != nil {
		return nil, err
	}
	if s.interviews == nil {
		return noInterview(jobID, language, models.InterviewNone, "", nil), nil
	}
	prep, err := s.interviews.Interview(ctx, ident, jobID, language)
	if err != nil {
		return nil, err
	}
	if prep == nil {
		return noInterview(jobID, language, models.InterviewNone, "", nil), nil
	}
	return s.settle(ident, prep).Show(), nil
}

// settle reads a prep left writing longer than InterviewTimeout by a service that stopped as failed.
func (s *CvService) settle(ident identity.IdentityContext, prep *models.InterviewPrep) *models.InterviewPrep {
	if prep.Status == models.InterviewWriting && !s.isAsking(interviewKey(ident, prep.JobID, prep.Language)) &&
		prep.UpdatedAt != nil && time.Since(*prep.UpdatedAt) > InterviewTimeout {
		prep.Status, prep.Reason = models.InterviewFailed, models.ClaudeFailed
	}
	return prep
}

// WriteInterview starts writing the job's prep in the background, replacing the one kept for the job and language with
// its edits, and answers writing; the prep already being written when there is one. Without Claude it answers failed,
// with the reason.
func (s *CvService) WriteInterview(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, request models.InterviewRequest) (*models.InterviewPrep, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	language, err := interviewLanguage(request.Language)
	if err != nil {
		return nil, err
	}
	job, _, err := s.sources.Job(ctx, jobID)
	if err != nil {
		return nil, err
	}
	profile, _, err := s.sources.Profile(ctx)
	if err != nil {
		return nil, err
	}
	if !cvdoc.ReadyForClaude(profile) {
		return nil, profileIncomplete(profile)
	}
	if s.interviews == nil || s.interviewWriter == nil {
		return noInterview(jobID, language, models.InterviewFailed, models.RulesOff, nil), nil
	}
	switch status := s.interviewWriter.Status(); status.State {
	case models.RulesOff, models.NoToken, models.UsageLimit:
		return noInterview(jobID, language, models.InterviewFailed, status.State, status.LimitUntil), nil
	}
	key := interviewKey(ident, jobID, language)
	if s.isAsking(key) {
		return s.Interview(ctx, ident, jobID, language)
	}
	cv, err := s.latestReadyCv(ctx, ident, jobID, language)
	if err != nil {
		return nil, err
	}
	writing, err := s.interviews.StartInterview(ctx, ident, jobID, language)
	if err != nil {
		return nil, err
	}
	if s.startAsking(key) {
		go func() {
			defer s.doneAsking(key)
			ctx, cancel := background(ident, InterviewTimeout)
			defer cancel()
			prep := s.interviewWriter.Interview(ctx, models.InterviewSource{Job: job, Profile: profile, CV: cv, Language: language})
			if prep.Written != nil {
				prep.Written.Header = interviewHeader(profile, job, cv, language)
				prep.Written.FileName = fileNameFor(cvdoc.FileName(profile.Name, job.Company), "Interview") + ".pdf"
			}
			if err := s.interviews.FinishInterview(identity.WithContext(context.Background(), ident), ident, *writing.ID, prep); err != nil {
				slog.Warn("interview prep not kept", "job_id", jobID, "error", err)
			}
		}()
	}
	return writing.Show(), nil
}

// latestReadyCv is the newest ready CV for the job, in the prep's language when there is one; nil without any.
func (s *CvService) latestReadyCv(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, language string) (*models.Cv, error) {
	list, err := s.repo.List(ctx, ident, &jobID)
	if err != nil {
		return nil, err
	}
	var found *models.Cv
	for i := range list {
		cv := &list[i]
		if cv.Status != models.StatusReady || cv.Tailored == nil {
			continue
		}
		if cvdoc.LanguageOf(cv.Tailored.Language) == language {
			return cv, nil
		}
		if found == nil {
			found = cv
		}
	}
	return found, nil
}

// interviewHeader is the header the prep's files print: the CV's when there is one, else the profile's.
func interviewHeader(profile models.Profile, job models.Job, cv *models.Cv, language string) models.CvDocument {
	document := cvdoc.Write(profile, cvdoc.ReadJob(job), models.CvRequest{Language: language}, time.Now()).Profile
	if cv != nil && cv.Tailored != nil {
		document = *cv.Tailored
	}
	return models.CvDocument{Name: document.Name, Headline: document.Headline, Contact: document.Contact, Links: document.Links, Language: language}
}

// interviewByID is the caller's prep id, or 404.
func (s *CvService) interviewByID(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.InterviewPrep, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	var prep *models.InterviewPrep
	if s.interviews != nil {
		var err error
		if prep, err = s.interviews.InterviewByID(ctx, ident, id); err != nil {
			return nil, err
		}
	}
	if prep == nil {
		return nil, apperrors.NewNotFound("Interview prep", id.String())
	}
	return s.settle(ident, prep), nil
}

func notReady() error {
	return apperrors.New(apperrors.ConstraintViolation, "the interview prep is not ready yet")
}

// EditInterview keeps the person's wording of a ready prep: the questions and stories sent, in their order and with
// their ids, and the questions to ask. Edits are not checked again.
func (s *CvService) EditInterview(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, edit models.InterviewPrepEdit) (*models.InterviewPrep, error) {
	if err := cleanInterviewEdit(&edit); err != nil {
		return nil, err
	}
	prep, err := s.interviewByID(ctx, ident, id)
	if err != nil {
		return nil, err
	}
	if prep.Status != models.InterviewReady {
		return nil, notReady()
	}
	edited, err := applyInterviewEdit(prep.Show().InterviewContent, edit)
	if err != nil {
		return nil, err
	}
	saved, err := s.interviews.EditInterview(ctx, ident, id, edited)
	if err != nil {
		return nil, err
	}
	if saved == nil {
		return nil, notReady()
	}
	return saved.Show(), nil
}

// cleanInterviewEdit trims the edit and refuses one past the limits.
func cleanInterviewEdit(edit *models.InterviewPrepEdit) error {
	over := func(text string, limit int) bool { return utf8.RuneCountInString(text) > limit }
	if len(edit.Questions) > grounding.MaxQuestions {
		return invalid("questions", fmt.Sprintf("'questions' holds at most %d questions", grounding.MaxQuestions))
	}
	for i := range edit.Questions {
		q := &edit.Questions[i]
		q.ID, q.Text, q.Why = strings.TrimSpace(q.ID), strings.TrimSpace(q.Text), strings.TrimSpace(q.Why)
		if q.Text == "" || over(q.Text, grounding.MaxQuestionText) || over(q.Why, grounding.MaxWhy) {
			return invalid("questions", fmt.Sprintf("each question is 1 to %d characters, its 'why' at most %d", grounding.MaxQuestionText, grounding.MaxWhy))
		}
	}
	if len(edit.Stories) > grounding.MaxStories {
		return invalid("stories", fmt.Sprintf("'stories' holds at most %d stories", grounding.MaxStories))
	}
	for i := range edit.Stories {
		story := &edit.Stories[i]
		story.ID, story.Title = strings.TrimSpace(story.ID), strings.TrimSpace(story.Title)
		parts := []*string{&story.Situation, &story.Task, &story.Action, &story.Result}
		long := false
		for _, part := range parts {
			*part = strings.TrimSpace(*part)
			long = long || over(*part, grounding.MaxStoryPart)
		}
		if story.Title == "" || over(story.Title, grounding.MaxStoryTitle) || long {
			return invalid("stories", fmt.Sprintf("each story has a title of 1 to %d characters and parts of at most %d", grounding.MaxStoryTitle, grounding.MaxStoryPart))
		}
	}
	ask := []string{}
	for _, item := range edit.Ask {
		if item = strings.TrimSpace(item); item != "" {
			ask = append(ask, item)
		}
	}
	if len(ask) > grounding.MaxAsks || slices.ContainsFunc(ask, func(item string) bool { return over(item, grounding.MaxAsk) }) {
		return invalid("ask", fmt.Sprintf("'ask' holds at most %d questions of %d characters", grounding.MaxAsks, grounding.MaxAsk))
	}
	edit.Ask = ask
	return nil
}

// applyInterviewEdit is the prep as the edit leaves it: each question and story it sends, by id, with the person's
// text; those it leaves out removed, and a question whose story was removed left without one.
func applyInterviewEdit(shown models.InterviewContent, edit models.InterviewPrepEdit) (models.InterviewContent, error) {
	edited := models.InterviewContent{Ask: edit.Ask, Missing: shown.Missing, Sources: shown.Sources}.NonNil()
	kept := map[string]bool{}
	for _, change := range edit.Stories {
		at := slices.IndexFunc(shown.Stories, func(story models.InterviewStory) bool { return story.ID == change.ID })
		if at < 0 || kept[change.ID] {
			return edited, invalid("stories", "unknown or repeated story id "+change.ID)
		}
		kept[change.ID] = true
		story := shown.Stories[at]
		story.Title, story.Situation, story.Task, story.Action, story.Result = change.Title, change.Situation, change.Task, change.Action, change.Result
		edited.Stories = append(edited.Stories, story)
	}
	seen := map[string]bool{}
	for _, change := range edit.Questions {
		at := slices.IndexFunc(shown.Questions, func(question models.InterviewQuestion) bool { return question.ID == change.ID })
		if at < 0 || seen[change.ID] {
			return edited, invalid("questions", "unknown or repeated question id "+change.ID)
		}
		seen[change.ID] = true
		question := shown.Questions[at]
		question.Text, question.Why = change.Text, change.Why
		if question.Story != nil && !kept[*question.Story] {
			question.Story = nil
		}
		edited.Questions = append(edited.Questions, question)
	}
	return edited, nil
}

// InterviewFile renders a ready prep, as the person edited it, as a PDF or a DOCX with the CV's header, in one of
// render.Templates.
func (s *CvService) InterviewFile(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, format, template string) (*File, error) {
	if format != "pdf" && format != "docx" {
		return nil, invalid("format", "'format' must be pdf or docx")
	}
	if !render.Known(template) {
		return nil, invalid("template", "'template' must be one of "+strings.Join(render.Templates, ", "))
	}
	prep, err := s.interviewByID(ctx, ident, id)
	if err != nil {
		return nil, err
	}
	if prep.Status != models.InterviewReady || prep.Written == nil {
		return nil, notReady()
	}
	interview := render.Interview{Header: prep.Written.Header, Language: prep.Language, Content: prep.Show().InterviewContent}
	name := strings.TrimSuffix(prep.Written.FileName, ".pdf")
	if format == "docx" {
		raw, err := render.InterviewDOCX(interview, template)
		if err != nil {
			return nil, apperrors.NewInternal(err)
		}
		return &File{Name: name + ".docx", ContentType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Body: raw}, nil
	}
	page, err := render.InterviewHTML(interview, template)
	if err != nil {
		return nil, apperrors.NewInternal(err)
	}
	pdf, err := s.printer.PDF(ctx, page)
	if err != nil {
		return nil, err
	}
	return &File{Name: name + ".pdf", ContentType: "application/pdf", Body: pdf}, nil
}

// DeleteInterview removes the caller's prep id.
func (s *CvService) DeleteInterview(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) error {
	if _, err := s.interviewByID(ctx, ident, id); err != nil {
		return err
	}
	removed, err := s.interviews.DeleteInterview(ctx, ident, id)
	if err != nil {
		return err
	}
	if !removed {
		return apperrors.NewNotFound("Interview prep", id.String())
	}
	return nil
}
