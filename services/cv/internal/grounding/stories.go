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

// StoriesSystem is the system prompt of the story bank.
//
//go:embed prompts/stories-system.md
var StoriesSystem string

//go:embed prompts/stories.schema.json
var storiesSchema []byte

// StoriesSchema is the bank's JSON schema on one line.
func StoriesSchema() string { return compact(storiesSchema) }

// Limits of a story bank: how many stories it holds once written.
const (
	MinBankStories = 5
	MaxBankStories = 10
)

// StoryTopics are the kinds of question a story can answer.
var StoryTopics = []string{"leadership", "teamwork", "conflict", "failure", "pressure", "ownership", "delivery", "problem_solving",
	"learning", "communication"}

// StoryAnswer is a STAR story of the bank as Claude writes it.
type StoryAnswer struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Entry      string     `json:"entry"`
	Topics     []string   `json:"topics"`
	Situation  []Sentence `json:"situation"`
	Task       []Sentence `json:"task"`
	Action     []Sentence `json:"action"`
	Result     []Sentence `json:"result"`
	Reflection []Sentence `json:"reflection"`
}

// StoriesAnswer is Claude's answer for the bank (prompts/stories.schema.json).
type StoriesAnswer struct {
	Stories []StoryAnswer `json:"stories"`
}

// ParseStories reads Claude's answer for the bank.
func ParseStories(raw json.RawMessage) (StoriesAnswer, error) {
	var answer StoriesAnswer
	err := json.Unmarshal(raw, &answer)
	return answer, err
}

type keptStoryMessage struct {
	Title  string   `json:"title"`
	Entry  string   `json:"entry"`
	Topics []string `json:"topics"`
}

type storiesMessage struct {
	Language string             `json:"language"`
	Write    int                `json:"write"`
	Roles    []Entry            `json:"roles"`
	Projects []Entry            `json:"projects"`
	Facts    []Fact             `json:"facts"`
	Kept     []keptStoryMessage `json:"kept"`
	Refused  []string           `json:"refused,omitempty"`
}

// StoriesToWrite is how many stories a bank asks Claude for beside the kept ones: up to MaxBankStories in all.
func StoriesToWrite(kept int) int { return max(MaxBankStories-kept, 0) }

