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
	MaxStories      = 6
	MaxAsks         = 6
)

// InterviewQuestion is a likely question as Claude writes it.
type InterviewQuestion struct {
	ID    string   `json:"id"`
	Kind  string   `json:"kind"`
	Text  string   `json:"text"`
	Why   Sentence `json:"why"`
	Story string   `json:"story"`
	Entry string   `json:"entry"`
	Hint  string   `json:"hint"`
}

// InterviewStory is a STAR story as Claude writes it.
type InterviewStory struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Entry     string     `json:"entry"`
	Situation []Sentence `json:"situation"`
	Task      []Sentence `json:"task"`
	Action    []Sentence `json:"action"`
	Result    []Sentence `json:"result"`
}

// Unanswered is a likely question the facts cannot answer.
type Unanswered struct {
	Question string `json:"question"`
	Entry    string `json:"entry"`
	Hint     string `json:"hint"`
}

// InterviewAnswer is Claude's answer for the prep (prompts/interview.schema.json).
type InterviewAnswer struct {
	Questions  []InterviewQuestion `json:"questions"`
	Stories    []InterviewStory    `json:"stories"`
	Ask        []Sentence          `json:"ask"`
	Unanswered []Unanswered        `json:"unanswered"`
}

// ParseInterview reads Claude's answer for the prep.
func ParseInterview(raw json.RawMessage) (InterviewAnswer, error) {
	var answer InterviewAnswer
	err := json.Unmarshal(raw, &answer)
	return answer, err
}

type interviewMessage struct {
	Language string             `json:"language"`
	Analysis *Analysis          `json:"analysis,omitempty"`
	Job      letterJob          `json:"job"`
	CV       *models.CvDocument `json:"cv"`
	Roles    []Entry            `json:"roles"`
	Projects []Entry            `json:"projects"`
	Facts    []Fact             `json:"facts"`
}

// InterviewPrompt is the prep's message: the job's analysis, the job, the CV the interviewer read (nil without one)
// and the numbered facts with the job's.
func (c Catalogue) InterviewPrompt(analysis *Analysis, job cvdoc.Job, cv *models.CvDocument) string {
	message := interviewMessage{Language: cvdoc.LanguageOf(c.Language), Analysis: analysis, CV: cv, Roles: nonEmpty(c.Roles),
		Projects: nonEmpty(c.Projects), Facts: c.FactList(),
		Job: letterJob{Title: job.Title, Company: job.Company, Matched: nonNil(c.Matched), Related: relatedOrEmpty(c.Related), Missing: nonNil(c.Missing)}}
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

// checkWhy reports why a question's reason cannot be kept: it must cite a J fact, every number in it must be held by
// a fact it cites, and it claims no missing or related requirement and no tool unless a cited fact names it.
func (c Catalogue) checkWhy(why Sentence) string {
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
	if !job {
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
	case text == "":
		return "empty"
	case utf8.RuneCountInString(text) > MaxQuestionText:
		return fmt.Sprintf("over %d characters", MaxQuestionText)
	}
	if reason := c.checkWhy(question.Why); reason != "" {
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

// keptStory is a story that passed the checks, or why it did not.
type keptStory struct {
	story models.InterviewStory
	about string
	ok    bool
}

// story checks one STAR story: every sentence through CheckStory, and the story dropped whole when a part is left
// empty or over its limit, or its title fails.
func (c Catalogue) story(written InterviewStory, entries map[string]Entry, refuse func(string)) keptStory {
	where := "story " + written.ID
	owner, about, from := "", "", ""
	if id := strings.TrimSpace(written.Entry); id != "" {
		entry, ok := entries[id]
		if !ok {
			refuse(where + ": comes from an unknown entry " + id)
			return keptStory{}
		}
		owner, about, from = entry.ID, entry.Ref, entry.Title
	}
	dropped := keptStory{about: about}
	facts := []string{}
	part := func(name string, sentences []Sentence) (string, bool) {
		kept := []string{}
		for i, sentence := range sentences {
			sentence.Text = plain(sentence.Text)
			if reason := c.CheckStory(sentence, owner); reason != "" {
				refuse(fmt.Sprintf("%s %s sentence %d: %s", where, name, i+1, reason))
				continue
			}
			kept = append(kept, sentence.Text)
			for _, id := range sentence.Facts {
				if !slices.Contains(facts, id) {
					facts = append(facts, id)
				}
			}
		}
		text := strings.Join(kept, " ")
		switch {
		case text == "":
			refuse(where + ": " + name + " is empty after the checks")
			return "", false
		case utf8.RuneCountInString(text) > MaxStoryPart:
			refuse(fmt.Sprintf("%s: %s over %d characters", where, name, MaxStoryPart))
			return "", false
		}
		return text, true
	}
	story := models.InterviewStory{From: from, About: about}
	var ok bool
	for _, p := range []struct {
		name      string
		sentences []Sentence
		into      *string
	}{{"situation", written.Situation, &story.Situation}, {"task", written.Task, &story.Task},
		{"action", written.Action, &story.Action}, {"result", written.Result, &story.Result}} {
		if *p.into, ok = part(p.name, p.sentences); !ok {
			return dropped
		}
	}
	story.Title = plain(written.Title)
	if utf8.RuneCountInString(story.Title) > MaxStoryTitle {
		refuse(fmt.Sprintf("%s: title over %d characters", where, MaxStoryTitle))
		return dropped
	}
	if reason := c.CheckStory(Sentence{Text: story.Title, Facts: facts}, owner); reason != "" {
		refuse(where + " title: " + reason)
		return dropped
	}
	story.Facts = facts
	return keptStory{story: story, about: about, ok: true}
}

// AssembleInterview builds the prep from Claude's answer: the questions, stories and questions to ask that pass the
// checks, the likely questions without a story as missing facts, and the text of every fact cited. It returns the
// prep and why each item was left out; nothing refused is replaced.
func (c Catalogue) AssembleInterview(answer InterviewAnswer) (models.InterviewContent, []string) {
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

	stories, dropped := map[string]string{}, map[string]string{}
	for i, written := range answer.Stories {
		id := strings.TrimSpace(written.ID)
		_, used := stories[id]
		if _, lost := dropped[id]; used || lost {
			refuse("story " + id + ": its id is used twice")
			continue
		}
		if i >= MaxStories {
			refuse(fmt.Sprintf("story %s: over %d stories", id, MaxStories))
			continue
		}
		kept := c.story(written, entries, refuse)
		if !kept.ok {
			dropped[id] = kept.about
			continue
		}
		kept.story.ID = fmt.Sprintf("s%d", len(content.Stories)+1)
		stories[id] = kept.story.ID
		content.Stories = append(content.Stories, kept.story)
		cite(kept.story.Facts)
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
		question := models.InterviewQuestion{ID: fmt.Sprintf("q%d", len(content.Questions)+1), Kind: written.Kind, Text: written.Text,
			Why: written.Why.Text, Facts: []string{}}
		for _, id := range written.Why.Facts {
			if !slices.Contains(question.Facts, id) {
				question.Facts = append(question.Facts, id)
			}
		}
		cite(question.Facts)
		storyID := strings.TrimSpace(written.Story)
		if kept, ok := stories[storyID]; ok && storyID != "" {
			question.Story = &kept
		} else {
			about := ref(written.Entry)
			if lost, ok := dropped[storyID]; ok && lost != "" {
				about = lost
			}
			content.Missing = append(content.Missing, models.InterviewMissing{Question: question.Text, About: about, Hint: strings.TrimSpace(written.Hint)})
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
