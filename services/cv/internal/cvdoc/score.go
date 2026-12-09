package cvdoc

import (
	_ "embed"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"cv/internal/models"
)

// The match score as Find jobs shows it: a port of matchJob with a person in apps/frontend/src/features/jobs/match.ts.
// Both read the same cases (apps/frontend/src/test/match-eval/match-cases.json) in their tests, so a change to one
// that the other does not follow fails.

//go:embed areas.json
var areasJSON []byte

// areaRules are the jobs service's title patterns per area; the web app holds the same file
// (apps/frontend/src/features/jobs/areas.json), kept identical by a test.
var areaRules = func() map[string]*regexp.Regexp {
	patterns := map[string]string{}
	if err := json.Unmarshal(areasJSON, &patterns); err != nil {
		panic(err)
	}
	rules := map[string]*regexp.Regexp{}
	for area, pattern := range patterns {
		rules[area] = regexp.MustCompile(pattern)
	}
	return rules
}()

// marks are the letters Unicode decomposes into a base letter and a mark, as the web app's normalize("NFD") strips
// them; letters it does not decompose (ł, ø, đ, ß) stay.
var marks = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ā", "a", "ă", "a", "ą", "a",
	"ç", "c", "ć", "c", "č", "c", "ď", "d", "è", "e", "é", "e", "ê", "e", "ë", "e", "ē", "e", "ė", "e", "ę", "e", "ě", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ī", "i", "į", "i", "ľ", "l", "ĺ", "l", "ñ", "n", "ń", "n", "ň", "n",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ō", "o", "ő", "o", "ŕ", "r", "ř", "r",
	"ś", "s", "š", "s", "ş", "s", "ș", "s", "ť", "t", "ţ", "t", "ț", "t",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ū", "u", "ů", "u", "ű", "u", "ý", "y", "ÿ", "y", "ź", "z", "ż", "z", "ž", "z",
)

func foldTitle(value string) string { return marks.Replace(strings.ToLower(value)) }

func areasOf(title string) []string {
	folded := foldTitle(title)
	areas := []string{}
	for area, rule := range areaRules {
		if rule.MatchString(folded) {
			areas = append(areas, area)
		}
	}
	return areas
}

// Person is what the score knows about the person beyond skills.
type Person struct {
	Years          int
	Areas          []string
	Recent         map[string]bool
	Titles         []string
	Languages      []string
	Certifications []string
	City           string
	WorkModes      []string
	Relocates      bool
	// Levels and Domains are the levels and fields of work the person wants; the fit reads them.
	Levels  []string
	Domains []string
}

const recentYears = 3

var month = regexp.MustCompile(`^(\d{4})-(\d{2})$`)

func monthOf(value string, fallback int) int {
	parts := month.FindStringSubmatch(value)
	if parts == nil {
		return fallback
	}
	return atoi(parts[1])*12 + atoi(parts[2]) - 1
}

func atoi(digits string) int {
	n := 0
	for _, r := range digits {
		n = n*10 + int(r-'0')
	}
	return n
}

// PersonOf reads the person from a profile as the web app's personOf does.
func PersonOf(profile models.Profile, now time.Time) Person {
	titles := []string{}
	for _, title := range append(append(append([]string{}, profile.TargetRoles...), roleTitles(profile)...), strings.Split(profile.Headline, "|")...) {
		if title = strings.TrimSpace(title); title != "" {
			titles = append(titles, title)
		}
	}
	thisMonth := now.Year()*12 + int(now.Month()) - 1
	first := -1
	recent := map[string]bool{}
	for _, role := range profile.Experience {
		if month.MatchString(role.Start) && (first < 0 || monthOf(role.Start, 0) < first) {
			first = monthOf(role.Start, 0)
		}
		if monthOf(strings.TrimSpace(role.End), thisMonth) < thisMonth-recentYears*12 {
			continue
		}
		skills := append([]string{}, role.Tools...)
		for _, bullet := range role.Bullets {
			skills = append(skills, bullet.Skills...)
		}
		for _, note := range role.Notes {
			skills = append(skills, note.Skills...)
		}
		for _, skill := range skills {
			recent[skillKey(skill)] = true
		}
	}
	years := 0
	if first >= 0 {
		years = max(0, (thisMonth-first)/12)
	}
	areas := []string{}
	for _, title := range titles {
		for _, area := range areasOf(title) {
			if !slices.Contains(areas, area) {
				areas = append(areas, area)
			}
		}
	}
	person := Person{Years: years, Areas: areas, Recent: recent, Titles: titles, City: profile.City,
		WorkModes: profile.WorkModes, Relocates: profile.OpenToRelocation, Languages: []string{}, Certifications: []string{},
		Levels: profile.TargetSeniority, Domains: profile.Domains}
	for _, language := range profile.Languages {
		person.Languages = append(person.Languages, language.Name)
	}
	for _, certification := range profile.Certifications {
		person.Certifications = append(person.Certifications, certification.Name)
	}
	return person
}

