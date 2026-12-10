package grounding

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"cv/internal/cvdoc"
)

// minQuote is the shortest quote, folded, that counts.
const minQuote = 2

var unmark = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// FoldQuote is text as quotes are matched: lower case, without diacritics, its letters and digits in words joined by
// one space.
func FoldQuote(text string) string {
	plain, _, err := transform.String(unmark, text)
	if err != nil {
		plain = text
	}
	return strings.Join(strings.FieldsFunc(strings.ToLower(plain), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

// AdText is the job's ad as quotes are found in it: its title, what it says about the role and the company, its lines
// and the skills read from it.
func AdText(job cvdoc.Job) string {
	parts := []string{job.Title, job.About, job.AboutCompany}
	if job.Product != "products" {
		parts = append(parts, job.Product)
	}
	for _, lines := range [][]string{job.Responsibilities, job.Qualifications, job.Bonuses, job.MustHave, job.NiceToHave} {
		parts = append(parts, lines...)
	}
	return strings.Join(parts, "\n")
}

// quoted keeps the requirements whose quote is in the job's ad, words whole, and counts the others.
func quoted(requirements []Requirement, job cvdoc.Job) ([]Requirement, int) {
	ad := " " + FoldQuote(AdText(job)) + " "
	kept := []Requirement{}
	for _, requirement := range requirements {
		quote := FoldQuote(requirement.Quote)
		if len([]rune(quote)) >= minQuote && strings.Contains(ad, " "+quote+" ") {
			kept = append(kept, requirement)
		}
	}
	return kept, len(requirements) - len(kept)
}
