package services

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"jobs/internal/data/repositories"
	"jobs/internal/extract"
	"jobs/internal/identity"
	"jobs/internal/models"
)

const (
	// DefaultDays and MaxDays bound GET /insights's trend window.
	DefaultDays = 90
	MaxDays     = 365
	// TopSkills and TopTitles cap the skills and titles GET /insights returns.
	TopSkills = 40
	TopTitles = 8
	// RecentDays is the window of new_7d and closed_7d; ChangeDays the one of change_30d.
	RecentDays = 7
	ChangeDays = 30
)

// InsightService sums up the catalog jobs for GET /insights.
type InsightService struct {
	repo repositories.InsightRepository
	now  func() time.Time
}

func NewInsightService(repo repositories.InsightRepository) *InsightService {
	return &InsightService{repo: repo, now: time.Now}
}

// WithClock returns a copy that reads the time from now.
func (s *InsightService) WithClock(now func() time.Time) *InsightService {
	clocked := *s
	clocked.now = now
	return &clocked
}

// InsightQuery is GET /insights's query string as sent.
type InsightQuery struct {
	Areas []string
	Days  string
}

func (s *InsightService) Insights(ctx context.Context, ident identity.IdentityContext, query InsightQuery) (*models.Insights, error) {
	if err := requireSubject(ident); err != nil {
		return nil, err
	}
	areas, days, err := CleanInsightQuery(query)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC().Truncate(time.Second)
	year, month, date := now.Date()
	today := time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
	q := models.InsightQuery{Areas: areas, Since: now.AddDate(0, 0, -RecentDays), Limit: TopSkills, From: today.AddDate(0, 0, 1-days)}
	if len(areas) == 0 {
		q.Past = today.AddDate(0, 0, -ChangeDays)
	}
	counts, err := s.repo.Insights(ctx, ident, q)
	if err != nil {
		return nil, err
	}
	insights := Summarize(now, counts)
	if len(areas) == 1 {
		insights.Roles, insights.RolesOther = RoleCounts(areas[0], counts.Titles)
	}
	return insights, nil
}

// RoleCounts counts the titles by the role families of the area (folded), most open first, and the titles in
// none; no families and 0 for an area without them.
func RoleCounts(area string, titles []string) ([]models.TitleCount, int) {
	name := ""
	for _, known := range extract.Areas {
		if extract.Fold(known) == area {
			name = known
		}
	}
	roles := []models.TitleCount{}
	if len(extract.AreaRoles[name]) == 0 {
		return roles, 0
	}
	counts, other := map[string]int{}, 0
	for _, title := range titles {
		if role := extract.RoleOf(name, title); role != "" {
			counts[role]++
		} else {
			other++
		}
	}
	for _, r := range extract.AreaRoles[name] {
		if counts[r.Name] > 0 {
			roles = append(roles, models.TitleCount{Name: r.Name, Open: counts[r.Name]})
		}
	}
	slices.SortStableFunc(roles, func(a, b models.TitleCount) int { return b.Open - a.Open })
	return roles, other
}

// CleanInsightQuery folds the areas, as GET /jobs does, and validates the trend window.
func CleanInsightQuery(q InsightQuery) ([]string, int, error) {
	areas := []string{}
	for _, area := range q.Areas {
		if area = strings.TrimSpace(extract.Fold(area)); area != "" && !slices.Contains(areas, area) {
			areas = append(areas, area)
		}
	}
	days := DefaultDays
	if raw := strings.TrimSpace(q.Days); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > MaxDays {
			return nil, 0, invalid("days", fmt.Sprintf("'days' must be from 1 to %d", MaxDays))
		}
		days = parsed
	}
	return areas, days, nil
}

// Summarize completes the counts: each skill's open jobs, its share of the open jobs and its change since the past
// snapshot.
func Summarize(now time.Time, c *models.InsightCounts) *models.Insights {
	skills := make([]models.SkillCount, len(c.Skills))
	for i, skill := range c.Skills {
		skill.Open = skill.Must + skill.Nice
		if c.Open > 0 {
			skill.Share = math.Round(float64(skill.Open)/float64(c.Open)*1000) / 1000
		}
		if past, ok := c.Past[strings.ToLower(skill.Name)]; ok {
			change := skill.Open - past
			skill.Change30d = &change
		}
		skills[i] = skill
	}
	return &models.Insights{
		AsOf: now, Open: c.Open, New7d: c.New, Closed7d: c.Closed,
		Areas: nonNilList(c.Areas), Skills: skills, Titles: CommonTitles(c.Titles, TopTitles), Roles: []models.TitleCount{},
		Trend: nonNilList(c.Trend),
	}
}

var (
	titleSuffix = regexp.MustCompile(`\s+[-–—|@]\s*|\s*[(\[,]`)
	titleLevel  = regexp.MustCompile(`(?i)^(?:(?:senior|sr\.?|junior|jr\.?|lead|principal|staff|mid(?:-level)?|medior|middle|intern|trainee|entry[- ]level|expert|associate)\s+)+`)
	titleGrade  = regexp.MustCompile(`(?i)\s+(?:i{1,3}|iv|v|[1-5])$`)
)

// CommonTitles counts the titles without their seniority ("Senior", "II") and what follows a dash, an @ or a
// bracket, case-insensitively, under their most common spelling; the most common first, at most limit.
func CommonTitles(titles []string, limit int) []models.TitleCount {
	counts := map[string]int{}
	spellings := map[string]map[string]int{}
	for _, title := range titles {
		title = titleSuffix.Split(title, 2)[0]
		title = strings.Join(strings.Fields(titleGrade.ReplaceAllString(titleLevel.ReplaceAllString(strings.TrimSpace(title), ""), "")), " ")
		if title == "" {
			continue
		}
		key := strings.ToLower(title)
		counts[key]++
		if spellings[key] == nil {
			spellings[key] = map[string]int{}
		}
		spellings[key][title]++
	}
	common := make([]models.TitleCount, 0, len(counts))
	for key, open := range counts {
		name, most := "", 0
		for spelling, n := range spellings[key] {
			if n > most || n == most && spelling < name {
				name, most = spelling, n
			}
		}
		common = append(common, models.TitleCount{Name: name, Open: open})
	}
	slices.SortFunc(common, func(a, b models.TitleCount) int {
		if a.Open != b.Open {
			return b.Open - a.Open
		}
		return strings.Compare(a.Name, b.Name)
	})
	return common[:min(limit, len(common))]
}

func nonNilList[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
