package extract

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxCandidateWords = 4

var (
	// askedFor finds, in folded text, what follows "experiență în", "cunoștințe de", "knowledge of" and the like.
	askedFor = regexp.MustCompile(`(?:^|[^\p{L}])(?:` +
		`(?:experienta|experienta practica|cunostinte|cunostinte solide|cunostinte bune|cunostinte avansate|cunoasterea|cunoastere)` +
		` (?:in utilizarea|in domeniul|de lucru cu|in|cu|de|despre|privind)` +
		`|(?:knowledge|understanding|familiarity|proficiency|expertise|experience|hands-on experience|exposure)` +
		` (?:of|with|in|using)` +
		`) (.+)`)
	// candidateEnd ends a phrase: punctuation or a joining word.
	candidateEnd = regexp.MustCompile(`[,;:.()/\[\]!?•–—"]| (?:si|sau|and|or|ca|as|for|pentru|la|is|este|to|a|an|the)(?: |$)`)
	// techToken is a token spelled like a product: inner capitals (ClickHouse, QoS) or three to five capitals and
	// digits (SNMP, DB2).
	techToken = regexp.MustCompile(`(?:^|[^\p{L}\p{N}])(\p{Lu}*\p{Ll}+\p{Lu}[\p{L}\p{N}]*|\p{Lu}[\p{Lu}\p{N}]{2,4})(?:$|[^\p{L}\p{N}])`)
	// candidateNoise are words a candidate never is, folded.
	candidateNoise = map[string]bool{
		"a": true, "an": true, "the": true, "un": true, "o": true, "cel": true, "putin": true, "minimum": true, "minim": true,
		"it": true, "hr": true, "cv": true, "srl": true, "sa": true, "um": true, "ro": true, "eu": true, "ue": true, "us": true,
		"uk": true, "ii": true, "iii": true, "iv": true, "ia": true, "ib": true, "nr": true, "art": true, "alin": true, "lit": true,
	}
	leadingWords = regexp.MustCompile(`^(?:(?:a|an|the|un|o|cel putin|minimum|minim|strong|solid|good|basic|advanced|buna|bune|solide|avansate|foarte|very|deep|proven|relevant|working|practical|hands-on|utilizarea|operare|domeniul|lucru cu|lucrul cu)\s+)+`)
)

// Candidates returns the phrases of an ad's requirements and responsibilities (its whole text when it has no
// sections) that read like a skill the dictionary does not know: what follows "experiență în", "cunoștințe de",
// "knowledge of", "experience with" and the like, and tokens spelled like a product. The dictionary grows from them;
// Read does not use them.
func Candidates(text string) []string {
	ad := sectionsOf(adLines(text), "")
	lines := append(slices.Clone(ad.mustLines), ad.parts[niceToHave]...)
	if !ad.sectioned {
		lines = ad.parts[body]
	}
	dictionary := Skills()
	seen := map[string]bool{}
	var found []string
	add := func(phrase string) {
		phrase = strings.TrimSpace(phrase)
		key := Fold(phrase)
		if utf8.RuneCountInString(phrase) < 2 || candidateNoise[key] || seen[key] || len(dictionary.Find(phrase)) > 0 {
			return
		}
		seen[key] = true
		found = append(found, phrase)
	}
	for _, line := range lines {
		runes := []rune(line)
		folded := foldRunes(runes)
		if m := askedFor.FindStringSubmatchIndex(folded); m != nil {
			start := utf8.RuneCountInString(folded[:m[2]])
			rest := folded[m[2]:]
			if end := candidateEnd.FindStringIndex(rest); end != nil {
				rest = rest[:end[0]]
			}
			trimmed := leadingWords.ReplaceAllString(rest, "")
			start += utf8.RuneCountInString(rest) - utf8.RuneCountInString(trimmed)
			if words := strings.Fields(trimmed); len(words) > 0 && len(words) <= maxCandidateWords {
				add(string(runes[start : start+utf8.RuneCountInString(trimmed)]))
			}
		}
		if !hasLower(line) {
			continue
		}
		covered := dictionary.known(runes)
		masked := slices.Clone(runes)
		for i := range masked {
			if covered[i] {
				masked[i] = ' '
			}
		}
		for _, m := range techToken.FindAllStringSubmatch(string(masked), -1) {
			add(m[1])
		}
	}
	return found
}

func hasLower(line string) bool {
	return strings.IndexFunc(line, unicode.IsLower) >= 0
}
