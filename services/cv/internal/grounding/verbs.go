package grounding

import (
	"slices"
	"strings"

	"cv/internal/cvdoc"
)

// Verb levels: what a sentence claims the person did.
const (
	tookPart = 1
	did      = 2
	owned    = 3
)

type verb struct {
	level int
	word  string
}

func wordSet(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, word := range words {
		set[word] = true
	}
	return set
}

var (
	tookPartWords = wordSet("helped", "assisted", "supported", "contributed", "participated", "collaborated", "used",
		"ajutat", "sprijinit", "contribuit", "participat", "colaborat", "folosit", "utilizat")
	tookPartPhrases = [][2]string{{"worked", "on"}, {"was", "involved"}, {"were", "involved"}, {"lucrat", "la"}}
	ownedWords      = wordSet("led", "headed", "owned", "owns", "owning", "directed", "directing", "spearheaded", "spearheading",
		"spearheads", "oversaw", "oversee", "oversees", "overseeing", "overseen", "architected", "architecting", "founded", "cofounded",
		"initiated", "condus", "conducand", "initiat")
	ownedPhrases = [][2]string{{"fost", "responsabil"}, {"fost", "responsabila"}}
	managing     = wordSet("managed", "managing", "manages", "gestionat", "gestionand", "coordinated", "coordinating",
		"coordinates", "coordonat", "coordonand")
	people = wordSet("team", "teams", "engineers", "developers", "people", "staff", "reports", "squad", "squads", "interns",
		"members", "employees", "contractors", "echipa", "echipe", "echipei", "echipele", "oameni", "ingineri", "dezvoltatori",
		"persoane", "colegi", "membri")
	leadObjects = wordSet("a", "an", "the", "team", "teams", "engineers", "developers", "people", "our", "my")
	// subjects make a base form a verb in the present ("the pipelines I own"), as does the start of a bullet when an
	// owning verb has an object ("Own the CI platform", not "Lead time").
	subjects = wordSet("i", "we")
	// afterTo are the words that make "to" not an infinitive: "contributed to design reviews".
	afterTo     = wordSet("contributed", "contributing", "contribuit")
	ownedBases  = wordSet("lead", "head", "own", "direct", "architect", "oversee", "spearhead", "found")
	tookBases   = wordSet("collaborate", "contribute", "support")
	romanianDid = []string{"implementat", "construit", "reconstruit", "dezvoltat", "migrat", "automatizat", "administrat",
		"configurat", "proiectat", "reproiectat", "scris", "rescris", "creat", "optimizat", "redus", "livrat", "integrat",
		"monitorizat", "intretinut", "mentinut", "testat", "documentat", "scalat", "securizat", "refactorizat", "realizat",
		"lansat", "rezolvat", "imbunatatit", "crescut", "mutat", "instalat", "actualizat", "depanat", "analizat", "investigat",
		"definit", "standardizat", "simplificat", "modernizat", "orchestrat", "operat", "extins", "adaugat", "eliminat",
		"inlocuit", "organizat", "planificat", "pregatit", "prezentat", "publicat", "restructurat", "revizuit", "validat",
		"verificat", "instruit", "predat", "mentorat", "generat", "consolidat", "accelerat", "evaluat"}
	didWords, didBases = didVerbs()
)

// didVerbs are the action verbs of cvdoc that neither take part nor own, as past forms, and their base forms.
func didVerbs() (map[string]bool, map[string]bool) {
	pasts, bases := cvdoc.ActionVerbs()
	words, kept := wordSet(romanianDid...), map[string]bool{}
	for _, past := range pasts {
		if !tookPartWords[past] && !ownedWords[past] {
			words[past] = true
		}
	}
	for _, base := range bases {
		if ownedBases[base] || tookBases[base] || base == "manage" {
			continue
		}
		kept[base] = true
		for _, past := range pastForms(base) {
			if !tookPartWords[past] && !ownedWords[past] && !managing[past] {
				words[past] = true
			}
		}
	}
	return words, kept
}

