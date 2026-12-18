package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"cv/internal/a2ui"
	"cv/internal/apperrors"
	"cv/internal/data/repositories"
	"cv/internal/grounding"
	"cv/internal/identity"
	"cv/internal/models"
)

// PracticeWriter writes the feedback on a practice answer; *writer.Writer is one.
type PracticeWriter interface {
	Practice(ctx context.Context, source models.PracticeSource) models.PracticeOutcome
}

// PracticeTimeout is the longest writing the feedback on one answer may take: the job's analysis and two attempts,
// each up to Claude's 3-minute deadline, plus a margin. A session left thinking longer by a service that stopped is
// failed.
const PracticeTimeout = 10 * time.Minute

// WithPractice lets the service run practice sessions and keep them.
func (s *CvService) WithPractice(store repositories.Practices, author PracticeWriter) *CvService {
	s.practices, s.practiceWriter = store, author
	if s.asking == nil {
		s.asking = map[string]bool{}
	}
	return s
}

func practiceKey(ident identity.IdentityContext, id uuid.UUID) string {
	return "practice/" + ident.TenantID.String() + "/" + id.String()
}

// asked is the question session is on.
func asked(session *models.PracticeSession) a2ui.Asked {
	return a2ui.Asked{Question: session.Questions[session.Current], Number: session.Current + 1, Total: len(session.Questions)}
}

func practiceConflict(message string) error {
	return apperrors.New(apperrors.ConstraintViolation, message)
}

// Practice is the newest session for the job, language and round: none until one is started.
func (s *CvService) Practice(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, language, round string) (*models.PracticeSession, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	language, err := interviewLanguage(language)
	if err != nil {
		return nil, err
	}
	if round, err = interviewRound(round); err != nil {
		return nil, err
	}
	none := &models.PracticeSession{JobID: jobID, Language: language, Round: round, Status: models.SessionNone}
	if s.practices == nil {
		return none, nil
	}
	session, err := s.practices.LatestPractice(ctx, ident, jobID, language, round)
	if err != nil || session == nil {
		return none, err
	}
	return s.settlePractice(ctx, ident, session)
}

// StartPractice starts a session over the ready prep of the round: up to grounding.MaxPracticeQuestions of its
// questions, the first one asked.
func (s *CvService) StartPractice(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, request models.PracticeRequest) (*models.PracticeSession, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	language, err := interviewLanguage(request.Language)
	if err != nil {
		return nil, err
	}
	round, err := interviewRound(request.Round)
	if err != nil {
		return nil, err
	}
	if s.practices == nil || s.interviews == nil {
		return nil, practiceConflict("practice sessions are not kept")
	}
	prep, err := s.interviews.Interview(ctx, ident, jobID, language, round)
	if err != nil {
		return nil, err
	}
	questions := []models.PracticeQuestion{}
	if prep != nil && prep.Status == models.InterviewReady {
		for _, question := range prep.Show().Questions {
			if len(questions) < grounding.MaxPracticeQuestions {
				questions = append(questions, models.PracticeQuestion{Text: question.Text, Why: question.Why, Source: question.Source})
			}
		}
	}
	if len(questions) == 0 {
		err := apperrors.New(apperrors.ConstraintViolation, "Prepare this round first: practice asks the questions of its prep")
		err.Context = map[string]any{"reason": "prep_not_ready"}
		return nil, err
	}
	id := uuid.New()
	session := models.PracticeSession{ID: &id, JobID: jobID, Language: language, Round: round, Status: models.SessionAsking, Questions: questions,
		Answers: make([]models.PracticeTurn, len(questions))}
	return s.practices.StartPractice(ctx, ident, session, a2ui.Start(id, asked(&session)))
}

// practiceByID is the caller's session id, settled, or 404.
func (s *CvService) practiceByID(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) (*models.PracticeSession, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	var session *models.PracticeSession
	if s.practices != nil {
		var err error
		if session, err = s.practices.PracticeByID(ctx, ident, id); err != nil {
			return nil, err
		}
	}
	if session == nil {
		return nil, apperrors.NewNotFound("Practice session", id.String())
	}
	return s.settlePractice(ctx, ident, session)
}

