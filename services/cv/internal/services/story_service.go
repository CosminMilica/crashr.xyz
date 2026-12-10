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
)

// StoriesTimeout is the longest writing one story bank may take: two attempts, each up to Claude's 3-minute deadline,
// plus a margin. A bank left writing longer by a service that stopped is failed.
const StoriesTimeout = 7 * time.Minute

// MaxClaim is the longest sentence a person can refuse, in characters.
const MaxClaim = 1000

// bankPoll is how often a prep waiting for the bank another request writes looks again.
var bankPoll = 250 * time.Millisecond

// WithStories lets the service keep each person's story bank and the claims they refused.
func (s *CvService) WithStories(stories repositories.Stories, claims repositories.RefusedClaims) *CvService {
	s.stories, s.claims = stories, claims
	if s.asking == nil {
		s.asking = map[string]bool{}
	}
	return s
}

func storiesKey(ident identity.IdentityContext, language string) string {
	return "stories/" + ident.TenantID.String() + "/" + language
}

func noBank(language, status, reason string, until *time.Time) *models.StoryBank {
	return &models.StoryBank{Language: language, Status: status, Reason: reason, LimitUntil: until, Stories: []models.Story{}}
}

// Stories is the person's story bank in language: none until asked for, writing, ready or failed, with its stories.
func (s *CvService) Stories(ctx context.Context, ident identity.IdentityContext, language string) (*models.StoryBank, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	language, err := interviewLanguage(language)
	if err != nil {
		return nil, err
	}
	if s.stories == nil {
		return noBank(language, models.InterviewNone, "", nil), nil
	}
	bank, err := s.stories.StoryBank(ctx, ident, language)
	if err != nil || bank == nil {
		return noBank(language, models.InterviewNone, "", nil), err
	}
	if bank.Status == models.InterviewWriting && !s.isAsking(storiesKey(ident, language)) && bank.UpdatedAt != nil &&
		time.Since(*bank.UpdatedAt) > StoriesTimeout {
		bank.Status, bank.Reason = models.InterviewFailed, models.ClaudeFailed
	}
	return bank, nil
}

// WriteStories starts writing the person's story bank in the background and answers writing; the bank already being
// written when there is one. The stories the person edited are kept, the others replaced. Without Claude it answers
// failed, with the reason.
func (s *CvService) WriteStories(ctx context.Context, ident identity.IdentityContext, request models.StoryRequest) (*models.StoryBank, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	language, err := interviewLanguage(request.Language)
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
	if s.stories == nil || s.claims == nil || s.interviewWriter == nil {
		return noBank(language, models.InterviewFailed, models.RulesOff, nil), nil
	}
	switch status := s.interviewWriter.Status(); status.State {
	case models.RulesOff, models.NoToken, models.UsageLimit:
		return noBank(language, models.InterviewFailed, status.State, status.LimitUntil), nil
	}
	key := storiesKey(ident, language)
	if !s.startAsking(key) {
		return s.Stories(ctx, ident, language)
	}
	source := models.StorySource{Profile: profile, Language: language}
	bank, err := s.stories.StartStoryBank(ctx, ident, language)
	if err == nil {
		source.Refused, err = s.refusedTexts(ctx, ident)
	}
	if err != nil {
		s.doneAsking(key)
		return nil, err
	}
	for _, story := range bank.Stories {
		if story.EditedAt != nil {
			source.Kept = append(source.Kept, story)
		}
	}
	go func() {
		ctx, cancel := background(ident, StoriesTimeout)
		defer cancel()
		s.writeBank(ctx, ident, key, source)
	}()
	return bank, nil
}

// writeBank writes the bank of a person whose bank is marked writing, keeps how it ended and lets key go.
func (s *CvService) writeBank(ctx context.Context, ident identity.IdentityContext, key string, source models.StorySource) {
	defer s.doneAsking(key)
	bank := s.interviewWriter.Stories(ctx, source)
	if err := s.stories.FinishStoryBank(identity.WithContext(context.Background(), ident), ident, bank); err != nil {
		slog.Warn("story bank not kept", "language", source.Language, "error", err)
	}
}