// pastForms are the regular past forms of a base: "migrate" is "migrated", "deploy" "deployed", "unify" "unified",
// "plan" "planned".
func pastForms(base string) []string {
	n := len(base)
	switch {
	case strings.HasSuffix(base, "e"):
		return []string{base + "d"}
	case n > 1 && base[n-1] == 'y' && !isVowel(base[n-2]):
		return []string{base[:n-1] + "ied"}
	case n > 2 && !isVowel(base[n-1]) && !strings.ContainsRune("wxy", rune(base[n-1])) && isVowel(base[n-2]) && !isVowel(base[n-3]):
		return []string{base + "ed", base + base[n-1:] + "ed"}
	}
	return []string{base + "ed"}
}

func isVowel(b byte) bool {
	return strings.IndexByte("aeiou", b) >= 0
}

// Level is how much a text claims the person did: 1 took part ("helped", "am folosit"), 2 did ("migrated", "am
// implementat"), 3 owned ("led", "managed or coordinated a team", "am condus"), 0 when it names none of these verbs. Words are
// matched whole on the folded text in English and Romanian, whatever the language, since a fact and the sentence
// citing it can be in different ones.
func Level(text, language string) int {
	return strongest(text, language).level
}

func strongest(text, _ string) verb {
	tokens := strings.Fields(FoldQuote(text))
	best := verb{}
	for i := range tokens {
		if found := verbAt(tokens, i); found.level > best.level {
			best = found
		}
	}
	return best
}

func verbAt(tokens []string, i int) verb {
	word, next := tokens[i], ""
	if i+1 < len(tokens) {
		next = tokens[i+1]
	}
	switch {
	case managing[word]:
		if governsPeople(tokens[i+1:]) {
			return verb{owned, word}
		}
		return verb{did, word}
	case word == "leading" || word == "leads" || word == "heads":
		if leadObjects[next] {
			return verb{owned, word}
		}
	case ownedWords[word]:
		return verb{owned, word}
	case slices.Contains(ownedPhrases, [2]string{word, next}):
		return verb{owned, word + " " + next}
	case slices.Contains(tookPartPhrases, [2]string{word, next}):
		return verb{tookPart, word + " " + next}
	case word == "used":
		if next != "by" {
			return verb{tookPart, word}
		}
	case tookPartWords[word]:
		return verb{tookPart, word}
	case didWords[word]:
		return verb{did, word}
	case word == "to" && (i == 0 || !afterTo[tokens[i-1]]):
		return infinitive(tokens[i+1:])
	case i > 0 && subjects[tokens[i-1]] && !tookBases[word]:
		return infinitive(tokens[i:])
	case i == 0 && !tookBases[word] && (!ownedBases[word] || leadObjects[next]):
		return infinitive(tokens[i:])
	}
	return verb{}
}

// infinitive is the level of the verb after "to": "chosen to lead the migration", "used Terraform to provision".
func infinitive(rest []string) verb {
	if len(rest) == 0 {
		return verb{}
	}
	base := rest[0]
	switch {
	case (base == "manage" || base == "coordinate") && governsPeople(rest[1:]):
		return verb{owned, base}
	case base == "manage" || didBases[base]:
		return verb{did, base}
	case ownedBases[base]:
		return verb{owned, base}
	case tookBases[base]:
		return verb{tookPart, base}
	}
	return verb{}
}

// governsPeople reports whether one of the next few words is people: "managed a team of 4", "managed 3 engineers".
func governsPeople(rest []string) bool {
	return slices.ContainsFunc(rest[:min(len(rest), 4)], func(word string) bool { return people[word] })
}

// overstates is the strongest verb of the sentence and what the facts say when the sentence claims more than its
// strongest fact: a fact without any of these verbs counts as did.
func overstates(text, language string, facts []string) (string, string) {
	if len(facts) == 0 {
		return "", ""
	}
	claim := strongest(text, language)
	held := verb{}
	for _, fact := range facts {
		found := strongest(fact, language)
		if found.level == 0 {
			found = verb{level: did}
		}
		if found.level > held.level || found.level == held.level && held.word == "" {
			held = found
		}
	}
	if claim.level <= held.level {
		return "", ""
	}
	if held.word == "" {
		return claim.word, "no ownership"
	}
	return claim.word, held.word
}
