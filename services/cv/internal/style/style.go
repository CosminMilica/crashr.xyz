// Package style finds what makes a written CV read as machine-made: bullets that
// list tools, trailing "-ing" clauses, stock words, bullets that all start or
// run alike, a summary formula or a summary of verb-first fragments, and a skills list with the same skill twice.
// docs/cv-writing.md lists the rules.
package style

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"cv/internal/cvdoc"
	"cv/internal/models"
)

// Rules, as a finding names them.
const (
	Tools       = "tools"         // a sentence names more than MaxTools skills
	IngTail     = "ing-tail"      // a sentence ends on ", delivering …"
	Stock       = "stock-word"    // a word recruiters read as filler
	SameStart   = "same-start"    // too many bullets start with the same word
	Uniform     = "uniform"       // a role's bullets are all about as long
	Formula     = "formula"       // "<title> with N years of experience …"
	Fragments   = "fragments"     // two or more summary sentences start with a bare verb ("Own …. Wrote ….")
	Figures     = "figures"       // the summary has a number in it; numbers belong in the bullets
	Long        = "long-summary"  // the summary runs past MaxSummary characters or 3 sentences
	SumTools    = "summary-tools" // the summary names more than MaxSummaryTools tools or platforms: it is a profile, not the skills list
	FirstPerson = "first-person"  // an English summary says "I", "my", "we"
	DoubleSkill = "double-skill"  // the skills name one skill twice
)

// MaxTools is how many skills one sentence may name before it reads as a list.
const MaxTools = 2

// MaxSummary is the longest summary, in characters.
const MaxSummary = 330

// MaxSummaryTools is how many tools or platforms the whole summary may name.
const MaxSummaryTools = 2

var (
	firstPerson = regexp.MustCompile(`(^|[^\pL])(I|[Mm]y|[Ww]e|[Oo]ur|[Mm]e)([^\pL]|$)`)
	ingTail     = regexp.MustCompile(`,\s+(?:and\s+)?([a-z]+ing)\b`)
	figure      = regexp.MustCompile(`(?:^|[^\pL\d])([$€£]?\d[\d.,]*(?:%|k\b|\+)?)`)
	formula     = regexp.MustCompile(`(?i)^[\pL\d /&+.-]{2,60}\s(?:with\s+\d+\+?\s+years?\s+of\s+experience\b|cu\s+\d+\+?\s+(?:de\s+)?ani\s+de\s+experien)`)
)

// bareVerbs open an English sentence that has no subject.
var bareVerbs = map[string]bool{}

func init() {
	for _, verb := range strings.Fields(`own owned run ran lead led build built write wrote trace traced design designed
		manage managed drive drove deliver delivered automate automated migrate migrated operate operated maintain
		maintained create created develop developed implement implemented reduce reduced cut ship shipped scale scaled
		secure secured architect architected keep kept help helped support supported provision provisioned monitor
		monitored investigate investigated back backed handle handled`) {
		bareVerbs[verb] = true
	}
}

// notTails are "-ing" words that start a plain clause, not a tacked-on claim.
var notTails = map[string]bool{"including": true, "during": true, "according": true, "something": true, "nothing": true, "anything": true}

// Finding is one thing that reads as machine-made, where it is.
type Finding struct {
	Where string `json:"where"`
	Rule  string `json:"rule"`
	Text  string `json:"text"`
}

// Report is what Lint found. Score is findings per sentence: 0 is clean.
type Report struct {
	Sentences int            `json:"sentences"`
	Findings  []Finding      `json:"findings"`
	ByRule    map[string]int `json:"by_rule"`
	Score     float64        `json:"score"`
}

type linter struct {
	report Report
	skills []string
}

// newLinter checks sentences against the known skills, the longest name first (see tools).
func newLinter(known []string) *linter {
	ordered := slices.Clone(known)
	slices.SortStableFunc(ordered, func(a, b string) int { return len(b) - len(a) })
	return &linter{report: Report{Findings: []Finding{}, ByRule: map[string]int{}}, skills: ordered}
}

