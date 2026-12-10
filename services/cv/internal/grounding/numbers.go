package grounding

import (
	"cmp"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"cv/internal/cvdoc"
)

// numberToken is a number as written: digit groups joined by "." or ",", and thousands joined by a space, a
// no-break space or a narrow no-break space ("180 000").
var numberToken = regexp.MustCompile(`\b\d+(?:[.,]\d+)*(?:[ \x{00A0}\x{202F}]\d{3}(?:[.,]\d+)*)*`)

// scale is a multiplier written after a number: "1.5k", "2M", "2 million", "1,5 mii".
var scale = regexp.MustCompile(`^(?:([kKMB])|(?i:[ \x{00A0}]?(thousands?|millions?|billions?|mii|mie|milion|milioane|miliard|miliarde)))\b`)

var scales = map[string]int64{
	"k": 1e3, "K": 1e3, "M": 1e6, "B": 1e9,
	"thousand": 1e3, "thousands": 1e3, "mii": 1e3, "mie": 1e3,
	"million": 1e6, "millions": 1e6, "milion": 1e6, "milioane": 1e6,
	"billion": 1e9, "billions": 1e9, "miliard": 1e9, "miliarde": 1e9,
}

// numberWords are quantities written as words, by language: a value ("twelve" is 12), a multiplier ("x2" for doubled)
// or an order of magnitude ("~1000" for thousands of). "one", "first" and Romanian "nouă" (also "new") are left out.
var numberWords = map[string]map[string]string{
	cvdoc.English: {"two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9",
		"ten": "10", "eleven": "11", "twelve": "12", "fifteen": "15", "twenty": "20", "thirty": "30", "forty": "40", "fifty": "50",
		"dozen": "12", "doubled": "x2", "doubling": "x2", "twice": "x2", "twofold": "x2",
		"tripled": "x3", "tripling": "x3", "threefold": "x3", "quadrupled": "x4", "fourfold": "x4", "tenfold": "x10",
		"halve": "/2", "halved": "/2", "halving": "/2", "dozens": "~12", "hundreds": "~100", "thousands": "~1000",
		"millions": "~1000000"},
	cvdoc.Romanian: {"doi": "2", "două": "2", "doua": "2", "trei": "3", "patru": "4", "cinci": "5", "șase": "6", "sase": "6",
		"șapte": "7", "sapte": "7", "opt": "8", "zece": "10", "doisprezece": "12", "douăsprezece": "12", "douăzeci": "20",
		"dublat": "x2", "dublată": "x2", "dublând": "x2", "triplat": "x3", "triplată": "x3",
		"înjumătățit": "/2", "înjumătățită": "/2", "injumatatit": "/2", "zeci": "~10", "sute": "~100", "mii": "~1000",
		"milioane": "~1000000"},
}

// magnitudes are the orders of magnitude a number of the facts holds, so "thousands of users" rests on "40,000 users".
var magnitudes = []struct {
	key   string
	value int64
}{{"~10", 10}, {"~12", 12}, {"~100", 100}, {"~1000", 1e3}, {"~1000000", 1e6}}

var letters = regexp.MustCompile(`\p{L}+`)

// wordFigures are the quantities text writes as words in language (both languages for the facts), outside the spans
// the digits took ("2 million").
func wordFigures(text, language string, taken [][2]int) []figure {
	found := []figure{}
	words := letters.FindAllStringIndex(text, -1)
	for i, at := range words {
		if slices.ContainsFunc(taken, func(span [2]int) bool { return at[0] >= span[0] && at[0] < span[1] }) {
			continue
		}
		word := strings.ToLower(text[at[0]:at[1]])
		value := ""
		for _, lang := range []string{cvdoc.English, cvdoc.Romanian} {
			if language == facts || language == lang {
				value = cmp.Or(value, numberWords[lang][word])
			}
		}
		if word == "half" && i > 0 && strings.ToLower(text[words[i-1][0]:words[i-1][1]]) == "in" && language != cvdoc.Romanian {
			value = "/2"
		}
		if value != "" {
			found = append(found, figure{text: text[at[0]:at[1]], value: value})
		}
	}
	return found
}

// facts reads a number of the facts: the facts may be in either language, so a single separator before exactly
// three digits ("1,500", "1.500") is read as thousands.
const facts = ""

// figure is one number of a text: its value, when it reads as one, and how it was written.
type figure struct {
	text    string
	value   string
	literal string
}

// figures reads the numbers of text. language is the text's ("en" or "ro"), which decides what "1,500" and "1.500"
// are, or facts.
func figures(text, language string) []figure {
	found, taken := []figure{}, [][2]int{}
	for _, at := range numberToken.FindAllStringIndex(text, -1) {
		token := text[at[0]:at[1]]
		taken = append(taken, [2]int{at[0], at[1]})
		parts := []string{token}
		if strings.ContainsAny(token, "   ") && !spacedThousands(token, text[at[1]:]) {
			parts = strings.FieldsFunc(token, isSpace)
		}
		for i, part := range parts {
			multiplier, written := int64(1), ""
			if i == len(parts)-1 {
				if m := scale.FindStringSubmatch(text[at[1]:]); m != nil {
					written = m[0]
					taken[len(taken)-1][1] = at[1] + len(m[0])
					multiplier = scales[m[1]+strings.ToLower(m[2])]
				}
			}
			value := read(part, language)
			if value != nil {
				value.Mul(value, new(big.Rat).SetInt64(multiplier))
			}
			number := figure{text: part + written}
			if value != nil {
				number.value = value.RatString()
			}
			if multiplier == 1 {
				number.literal = part
			}
			found = append(found, number)
		}
	}
	return append(found, wordFigures(text, language, taken)...)
}

