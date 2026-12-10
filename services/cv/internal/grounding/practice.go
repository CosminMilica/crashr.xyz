package grounding

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"cv/internal/cvdoc"
	"cv/internal/models"
)

// PracticeSystem is the system prompt of the feedback on a practice answer.
//
//go:embed prompts/practice-system.md
var PracticeSystem string

func init() {
	PracticeSystem = strings.Replace(PracticeSystem, "{{letter_cliches}}", cvdoc.Quoted(cvdoc.LetterCliches), 1)
}

//go:embed prompts/practice.schema.json
var practiceSchema []byte

// PracticeSchema is the feedback's JSON schema on one line.
func PracticeSchema() string { return compact(practiceSchema) }

// Limits of a practice session and its feedback, in items and characters.
const (
	MaxPracticeQuestions = 8
	MaxPracticeAnswer    = 3000
	MaxNotes             = 3
	MaxNote              = 300
	MaxStronger          = 5
)

// PracticeAnswer is Claude's feedback on an answer (prompts/practice.schema.json).
type PracticeAnswer struct {
	Verdict  string     `json:"verdict"`
	Landed   []Sentence `json:"landed"`
	Sharpen  []Sentence `json:"sharpen"`
	Stronger []Sentence `json:"stronger"`
}

// ParsePractice reads Claude's feedback on an answer.
func ParsePractice(raw json.RawMessage) (PracticeAnswer, error) {
	var answer PracticeAnswer
	err := json.Unmarshal(raw, &answer)
	return answer, err
}

type practiceMessage struct {
	Language string                  `json:"language"`
	Round    string                  `json:"round"`
	Analysis *Analysis               `json:"analysis,omitempty"`
	Job      letterJob               `json:"job"`
	CV       *models.CvDocument      `json:"cv"`
	Roles    []Entry                 `json:"roles"`
	Projects []Entry                 `json:"projects"`
	Facts    []Fact                  `json:"facts"`
	Bank     []promptStory           `json:"bank"`
	Refused  []string                `json:"refused,omitempty"`
	Question models.PracticeQuestion `json:"question"`
	Answer   string                  `json:"answer"`
}

// PracticePrompt is the feedback's message: the round, the job's analysis, the job, the CV the interviewer read (nil
// without one), the numbered facts, the bank's stories, the question and the person's answer.
func (c Catalogue) PracticePrompt(analysis *Analysis, job cvdoc.Job, cv *models.CvDocument, round string, bank []models.Story,
	question models.PracticeQuestion, answer string) string {
	message := practiceMessage{Language: cvdoc.LanguageOf(c.Language), Round: round, Analysis: analysis, CV: cv, Roles: nonEmpty(c.Roles),
		Projects: nonEmpty(c.Projects), Facts: c.FactList(), Bank: []promptStory{}, Refused: c.Refused, Question: question, Answer: answer,
		Job: letterJob{Title: job.Title, Company: job.Company, Matched: nonNil(c.Matched), Related: relatedOrEmpty(c.Related), Missing: nonNil(c.Missing)}}
	for i, story := range bank {
		message.Bank = append(message.Bank, promptStory{ID: bankID(i), Title: story.Title, Entry: story.Owner, Topics: nonNil(story.Topics),
			Situation: story.Situation, Task: story.Task, Action: story.Action, Result: story.Result, Reflection: story.Reflection})
	}
	raw, err := json.Marshal(message)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

var errNoStronger = errors.New("every sentence of the stronger answer was refused")

// checkNote reports why a sentence of what landed or what to sharpen cannot be kept, or "": at most MaxNote
// characters, no refused claim, and every number held by the answer or a fact it cites.
func (c Catalogue) checkNote(note Sentence, answer string) string {
	text := note.Text
	switch {
	case text == "":
		return "empty"
	case utf8.RuneCountInString(text) > MaxNote:
		return fmt.Sprintf("over %d characters", MaxNote)
	case c.isRefused(text) || c.holdsRefused(text):
		return refusedReason
	}
	held := []string{answer}
	for _, id := range note.Facts {
		fact, ok := c.Facts[id]
		if !ok {
			return "cites an unknown fact " + id
		}
		held = append(held, fact.Text)
	}
	if value := unheld(text, c.Language, heldNumbers(held)); value != "" {
		return "names " + value + ", which neither the answer nor a cited fact holds"
	}
	return ""
}

func (c Catalogue) notes(where string, written []Sentence, answer string, refuse func(string)) []string {
	kept := []string{}
	for i, note := range written {
		note.Text = plain(note.Text)
		if len(kept) == MaxNotes {
			refuse(fmt.Sprintf("%s sentence %d: over %d sentences", where, i+1, MaxNotes))
			continue
		}
		if reason := c.checkNote(note, answer); reason != "" {
			refuse(fmt.Sprintf("%s sentence %d: %s", where, i+1, reason))
			continue
		}
		kept = append(kept, note.Text)
	}
	return kept
}

// AssemblePractice checks Claude's feedback on the person's answer: the verdict, what landed and what to sharpen, and
// the stronger answer, whose every sentence passes CheckLetter as a prep's answer does. It returns the feedback and
// why each sentence was left out, or an error when the verdict is unknown or no sentence of the stronger answer is
// left.
func (c Catalogue) AssemblePractice(written PracticeAnswer, answer string) (models.PracticeFeedback, []string, error) {
	refusals := []string{}
	refuse := func(reason string) { refusals = append(refusals, reason) }
	switch written.Verdict {
	case models.VerdictStrong, models.VerdictSolid, models.VerdictGap:
	default:
		return models.PracticeFeedback{}, refusals, fmt.Errorf("unknown verdict %q", written.Verdict)
	}
	feedback := models.PracticeFeedback{Verdict: written.Verdict, Landed: c.notes("landed", written.Landed, answer, refuse),
		Sharpen: c.notes("sharpen", written.Sharpen, answer, refuse)}
	feedback.Stronger, _ = c.sentences("stronger", written.Stronger, MaxStronger, refuse)
	if len(feedback.Stronger) == 0 {
		return feedback, refusals, errNoStronger
	}
	return feedback, refusals, nil
}