// settlePractice fails a session left thinking longer than PracticeTimeout by a service that stopped, and draws it so.
func (s *CvService) settlePractice(ctx context.Context, ident identity.IdentityContext, session *models.PracticeSession) (*models.PracticeSession, error) {
	if session.Status != models.SessionThinking || s.isAsking(practiceKey(ident, *session.ID)) || session.UpdatedAt == nil ||
		time.Since(*session.UpdatedAt) <= PracticeTimeout {
		return session, nil
	}
	failed, err := s.advance(ctx, ident, session, models.SessionFailed, models.ClaudeFailed, session.Current, session.Answers,
		a2ui.Failed(a2ui.SurfaceID(*session.ID), asked(session), session.Answers[session.Current].Answer, models.ClaudeFailed))
	if err != nil || failed != nil {
		return failed, err
	}
	return s.practices.PracticeByID(ctx, ident, *session.ID)
}

// advance moves session from where it is to status at question current with answers, appending messages; nil when it
// moved on before.
func (s *CvService) advance(ctx context.Context, ident identity.IdentityContext, session *models.PracticeSession, status, reason string, current int,
	answers []models.PracticeTurn, messages []json.RawMessage) (*models.PracticeSession, error) {
	next := models.PracticeSession{Status: status, Reason: reason, Current: current, Answers: answers}
	return s.practices.AdvancePractice(ctx, ident, *session.ID, session.Status, session.Current, next, messages)
}

// PracticeMessages are the session's messages after seq after ("" for all), and where it is.
func (s *CvService) PracticeMessages(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, after string) (*models.PracticeMessages, error) {
	from := 0
	if after != "" {
		var err error
		if from, err = strconv.Atoi(after); err != nil || from < 0 {
			return nil, invalid("after", "'after' must be a number of 0 or more")
		}
	}
	session, err := s.practiceByID(ctx, ident, id)
	if err != nil {
		return nil, err
	}
	messages, err := s.practices.PracticeMessages(ctx, ident, id, from)
	if err != nil {
		return nil, err
	}
	if messages == nil {
		messages = []models.PracticeMessage{}
	}
	return &models.PracticeMessages{Status: session.Status, Reason: session.Reason, LastSeq: session.LastSeq, Messages: messages}, nil
}

var practiceActions = []string{models.ActionSubmitAnswer, models.ActionSkip, models.ActionNext, models.ActionRetry, models.ActionFinish}

// allowed reports whether the action may be taken while the session is in status.
func allowed(action, status string) bool {
	switch action {
	case models.ActionSubmitAnswer:
		return status == models.SessionAsking
	case models.ActionSkip:
		return status == models.SessionAsking || status == models.SessionFailed
	case models.ActionNext:
		return status == models.SessionFeedback
	case models.ActionRetry:
		return status == models.SessionFailed
	}
	return status != models.SessionThinking && status != models.SessionDone
}

// PracticeAct takes an action the session's surface sent (an A2UI v1.0 action message) and answers where the session
// is now; the feedback on an answer is written in the background.
func (s *CvService) PracticeAct(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, message a2ui.ClientMessage) (*models.PracticeActed, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	switch {
	case message.Version != a2ui.Version:
		return nil, invalid("version", "'version' must be "+a2ui.Version)
	case message.Action == nil:
		return nil, invalid("action", "the message must be an action")
	case message.Action.SurfaceID != a2ui.SurfaceID(id):
		return nil, invalid("surfaceId", "'surfaceId' must be the session's surface")
	case !slices.Contains(practiceActions, message.Action.Name):
		return nil, invalid("name", "'name' must be one of "+strings.Join(practiceActions, ", "))
	}
	name, answer := message.Action.Name, ""
	if name == models.ActionSubmitAnswer {
		text, _ := message.Action.Context["answer"].(string)
		answer = strings.TrimSpace(text)
		if answer == "" || utf8.RuneCountInString(answer) > grounding.MaxPracticeAnswer {
			return nil, invalid("answer", fmt.Sprintf("'answer' is 1 to %d characters", grounding.MaxPracticeAnswer))
		}
	}
	session, err := s.practiceByID(ctx, ident, id)
	if err != nil {
		return nil, err
	}
	if !allowed(name, session.Status) {
		return nil, practiceConflict(fmt.Sprintf("'%s' cannot be taken while the session is %s", name, session.Status))
	}
	if name == models.ActionRetry {
		answer = session.Answers[session.Current].Answer
	}
	moved, err := s.act(ctx, ident, session, name, answer)
	if err != nil {
		return nil, err
	}
	if moved == nil {
		return nil, practiceConflict("the session moved on; load its messages again")
	}
	return &models.PracticeActed{Status: moved.Status, LastSeq: moved.LastSeq}, nil
}

