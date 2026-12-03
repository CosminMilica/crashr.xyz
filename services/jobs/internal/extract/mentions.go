package extract

import (
	"regexp"
	"strings"
)

// Mention is a skill a person's own text names, with the sentence that names it.
type Mention struct {
	Skill string
	Text  string
}

var (
	sentenceBreak = regexp.MustCompile(`[.!?]+(?:\s+|$)|\n+`)
	negated       = regexp.MustCompile(`(?i)(?:\b(?:haven't|have not|hasn't|has not|never|didn't|did not|don't|do not|not used|no experience)\b|\b(?:nu am|n-am|niciodată)\b)`)
)

// Mentions are the skills texts name, each once with the first sentence that names it. A sentence that says the
// person has not done something ("I haven't used Jenkins in production") names nothing.
func (d *Dictionary) Mentions(texts []string) []Mention {
	seen := map[string]bool{}
	mentions := []Mention{}
	for _, text := range texts {
		for _, sentence := range sentenceBreak.Split(text, -1) {
			sentence = strings.TrimSpace(sentence)
			if sentence == "" || negated.MatchString(sentence) {
				continue
			}
			for _, name := range d.Find(sentence) {
				if !seen[name] {
					seen[name] = true
					mentions = append(mentions, Mention{Skill: name, Text: sentence})
				}
			}
		}
	}
	return mentions
}
