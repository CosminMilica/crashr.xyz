package grounding

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"cv/internal/cvdoc"
	"cv/internal/models"
)

// InterviewSystem is the system prompt of the interview prep.
//
//go:embed prompts/interview-system.md
var InterviewSystem string

func init() {
	InterviewSystem = strings.Replace(InterviewSystem, "{{letter_cliches}}", cvdoc.Quoted(cvdoc.LetterCliches), 1)
}

//go:embed prompts/interview.schema.json
var interviewSchema []byte

// InterviewSchema is the prep's JSON schema on one line.
func InterviewSchema() string { return compact(interviewSchema) }

// Limits of an interview prep, in characters and items; what Claude writes past one is refused, and an edit past one
// is invalid.
const (
	MaxQuestionText = 300
	MaxWhy          = 500
	MaxStoryTitle   = 120
	MaxStoryPart    = 1000
	MaxAsk          = 300
	MaxQuestions    = 12
	MaxAsks         = 6
)

// Limits of what an answer and a pitch hold, in sentences.
const (
	MaxAnswer = 5
	MinPitch  = 2
	MaxPitch  = 5
	// MaxEditedSentence is the longest sentence of an answer or a pitch the person writes, MaxEditedAnswer the most
	// sentences of an answer they write.
	MaxEditedSentence = 500
	MaxEditedAnswer   = 8
)

// InterviewQuestion is a likely question as Claude writes it.
type InterviewQuestion struct {
	ID     string     `json:"id"`
	Kind   string     `json:"kind"`
	Source string     `json:"source"`
	Text   string     `json:"text"`
	Why    Sentence   `json:"why"`
	Answer []Sentence `json:"answer"`
	Story  string     `json:"story"`
	Fit    string     `json:"fit"`
	Entry  string     `json:"entry"`
	Hint   string     `json:"hint"`
}

// Unanswered is a likely question the facts cannot answer.
type Unanswered struct {
	Question string `json:"question"`
	Entry    string `json:"entry"`
	Hint     string `json:"hint"`
}

// InterviewAnswer is Claude's answer for the prep (prompts/interview.schema.json).
type InterviewAnswer struct {
	Pitch      []Sentence          `json:"pitch"`
	Questions  []InterviewQuestion `json:"questions"`
	Ask        []Sentence          `json:"ask"`
	Unanswered []Unanswered        `json:"unanswered"`
}

// ParseInterview reads Claude's answer for the prep.
func ParseInterview(raw json.RawMessage) (InterviewAnswer, error) {
	var answer InterviewAnswer
	err := json.Unmarshal(raw, &answer)
	return answer, err
}

// Prep is what a prep is written for besides the catalogue: the round and the bank's stories offered to it, which
// Claude knows as b1, b2… in this order.
type Prep struct {
	Round string
	Bank  []models.Story
}

// bankID is the id Claude knows the bank's i-th story by.
func bankID(i int) string { return fmt.Sprintf("b%d", i+1) }

// HasPitch reports whether a prep for round holds a pitch.
func HasPitch(round string) bool { return round == models.RoundHR || round == models.RoundFinal }

type promptStory struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Entry      string   `json:"entry"`
	Topics     []string `json:"topics"`
	Situation  string   `json:"situation"`
	Task       string   `json:"task"`
	Action     string   `json:"action"`
	Result     string   `json:"result"`
	Reflection string   `json:"reflection"`
}

type interviewMessage struct {
	Language string             `json:"language"`
	Round    string             `json:"round"`
	Analysis *Analysis          `json:"analysis,omitempty"`
	Job      letterJob          `json:"job"`
	CV       *models.CvDocument `json:"cv"`
	Roles    []Entry            `json:"roles"`
	Projects []Entry            `json:"projects"`
	Facts    []Fact             `json:"facts"`
	Bank     []promptStory      `json:"bank"`
	Refused  []string           `json:"refused,omitempty"`
}

