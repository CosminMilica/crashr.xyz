package unit_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"jobs/internal/identity"
	"jobs/internal/importer"
	"jobs/internal/models"
	"jobs/internal/routes"
	"jobs/internal/services"
	"jobs/tests/testutil"
)

// memoryInsights records the query and answers with fixed counts.
type memoryInsights struct {
	counts *models.InsightCounts
	query  models.InsightQuery
	fail   error
}

func (m *memoryInsights) Insights(_ context.Context, _ identity.IdentityContext, q models.InsightQuery) (*models.InsightCounts, error) {
	m.query = q
	return m.counts, m.fail
}

var insightsNow = time.Date(2026, 11, 28, 15, 4, 5, 999, time.UTC)

func insightsHandler(repo *memoryInsights, ident *identity.IdentityContext) http.Handler {
	router := chi.NewRouter()
	clocked := services.NewInsightService(repo).WithClock(func() time.Time { return insightsNow })
	routes.Register(router, routes.Deps{DB: okPinger{}, Insights: clocked})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ident != nil {
			r = r.WithContext(identity.WithContext(r.Context(), *ident))
		}
		router.ServeHTTP(w, r)
	})
}

func TestInsightsRoute(t *testing.T) {
	repo := &memoryInsights{counts: &models.InsightCounts{Open: 3, New: 1, Closed: 2,
		Skills: []models.SkillCount{{Name: "Go", Must: 1, Nice: 1, New7d: 1}}, Past: map[string]int{"go": 5}}}
	dev := identity.Dev()
	status, body := testutil.Do(t, insightsHandler(repo, &dev), http.MethodGet, "/api/v1/insights", nil)
	if status != http.StatusOK || body["as_of"] != "2026-11-28T15:04:05Z" || body["open"] != 3.0 || body["new_7d"] != 1.0 || body["closed_7d"] != 2.0 {
		t.Fatalf("insights: %d %v", status, body)
	}
	if areas, _ := body["areas"].([]any); areas == nil || len(areas) != 0 {
		t.Fatalf("areas is an empty array, not null: %v", body["areas"])
	}
	if trend, _ := body["trend"].([]any); trend == nil || len(trend) != 0 {
		t.Fatalf("trend is an empty array, not null: %v", body["trend"])
	}
	skill := body["skills"].([]any)[0].(map[string]any)
	if skill["open"] != 2.0 || skill["share"] != 0.667 || skill["change_30d"] != -3.0 {
		t.Fatalf("skill: %v", skill)
	}
	want := models.InsightQuery{Areas: []string{}, Since: time.Date(2026, 11, 21, 15, 4, 5, 0, time.UTC), Limit: services.TopSkills,
		From: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC), Past: time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC)}
	if !repo.query.Since.Equal(want.Since) || !repo.query.From.Equal(want.From) || !repo.query.Past.Equal(want.Past) ||
		repo.query.Limit != want.Limit || len(repo.query.Areas) != 0 {
		t.Fatalf("query: %+v", repo.query)
	}

	status, _ = testutil.Do(t, insightsHandler(repo, &dev), http.MethodGet, "/api/v1/insights?area=Back%20End&area=%C8%98ales&area=back%20end&area=%20&days=1", nil)
	if status != http.StatusOK || len(repo.query.Areas) != 2 || repo.query.Areas[0] != "back end" || repo.query.Areas[1] != "sales" ||
		!repo.query.Past.IsZero() || !repo.query.From.Equal(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("areas are folded once each and skip change_30d; days=1 is today: %d %+v", status, repo.query)
	}

	for _, days := range []string{"0", "366", "abc", "1.5"} {
		status, body := testutil.Do(t, insightsHandler(repo, &dev), http.MethodGet, "/api/v1/insights?days="+days, nil)
		if status != http.StatusUnprocessableEntity || testutil.ErrorCode(body) != "VALIDATION_FAILED" || errorContext(body, "field") != "days" {
			t.Fatalf("days=%s: %d %v", days, status, body)
		}
	}
	if status, _ := testutil.Do(t, insightsHandler(repo, &dev), http.MethodGet, "/api/v1/insights?days=365", nil); status != http.StatusOK {
		t.Fatalf("days=365: %d", status)
	}
	if status, _ := testutil.Do(t, insightsHandler(repo, nil), http.MethodGet, "/api/v1/insights", nil); status != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", status)
	}
	repo.fail = errors.New("database down")
	if status, _ := testutil.Do(t, insightsHandler(repo, &dev), http.MethodGet, "/api/v1/insights", nil); status != http.StatusInternalServerError {
		t.Fatalf("a failed count: %d", status)
	}
}

