package pipeline

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"cv/internal/claude"
	"cv/internal/cvdoc"
	"cv/internal/grounding"
	"cv/internal/models"
	"cv/internal/style"
)

// RepairRounds is how many times failing sentences go back to Claude before a refused one is left out.
const RepairRounds = 2

//go:embed prompts/repair.md
var repairSystem string

//go:embed prompts/review.md
var reviewSystem string

//go:embed prompts/repair.schema.json
var repairSchema []byte

//go:embed prompts/review.schema.json
var reviewSchema []byte

// FirstPerson is the rule for "I", "my" or "we" in an English sentence.
const FirstPerson = "first-person"

// NoResult is the rule for a bullet with no number when a fact it rests on holds its result.
const NoResult = "no-result"

var firstPerson = regexp.MustCompile(`(^|[^\pL])(I|[Mm]y|[Ww]e|[Oo]ur|[Mm]e)([^\pL]|$)`)

// place is one sentence of an answer: the summary ("summary") or an entry's id, and its index there.
type place struct {
	Where string `json:"where"`
	Index int    `json:"index"`
}

// item is a sentence that failed, with why and the facts it may cite.
type item struct {
	place
	Text    string   `json:"text"`
	Facts   []string `json:"facts"`
	Reasons []string `json:"reasons"`
	Allowed []string `json:"allowed"`
}

// fix is Claude's new version of a sentence; an empty text leaves it out.
type fix struct {
	place
	Text  string   `json:"text"`
	Facts []string `json:"facts"`
}

// sentences are the summary and each entry's bullets, by where they sit.
func sentences(answer grounding.Answer) map[string][]grounding.Sentence {
	all := map[string][]grounding.Sentence{"summary": answer.Summary}
	for _, section := range append(slices.Clone(answer.Roles), answer.Projects...) {
		all[section.ID] = section.Bullets
	}
	return all
}

func withSentences(answer grounding.Answer, all map[string][]grounding.Sentence) grounding.Answer {
	answer.Summary = all["summary"]
	roles, projects := []grounding.Section{}, []grounding.Section{}
	for _, section := range answer.Roles {
		roles = append(roles, grounding.Section{ID: section.ID, Bullets: all[section.ID]})
	}
	for _, section := range answer.Projects {
		projects = append(projects, grounding.Section{ID: section.ID, Bullets: all[section.ID]})
	}
	answer.Roles, answer.Projects = roles, projects
	return answer
}

func owner(where string) string {
	if where == "summary" {
		return ""
	}
	return where
}

// reasons is why one sentence cannot stay as it is: the facts check, then what reads machine-made in it.
func reasons(c grounding.Catalogue, sentence grounding.Sentence, where string, evidence []grounding.Evidence) (refused string, flagged []string) {
	refused = c.Check(sentence, owner(where))
	for _, finding := range style.Sentence(sentence.Text, c.Known) {
		flagged = append(flagged, finding.Rule+": "+finding.Text)
	}
	if id := c.LostResult(sentence, owner(where), evidence); id != "" {
		flagged = append(flagged, NoResult+": "+id+" holds a result or scale this bullet leaves out")
	}
	if c.Language != cvdoc.Romanian && firstPerson.MatchString(sentence.Text) {
		flagged = append(flagged, FirstPerson+": "+strings.TrimSpace(firstPerson.FindString(sentence.Text)))
	}
	return refused, flagged
}

// problems are the sentences of answer that fail; a summary that fails as a whole sends every one of its sentences.
func problems(c grounding.Catalogue, in Input, answer grounding.Answer) []item {
	all := sentences(answer)
	whole := []string{}
	if len(answer.Summary) > 0 {
		texts := []string{}
		for _, sentence := range answer.Summary {
			texts = append(texts, sentence.Text)
		}
		for _, finding := range style.Summary(strings.Join(texts, " "), c.Known) {
			whole = append(whole, "the summary, "+finding.Rule+": "+finding.Text)
		}
	}
	items := []item{}
	for _, where := range order(in, answer) {
		for index, sentence := range all[where] {
			refused, flagged := reasons(c, sentence, where, answer.Plan.Evidence)
			why := flagged
			if refused != "" {
				why = append([]string{refused}, flagged...)
			}
			if where == "summary" {
				why = append(why, whole...)
			}
			if len(why) > 0 {
				items = append(items, item{place: place{where, index}, Text: sentence.Text, Facts: sentence.Facts, Reasons: why, Allowed: allowed(c, where)})
			}
		}
	}
	return items
}