func (l *linter) add(where, rule, text string) {
	l.report.Findings = append(l.report.Findings, Finding{Where: where, Rule: rule, Text: text})
	l.report.ByRule[rule]++
}

// sentence applies the rules every sentence follows, plus the extra stock words.
func (l *linter) sentence(where, text string, extra ...string) {
	l.report.Sentences++
	if names := named(text, l.skills, false); len(names) > MaxTools {
		l.add(where, Tools, fmt.Sprintf("names %d tools: %s", len(names), strings.Join(names, ", ")))
	}
	for _, match := range ingTail.FindAllStringSubmatch(text, -1) {
		if !notTails[strings.ToLower(match[1])] {
			l.add(where, IngTail, strings.TrimSpace(match[0]))
		}
	}
	lower := strings.ToLower(text)
	for _, word := range append(slices.Clone(cvdoc.StockWords), extra...) {
		if cvdoc.HasWord(lower, word) {
			l.add(where, Stock, word)
		}
	}
}

// Sentence is what reads as machine-made in one sentence alone: more than MaxTools tools, a trailing "-ing" clause, a
// stock word. known are the skills it counts as tools.
func Sentence(text string, known []string) []Finding {
	l := newLinter(known)
	l.sentence("", text)
	return l.report.Findings
}

// Summary is what reads as machine-made in a summary as a whole: the "<title> with N years" formula, verb-first
// fragments, figures, a list of tools. known are the skills it counts as tools.
func Summary(summary string, known []string) []Finding {
	findings := []Finding{}
	for _, finding := range Lint(models.CvDocument{Summary: summary}, known).Findings {
		if finding.Rule == Formula || finding.Rule == Fragments || finding.Rule == Figures || finding.Rule == Long || finding.Rule == SumTools || finding.Rule == FirstPerson {
			findings = append(findings, finding)
		}
	}
	return findings
}

func (l *linter) done() Report {
	if l.report.Sentences > 0 {
		l.report.Score = math.Round(float64(len(l.report.Findings))/float64(l.report.Sentences)*100) / 100
	}
	return l.report
}

// Lint reads the CV's summary and bullets; known are the skills it counts as
// tools (the person's skills and the CV's).
func Lint(document models.CvDocument, known []string) Report {
	l := newLinter(append(append([]string{}, known...), document.Skills...))
	openers := []string{}
	for i, line := range sentences(document.Summary) {
		l.sentence(fmt.Sprintf("summary %d", i+1), line)
		if fields := strings.Fields(line); len(fields) > 0 && bareVerbs[strings.ToLower(strings.Trim(fields[0], ",.;:"))] {
			openers = append(openers, fields[0])
		}
	}
	if summary := strings.TrimSpace(document.Summary); len([]rune(summary)) > MaxSummary || len(sentences(summary)) > 3 {
		l.add("summary", Long, fmt.Sprintf("%d characters, %d sentences", len([]rune(summary)), len(sentences(summary))))
	}
	if found := firstPerson.FindString(document.Summary); found != "" && document.Language != cvdoc.Romanian {
		l.add("summary", FirstPerson, strings.TrimSpace(found))
	}
	if names := named(document.Summary, l.skills, true); len(names) > MaxSummaryTools {
		l.add("summary", SumTools, fmt.Sprintf("names %d tools: %s", len(names), strings.Join(names, ", ")))
	}
	if found := figure.FindAllStringSubmatch(document.Summary, -1); len(found) > 0 {
		numbers := make([]string, 0, len(found))
		for _, match := range found {
			numbers = append(numbers, match[1])
		}
		l.add("summary", Figures, strings.Join(numbers, ", "))
	}
	if len(openers) >= 2 {
		l.add("summary", Fragments, fmt.Sprintf("%d sentences start with a bare verb: %s", len(openers), strings.Join(openers, ", ")))
	}
	if formula.MatchString(strings.TrimSpace(document.Summary)) {
		l.add("summary", Formula, strings.SplitN(document.Summary, ",", 2)[0])
	}
	starts := map[string][]string{}
	bullets := func(kind, name string, items []string) {
		lengths := []float64{}
		for i, bullet := range items {
			where := fmt.Sprintf("%s %q bullet %d", kind, name, i+1)
			l.sentence(where, bullet)
			if fields := strings.Fields(bullet); len(fields) > 0 {
				first := strings.ToLower(strings.Trim(fields[0], ",.;:"))
				starts[first] = append(starts[first], where)
			}
			lengths = append(lengths, float64(len(bullet)))
		}
		if len(lengths) >= 4 && variation(lengths) < 0.15 {
			l.add(fmt.Sprintf("%s %q", kind, name), Uniform, "every bullet is about as long")
		}
	}
	for _, role := range document.Experience {
		bullets("role", role.Role, role.Bullets)
	}
	for _, project := range document.Projects {
		bullets("project", project.Name, project.Bullets)
	}
	words := make([]string, 0, len(starts))
	for word := range starts {
		words = append(words, word)
	}
	slices.Sort(words)
	for _, word := range words {
		if places := starts[word]; len(places) > 2 {
			l.add(strings.Join(places[2:], "; "), SameStart, fmt.Sprintf("%d bullets start with %q", len(places), word))
		}
	}
	for i, skill := range document.Skills {
		for _, earlier := range document.Skills[:i] {
			if cvdoc.SameSkill(skill, earlier) {
				l.add("skills", DoubleSkill, earlier+" and "+skill)
				break
			}
		}
	}
	return l.done()
}