func roleTitles(profile models.Profile) []string {
	titles := make([]string, 0, len(profile.Experience))
	for _, role := range profile.Experience {
		titles = append(titles, role.Role)
	}
	return titles
}

var near = map[string][]string{
	"DevOps": {"Sysadmin"}, "Sysadmin": {"DevOps"}, "Backend": {"Full stack"}, "Full stack": {"Backend", "Frontend"},
	"Frontend": {"Full stack"}, "Data": {"AI"}, "AI": {"Data"},
}

var titleNoise = func() map[string]bool {
	words := map[string]bool{}
	for _, word := range strings.Fields(`senior sr junior jr lead leader principal staff head chief intern internship trainee mid
		medior i ii iii iv v engineer engineering developer development specialist expert consultant professional associate
		officer team remote hybrid and or of the for with in at to a an de si pentru la cu m f x d w`) {
		words[word] = true
	}
	return words
}()

var notWord = regexp.MustCompile(`[^\pL\pN+#]+`)

func titleWords(title string) map[string]bool {
	words := map[string]bool{}
	for _, word := range notWord.Split(foldTitle(title), -1) {
		if utf8.RuneCountInString(word) > 1 && !titleNoise[word] {
			words[word] = true
		}
	}
	return words
}

func nearTo(area string, areas []string) bool {
	return slices.ContainsFunc(near[area], func(other string) bool { return slices.Contains(areas, other) })
}

// titleFit is 1 for a job in one of the person's areas, 0.5 in a near one, raised by the share of the job title's
// words one of their titles has; ok is false when the job or the person names no area.
func titleFit(job models.Job, person Person) (fit float64, ok bool) {
	if len(job.Areas) == 0 || len(person.Areas) == 0 {
		return 0, false
	}
	area := 0.0
	switch {
	case slices.ContainsFunc(job.Areas, func(a string) bool { return slices.Contains(person.Areas, a) }):
		area = 1
	case slices.ContainsFunc(job.Areas, func(a string) bool { return nearTo(a, person.Areas) }):
		area = 0.5
	}
	words := titleWords(job.Title)
	shared := 0.0
	if len(words) > 0 {
		for _, title := range person.Titles {
			count := 0
			for word := range titleWords(title) {
				if words[word] {
					count++
				}
			}
			shared = math.Max(shared, float64(count)/float64(len(words)))
		}
	}
	return math.Max(area, shared), true
}

var levelRank = []string{"junior", "mid", "senior", "lead"}
var levelYears = map[string]int{"mid": 2, "senior": 5, "lead": 7}
var titleLevels = []struct {
	level   string
	pattern *regexp.Regexp
}{
	{"lead", regexp.MustCompile(`(?i)\b(?:lead|leader|principal|staff|head of|architect)\b`)},
	{"senior", regexp.MustCompile(`(?i)\b(?:senior|sr)\b`)},
}

func levelOf(job models.Job) string {
	named := ""
	for _, rule := range titleLevels {
		if rule.pattern.MatchString(job.Title) {
			named = rule.level
			break
		}
	}
	if slices.Index(levelRank, named) > slices.Index(levelRank, job.Level) {
		return named
	}
	return job.Level
}

func levelFromYears(years int) string {
	switch {
	case years >= 7:
		return "lead"
	case years >= 5:
		return "senior"
	case years >= 2:
		return "mid"
	}
	return "junior"
}

func yearsRequired(job models.Job) int {
	if job.YearsRequired == nil {
		return 0
	}
	return *job.YearsRequired
}

func seniorityFactor(job models.Job, years int) float64 {
	asked := yearsRequired(job)
	if asked == 0 {
		asked = levelYears[levelOf(job)]
	}
	if asked <= years {
		return 1
	}
	return math.Max(0.5, 1-float64(asked-years)*0.1)
}

func outgrown(job models.Job, years int) bool {
	level := levelOf(job)
	if level == "" && yearsRequired(job) > 0 {
		level = levelFromYears(yearsRequired(job))
	}
	return level != "" && slices.Index(levelRank, levelFromYears(years))-slices.Index(levelRank, level) >= 2
}