func TestSummarizeSkills(t *testing.T) {
	summary := services.Summarize(insightsNow, &models.InsightCounts{Open: 3, Skills: []models.SkillCount{
		{Name: "Python", Must: 1}, {Name: "go", Must: 1, Nice: 1}, {Name: "Rust", Nice: 3},
	}, Past: map[string]int{"go": 2, "rust": 4}})
	got := summary.Skills
	if got[0].Open != 1 || got[0].Share != 0.333 || got[0].Change30d != nil {
		t.Fatalf("a skill missing from the past snapshot has no change: %+v", got[0])
	}
	if got[1].Open != 2 || got[1].Share != 0.667 || *got[1].Change30d != 0 {
		t.Fatalf("go: %+v", got[1])
	}
	if got[2].Open != 3 || got[2].Share != 1 || *got[2].Change30d != -1 {
		t.Fatalf("rust: %+v", got[2])
	}
	if summary.Areas == nil || summary.Trend == nil {
		t.Fatalf("lists are never nil: %+v", summary)
	}

	empty := services.Summarize(insightsNow, &models.InsightCounts{Skills: []models.SkillCount{{Name: "Go", Must: 1}}})
	if empty.Skills[0].Share != 0 || empty.Skills[0].Change30d != nil {
		t.Fatalf("an empty scope shares nothing: %+v", empty.Skills[0])
	}
}

// memorySnapshots counts the snapshots written.
type memorySnapshots struct {
	writes int
	fail   error
}

func (m *memorySnapshots) Snapshot(context.Context, time.Time) error {
	m.writes++
	return m.fail
}

func TestImporterWritesSnapshots(t *testing.T) {
	boards := []importer.Board{{Company: "A", Platform: "greenhouse", Board: "a"}}
	store := &memoryImports{jobs: map[string]models.ImportedJob{}}
	snapshots := &memorySnapshots{}
	im := importer.New(store, &fakeLister{}, boards, nil, freeLock, 0).WithSnapshots(snapshots)
	im.RunOnce(context.Background())
	if snapshots.writes != 1 {
		t.Fatalf("a run writes the snapshot: %d", snapshots.writes)
	}
	snapshots.fail = errors.New("database down")
	if results := im.RunOnce(context.Background()); len(results) != 1 || snapshots.writes != 2 {
		t.Fatalf("a failed snapshot is only logged: %+v %d", results, snapshots.writes)
	}
	busy := importer.New(store, &fakeLister{}, boards, nil, func(context.Context) (func(), bool, error) { return nil, false, nil }, 0).
		WithSnapshots(snapshots)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	busy.Run(ctx, time.Hour)
	if snapshots.writes != 3 {
		t.Fatalf("Run writes the snapshot when it starts: %d", snapshots.writes)
	}
	importer.New(store, &fakeLister{}, boards, nil, freeLock, 0).RunOnce(context.Background())
}

func TestCommonTitlesLeaveOutSeniorityAndSuffixes(t *testing.T) {
	titles := []string{
		"Senior DevOps Engineer", "DevOps Engineer - PHS @ING Hubs Romania", "devops engineer", "Lead DevOps Engineer II",
		"Cloud Engineer (f/m/d)", "Sr. Cloud Engineer, Payments", "Site Reliability Engineer | Remote", "Tech Lead", "  ",
		"Staff Platform Engineer, Agentic Engineering",
	}
	got := services.CommonTitles(titles, 3)
	want := []models.TitleCount{{Name: "DevOps Engineer", Open: 4}, {Name: "Cloud Engineer", Open: 2}, {Name: "Platform Engineer", Open: 1}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("title %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if all := services.CommonTitles(titles, 10); len(all) != 5 || all[4].Name != "Tech Lead" {
		t.Fatalf("a title that is only a level word keeps it: %+v", all)
	}
	if none := services.CommonTitles(nil, 8); none == nil || len(none) != 0 {
		t.Fatalf("no titles: %+v", none)
	}
}

func TestRoleCountsGroupAnAreasTitlesIntoFamilies(t *testing.T) {
	titles := []string{
		"Senior DevOps Engineer", "Cloud Engineer (Azure)", "AWS Cloud Engineer", "Site Reliability Engineer",
		"Staff Platform Engineer", "AI Platform Engineer", "MLOps Engineer", "Inginer DevOps", "Infrastructure Engineer",
		"Release Manager", "Technical Writer",
	}
	roles, other := services.RoleCounts("devops", titles)
	want := []models.TitleCount{{Name: "MLOps", Open: 2}, {Name: "Cloud", Open: 2}, {Name: "DevOps", Open: 2},
		{Name: "SRE", Open: 1}, {Name: "Platform", Open: 1}, {Name: "Infrastructure", Open: 1}, {Name: "Release & build", Open: 1}}
	if other != 1 || len(roles) != len(want) {
		t.Fatalf("roles %+v, other %d", roles, other)
	}
	for i := range want {
		if roles[i] != want[i] {
			t.Fatalf("role %d: got %+v, want %+v", i, roles[i], want[i])
		}
	}
	if roles, other := services.RoleCounts("product", titles); len(roles) != 0 || roles == nil || other != 0 {
		t.Fatalf("an area without families: %+v %d", roles, other)
	}
	if roles, _ := services.RoleCounts("backend", []string{"Java Developer", "Programator .NET", "Node.js Engineer"}); len(roles) != 3 {
		t.Fatalf("backend by language: %+v", roles)
	}
}
