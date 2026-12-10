package extract

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Public-sector ads (posturi.gov.ro) name a legal function and a grade ("consilier, grad IA"), often several posts in
// one title; the field of work is in the department ("… – Compartiment Financiar-Contabil") or only in the
// announcement. The rules read folded text, rune for rune aligned with the title so what they keep reads as written.

// PublicPost is what a public-sector title says. Title is the title to show: the posts in the domains (every post when
// none is), cleaned, and the department. Maybe is a generic office title (consilier, inspector, referent, expert,
// specialist) without a department, whose field only the announcement names. A suspended ad is in no domain.
type PublicPost struct {
	Title      string
	Department string
	Level      string
	Maybe      bool
	Suspended  bool
	Classification
	// function is a maybe's function ("consilier"), which the announcement's lines about the post name.
	function string
}

type unitRank int

// Units, from the smallest: a compartment or office is inside a service, a service inside a directorate.
const (
	compartment unitRank = iota
	service
	directorate
)

var (
	suspendedAd = regexp.MustCompile(`^\(?\s*anuntul a fost suspendat\s*\)?`)
	unitNoun    = regexp.MustCompile(`(?:^|[^\p{L}])((?:(?:in|din) cadrul|la|in|din|al|a)\s+)?(compartiment(?:ul(?:ui)?)?|compasrtiment|comp\.|` +
		`birou(?:l(?:ui)?)?|oficiu(?:l(?:ui)?)?|serviciu(?:l(?:ui)?)?|serv\.|secti(?:a|ei)|directi(?:a|ei|e)|departament(?:ul(?:ui)?)?)(?:$|[^\p{L}])`)
	unitEnd    = regexp.MustCompile(`[,;:()…\n]|\s(?:conform|pentru|cu|din|al|ale|aflat|care|pe|unde|la|in vederea)\s|\.\s|\.$|\s[-–—]\s+\S*[.\d]`)
	nominative = map[string]string{"compartimentului": "Compartimentul", "compasrtiment": "Compartiment", "comp.": "Compartiment",
		"biroului": "Biroul", "oficiului": "Oficiul", "serviciului": "Serviciul", "serv.": "Serviciul", "sectiei": "Secția",
		"directiei": "Direcția", "directie": "Direcția", "departamentului": "Departamentul"}

	// unitRules are the departments in the domains, as a word the title rules read; procurement is in none.
	procurement  = regexp.MustCompile(`achizit`)
	notPersonnel = regexp.MustCompile(`personal (?:nedidactic|didactic|auxiliar|de ingrijire|de deservire|pentru)`)
	unitRules    = []struct {
		pattern *regexp.Regexp
		as      string
	}{
		{regexp.MustCompile(`contab|financiar|buget|\beconomic|finante`), "contabilitate"},
		{regexp.MustCompile(`\btaxe\b|impozit|fiscal`), "fiscal"},
		{regexp.MustCompile(`\baudit`), "audit"},
		{regexp.MustCompile(`tehnologi\w* (?:a )?informatiei|informatic|\bit\b|\btic\b`), "sysadmin"},
		{regexp.MustCompile(`resurse umane|\brunos\b|\bru\b|\brus\b|\bpersonal\b`), "resurse umane"},
		{regexp.MustCompile(`salariz`), "salarizare"},
	}

	// office are the functions of office staff, whose department may name their field; the others (medic, îngrijitor)
	// never take it from the department.
	office = regexp.MustCompile(`^(?:consilier|inspector|insp\.?|referent|ref\.?|expert|specialist|consultant|functionar|sef|director|` +
		`administrator|manager|economist|contabil|analist|auditor|informatician|programator|responsabil|secretar|coordonator)\b`)
	// gradeWord are the words of a grade or of studies; officeWord those of an office function that names no field.
	gradeWord       = regexp.MustCompile(`^(?:debutant\w*|asistent|principal|superior\w*|clasa|grad|gradul|gr|profesional\w*|treapta|tr|nivel\w*|studii\w*|mediu|medii|a|s|m|ss|i|ii|iii|iv|ia|1a|ib|\d+)$`)
	continuation    = regexp.MustCompile(`^(?:cu|in|la|pe|pentru|din|de|specializare|functi\w*|jumatate|perioada|durata)$`)
	officeWord      = regexp.MustCompile(`^(?:consilier|inspector|insp|referent|ref|expert|specialist|spec|specialitate|de)$`)
	genericFunction = regexp.MustCompile(`^(?:consilier|inspector|insp\.?|referent|ref\.?|expert|specialist)\b`)

	postSplit = regexp.MustCompile(`\s*[,;/]\s*|\s+(?:si|și)\s+`)
	noise     = []*regexp.Regexp{
		regexp.MustCompile(`(?:cod\s*)?\bcor\b[\s.:]*\d+`),
		regexp.MustCompile(`\b(?:\d+(?:[,.]\d+)?|un|o|doua|trei|patru|cinci)\s+post(?:uri)?\b(?:\s+(?:temporar\s+)?vacante?)?(?:\s+de\s+(?:executie|conducere))?(?:\s+(?:de|pentru))?\b`),
		regexp.MustCompile(`\bpost(?:uri)?\s+(?:(?:temporar\s+)?vacante?|(?:de\s+)?executie)(?:\s+permanent)?(?:\s+de\s+executie)?(?:\s+de)?\b:?`),
		regexp.MustCompile(`\bconcurs(?:ul)?(?:\s+pentru)?\b|\banunt angajare(?:\s+de\s+personal(?:\s+civil)?\s+contractual)?|\bpromovare\b.*$|\bmarca\s+c\d+`),
		regexp.MustCompile(`(?:\bcu\s+)?(?:\b\d+(?:[,.]\d+)?\s*)?\bnorm[ae]\b(?:\s+(?:intreaga|partiala))?(?:\s+(?:de\s+)?\d+\s+ore(?:\s*/\s*zi)?)?|\btimp\s+partial(?:\s+\d+\s+ore\s*/\s*zi)?`),
		regexp.MustCompile(`\b(?:pe\s+|cu\s+)?(?:durata|perioada)\s+(?:ne)?determinata\b|\bpermanent\b`),
		regexp.MustCompile(`\b(?:nivel(?:\s+de)?\s+)?studii\s+(?:superioare|medii|generale|postliceale)\b|\bnivel(?:\s+de\s+studii)?\s+(?:s|m)\b`),
		regexp.MustCompile(`\(\s*[sm]\s*\)|\b[sm]\b`),
	}
	gradePhrase = regexp.MustCompile(`\b(?:grad(?:ul)?(?:\s+profesional)?|gr\.)\s*`)
	classPhrase = regexp.MustCompile(`\bclasa\s+(?:a\s+)?i{1,3}(?:-a)?\b`)
	gradeGlued  = regexp.MustCompile(`\b(?:i{1,3}|ia)s\b|\bi a\b`)
	stepPhrase  = regexp.MustCompile(`\b(?:treapta|tr\.?)\s*`)
	emptyParens = regexp.MustCompile(`\(\s*\)`)
	commas      = regexp.MustCompile(`(?:\s*,)+\s*`)
	gradeComma  = regexp.MustCompile(`(?i)(?:,\s+|\s+[-–]\s*)((?:I{1,3}|IA|1A|debutant\w*|principal|superior|asistent)\b)`)
	edges       = regexp.MustCompile(`^[\s\-–—.,;:/"”“]+|[\s\-–—.,;:/(]+$`)
	spaces      = regexp.MustCompile(`\s+`)

	civilGrade    = regexp.MustCompile(`\b(?:grad(?:ul)?\s+(?:profesional\s+)?)?(debutant|principal|superior)\b|\bgrad(?:ul)?\s+(?:profesional\s+)?(asistent)\b`)
	contractGrade = regexp.MustCompile(`(?:^|[^\p{L}])(ia|1a|i a|iii|ii|i)(?:$|[^\p{L}])`)
	gradeLevels   = map[string]string{"debutant": "junior", "asistent": "junior", "principal": "mid", "superior": "senior",
		"iii": "junior", "ii": "junior", "i": "mid", "ia": "senior", "1a": "senior", "i a": "senior"}
	romanGrade = regexp.MustCompile(`^(?:i{1,3}|ia|1a|ib)$`)

	// Announcements: the department is named where the post or its duties are, never where candidates file their
	// papers; the studies asked count only when no department is named.
	dutiesLine = regexp.MustCompile(`atributi`)
	postLine   = regexp.MustCompile(`\bpost(?:ul|ului|uri|urile)?\b|functi(?:a|ei|ilor|ia)\b|ocupar`)
	filingLine = regexp.MustCompile(`dosar|depun|inscrier|sediul|contact|relatii suplimentare|informatii suplimentare|e-?mail|telefon|\btel\b|` +
		`secretarul comisiei|contestati|adresa`)
	studiesLine  = regexp.MustCompile(`\bstudii\b[^\n]{0,240}`)
	studiesRules = []struct {
		pattern *regexp.Regexp
		as      string
	}{
		{regexp.MustCompile(`stiinte economice|\beconomic[ae]?\b|finante|contabilitate`), "contabilitate"},
		{regexp.MustCompile(`informatic|calculatoare|tehnologia informatiei`), "sysadmin"},
	}
)