var languages = map[string][]string{
	"english": {"english", "engleza"}, "romanian": {"romanian", "romana"}, "german": {"german", "germana"}, "french": {"french", "franceza"},
	"italian": {"italian", "italiana"}, "spanish": {"spanish", "spaniola"}, "dutch": {"dutch", "olandeza"}, "hungarian": {"hungarian", "maghiara"},
	"polish": {"polish", "poloneza"}, "portuguese": {"portuguese", "portugheza"}, "czech": {"czech", "ceha"}, "russian": {"russian", "rusa"},
	"turkish": {"turkish", "turca"}, "swedish": {"swedish", "suedeza"}, "japanese": {"japanese", "japoneza"}, "chinese": {"chinese", "mandarin", "chineza"},
}

var languageOf = func() map[string]string {
	m := map[string]string{}
	for language, names := range languages {
		for _, name := range names {
			m[name] = language
		}
	}
	return m
}()

var languageWords = func() *regexp.Regexp {
	names := make([]string, 0, len(languageOf))
	for name := range languageOf {
		names = append(names, name)
	}
	return regexp.MustCompile(`\b(` + strings.Join(names, "|") + `)\b`)
}()

var (
	certifications = regexp.MustCompile(`\b(ccna|ccnp|ccie|cka|ckad|cks|cissp|cism|cisa|oscp|ceh|itil|pmp|prince2|acca|cfa|cima|cpa|frm|rhcsa|rhce|lpic|aws certified|az-\d{3}|terraform associate)\b`)
	languageSkill  = regexp.MustCompile(`languag|fluent|speak|spoken|written|proficien|native|\b[abc][12]\b|level|communicat|required|mandatory|limba|vorbit|scris|nivel|obligatori`)
	certified      = regexp.MustCompile(`certif|credential|foundation`)
	soft           = regexp.MustCompile(`plus|ideal|optional|advantage|nice to have|bonus|prefer|desirabl|or equivalent|or similar|such as|e\.g\.|\bor\b|\bsau\b|avantaj|de preferat|constituie`)
	sentences      = regexp.MustCompile(`;|\.\s`)
	unchecked      = regexp.MustCompile(`communicat|team ?player|team spirit|problem[- ]solv|attitude|motivat|eager|passion|self[- ]starter|detail[- ]oriented|` +
		`proactive|curious|willing|ownership|interpersonal|emotional intelligence|fast[- ]paced|ability to (?:work|learn|adapt|thrive|analy)|` +
		`comunicare|spirit de echipa|orientat|dornic|pasiune|seriozitate|\benglish\b|\bengleza\b|` +
		`\d+\s*\+?\s*(?:(?:-|to)\s*\d+\s*)?(?:years?|yrs|ani)\b`)
	dashes = strings.NewReplacer("–", "-", "—", "-")
)

func languagesKnown(person Person) map[string]bool {
	listed := person.Languages
	if len(listed) == 0 {
		listed = []string{"English", "Romanian"}
	}
	known := map[string]bool{}
	for _, name := range listed {
		folded := strings.TrimSpace(foldTitle(name))
		if language, ok := languageOf[folded]; ok {
			folded = language
		}
		known[folded] = true
	}
	return known
}

// hardMissing counts what the job requires that the profile does not show, as the web app's hardMissing reads it.
func hardMissing(job models.Job, person Person) int {
	known := languagesKnown(person)
	held := make([]string, len(person.Certifications))
	for i, name := range person.Certifications {
		held[i] = foldTitle(name)
	}
	heldText := strings.Join(held, " | ")
	missing := map[string]bool{}
	if len(job.Qualifications) == 0 {
		for _, item := range job.MustHave {
			if language, ok := languageOf[strings.TrimSpace(foldTitle(item))]; ok && !known[language] {
				missing[language] = true
			}
		}
	}
	for _, line := range job.Qualifications {
		for _, sentence := range sentences.Split(line, -1) {
			folded := foldTitle(sentence)
			if soft.MatchString(folded) {
				continue
			}
			if languageSkill.MatchString(folded) && strings.Contains(strings.TrimSpace(folded), " ") {
				for _, word := range languageWords.FindAllStringSubmatch(folded, -1) {
					if language := languageOf[word[1]]; !known[language] {
						missing[language] = true
					}
				}
			}
			if certified.MatchString(folded) && strings.Count(folded, ",") < 2 {
				for _, name := range certifications.FindAllStringSubmatch(folded, -1) {
					if !strings.Contains(heldText, name[1]) {
						missing[name[1]] = true
					}
				}
			}
		}
	}
	return len(missing)
}

