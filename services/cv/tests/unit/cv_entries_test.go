package unit_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"cv/internal/apperrors"
	"cv/internal/cvdoc"
	"cv/internal/models"
	"cv/tests/testutil"
)

// entriesProfile is the sample profile with a project and a second school, to add from.
func entriesProfile(t *testing.T) models.Profile {
	profile := sampleProfile(t)
	profile.Projects = []models.Project{{ID: "p1", Name: "Home lab", Role: "Maintainer", Start: "2023-06",
		Bullets: []models.Bullet{{Text: "Provisioned 12 containers"}}}}
	profile.Education = append(profile.Education, models.Education{ID: "e2", Level: "master", Field: "Data", StartYear: "2021"})
	return profile
}

// readyForEntries is a ready CV of the sample profile, with the sources serving entriesProfile.
func readyForEntries(t *testing.T) (*cvHarness, http.Handler, string, models.CvDocument) {
	h, handler := newCvHarness(t)
	h.sources.profile = entriesProfile(t)
	_, cv := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": jobID})
	id := cv["id"].(string)
	h.repo.ready(t, id)
	_, got := testutil.Do(t, handler, http.MethodGet, cvsPath+"/"+id, nil)
	return h, handler, id, decodeAs[models.CvDocument](t, got["tailored"])
}