// Public reads a public-sector title.
func Public(title string) PublicPost {
	whole := newSpan(strings.Join(strings.Fields(title), " "))
	if suspendedAd.MatchString(whole.folded) {
		return PublicPost{Title: whole.String(), Suspended: true, Classification: Classification{Domains: []string{}, Areas: []string{}}}
	}
	function, units := whole, unitsOf(whole, false)
	if len(units) > 0 {
		function = whole.cut(0, units[0].from)
	}
	unit, unitClass := decide(units)
	posts := postsOf(function)
	p := PublicPost{Department: unit, Classification: Classification{Domains: []string{}, Areas: []string{}}}
	kept := []post{}
	for _, one := range posts {
		c := one.class
		if one.office && len(units) > 0 {
			c = withUnit(c, unitClass)
		}
		if len(c.Domains) > 0 {
			kept = append(kept, one)
			p.Classification = merge(p.Classification, c)
		}
	}
	p.Maybe = len(units) == 0 && len(kept) == 0 && len(posts) > 0 && !slices.ContainsFunc(posts, func(one post) bool { return !one.generic })
	if p.Maybe {
		p.function = strings.TrimSuffix(genericFunction.FindString(strings.TrimSpace(edges.ReplaceAllString(cleaned(function).folded, ""))), ".")
		p.function = FirstOf(map[string]string{"insp": "inspector", "ref": "referent"}[p.function], p.function)
	}
	shown := kept
	if len(kept) == 0 {
		shown = posts
	}
	names := []string{}
	for _, one := range shown {
		names = append(names, one.name)
		p.Level = FirstOf(p.Level, one.level)
	}
	p.Title = strings.Join(names, ", ")
	if len(shown) == len(posts) {
		p.Title = tidy(function)
	}
	p.Title = FirstOf(p.Title, whole.String())
	if unit != "" {
		p.Title += " · " + unit
	}
	return p
}