// order is where the sentences sit, the summary first, then the entries as the CV lists them.
func order(in Input, answer grounding.Answer) []string {
	wheres := []string{"summary"}
	for _, entry := range append(slices.Clone(in.Catalogue.Roles), in.Catalogue.Projects...) {
		for _, section := range append(slices.Clone(answer.Roles), answer.Projects...) {
			if section.ID == entry.ID {
				wheres = append(wheres, entry.ID)
			}
		}
	}
	return wheres
}

func allowed(c grounding.Catalogue, where string) []string {
	if where == "summary" {
		return slices.Clone(c.Order)
	}
	for _, entry := range append(slices.Clone(c.Roles), c.Projects...) {
		if entry.ID == where {
			return entry.Facts
		}
	}
	return []string{}
}

// repair sends the failing sentences back, at most RepairRounds times, then leaves out any the facts check still
// refuses. A step that fails keeps the answer as it is.
func repair(ctx context.Context, ask Ask, in Input, c grounding.Catalogue, plan grounding.Plan, answer grounding.Answer, trace *Trace) grounding.Answer {
	for round := 1; round <= RepairRounds; round++ {
		items := problems(c, in, answer)
		if len(items) == 0 {
			return answer
		}
		cited := map[string]bool{}
		for _, it := range items {
			for _, id := range it.Allowed {
				cited[id] = true
			}
		}
		facts := []grounding.Fact{}
		for _, fact := range c.FactList() {
			if cited[fact.ID] {
				facts = append(facts, fact)
			}
		}
		prompt := message(in, map[string]any{"language": cvdoc.LanguageOf(in.Request.Language), "analysis": view(in.Analysis),
			"angle": plan.Angle, "items": items, "facts": facts})
		var answered struct {
			Fixes []fix `json:"fixes"`
		}
		err := run(ctx, ask, trace, fmt.Sprintf("repair %d", round),
			claude.Request{System: system(repairSystem), Schema: compact(repairSchema), Prompt: prompt},
			func(raw json.RawMessage) error { return json.Unmarshal(raw, &answered) })
		if err != nil {
			break
		}
		answer = apply(answer, items, answered.Fixes)
	}
	return dropRefused(c, answer)
}

// apply puts each fix in place of the item it answers; an empty fix leaves the sentence out.
func apply(answer grounding.Answer, items []item, fixes []fix) grounding.Answer {
	all := sentences(answer)
	asked := map[place]bool{}
	for _, it := range items {
		asked[it.place] = true
	}
	gone := map[place]bool{}
	for _, f := range fixes {
		list := all[f.Where]
		if !asked[f.place] || f.Index < 0 || f.Index >= len(list) {
			continue
		}
		if strings.TrimSpace(f.Text) == "" {
			gone[f.place] = true
			continue
		}
		list[f.Index] = grounding.Sentence{Text: strings.TrimSpace(f.Text), Facts: f.Facts, Serves: list[f.Index].Serves}
	}
	for where, list := range all {
		kept := []grounding.Sentence{}
		for index, sentence := range list {
			if !gone[place{where, index}] {
				kept = append(kept, sentence)
			}
		}
		all[where] = kept
	}
	return withSentences(answer, all)
}

func dropRefused(c grounding.Catalogue, answer grounding.Answer) grounding.Answer {
	all := sentences(answer)
	for where, list := range all {
		kept := []grounding.Sentence{}
		for _, sentence := range list {
			if c.Check(sentence, owner(where)) == "" {
				kept = append(kept, sentence)
			}
		}
		all[where] = kept
	}
	return withSentences(answer, all)
}

type cvView struct {
	Summary []numbered `json:"summary"`
	Entries []entryCV  `json:"entries"`
}

type numbered struct {
	Index  int      `json:"index"`
	Text   string   `json:"text"`
	Facts  []string `json:"facts"`
	Serves string   `json:"serves,omitempty"`
}

type entryCV struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Bullets []numbered `json:"bullets"`
}