// StoriesPrompt is the bank's message: the numbered facts of the person, the stories they edited, which are kept, and
// how many to write.
func (c Catalogue) StoriesPrompt(kept []models.Story) string {
	message := storiesMessage{Language: cvdoc.LanguageOf(c.Language), Write: StoriesToWrite(len(kept)), Roles: nonEmpty(c.Roles),
		Projects: nonEmpty(c.Projects), Facts: c.FactList(), Kept: []keptStoryMessage{}, Refused: c.Refused}
	for _, story := range kept {
		message.Kept = append(message.Kept, keptStoryMessage{Title: story.Title, Entry: c.entryByRef(story.About).ID, Topics: nonNil(story.Topics)})
	}
	raw, err := json.Marshal(message)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func (c Catalogue) entryByRef(ref string) Entry {
	for _, entry := range append(slices.Clone(c.Roles), c.Projects...) {
		if ref != "" && entry.Ref == ref {
			return entry
		}
	}
	return Entry{}
}

// bankStory checks one story of the bank: it comes from one role or project, every sentence passes CheckStory with
// that entry as its owner, and the story is dropped whole when a part is left empty or over its limit, or its title
// fails.
func (c Catalogue) bankStory(written StoryAnswer, entries map[string]Entry, refuse func(string)) (models.Story, bool) {
	where := "story " + written.ID
	entry, ok := entries[strings.TrimSpace(written.Entry)]
	if !ok {
		refuse(where + ": comes from no known role or project " + written.Entry)
		return models.Story{}, false
	}
	story := models.Story{Owner: entry.ID, About: entry.Ref, From: entry.Title, Status: models.StoryOK, Topics: []string{}, Facts: []string{},
		Sources: map[string]string{}}
	part := func(name string, sentences []Sentence) (string, bool) {
		kept := []string{}
		for i, sentence := range sentences {
			sentence.Text = plain(sentence.Text)
			if reason := c.CheckStory(sentence, entry.ID); reason != "" {
				refuse(fmt.Sprintf("%s %s sentence %d: %s", where, name, i+1, reason))
				continue
			}
			kept = append(kept, sentence.Text)
			for _, id := range sentence.Facts {
				if !slices.Contains(story.Facts, id) {
					story.Facts = append(story.Facts, id)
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
	for _, p := range []struct {
		name      string
		sentences []Sentence
		into      *string
	}{{"situation", written.Situation, &story.Situation}, {"task", written.Task, &story.Task}, {"action", written.Action, &story.Action},
		{"result", written.Result, &story.Result}, {"reflection", written.Reflection, &story.Reflection}} {
		if *p.into, ok = part(p.name, p.sentences); !ok {
			return models.Story{}, false
		}
	}
	story.Title = plain(written.Title)
	if utf8.RuneCountInString(story.Title) > MaxStoryTitle {
		refuse(fmt.Sprintf("%s: title over %d characters", where, MaxStoryTitle))
		return models.Story{}, false
	}
	if reason := c.CheckStory(Sentence{Text: story.Title, Facts: story.Facts}, entry.ID); reason != "" {
		refuse(where + " title: " + reason)
		return models.Story{}, false
	}
	for _, topic := range written.Topics {
		if topic = strings.TrimSpace(topic); slices.Contains(StoryTopics, topic) && !slices.Contains(story.Topics, topic) {
			story.Topics = append(story.Topics, topic)
		}
	}
	for _, id := range story.Facts {
		story.Sources[id] = c.Facts[id].Text
	}
	return story, true
}

// AssembleStories builds the bank's new stories from Claude's answer: those that pass the checks, at most limit. It
// returns them and why each was left out.
func (c Catalogue) AssembleStories(answer StoriesAnswer, limit int) ([]models.Story, []string) {
	refusals := []string{}
	refuse := func(reason string) { refusals = append(refusals, reason) }
	entries := map[string]Entry{}
	for _, entry := range append(slices.Clone(c.Roles), c.Projects...) {
		entries[entry.ID] = entry
	}
	stories, titles := []models.Story{}, []string{}
	for _, written := range answer.Stories {
		if len(stories) == limit {
			refuse(fmt.Sprintf("story %s: over %d stories", written.ID, limit))
			continue
		}
		story, ok := c.bankStory(written, entries, refuse)
		if !ok {
			continue
		}
		if slices.Contains(titles, strings.ToLower(story.Title)) {
			refuse("story " + written.ID + ": its title is used twice")
			continue
		}
		titles = append(titles, strings.ToLower(story.Title))
		stories = append(stories, story)
	}
	return stories, refusals
}

// HoldStory is a story of the bank as the current profile holds it: its entry and fact ids renumbered to the
// catalogue's. A story the person did not edit holds only while its entry is still there, each fact it cites still
// says the same about it, and none of its sentences is a claim the person refused; ok is false for one that does not.
// A story the person edited is their own words and always holds.
func (c Catalogue) HoldStory(story models.Story) (models.Story, bool) {
	story = story.NonNil()
	entry := c.entryByRef(story.About)
	edited := story.EditedAt != nil
	if entry.ID == "" && !edited {
		return story, false
	}
	held := story
	held.Owner, held.Facts, held.Sources = entry.ID, []string{}, map[string]string{}
	for _, id := range story.Facts {
		text, ok := story.Sources[id]
		found := ""
		for _, factID := range c.Order {
			if fact := c.Facts[factID]; ok && entry.ID != "" && fact.Owner == entry.ID && fact.Text == text {
				found = factID
				break
			}
		}
		if found == "" {
			if edited {
				continue
			}
			return story, false
		}
		held.Facts = append(held.Facts, found)
		held.Sources[found] = text
	}
	if !edited && slices.ContainsFunc([]string{story.Title, story.Situation, story.Task, story.Action, story.Result, story.Reflection}, c.holdsRefused) {
		return story, false
	}
	return held, true
}