// Announced is a maybe read with its announcement: in the domains its department names on a line about the post (its
// duties first), or failing a department, the studies it asks for. Whole-text counts would mislead: almost every
// announcement names human resources, where candidates file, and the fiscal-budget law.
func (p PublicPost) Announced(text string) PublicPost {
	if !p.Maybe {
		return p
	}
	p.Maybe = false
	var chosen []unitMatch
	for _, wanted := range []*regexp.Regexp{dutiesLine, postLine} {
		for _, line := range splitLines(normalised.Replace(text)) {
			s := newSpan(line)
			if wanted.MatchString(s.folded) && strings.Contains(s.folded, p.function) && !filingLine.MatchString(s.folded) {
				if units := unitsOf(s, true); len(units) > 0 {
					chosen = units
					break
				}
			}
		}
		if chosen != nil {
			break
		}
	}
	unit, unitClass := decide(chosen)
	if chosen == nil {
		as := []string{}
		for _, m := range studiesLine.FindAllString(Fold(text), -1) {
			for _, rule := range studiesRules {
				if rule.pattern.MatchString(m) && !slices.Contains(as, rule.as) {
					as = append(as, rule.as)
				}
			}
		}
		unitClass = Classify(strings.Join(as, " "))
	}
	p.Classification = merge(p.Classification, unitClass)
	if unit != "" {
		p.Department = unit
		p.Title = strings.SplitN(p.Title, " · ", 2)[0] + " · " + unit
	}
	return p
}

// PublicLevel is the level a public-sector title's grade means: debutant and asistent junior, principal mid and
// superior senior for civil servants; debutant, III and II junior, I mid and IA senior for contract staff.
func PublicLevel(title string) string { return Public(title).Level }

type post struct {
	name    string
	class   Classification
	level   string
	office  bool
	generic bool
}