func decodeAs[T any](t *testing.T, value any) T {
	t.Helper()
	var out T
	raw, _ := json.Marshal(value)
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// baseEdit keeps the document's text, without the roles and projects.
func baseEdit(document models.CvDocument) map[string]any {
	return map[string]any{"headline": document.Headline, "summary": document.Summary, "skills": document.Skills, "additional": document.Additional}
}

func TestProfileEntriesThroughRoutes(t *testing.T) {
	h, handler := newCvHarness(t)
	h.sources.profile = entriesProfile(t)
	if status, _ := testutil.Do(t, handler, http.MethodGet, cvsPath+"/"+uuid.NewString()+"/profile-entries", nil); status != http.StatusNotFound {
		t.Fatalf("unknown CV: %d", status)
	}
	_, cv := testutil.Do(t, handler, http.MethodPost, cvsPath, map[string]any{"job_id": jobID})
	path := cvsPath + "/" + cv["id"].(string) + "/profile-entries"
	if status, body := testutil.Do(t, handler, http.MethodGet, path, nil); status != http.StatusConflict || testutil.ErrorCode(body) != "CONSTRAINT_VIOLATION" {
		t.Fatalf("not ready: %d %v", status, body)
	}
	h.repo.ready(t, cv["id"].(string))
	status, body := testutil.Do(t, handler, http.MethodGet, path, nil)
	if status != http.StatusOK {
		t.Fatalf("entries: %d %v", status, body)
	}
	profile := entriesProfile(t)
	want := models.ProfileEntries{Experience: []models.ProfileRole{}, Projects: []models.ProfileProject{}, Education: []models.ProfileEducation{}}
	for _, role := range profile.Experience {
		want.Experience = append(want.Experience, models.ProfileRole{ID: role.ID, RoleSection: cvdoc.RoleEntry(role, cvdoc.English)})
	}
	for _, project := range profile.Projects {
		want.Projects = append(want.Projects, models.ProfileProject{ID: project.ID, ProjectSection: cvdoc.ProjectEntry(project, cvdoc.English)})
	}
	for _, item := range profile.Education {
		want.Education = append(want.Education, models.ProfileEducation{ID: item.ID, EducationLine: cvdoc.EducationEntry(item, cvdoc.English)})
	}
	equal(t, decodeAs[models.ProfileEntries](t, body), want)
	role := body["experience"].([]any)[0].(map[string]any)
	if role["id"] != "r1" || role["role"] != "DevOps Engineer" || body["education"].([]any)[1].(map[string]any)["id"] != "e2" {
		t.Fatalf("wire shape: %v", body)
	}

	h.sources.profile.Experience, h.sources.profile.Projects, h.sources.profile.Education = nil, nil, nil
	if _, empty := testutil.Do(t, handler, http.MethodGet, path, nil); empty["experience"] == nil || empty["projects"] == nil || empty["education"] == nil {
		t.Fatalf("lists are never null: %v", empty)
	}
	h.sources.profileErr = apperrors.NewDependencyUnavailable("profile")
	if status, body := testutil.Do(t, handler, http.MethodGet, path, nil); status != http.StatusServiceUnavailable {
		t.Fatalf("profile unavailable: %d %v", status, body)
	}
}

func TestEditingEntriesKeepsMovesRemovesAndAdds(t *testing.T) {
	h, handler, id, document := readyForEntries(t)
	tailored := cvsPath + "/" + id + "/tailored"
	profile := entriesProfile(t)

	edit := baseEdit(document)
	edit["experience_entries"] = []map[string]any{
		{"profile": "r1", "bullets": []string{" Built the Terraform modules. ", ""}},
		{"cv": 1, "bullets": []string{"Kept the office servers patched."}},
	}
	edit["project_entries"] = []map[string]any{{"profile": "p1", "bullets": []string{"Runs a home lab."}}}
	edit["education_entries"] = []map[string]any{{"profile": "e2", "bullets": []string{"ignored"}}, {"cv": 0}}
	status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit)
	if status != http.StatusOK {
		t.Fatalf("edit: %d %v", status, body)
	}
	saved := decodeAs[models.CvDocument](t, body["tailored"])
	added := cvdoc.RoleEntry(profile.Experience[0], cvdoc.English)
	equal(t, saved.Experience, []models.RoleSection{
		{Role: added.Role, Meta: added.Meta, Bullets: []string{"Built the Terraform modules."}},
		{Role: document.Experience[1].Role, Meta: document.Experience[1].Meta, Bullets: []string{"Kept the office servers patched."}},
	})
	project := cvdoc.ProjectEntry(profile.Projects[0], cvdoc.English)
	equal(t, saved.Projects, []models.ProjectSection{{Name: project.Name, Meta: project.Meta, Bullets: []string{"Runs a home lab."}}})
	equal(t, saved.Education, []models.EducationLine{cvdoc.EducationEntry(profile.Education[1], cvdoc.English), document.Education[0]})

	edit = baseEdit(saved)
	edit["experience_entries"], edit["project_entries"], edit["education_entries"] = []map[string]any{{"cv": 1, "bullets": []string{"Moved first."}}},
		[]map[string]any{}, []map[string]any{}
	status, body = testutil.Do(t, handler, http.MethodPut, tailored, edit)
	if status != http.StatusOK {
		t.Fatalf("remove: %d %v", status, body)
	}
	removed := decodeAs[models.CvDocument](t, body["tailored"])
	equal(t, removed.Experience, []models.RoleSection{{Role: saved.Experience[1].Role, Meta: saved.Experience[1].Meta, Bullets: []string{"Moved first."}}})
	equal(t, removed.Projects, []models.ProjectSection{})
	equal(t, removed.Education, []models.EducationLine{})
	if body["tailored"].(map[string]any)["education"] == nil || body["tailored"].(map[string]any)["projects"] == nil {
		t.Fatalf("an emptied section is an empty list: %v", body["tailored"])
	}

	// Entries naming only the CV never read the profile.
	h.sources.profileErr = apperrors.NewDependencyUnavailable("profile")
	edit = baseEdit(removed)
	edit["experience_entries"], edit["projects"] = []map[string]any{{"cv": 0, "bullets": []string{"Kept."}}}, [][]string{}
	if status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit); status != http.StatusOK {
		t.Fatalf("cv entries without the profile: %d %v", status, body)
	}
	edit["experience_entries"] = []map[string]any{{"profile": "r2"}}
	if status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit); status != http.StatusServiceUnavailable {
		t.Fatalf("a profile entry needs the profile: %d %v", status, body)
	}
}

func TestEditingWithoutEntriesKeepsTheOldRules(t *testing.T) {
	_, handler, id, document := readyForEntries(t)
	tailored := cvsPath + "/" + id + "/tailored"
	edit := baseEdit(document)
	edit["experience"], edit["projects"], edit["experience_order"] = bulletsOf(decodeAs[any](t, document.Experience)), [][]string{}, []int{1, 0}
	status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit)
	if status != http.StatusOK {
		t.Fatalf("old edit: %d %v", status, body)
	}
	saved := decodeAs[models.CvDocument](t, body["tailored"])
	equal(t, saved.Experience, []models.RoleSection{document.Experience[1], document.Experience[0]})
	equal(t, saved.Education, document.Education)

	edit["experience"] = [][]string{}
	if status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit); status != http.StatusUnprocessableEntity || errorField(body) != "experience" {
		t.Fatalf("a role left out without entries: %d %v", status, body)
	}
	edit["experience_entries"] = []map[string]any{{"cv": 0}}
	edit["experience_order"] = []int{5, 5}
	if status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit); status != http.StatusOK {
		t.Fatalf("entries replace experience and experience_order: %d %v", status, body)
	}
	edit["projects"] = [][]string{{"One project too many."}}
	if status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit); status != http.StatusUnprocessableEntity || errorField(body) != "experience" {
		t.Fatalf("projects without entries keep their count: %d %v", status, body)
	}
}