// review lets the hiring manager reorder each entry's bullets and rewrite a few sentences; a rewrite that fails the
// check or reads worse than the original is not kept. A step that fails keeps the answer as it is.
func review(ctx context.Context, ask Ask, in Input, c grounding.Catalogue, plan grounding.Plan, answer grounding.Answer, trace *Trace) grounding.Answer {
	all := sentences(answer)
	number := func(list []grounding.Sentence) []numbered {
		out := []numbered{}
		for index, sentence := range list {
			out = append(out, numbered{index, sentence.Text, sentence.Facts, sentence.Serves})
		}
		return out
	}
	cv := cvView{Summary: number(answer.Summary), Entries: []entryCV{}}
	titles := map[string]string{}
	for _, entry := range append(slices.Clone(c.Roles), c.Projects...) {
		titles[entry.ID] = entry.Title
	}
	for _, where := range order(in, answer)[1:] {
		cv.Entries = append(cv.Entries, entryCV{ID: where, Title: titles[where], Bullets: number(all[where])})
	}
	findings := style.Lint(document(answer), c.Known).Findings
	prompt := message(in, map[string]any{"language": cvdoc.LanguageOf(in.Request.Language), "analysis": view(in.Analysis),
		"angle": plan.Angle, "cv": cv, "style": findings, "facts": c.FactList()})
	var answered struct {
		Order []struct {
			ID      string `json:"id"`
			Bullets []int  `json:"bullets"`
		} `json:"order"`
		Rewrites []fix    `json:"rewrites"`
		Changes  []string `json:"changes"`
	}
	err := run(ctx, ask, trace, "review", claude.Request{System: system(reviewSystem), Schema: compact(reviewSchema), Prompt: prompt},
		func(raw json.RawMessage) error { return json.Unmarshal(raw, &answered) })
	if err != nil {
		return answer
	}
	for _, rewrite := range answered.Rewrites {
		list := all[rewrite.Where]
		if rewrite.Index < 0 || rewrite.Index >= len(list) || strings.TrimSpace(rewrite.Text) == "" {
			continue
		}
		original := list[rewrite.Index]
		candidate := grounding.Sentence{Text: strings.TrimSpace(rewrite.Text), Facts: rewrite.Facts, Serves: original.Serves}
		refused, flagged := reasons(c, candidate, rewrite.Where, plan.Evidence)
		_, before := reasons(c, original, rewrite.Where, plan.Evidence)
		language := cvdoc.LanguageOf(in.Request.Language)
		if refused != "" || len(flagged) > len(before) || grounding.Numbers(candidate.Text, language) < grounding.Numbers(original.Text, language) {
			continue
		}
		if rewrite.Where == "summary" {
			if len(style.Summary(join(list), c.Known)) == 0 {
				continue
			}
			next := slices.Clone(list)
			next[rewrite.Index] = candidate
			if len(style.Summary(join(next), c.Known)) > len(style.Summary(join(list), c.Known)) {
				continue
			}
		}
		list[rewrite.Index] = candidate
	}
	for _, o := range answered.Order {
		list, ok := all[o.ID]
		if !ok || o.ID == "summary" || !permutation(o.Bullets, len(list)) {
			continue
		}
		reordered := make([]grounding.Sentence, 0, len(list))
		for _, index := range o.Bullets {
			reordered = append(reordered, list[index])
		}
		all[o.ID] = reordered
	}
	reviewed := withSentences(answer, all)
	reviewed.Changes = answered.Changes
	return reviewed
}

// document is the answer as a CV, for the style lint: entries by their ids.
func document(answer grounding.Answer) models.CvDocument {
	texts := func(list []grounding.Sentence) []string {
		out := []string{}
		for _, sentence := range list {
			out = append(out, sentence.Text)
		}
		return out
	}
	doc := models.CvDocument{Summary: join(answer.Summary)}
	for _, section := range answer.Roles {
		doc.Experience = append(doc.Experience, models.RoleSection{Role: section.ID, Bullets: texts(section.Bullets)})
	}
	for _, section := range answer.Projects {
		doc.Projects = append(doc.Projects, models.ProjectSection{Name: section.ID, Bullets: texts(section.Bullets)})
	}
	return doc
}

func join(list []grounding.Sentence) string {
	texts := []string{}
	for _, sentence := range list {
		texts = append(texts, sentence.Text)
	}
	return strings.Join(texts, " ")
}

func permutation(indexes []int, n int) bool {
	if len(indexes) != n {
		return false
	}
	seen := make([]bool, n)
	for _, index := range indexes {
		if index < 0 || index >= n || seen[index] {
			return false
		}
		seen[index] = true
	}
	return true
}
