package grounding

import (
	"strings"
	"unicode"
)

// Fold is a sentence as refused claims are compared: lowercased, with spaces and punctuation folded to one space.
func Fold(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

// WithRefused is the catalogue with the claims the person refused: sent to Claude as claims never to write, and
// refused by Check.
func (c Catalogue) WithRefused(claims []string) Catalogue {
	c.Refused, c.refused = []string{}, map[string]bool{}
	for _, claim := range claims {
		folded := Fold(claim)
		if folded == "" || c.refused[folded] {
			continue
		}
		c.refused[folded] = true
		c.Refused = append(c.Refused, strings.TrimSpace(claim))
	}
	return c
}

func (c Catalogue) isRefused(text string) bool {
	return c.refused[Fold(text)]
}

// holdsRefused reports whether text, one or more sentences, holds a refused claim whole.
func (c Catalogue) holdsRefused(text string) bool {
	padded := " " + Fold(text) + " "
	for claim := range c.refused {
		if strings.Contains(padded, " "+claim+" ") {
			return true
		}
	}
	return false
}

const refusedReason = "is a claim the person refused"