func TestEditingEntriesRejectsBadEntries(t *testing.T) {
	_, handler, id, document := readyForEntries(t)
	tailored := cvsPath + "/" + id + "/tailored"
	many := []map[string]any{}
	for i := 0; i <= 30; i++ {
		many = append(many, map[string]any{"cv": 0})
	}
	tooMany := make([]string, 13)
	for i := range tooMany {
		tooMany[i] = "Did a thing."
	}
	for _, tc := range []struct {
		name, field string
		entries     []map[string]any
	}{
		{"both", "experience_entries", []map[string]any{{"cv": 0, "profile": "r1"}}},
		{"neither", "experience_entries", []map[string]any{{"bullets": []string{"Orphan."}}}},
		{"blank profile", "project_entries", []map[string]any{{"profile": "  "}}},
		{"cv twice", "experience_entries", []map[string]any{{"cv": 0}, {"cv": 0}}},
		{"profile twice", "education_entries", []map[string]any{{"profile": "e2"}, {"profile": "e2"}}},
		{"out of range", "experience_entries", []map[string]any{{"cv": 2}}},
		{"negative", "education_entries", []map[string]any{{"cv": -1}}},
		{"no projects in the CV", "project_entries", []map[string]any{{"cv": 0}}},
		{"unknown profile id", "experience_entries", []map[string]any{{"profile": "r9"}}},
		{"a role id among projects", "project_entries", []map[string]any{{"profile": "r1"}}},
		{"over 30", "education_entries", many},
		{"too many bullets", "experience_entries", []map[string]any{{"cv": 0, "bullets": tooMany}}},
		{"long bullet", "project_entries", []map[string]any{{"profile": "p1", "bullets": []string{strings.Repeat("a", 401)}}}},
	} {
		edit := baseEdit(document)
		edit["experience"], edit["projects"] = bulletsOf(decodeAs[any](t, document.Experience)), [][]string{}
		edit[tc.field] = tc.entries
		if status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Errorf("%s: %d %v", tc.name, status, body)
		}
	}
}

func TestEditingContactAndLinks(t *testing.T) {
	_, handler, id, document := readyForEntries(t)
	tailored := cvsPath + "/" + id + "/tailored"
	edit := baseEdit(document)
	edit["experience"], edit["projects"] = bulletsOf(decodeAs[any](t, document.Experience)), [][]string{}
	status, body := testutil.Do(t, handler, http.MethodPut, tailored, edit)
	if status != http.StatusOK {
		t.Fatalf("an edit without contact: %d %v", status, body)
	}
	saved := decodeAs[models.CvDocument](t, body["tailored"])
	equal(t, saved.Contact, document.Contact)
	equal(t, saved.Links, document.Links)

	edit["contact"] = []string{" new@example.com ", "", "0700 000 000", "Cluj-Napoca, Romania"}
	edit["links"] = []string{"github.com/new"}
	status, body = testutil.Do(t, handler, http.MethodPut, tailored, edit)
	if status != http.StatusOK {
		t.Fatalf("an edit of the contact: %d %v", status, body)
	}
	saved = decodeAs[models.CvDocument](t, body["tailored"])
	equal(t, saved.Contact, []string{"new@example.com", "0700 000 000", "Cluj-Napoca, Romania"})
	equal(t, saved.Links, []string{"github.com/new"})

	edit["links"] = []string{}
	if status, body = testutil.Do(t, handler, http.MethodPut, tailored, edit); status != http.StatusOK {
		t.Fatalf("links removed: %d %v", status, body)
	}
	equal(t, decodeAs[models.CvDocument](t, body["tailored"]).Links, []string{})

	for _, tc := range []struct {
		field string
		lines []string
	}{
		{"contact", []string{"a", "b", "c", "d", "e", "f"}},
		{"links", []string{strings.Repeat("x", 201)}},
	} {
		bad := baseEdit(document)
		bad["experience"], bad["projects"] = bulletsOf(decodeAs[any](t, document.Experience)), [][]string{}
		bad[tc.field] = tc.lines
		if status, body := testutil.Do(t, handler, http.MethodPut, tailored, bad); status != http.StatusUnprocessableEntity || errorField(body) != tc.field {
			t.Fatalf("%s over its limits: %d %v", tc.field, status, body)
		}
	}
}
