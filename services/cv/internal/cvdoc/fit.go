package cvdoc

import (
	"math"
	"slices"
	"strings"
)

// The fit score from 1 to 5, rule for rule as the web app's fit.ts (docs/plans/2026-12-09-fit-score.md): a weighted
// sum of the match, the place and the preferences, put through a fixed curve and capped for a missing requirement or
// a place ruled out. A job whose ad gave no requirements is not scored. The shared cases (match-cases.json, "fits")
// keep both the same.
const (
	weightMatch       = 0.85
	weightPlace       = 0.1
	weightPreferences = 0.05
	fitCap            = 2.0
	fitMove           = 0.75
	fitOtherMode      = 0.5
	fewRequirements   = 3
)

var fitCurve = [][2]float64{{0, 0}, {0.2, 0.1}, {0.4, 0.3}, {0.55, 0.75}, {0.7, 0.9}, {1, 1}}

// Fit is a job's fit for the person; Fit is 0 and Scored false when the ad gave no requirements to score against.
type Fit struct {
	Fit    float64
	Scored bool
	Raw    float64
	Capped bool
	Rough  bool
}

func fitCurveAt(raw float64) float64 {
	x := math.Min(1, math.Max(0, raw))
	for i := 1; i < len(fitCurve); i++ {
		x0, y0, x1, y1 := fitCurve[i-1][0], fitCurve[i-1][1], fitCurve[i][0], fitCurve[i][1]
		if x <= x1 {
			return y0 + ((x-x0)/(x1-x0))*(y1-y0)
		}
	}
	return 1
}

func placeCity(value string) string {
	if folded := plain(value); folded != "bucuresti" {
		return folded
	}
	return "bucharest"
}

func otherCity(job Job, person Person) bool {
	return job.City != "" && strings.TrimSpace(person.City) != "" && placeCity(job.City) != placeCity(person.City)
}

func fitPlace(job Job, person Person) (float64, bool) {
	if job.City == "" && job.WorkMode == "" {
		return 0, false
	}
	if placeRulesOut(job.Job, person) {
		return 0, true
	}
	if job.WorkMode == "remote" {
		return 1, true
	}
	city, mode := 1.0, 1.0
	if otherCity(job, person) {
		city = fitMove
	}
	if job.WorkMode != "" && len(person.WorkModes) > 0 && !slices.Contains(person.WorkModes, job.WorkMode) {
		mode = fitOtherMode
	}
	return city * mode, true
}

func fitLevel(job Job) string {
	if level := levelOf(job.Job); level != "" {
		return level
	}
	if years := yearsRequired(job.Job); years > 0 {
		return levelFromYears(years)
	}
	return ""
}

func targetLevel(level string) string {
	switch level {
	case "intern":
		return "junior"
	case "principal":
		return "lead"
	}
	return level
}

func fitPreferences(job Job, person Person) (float64, bool) {
	sum, known := 0.0, 0
	if level := fitLevel(job); len(person.Levels) > 0 && level != "" {
		distance := len(levelRank)
		for _, wanted := range person.Levels {
			gap := slices.Index(levelRank, targetLevel(wanted)) - slices.Index(levelRank, level)
			distance = min(distance, max(gap, -gap))
		}
		if distance < 2 {
			sum++
		}
		known++
	}
	if len(person.Domains) > 0 && len(job.Domains) > 0 {
		if slices.ContainsFunc(job.Domains, func(domain string) bool { return slices.Contains(person.Domains, domain) }) {
			sum++
		}
		known++
	}
	if known == 0 {
		return 0, false
	}
	return sum / float64(known), true
}

// FitOf is the fit Find jobs shows for the job, from 1.0 to 5.0 with one decimal; none for a job whose ad gave no
// requirements, since place and preferences alone say nothing about whether the person can do it.
func FitOf(job Job, skills []string, person Person) Fit {
	read := len(job.Keywords)
	lines := unread(job.Job, job.Keywords)
	total, sum := 0.0, 0.0
	if read+lines > 0 {
		total += weightMatch
		sum += weightMatch * (float64(ScoreJob(job, skills, person)) / 100)
	}
	if value, ok := fitPlace(job, person); ok {
		total += weightPlace
		sum += weightPlace * value
	}
	if value, ok := fitPreferences(job, person); ok {
		total += weightPreferences
		sum += weightPreferences * value
	}
	raw := 0.0
	if total > 0 {
		raw = sum / total
	}
	capped := hardMissing(job.Job, person) > 0 || placeRulesOut(job.Job, person)
	if read+lines == 0 {
		return Fit{Raw: raw, Capped: capped}
	}
	fit := math.Round((1+4*fitCurveAt(raw))*10) / 10
	if capped {
		fit = math.Min(fit, fitCap)
	}
	rough := read+lines > 0 && (read < fewRequirements || read < lines)
	return Fit{Fit: fit, Scored: true, Raw: raw, Capped: capped, Rough: rough}
}