// EditStory keeps the person's wording of one of their stories; it is not checked again and is kept when the bank is
// written again.
func (s *CvService) EditStory(ctx context.Context, ident identity.IdentityContext, id uuid.UUID, edit models.StoryEdit) (*models.Story, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	parts := []*string{&edit.Situation, &edit.Task, &edit.Action, &edit.Result}
	edit.Title, edit.Reflection = strings.TrimSpace(edit.Title), strings.TrimSpace(edit.Reflection)
	bad := edit.Title == "" || utf8.RuneCountInString(edit.Title) > grounding.MaxStoryTitle || utf8.RuneCountInString(edit.Reflection) > grounding.MaxStoryPart
	for _, part := range parts {
		*part = strings.TrimSpace(*part)
		bad = bad || *part == "" || utf8.RuneCountInString(*part) > grounding.MaxStoryPart
	}
	if bad {
		return nil, invalid("story", fmt.Sprintf("a story has a title of 1 to %d characters, a situation, task, action and result of 1 to %d and a reflection of at most %d",
			grounding.MaxStoryTitle, grounding.MaxStoryPart, grounding.MaxStoryPart))
	}
	var story *models.Story
	if s.stories != nil {
		var err error
		if story, err = s.stories.EditStory(ctx, ident, id, edit); err != nil {
			return nil, err
		}
	}
	if story == nil {
		return nil, apperrors.NewNotFound("Story", id.String())
	}
	return story, nil
}

// DeleteStory removes one of the person's stories.
func (s *CvService) DeleteStory(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	removed := false
	if s.stories != nil {
		var err error
		if removed, err = s.stories.DeleteStory(ctx, ident, id); err != nil {
			return err
		}
	}
	if !removed {
		return apperrors.NewNotFound("Story", id.String())
	}
	return nil
}

func (s *CvService) refusedTexts(ctx context.Context, ident identity.IdentityContext) ([]string, error) {
	claims, err := s.RefusedClaims(ctx, ident)
	texts := []string{}
	for _, claim := range claims {
		texts = append(texts, claim.Text)
	}
	return texts, err
}

// RefusedClaims are the sentences the person refused, oldest first.
func (s *CvService) RefusedClaims(ctx context.Context, ident identity.IdentityContext) ([]models.RefusedClaim, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	if s.claims == nil {
		return []models.RefusedClaim{}, nil
	}
	return s.claims.RefusedClaims(ctx, ident)
}

// RefuseClaim keeps a sentence the person cannot defend, so it is never written for them again, and removes it from
// the pitch and the answers of the ready prep the request names.
func (s *CvService) RefuseClaim(ctx context.Context, ident identity.IdentityContext, request models.RefuseRequest) (*models.RefusedClaim, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	text := strings.Join(strings.Fields(request.Text), " ")
	if grounding.Fold(text) == "" || utf8.RuneCountInString(text) > MaxClaim {
		return nil, invalid("text", fmt.Sprintf("'text' is a sentence of 1 to %d characters", MaxClaim))
	}
	if s.claims == nil {
		return nil, apperrors.New(apperrors.ConstraintViolation, "refused claims are not kept")
	}
	var prep *models.InterviewPrep
	if request.InterviewPrepID != nil {
		var err error
		if prep, err = s.interviewByID(ctx, ident, *request.InterviewPrepID); err != nil {
			return nil, err
		}
		if prep.Status != models.InterviewReady {
			return nil, notReady()
		}
	}
	claim, err := s.claims.RefuseClaim(ctx, ident, text)
	if err != nil || prep == nil {
		return claim, err
	}
	content, removed := withoutClaim(prep.Show().InterviewContent, text)
	if removed {
		if _, err := s.interviews.EditInterview(ctx, ident, *prep.ID, content); err != nil {
			return nil, err
		}
	}
	return claim, nil
}

// withoutClaim is the content without each sentence of its pitch and answers that is claim, and whether it held one.
func withoutClaim(content models.InterviewContent, claim string) (models.InterviewContent, bool) {
	folded, removed := grounding.Fold(claim), false
	keep := func(sentences []string) []string {
		kept := []string{}
		for _, sentence := range sentences {
			if grounding.Fold(sentence) == folded {
				removed = true
				continue
			}
			kept = append(kept, sentence)
		}
		return kept
	}
	content.Pitch = keep(content.Pitch)
	content.Questions = slices.Clone(content.Questions)
	for i := range content.Questions {
		content.Questions[i].Answer = keep(content.Questions[i].Answer)
	}
	return content, removed
}

// DeleteRefusedClaim takes a refusal back: the sentence may be written again.
func (s *CvService) DeleteRefusedClaim(ctx context.Context, ident identity.IdentityContext, id uuid.UUID) error {
	if err := requireSubject(ident); err != nil {
		return err
	}
	removed := false
	if s.claims != nil {
		var err error
		if removed, err = s.claims.DeleteRefusedClaim(ctx, ident, id); err != nil {
			return err
		}
	}
	if !removed {
		return apperrors.NewNotFound("Refused claim", id.String())
	}
	return nil
}