// postsOf splits a title's function part into posts. A part belongs to the post before it when it starts with a
// grade, studies or a phrase ("grad IA", "cu atribuții …"), inside its parentheses, or in lower case after a title in
// capitals unless it names an office function ("Expert dezvoltare, implementare și administrare …").
func postsOf(function span) []post {
	function = cleaned(function)
	type bounds struct{ from, to int }
	parts := []bounds{}
	from := 0
	for _, m := range postSplit.FindAllStringIndex(function.folded, -1) {
		parts = append(parts, bounds{from, m[0]})
		from = m[1]
	}
	parts = append(parts, bounds{from, len(function.folded)})
	kept := []bounds{}
	for _, part := range parts {
		if n := len(kept); n > 0 && continues(function.cut(kept[0].from, kept[0].to), function.cut(kept[n-1].from, kept[n-1].to),
			function.cut(part.from, part.to)) {
			kept[n-1].to = part.to
			continue
		}
		kept = append(kept, part)
	}
	merged := []span{}
	for _, part := range kept {
		merged = append(merged, function.cut(part.from, part.to))
	}
	posts := []post{}
	for _, part := range merged {
		folded := strings.TrimSpace(edges.ReplaceAllString(part.folded, ""))
		if folded == "" {
			continue
		}
		one := post{name: tidy(part), level: gradeLevel(part.folded), office: office.MatchString(folded),
			class: Classification{Domains: []string{}, Areas: []string{}}}
		one.generic = genericFunction.MatchString(folded) && only(part, gradeWord, officeWord)
		if !procurement.MatchString(folded) {
			one.class = ClassifyRomanian(part.String())
		}
		posts = append(posts, one)
	}
	return posts
}