func (s *CvService) act(ctx context.Context, ident identity.IdentityContext, session *models.PracticeSession, name, answer string) (*models.PracticeSession, error) {
	surface := a2ui.SurfaceID(*session.ID)
	answers := slices.Clone(session.Answers)
	switch name {
	case models.ActionSubmitAnswer, models.ActionRetry:
		return s.think(ctx, ident, session, answers, answer)
	case models.ActionSkip:
		answers[session.Current] = models.PracticeTurn{Answer: answers[session.Current].Answer, Verdict: models.VerdictSkipped}
	case models.ActionFinish:
		return s.advance(ctx, ident, session, models.SessionDone, "", len(session.Questions), answers, a2ui.Summary(surface, session.Questions, answers))
	}
	next := session.Current + 1
	if next == len(session.Questions) {
		return s.advance(ctx, ident, session, models.SessionDone, "", next, answers, a2ui.Summary(surface, session.Questions, answers))
	}
	on := *session
	on.Current = next
	return s.advance(ctx, ident, session, models.SessionAsking, "", next, answers, a2ui.Question(surface, asked(&on)))
}

// think shows the answer as being read and writes its feedback in the background.
func (s *CvService) think(ctx context.Context, ident identity.IdentityContext, session *models.PracticeSession, answers []models.PracticeTurn,
	answer string) (*models.PracticeSession, error) {
	job, _, err := s.sources.Job(ctx, session.JobID)
	if err != nil {
		return nil, err
	}
	profile, _, err := s.sources.Profile(ctx)
	if err != nil {
		return nil, err
	}
	key := practiceKey(ident, *session.ID)
	if !s.startAsking(key) {
		return nil, practiceConflict("the answer is already being read")
	}
	answers[session.Current] = models.PracticeTurn{Answer: answer}
	surface, current := a2ui.SurfaceID(*session.ID), asked(session)
	thinking, err := s.advance(ctx, ident, session, models.SessionThinking, "", session.Current, answers, a2ui.Thinking(surface, current, answer))
	if err != nil || thinking == nil {
		s.forget(key)
		return thinking, err
	}
	source := models.PracticeSource{Job: job, Profile: profile, Language: session.Language, Round: session.Round, Question: current.Question, Answer: answer}
	go func() { // #nosec G118 -- the work outlives the request on purpose; background() gives it its own deadline
		defer s.doneAsking(key)
		ctx, cancel := background(ident, PracticeTimeout)
		defer cancel()
		kept := identity.WithContext(context.Background(), ident)
		outcome := models.PracticeOutcome{Reason: models.ClaudeFailed}
		switch err := s.practiceSources(ctx, ident, session.JobID, &source); {
		case s.practiceWriter == nil:
			outcome.Reason = models.RulesOff
		case err == nil:
			outcome = s.practiceWriter.Practice(ctx, source)
		default:
			slog.Warn("practice sources not read", "session_id", *session.ID, "error", err)
		}
		finished := slices.Clone(answers)
		var messages []json.RawMessage
		status, reason := models.SessionFailed, outcome.Reason
		if outcome.Feedback != nil {
			status, reason = models.SessionFeedback, ""
			finished[session.Current] = models.PracticeTurn{Answer: answer, Verdict: outcome.Feedback.Verdict, Feedback: outcome.Feedback}
			messages = a2ui.Feedback(surface, current, answer, *outcome.Feedback)
		} else {
			messages = a2ui.Failed(surface, current, answer, reason)
		}
		if _, err := s.advance(kept, ident, thinking, status, reason, thinking.Current, finished, messages); err != nil {
			slog.Warn("practice feedback not kept", "session_id", *session.ID, "error", err)
		}
	}()
	return thinking, nil
}

// practiceSources fills the latest ready CV for the job, the story bank and the refused claims.
func (s *CvService) practiceSources(ctx context.Context, ident identity.IdentityContext, jobID uuid.UUID, source *models.PracticeSource) error {
	cv, err := s.latestReadyCv(ctx, ident, jobID, source.Language)
	if err != nil {
		return err
	}
	source.CV = cv
	if source.Refused, err = s.refusedTexts(ctx, ident); err != nil {
		return err
	}
	if s.stories == nil {
		return nil
	}
	bank, err := s.stories.StoryBank(ctx, ident, source.Language)
	if err == nil && bank != nil {
		source.Bank = bank.Stories
	}
	return err
}