// unread counts the ad's requirement lines that name none of its requirements, as the web app's unreadLines.
func unread(job models.Job, requirements []string) int {
	names := []string{}
	for _, item := range requirements {
		group := []string{item}
		for _, same := range skillMap.Same {
			if skillKey(same[0]) == skillKey(item) {
				group = same
				break
			}
		}
		for _, name := range group {
			if strings.TrimSpace(name) != "" {
				names = append(names, regexp.QuoteMeta(name))
			}
		}
	}
	var named *regexp.Regexp
	if len(names) > 0 {
		named = regexp.MustCompile(`(?i)(^|[^\pL\pN_+#])(?:` + strings.Join(names, "|") + `)($|[^\pL\pN_+#])`)
	}
	count := 0
	for _, line := range job.Qualifications {
		trimmed := strings.TrimSpace(line)
		if len(strings.Fields(trimmed)) >= 3 && !strings.HasSuffix(trimmed, ":") &&
			!unchecked.MatchString(dashes.Replace(foldTitle(line))) && (named == nil || !named.MatchString(line)) {
			count++
		}
	}
	return count
}

func plain(value string) string { return strings.TrimSpace(foldTitle(value)) }

// placeRulesOut reports whether the person's place and work modes rule the job out, as the web app's knockoutFor.
func placeRulesOut(job models.Job, person Person) bool {
	far := job.City != "" && strings.TrimSpace(person.City) != "" && plain(job.City) != plain(person.City) && !person.Relocates
	mode := job.WorkMode
	if mode != "" && len(person.WorkModes) > 0 && !slices.Contains(person.WorkModes, mode) && !(mode == "onsite" && !far) {
		return true
	}
	return far && mode != "remote"
}

const (
	prior        = 10.0
	unreadWeight = 3.0
	depth        = 0.7
	overFactor   = 0.9
	hardCap      = 40
	// The score is scaled from meaningLow to meaningHigh as the ad's similarity to the person's roles rises from
	// lowMeaning to highMeaning (match.ts, the same numbers).
	lowMeaning  = 0.5
	highMeaning = 0.7
	meaningLow  = 0.6
	meaningHigh = 1.1
)

// meaningFactor scales the score by how close the ad reads to the person's target roles: a role by another name still
// counts, and one in another field costs 40%. An unknown similarity leaves the score as it is.
func meaningFactor(similarity *float64) float64 {
	if similarity == nil || math.IsNaN(*similarity) {
		return 1
	}
	place := math.Min(1, math.Max(0, (*similarity-lowMeaning)/(highMeaning-lowMeaning)))
	return meaningLow + (meaningHigh-meaningLow)*place
}

// ScoreJob is the match score Find jobs shows for the job: the requirements met (a skill not used in a recent role
// counts depth of itself, a language counts when the person speaks it), each unread requirement line met by half,
// drawn toward 50% by prior; lowered for missing years, an outgrown level and a role away from the person's, scaled by
// how close the ad reads to the person's target roles when the jobs service says, and
// capped at hardCap for a requirement the profile lacks or a place it rules out.
func ScoreJob(job Job, skills []string, person Person) int {
	have := map[string]string{}
	for _, skill := range skills {
		if key := skillKey(skill); key != "" {
			if _, ok := have[key]; !ok {
				have[key] = skill
			}
		}
	}
	speaks := languagesKnown(person)
	nice := map[string]bool{}
	for _, item := range job.NiceToHave {
		nice[lc(item)] = true
	}
	total, got := 0.0, 0.0
	for _, item := range job.Keywords {
		weight := 4.0
		if nice[lc(item)] {
			weight = 2
		}
		total += weight
		key := skillKey(item)
		language, isLanguage := languageOf[strings.TrimSpace(foldTitle(item))]
		via, _ := closeTo(item, have)
		switch {
		case isLanguage && speaks[language], !isLanguage && covered(item, have):
			factor := 1.0
			if !isLanguage && !recentlyUsed(key, person.Recent) {
				factor = depth
			}
			got += weight * factor
		case !isLanguage && len(via) > 0:
			got += weight / 2
		}
	}
	lines := float64(unread(job.Job, job.Keywords))
	if total == 0 && lines == 0 {
		return 0
	}
	skillScore := math.Round((got + (lines*unreadWeight+prior)/2) / (total + lines*unreadWeight + prior) * 100)
	over := 1.0
	if outgrown(job.Job, person.Years) {
		over = overFactor
	}
	fit := 1.0
	if value, ok := titleFit(job.Job, person); ok {
		fit = 0.6 + 0.4*value
	}
	score := int(math.Round(skillScore * seniorityFactor(job.Job, person.Years) * over * fit * meaningFactor(job.RoleSimilarity)))
	if hardMissing(job.Job, person) > 0 || placeRulesOut(job.Job, person) {
		score = min(score, hardCap)
	}
	return score
}

func recentlyUsed(key string, recent map[string]bool) bool {
	if recent[key] {
		return true
	}
	for _, tool := range coverBy[key] {
		if recent[tool] {
			return true
		}
	}
	return false
}