func continues(first, last, part span) bool {
	words := strings.FieldsFunc(part.folded, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 || gradeWord.MatchString(words[0]) || continuation.MatchString(words[0]) ||
		strings.Count(last.folded, "(") > strings.Count(last.folded, ")") {
		return true
	}
	text := []rune(strings.TrimLeft(part.String(), " -–—.\"”“„"))
	head := []rune(strings.TrimLeft(first.String(), " -–—.\"”“„"))
	return len(text) > 0 && len(head) > 0 && unicode.IsLower(text[0]) && unicode.IsUpper(head[0]) &&
		!office.MatchString(strings.TrimSpace(edges.ReplaceAllString(part.folded, "")))
}

// only reports whether every word of a part, cleaned, is one of kinds.
func only(part span, kinds ...*regexp.Regexp) bool {
	for _, word := range strings.FieldsFunc(cleaned(part).folded, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if !slices.ContainsFunc(kinds, func(kind *regexp.Regexp) bool { return kind.MatchString(word) }) {
			return false
		}
	}
	return true
}

// cleaned drops the counts, norms, codes and studies of a part.
func cleaned(part span) span {
	for _, pattern := range noise {
		part = part.replace(pattern, " ")
	}
	return part
}

// tidy is a post as it reads, cleaned: "consilier, grad profesional IA" reads "Consilier IA".
func tidy(part span) string {
	part = cleaned(part).replace(classPhrase, " ").replace(gradePhrase, " ")
	part = part.replaceFunc(gradeGlued, unglue).replace(emptyParens, " ")
	words := strings.Fields(strings.ReplaceAll(part.String(), " ,", ","))
	for i, word := range words {
		if romanGrade.MatchString(Fold(strings.Trim(word, ",.;:()"))) {
			words[i] = strings.ToUpper(word)
		}
	}
	text := strings.Trim(edges.ReplaceAllString(strings.Join(words, " "), ""), ", ")
	return upperFirst(gradeComma.ReplaceAllString(commas.ReplaceAllString(text, ", "), " $1"))
}

func gradeLevel(folded string) string {
	if m := civilGrade.FindStringSubmatch(folded); m != nil {
		return gradeLevels[FirstOf(m[1], m[2])]
	}
	folded = gradeGlued.ReplaceAllStringFunc(stepPhrase.ReplaceAllString(classPhrase.ReplaceAllString(folded, " "), " "), unglue)
	if m := contractGrade.FindStringSubmatch(folded); m != nil {
		return gradeLevels[m[1]]
	}
	return ""
}

// unglue reads "IIS" as II and "I A" as IA.
func unglue(grade string) string {
	if grade == "i a" {
		return "ia"
	}
	return strings.TrimSuffix(grade, "s")
}

type unitMatch struct {
	from   int
	rank   unitRank
	name   string
	folded string
}

// unitsOf finds the departments a line names, in order; in an announcement a department's noun is capitalised, so
// "raporturi de serviciu" names none.
func unitsOf(s span, capital bool) []unitMatch {
	matches := unitNoun.FindAllStringSubmatchIndex(s.folded, -1)
	units := []unitMatch{}
	for i, m := range matches {
		start := m[4]
		if capital && !unicode.IsUpper(s.text[s.at(start)]) {
			continue
		}
		end := len(s.folded)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		rest := s.folded[m[5]:end]
		if e := unitEnd.FindStringIndex(rest); e != nil {
			end = m[5] + e[0]
		}
		name := s.cut(start, end)
		words := strings.Fields(name.String())
		if len(words) < 2 {
			continue
		}
		if len(words) > 8 {
			words = words[:8]
		}
		for len(words) > 2 && utf8.RuneCountInString(strings.Trim(words[len(words)-1], ".-–—")) <= 1 {
			words = words[:len(words)-1]
		}
		noun := Fold(words[0])
		if nom, ok := nominative[noun]; ok {
			words[0] = nom
		} else {
			words[0] = upperFirst(words[0])
		}
		from := m[0]
		if m[2] >= 0 {
			from = m[2]
		}
		units = append(units, unitMatch{from: from, rank: rankOf(noun), name: strings.TrimRight(strings.Join(words, " "), " -–—"),
			folded: Fold(strings.Join(words[1:], " "))})
	}
	return units
}

func rankOf(noun string) unitRank {
	switch {
	case strings.HasPrefix(noun, "serv"), strings.HasPrefix(noun, "secti"):
		return service
	case strings.HasPrefix(noun, "directi"), strings.HasPrefix(noun, "departament"):
		return directorate
	}
	return compartment
}

// decide reads a line's departments from the smallest up: the first one a rule names, procurement among them, gives
// the field; when none does, the smallest is the department, in no domain.
func decide(units []unitMatch) (string, Classification) {
	none := Classification{Domains: []string{}, Areas: []string{}}
	if len(units) == 0 {
		return "", none
	}
	ordered := slices.Clone(units)
	slices.SortStableFunc(ordered, func(a, b unitMatch) int { return int(a.rank) - int(b.rank) })
	for _, u := range ordered {
		if procurement.MatchString(u.folded) {
			return u.name, none
		}
		as := []string{}
		folded := notPersonnel.ReplaceAllString(u.folded, " ")
		for _, rule := range unitRules {
			if rule.pattern.MatchString(folded) {
				as = append(as, rule.as)
			}
		}
		if len(as) > 0 {
			return u.name, Classify(strings.Join(as, " "))
		}
	}
	return ordered[0].name, none
}

// withUnit adds the department's domains a post's function does not name; an IT department adds Sysadmin only to a
// post that names no IT area.
func withUnit(c, unit Classification) Classification {
	extra := Classification{Domains: []string{}, Areas: []string{}}
	for _, area := range unit.Areas {
		if !slices.Contains(c.Domains, DomainOf(area)) {
			extra.Areas = append(extra.Areas, area)
		}
	}
	for _, domain := range unit.Domains {
		if !slices.Contains(c.Domains, domain) {
			extra.Domains = append(extra.Domains, domain)
		}
	}
	return merge(c, extra)
}

// merge is the union of two classifications, in the order of Domains and Areas.
func merge(a, b Classification) Classification {
	c := Classification{Domains: []string{}, Areas: []string{}}
	for _, domain := range Domains {
		if slices.Contains(a.Domains, domain) || slices.Contains(b.Domains, domain) {
			c.Domains = append(c.Domains, domain)
		}
	}
	for _, area := range Areas {
		if slices.Contains(a.Areas, area) || slices.Contains(b.Areas, area) {
			c.Areas = append(c.Areas, area)
		}
	}
	return c
}

func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// span is a text and its folding, rune for rune, so a match in the folded text cuts the text as written.
type span struct {
	text   []rune
	folded string
}

func newSpan(s string) span {
	runes := []rune(s)
	return span{runes, foldRunes(runes)}
}

func (s span) String() string { return string(s.text) }

// at is the rune index of a byte offset in the folded text.
func (s span) at(i int) int { return utf8.RuneCountInString(s.folded[:i]) }

func (s span) cut(from, to int) span { return newSpan(string(s.text[s.at(from):s.at(to)])) }

func (s span) replace(pattern *regexp.Regexp, with string) span {
	return s.replaceFunc(pattern, func(string) string { return with })
}

// replaceFunc replaces each match with what with returns for its folded text; the replacement is folded already.
func (s span) replaceFunc(pattern *regexp.Regexp, with func(string) string) span {
	matches := pattern.FindAllStringIndex(s.folded, -1)
	if matches == nil {
		return s
	}
	var out []rune
	last := 0
	for _, m := range matches {
		out = append(out, s.text[s.at(last):s.at(m[0])]...)
		out = append(out, []rune(with(s.folded[m[0]:m[1]]))...)
		last = m[1]
	}
	out = append(out, s.text[s.at(last):]...)
	return newSpan(string(spaces.ReplaceAllString(string(out), " ")))
}
