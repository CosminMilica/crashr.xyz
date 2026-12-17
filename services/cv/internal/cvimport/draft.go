package cvimport

import (
	"encoding/json"
	"errors"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"cv/internal/models"
)

// Values the profile service accepts.
var (
	LanguageLevels  = []string{"A1", "A2", "B1", "B2", "C1", "C2", "Native"}
	EducationLevels = []string{"high_school", "associate", "bachelor", "master", "doctorate", "other"}
)

const (
	minYear    = 1950
	maxYear    = 2100
	maxEntries = 30
	// wordShare is the least share of a sentence's words the CV must have for the sentence to be kept.
	wordShare = 0.6
)

var errEmpty = errors.New("the answer holds nothing from the CV")

// Parse reads the model's answer and keeps what fits the profile and what the CV's text says: a name, a company, a
// school, a project, a certification, a skill or a tool the text does not have is dropped, and so is a sentence whose
// words or numbers are mostly not in it. An answer with nothing left is an error.
func Parse(raw json.RawMessage, source string) (models.ProfileDraft, error) {
	var answer models.ProfileDraft
	if err := json.Unmarshal(raw, &answer); err != nil {
		return models.ProfileDraft{}, err
	}
	src := newSource(source)
	draft := models.ProfileDraft{
		Name:     src.named(cut(answer.Name, 120)),
		Headline: src.sentence(cut(answer.Headline, 120)),
		About:    src.sentence(cut(answer.About, 500)),
		Email:    src.email(answer.Email),
		Phone:    src.phone(cut(answer.Phone, 200)),
		GitHub:   src.link(cut(answer.GitHub, 200)),
		LinkedIn: src.link(cut(answer.LinkedIn, 200)),
		City:     src.named(cut(answer.City, 60)),
		Country:  src.named(cut(answer.Country, 60)),
		Skills:   src.names(answer.Skills, 100, 60),
	}
	for _, e := range answer.Experience {
		e.Role, e.Company, e.Location = cut(e.Role, 120), src.named(cut(e.Company, 120)), cut(e.Location, 120)
		if e.Role == "" || (e.Company == "" && src.named(e.Role) == "") {
			continue
		}
		e.Start, e.End = ordered(month(e.Start), month(e.End))
		e.Tools, e.Bullets = src.names(e.Tools, 30, 60), src.bullets(e.Bullets)
		draft.Experience = append(draft.Experience, e)
	}
	for _, p := range answer.Projects {
		if p.Name = src.named(cut(p.Name, 120)); p.Name == "" {
			continue
		}
		p.Role, p.URL = cut(p.Role, 120), src.link(cut(p.URL, 200))
		p.Start, p.End = ordered(month(p.Start), month(p.End))
		p.Tools, p.Bullets = src.names(p.Tools, 30, 60), src.bullets(p.Bullets)
		draft.Projects = append(draft.Projects, p)
	}
	for _, e := range answer.Education {
		e.School, e.Degree, e.Field = src.named(cut(e.School, 120)), cut(e.Degree, 120), cut(e.Field, 120)
		if e.School == "" && src.named(e.Degree) == "" {
			continue
		}
		if !slices.Contains(EducationLevels, e.Level) {
			e.Level = "other"
		}
		e.StartYear, e.EndYear = ordered(year(e.StartYear), year(e.EndYear))
		draft.Education = append(draft.Education, e)
	}
	for _, c := range answer.Certifications {
		if c.Name = src.named(cut(c.Name, 120)); c.Name == "" {
			continue
		}
		c.Issuer, c.CredentialID, c.URL = cut(c.Issuer, 120), cut(c.CredentialID, 120), src.link(cut(c.URL, 200))
		c.Issued, c.Expires = ordered(month(c.Issued), month(c.Expires))
		draft.Certifications = append(draft.Certifications, c)
	}
	seen := map[string]bool{}
	for _, l := range answer.Languages {
		l.Name = cut(l.Name, 120)
		if key := fold(l.Name); key != "" && !seen[key] && slices.Contains(LanguageLevels, l.Level) {
			seen[key] = true
			draft.Languages = append(draft.Languages, l)
		}
	}
	draft.Experience = capped(draft.Experience)
	draft.Projects = capped(draft.Projects)
	draft.Education = capped(draft.Education)
	draft.Certifications = capped(draft.Certifications)
	draft.Languages = capped(draft.Languages)
	if empty(draft) {
		return models.ProfileDraft{}, errEmpty
	}
	return draft, nil
}