var (
	salutation = regexp.MustCompile(`^(?:(?:Dear|Hi|Hello)\b|Bună ziua|Stimat[ăe]\s).*,$`)
	signOff    = regexp.MustCompile(`^(?:Kind regards|Best regards|Best|Regards|Thank you|Thanks|Cu stimă|Mulțumesc),?$`)
)

// LintLetter reads a cover letter and the messages, without their greetings
// and sign-offs; known are the skills it counts as tools.
func LintLetter(texts models.LetterTexts, known []string) Report {
	l := newLinter(known)
	read := func(where, text string) []string {
		lines := []string{}
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || salutation.MatchString(line) || signOff.MatchString(line) || !strings.ContainsAny(line, ".?") && len(line) < 40 {
				continue
			}
			lines = append(lines, sentences(line)...)
		}
		for i, line := range lines {
			l.sentence(fmt.Sprintf("%s %d", where, i+1), line, cvdoc.LetterCliches...)
		}
		return lines
	}
	read("letter", texts.CoverLetter)
	read("note", texts.ConnectionNote)
	read("message", texts.Message.Body)
	read("follow-up", texts.FollowUp.Body)
	return l.done()
}

// named are the skills a sentence names, each once, with the platforms a tool runs on when platforms is set; skills
// come longest first so "GitHub Actions" is not also counted as "GitHub".
func named(text string, skills []string, platforms bool) []string {
	named := []string{}
	rest := " " + text + " "
	for _, skill := range skills {
		skill = strings.TrimSpace(skill)
		if skill == "" || cvdoc.IsPractice(skill) || (!platforms && cvdoc.IsPlatform(skill)) || !cvdoc.HasWord(rest, skill) || slices.ContainsFunc(named, func(seen string) bool { return cvdoc.SameSkill(seen, skill) }) {
			continue
		}
		named = append(named, skill)
		rest = strings.ReplaceAll(rest, skill, " ")
	}
	return named
}

var sentenceEnd = regexp.MustCompile(`[.!?]\s+`)

func sentences(text string) []string {
	out := []string{}
	for _, part := range sentenceEnd.Split(strings.TrimSpace(text), -1) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// variation is the coefficient of variation: the spread of the values against their mean.
func variation(values []float64) float64 {
	mean := 0.0
	for _, value := range values {
		mean += value
	}
	mean /= float64(len(values))
	spread := 0.0
	for _, value := range values {
		spread += (value - mean) * (value - mean)
	}
	return math.Sqrt(spread/float64(len(values))) / mean
}