func isSpace(r rune) bool { return r == ' ' || r == ' ' || r == ' ' }

// spacedThousands reports whether a token with spaces is one number: one to three digits, then groups of exactly
// three, a decimal part only at the end, and no digit right after.
func spacedThousands(token, after string) bool {
	if after != "" && after[0] >= '0' && after[0] <= '9' {
		return false
	}
	groups := strings.FieldsFunc(token, isSpace)
	for i, group := range groups {
		digits := group
		if i == len(groups)-1 {
			if cut := strings.IndexAny(group, ".,"); cut >= 0 {
				digits = group[:cut]
				if strings.ContainsAny(group[cut+1:], ".,") {
					return false
				}
			}
		} else if strings.ContainsAny(group, ".,") {
			return false
		}
		if (i == 0 && (len(digits) < 1 || len(digits) > 3)) || (i > 0 && len(digits) != 3) {
			return false
		}
	}
	return true
}

// read is a number's value, nil when it is no number (a version such as 1.2.3). Thousands separators are ".", ","
// or a space; the decimal mark is the other of "." and ",". One separator before exactly three digits is thousands in
// facts, and per language otherwise: "1,500" is 1500 in English and 1.5 in Romanian, "1.500" the reverse.
func read(token, language string) *big.Rat {
	if strings.ContainsAny(token, "   ") {
		groups := strings.FieldsFunc(token, isSpace)
		last := groups[len(groups)-1]
		decimals := ""
		if cut := strings.IndexAny(last, ".,"); cut >= 0 {
			groups[len(groups)-1], decimals = last[:cut], last[cut+1:]
		}
		return rat(strings.Join(groups, ""), decimals)
	}
	groups := strings.FieldsFunc(token, func(r rune) bool { return r == '.' || r == ',' })
	marks := []byte{}
	for i := 0; i < len(token); i++ {
		if token[i] == '.' || token[i] == ',' {
			marks = append(marks, token[i])
		}
	}
	thousands := func(groups []string) bool {
		if len(groups[0]) > 3 || (len(groups[0]) > 1 && groups[0][0] == '0') || groups[0] == "0" {
			return false
		}
		for _, group := range groups[1:] {
			if len(group) != 3 {
				return false
			}
		}
		return true
	}
	switch {
	case len(marks) == 0:
		return rat(token, "")
	case len(marks) == 1:
		if thousands(groups) && thousandsMark(marks[0], language) {
			return rat(groups[0]+groups[1], "")
		}
		return rat(groups[0], groups[1])
	case strings.Count(string(marks), string(marks[0])) == len(marks):
		if thousands(groups) {
			return rat(strings.Join(groups, ""), "")
		}
		return nil
	}
	last := marks[len(marks)-1]
	if strings.Count(string(marks), string(last)) != 1 || !thousands(groups[:len(groups)-1]) {
		return nil
	}
	return rat(strings.Join(groups[:len(groups)-1], ""), groups[len(groups)-1])
}

// thousandsMark reports whether a single mark before three digits separates thousands in language.
func thousandsMark(mark byte, language string) bool {
	switch language {
	case cvdoc.English:
		return mark == ','
	case cvdoc.Romanian:
		return mark == '.'
	}
	return true
}

func rat(whole, decimals string) *big.Rat {
	value, ok := new(big.Rat).SetString(whole + "." + decimals + "0")
	if !ok {
		return nil
	}
	return value
}

// heldNumbers is what the numbers of texts may be written as: their values, and their own spellings with either mark
// (the facts' 180,000 and 99.9 are a Romanian 180.000 and 99,9).
func heldNumbers(texts []string) map[string]bool {
	held := map[string]bool{}
	for _, text := range texts {
		for _, number := range figures(text, facts) {
			if number.value != "" {
				held[number.value] = true
			}
			if value, ok := new(big.Rat).SetString(number.value); ok {
				for _, m := range magnitudes {
					if value.Cmp(new(big.Rat).SetInt64(m.value)) >= 0 {
						held[m.key] = true
					}
				}
			}
			if number.literal != "" {
				held["="+number.literal], held["="+otherSeparators.Replace(number.literal)] = true, true
			}
		}
	}
	return held
}

// unheld is the first number of text, written in language, that held does not hold; "" when there is none.
func unheld(text, language string, held map[string]bool) string {
	for _, number := range figures(text, language) {
		if (number.value == "" || !held[number.value]) && (number.literal == "" || !held["="+number.literal]) {
			return number.text
		}
	}
	return ""
}

// Numbers counts the numbers of text, read in language ("en" or "ro").
func Numbers(text, language string) int { return len(figures(text, language)) }

// LostResult is a fact of owner, cited by sentence or by the plan's evidence for the priority it serves, that holds a
// number when the sentence has none: a bullet that leaves its result out. Only highlights and notes count, never the
// role or project line with its dates; "" when nothing is lost.
func (c Catalogue) LostResult(sentence Sentence, owner string, evidence []Evidence) string {
	if owner == "" || Numbers(sentence.Text, c.Language) > 0 {
		return ""
	}
	ids := append([]string{}, sentence.Facts...)
	for _, e := range evidence {
		if e.Theme == sentence.Serves {
			ids = append(ids, e.Facts...)
		}
	}
	for _, id := range ids {
		fact, ok := c.Facts[id]
		if ok && fact.Owner == owner && strings.Contains(id, ".") && Numbers(fact.Text, "") > 0 {
			return id
		}
	}
	return ""
}