func empty(d models.ProfileDraft) bool {
	return d.Name == "" && d.Headline == "" && d.About == "" && d.Email == "" && d.Phone == "" && len(d.Skills) == 0 &&
		len(d.Experience) == 0 && len(d.Projects) == 0 && len(d.Education) == 0 && len(d.Certifications) == 0 && len(d.Languages) == 0
}

func capped[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list[:min(len(list), maxEntries)]
}

func cut(value string, limit int) string {
	value = strings.Join(strings.Fields(value), " ")
	if utf8.RuneCountInString(value) > limit {
		value = strings.TrimSpace(string([]rune(value)[:limit]))
	}
	return value
}

// month is value when it is YYYY-MM in range, else "".
func month(value string) string {
	y, m, ok := strings.Cut(strings.TrimSpace(value), "-")
	n, err := strconv.Atoi(m)
	if !ok || year(y) == "" || len(m) != 2 || err != nil || n < 1 || n > 12 {
		return ""
	}
	return y + "-" + m
}

// year is value when it is a year in range, else "".
func year(value string) string {
	value = strings.TrimSpace(value)
	n, err := strconv.Atoi(value)
	if len(value) != 4 || err != nil || n < minYear || n > maxYear {
		return ""
	}
	return value
}

// ordered drops a last that sorts before the first.
func ordered(first, last string) (string, string) {
	if first != "" && last != "" && last < first {
		return first, ""
	}
	return first, last
}

// fold is value lower-cased, without diacritics, with every run of other characters than letters and digits as one
// space.
func fold(value string) string {
	plain, _, _ := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC), value)
	return strings.Join(strings.FieldsFunc(strings.ToLower(plain), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

type source struct {
	text    string
	words   map[string]bool
	numbers map[string]bool
	digits  string
}

func newSource(text string) source {
	folded := fold(text)
	words := map[string]bool{}
	for _, w := range strings.Fields(folded) {
		words[w] = true
	}
	return source{text: " " + folded + " ", words: words, numbers: numbers(text), digits: onlyDigits(text)}
}

func numbers(value string) map[string]bool {
	found := map[string]bool{}
	for _, n := range strings.FieldsFunc(value, func(r rune) bool { return !unicode.IsDigit(r) }) {
		found[n] = true
	}
	return found
}

func onlyDigits(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, value)
}

// named is value when the text has it as whole words, else "".
func (s source) named(value string) string {
	if key := fold(value); key != "" && strings.Contains(s.text, " "+key+" ") {
		return value
	}
	return ""
}

// names is the values the text has, without repeats, at most limit of at most length characters.
func (s source) names(values []string, limit, length int) []string {
	kept, seen := []string{}, map[string]bool{}
	for _, value := range values {
		value = s.named(cut(value, length))
		if key := fold(value); key != "" && !seen[key] && len(kept) < limit {
			seen[key] = true
			kept = append(kept, value)
		}
	}
	return kept
}

// sentence is value when the text has most of its longer words and every number in it, else "".
func (s source) sentence(value string) string {
	if value == "" {
		return ""
	}
	for number := range numbers(value) {
		if !s.numbers[number] {
			return ""
		}
	}
	total, found := 0, 0
	for _, w := range strings.Fields(fold(value)) {
		if utf8.RuneCountInString(w) < 4 {
			continue
		}
		total++
		if s.words[w] {
			found++
		}
	}
	if total > 0 && float64(found) < wordShare*float64(total) {
		return ""
	}
	return value
}

func (s source) bullets(values []models.DraftBullet) []models.DraftBullet {
	kept := []models.DraftBullet{}
	for _, b := range values {
		b.Text, b.Result = s.sentence(cut(b.Text, 300)), s.sentence(cut(b.Result, 200))
		if b.Text != "" && len(kept) < 10 {
			kept = append(kept, b)
		}
	}
	return kept
}

func (s source) email(value string) string {
	value = strings.TrimSpace(value)
	if address, err := mail.ParseAddress(value); err != nil || address.Address != value || !strings.Contains(s.text, " "+fold(value)+" ") {
		return ""
	}
	return value
}

func (s source) phone(value string) string {
	if digits := onlyDigits(value); len(digits) >= 6 && strings.Contains(s.digits, digits) {
		return value
	}
	return ""
}

// link is value when the text has it, with or without its scheme and a trailing slash.
func (s source) link(value string) string {
	trimmed := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(value, "https://"), "http://"), "/")
	trimmed = strings.TrimPrefix(trimmed, "www.")
	if key := fold(trimmed); key == "" || !strings.Contains(s.text, key) {
		return ""
	}
	return value
}