// InterviewPrompt is the prep's message: the round, the job's analysis, the job, the CV the interviewer read (nil
// without one), the numbered facts with the job's and the person's stories.
func (c Catalogue) InterviewPrompt(analysis *Analysis, job cvdoc.Job, cv *models.CvDocument, prep Prep) string {
	message := interviewMessage{Language: cvdoc.LanguageOf(c.Language), Round: prep.Round, Analysis: analysis, CV: cv, Roles: nonEmpty(c.Roles),
		Projects: nonEmpty(c.Projects), Facts: c.FactList(), Bank: []promptStory{}, Refused: c.Refused,
		Job: letterJob{Title: job.Title, Company: job.Company, Matched: nonNil(c.Matched), Related: relatedOrEmpty(c.Related), Missing: nonNil(c.Missing)}}
	for i, story := range prep.Bank {
		message.Bank = append(message.Bank, promptStory{ID: bankID(i), Title: story.Title, Entry: story.Owner, Topics: nonNil(story.Topics),
			Situation: story.Situation, Task: story.Task, Action: story.Action, Result: story.Result, Reflection: story.Reflection})
	}
	raw, err := json.Marshal(message)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

// CheckStory reports why a sentence cannot go in a STAR story from owner, or "" when it can. A story from a role or
// project is checked as that entry's CV bullet (Check with owner); a story about the person as a whole cites only facts
// about the person as a whole.
func (c Catalogue) CheckStory(sentence Sentence, owner string) string {
	if owner != "" {
		return c.Check(sentence, owner)
	}
	for _, id := range sentence.Facts {
		if fact, ok := c.Facts[id]; ok && fact.Owner != "" {
			return "cites " + id + ", which is not about the person as a whole"
		}
	}
	return c.Check(sentence, "")
}

// checkWhy reports why a question's reason cannot be kept: a question from the ad cites a J fact, a usual question for
// the round may cite none; every number in it must be held by a fact it cites, and it claims no missing or related
// requirement and no tool unless a cited fact names it.
func (c Catalogue) checkWhy(why Sentence, fromAd bool) string {
	text := strings.TrimSpace(why.Text)
	switch {
	case text == "":
		return "why: empty"
	case utf8.RuneCountInString(text) > MaxWhy:
		return fmt.Sprintf("why: over %d characters", MaxWhy)
	}
	cited, job := []string{}, false
	for _, id := range why.Facts {
		fact, ok := c.Facts[id]
		if !ok {
			return "why: cites an unknown fact " + id
		}
		job = job || fact.Owner == jobOwner
		cited = append(cited, fact.Text)
	}
	if fromAd && !job {
		return "why: cites no J fact"
	}
	if value := unheld(text, c.Language, heldNumbers(cited)); value != "" {
		return "why: names " + value + ", which no cited fact holds"
	}
	held := strings.Join(cited, " ")
	for _, skill := range c.Missing {
		if cvdoc.NamesSkill(text, skill) && !cvdoc.NamesSkill(held, skill) {
			return "why: claims " + skill + ", which the profile does not show"
		}
	}
	for _, close := range c.Related {
		if cvdoc.NamesSkill(text, close.Skill) && !cvdoc.NamesSkill(held, close.Skill) {
			return "why: names " + close.Skill + ", which the person knows only through " + cvdoc.JoinList(close.Via)
		}
	}
	if tool := c.unknownTool(text, cited); tool != "" {
		return "why: names " + tool + ", which the profile does not show"
	}
	return ""
}

// checkQuestion reports why a likely question cannot be kept, or "".
func (c Catalogue) checkQuestion(question InterviewQuestion) string {
	text := strings.TrimSpace(question.Text)
	switch {
	case !slices.Contains([]string{models.QuestionRole, models.QuestionTechnical, models.QuestionBehavioral, models.QuestionGap}, question.Kind):
		return "unknown kind " + question.Kind
	case question.Source != models.FromAd && question.Source != models.FromRound:
		return "unknown source " + question.Source
	case text == "":
		return "empty"
	case utf8.RuneCountInString(text) > MaxQuestionText:
		return fmt.Sprintf("over %d characters", MaxQuestionText)
	}
	if reason := c.checkWhy(question.Why, question.Source == models.FromAd); reason != "" {
		return reason
	}
	cited := []string{}
	for _, id := range question.Why.Facts {
		cited = append(cited, c.Facts[id].Text)
	}
	if value := unheld(text, c.Language, heldNumbers(cited)); value != "" {
		return "names " + value + ", which no cited fact holds"
	}
	if question.Kind == models.QuestionTechnical {
		if skill := c.unasked(text); skill != "" {
			return "asks about " + skill + ", which the ad does not ask for"
		}
	}
	return ""
}

// unasked is a skill-map tool the text names that the ad neither requires nor names in its own text; "" for none.
func (c Catalogue) unasked(text string) string {
	asked := append(append([]string{}, c.Matched...), c.Missing...)
	for _, close := range c.Related {
		asked = append(asked, close.Skill)
	}
	ad := []string{}
	for _, fact := range c.Facts {
		if fact.Owner == jobOwner {
			ad = append(ad, fact.Text)
		}
	}
	adText := strings.Join(ad, " ")
	for _, tool := range cvdoc.ToolsNotShown(nil) {
		if !cvdoc.NamesSkill(text, tool) || cvdoc.NamesSkill(adText, tool) {
			continue
		}
		if !slices.ContainsFunc(asked, func(skill string) bool { return cvdoc.SameSkill(skill, tool) }) {
			return tool
		}
	}
	return ""
}

// sentences keeps the sentences of an answer or a pitch that pass CheckLetter, at most limit, with the facts they cite.
func (c Catalogue) sentences(where string, written []Sentence, limit int, refuse func(string)) ([]string, []string) {
	kept, facts := []string{}, []string{}
	for i, sentence := range written {
		sentence.Text = plain(sentence.Text)
		if len(kept) == limit {
			refuse(fmt.Sprintf("%s sentence %d: over %d sentences", where, i+1, limit))
			continue
		}
		if reason := c.CheckLetter(sentence); reason != "" {
			refuse(fmt.Sprintf("%s sentence %d: %s", where, i+1, reason))
			continue
		}
		kept = append(kept, sentence.Text)
		for _, id := range sentence.Facts {
			if !slices.Contains(facts, id) {
				facts = append(facts, id)
			}
		}
	}
	return kept, facts
}

// AssembleInterview builds the prep from Claude's answer: the pitch of an hr or final prep, the questions with their
// answers and the bank's story that fits each, the questions to ask, the likely questions without a story as missing
// facts, and the text of every fact cited. It returns the prep and why each item was left out; nothing refused is
// replaced.
func (c Catalogue) AssembleInterview(answer InterviewAnswer, prep Prep) (models.InterviewContent, []string) {
	refusals := []string{}
	refuse := func(reason string) { refusals = append(refusals, reason) }
	entries := map[string]Entry{}
	for _, entry := range append(slices.Clone(c.Roles), c.Projects...) {
		entries[entry.ID] = entry
	}
	ref := func(id string) string { return entries[strings.TrimSpace(id)].Ref }
	content := models.InterviewContent{}.NonNil()
	cited := []string{}
	cite := func(ids []string) {
		for _, id := range ids {
			if !slices.Contains(cited, id) {
				cited = append(cited, id)
			}
		}
	}
	bank := map[string]models.Story{}
	for i, story := range prep.Bank {
		bank[bankID(i)] = story
	}

	if len(answer.Pitch) > 0 {
		pitch, facts := c.sentences("pitch", answer.Pitch, MaxPitch, refuse)
		switch {
		case !HasPitch(prep.Round):
			refuse("pitch: only an hr or final prep holds one")
		case len(pitch) < MinPitch:
			refuse(fmt.Sprintf("pitch: fewer than %d sentences left", MinPitch))
		default:
			content.Pitch = pitch
			cite(facts)
		}
	}

	asked := []string{}
	for i, written := range answer.Questions {
		if i >= MaxQuestions {
			refuse(fmt.Sprintf("question %s: over %d questions", written.ID, MaxQuestions))
			continue
		}
		written.Text, written.Why.Text = plain(written.Text), plain(written.Why.Text)
		if reason := c.checkQuestion(written); reason != "" {
			refuse("question " + written.ID + ": " + reason)
			continue
		}
		question := models.InterviewQuestion{ID: fmt.Sprintf("q%d", len(content.Questions)+1), Kind: written.Kind, Source: written.Source,
			Text: written.Text, Why: written.Why.Text, Fit: models.FitNone, Facts: []string{}}
		for _, id := range written.Why.Facts {
			if !slices.Contains(question.Facts, id) {
				question.Facts = append(question.Facts, id)
			}
		}
		cite(question.Facts)
		var facts []string
		question.Answer, facts = c.sentences("question "+written.ID+" answer", written.Answer, MaxAnswer, refuse)
		cite(facts)
		storyID := strings.TrimSpace(written.Story)
		story, inBank := bank[storyID]
		switch {
		case storyID == "":
		case !inBank:
			refuse("question " + written.ID + ": story " + storyID + " is not in the bank")
		case written.Fit != models.FitStrong && written.Fit != models.FitPartial:
			refuse("question " + written.ID + ": story " + storyID + " fits " + written.Fit)
		default:
			id := story.ID.String()
			question.Story, question.Fit = &id, written.Fit
		}
		if question.Story == nil {
			content.Missing = append(content.Missing, models.InterviewMissing{Question: question.Text, About: ref(written.Entry), Hint: strings.TrimSpace(written.Hint)})
		}
		content.Questions = append(content.Questions, question)
		asked = append(asked, strings.ToLower(question.Text))
	}

	for i, sentence := range answer.Ask {
		where := fmt.Sprintf("ask %d: ", i+1)
		sentence.Text = plain(sentence.Text)
		if i >= MaxAsks {
			refuse(fmt.Sprintf("%sover %d questions to ask", where, MaxAsks))
			continue
		}
		if utf8.RuneCountInString(sentence.Text) > MaxAsk {
			refuse(fmt.Sprintf("%sover %d characters", where, MaxAsk))
			continue
		}
		if !slices.ContainsFunc(sentence.Facts, func(id string) bool { return c.Facts[id].Owner == jobOwner }) {
			refuse(where + "cites no J fact")
			continue
		}
		if reason := c.CheckLetter(sentence); reason != "" {
			refuse(where + reason)
			continue
		}
		content.Ask = append(content.Ask, sentence.Text)
		cite(sentence.Facts)
	}

	for _, item := range answer.Unanswered {
		question := plain(item.Question)
		if question == "" || utf8.RuneCountInString(question) > MaxQuestionText || slices.Contains(asked, strings.ToLower(question)) {
			continue
		}
		asked = append(asked, strings.ToLower(question))
		content.Missing = append(content.Missing, models.InterviewMissing{Question: question, About: ref(item.Entry), Hint: strings.TrimSpace(item.Hint)})
	}

	for _, id := range cited {
		content.Sources[id] = c.Facts[id].Text
	}
	return content, refusals
}
