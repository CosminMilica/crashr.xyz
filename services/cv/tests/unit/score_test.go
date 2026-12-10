package unit_test

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"cv/internal/cvdoc"
	"cv/internal/models"
)

const matchEval = "../../../../apps/frontend/src/test/match-eval/"

// The web app's matchJob and fitOf, and ScoreJob and FitOf, read the same cases (match.eval.test.ts): 60 jobs, each
// scored for five profiles, must come out the same in both.
func TestScoreJobMatchesTheWebAppOnTheSharedCases(t *testing.T) {
	var jobs []models.Job
	readJSON(t, matchEval+"jobs.json", &jobs)
	var profile map[string]json.RawMessage
	readJSON(t, matchEval+"profile.json", &profile)
	var cases struct {
		Now      time.Time `json:"now"`
		Profiles []struct {
			Name  string                     `json:"name"`
			Patch map[string]json.RawMessage `json:"patch"`
		} `json:"profiles"`
		Jobs   []models.Job                   `json:"jobs"`
		Scores map[string]map[string]int      `json:"scores"`
		Fits   map[string]map[string]*float64 `json:"fits"`
	}
	readJSON(t, matchEval+"match-cases.json", &cases)
	all := append(jobs, cases.Jobs...)
	if len(all) != 60 || len(cases.Profiles) != 5 {
		t.Fatalf("%d jobs and %d profiles in the cases", len(all), len(cases.Profiles))
	}
	for _, variant := range cases.Profiles {
		merged := map[string]json.RawMessage{}
		for key, value := range profile {
			merged[key] = value
		}
		for key, value := range variant.Patch {
			merged[key] = value
		}
		raw, _ := json.Marshal(merged)
		var person models.Profile
		if err := json.Unmarshal(raw, &person); err != nil {
			t.Fatal(err)
		}
		reader := cvdoc.PersonOf(person, cases.Now)
		known := cvdoc.MatchingSkills(person)
		for _, job := range all {
			got := cvdoc.ScoreJob(cvdoc.ReadJob(job), known, reader)
			if want := cases.Scores[variant.Name][job.ID.String()]; got != want {
				t.Errorf("%s, %s %q: got %d, the web app %d", variant.Name, job.ID, job.Title, got, want)
			}
			fit := cvdoc.FitOf(cvdoc.ReadJob(job), known, reader)
			want, listed := cases.Fits[variant.Name][job.ID.String()]
			switch {
			case !listed:
				t.Errorf("%s, %s %q: no fit in the cases", variant.Name, job.ID, job.Title)
			case want == nil && fit.Scored, want != nil && (!fit.Scored || fit.Fit != *want):
				t.Errorf("%s, %s %q: fit %+v, the web app %v", variant.Name, job.ID, job.Title, fit, want)
			}
		}
	}
}

func TestAreasCopiesAreIdentical(t *testing.T) {
	ours, err := os.ReadFile("../../internal/cvdoc/areas.json")
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := os.ReadFile("../../../../apps/frontend/src/features/jobs/areas.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(ours) != string(theirs) {
		t.Fatal("services/cv/internal/cvdoc/areas.json must be a copy of apps/frontend/src/features/jobs/areas.json")
	}
}

func TestPersonOfReadsYearsRecentSkillsAndTitles(t *testing.T) {
	profile := models.Profile{
		Headline: "DevOps Engineer | Software Engineer", TargetRoles: []string{"Site Reliability Engineer"},
		Experience: []models.Experience{
			{Role: "Analist de date", Start: "2022-01", End: "2022-12", Tools: []string{"Excel"}},
			{Role: "SRE", Start: "2024-01", End: "", Tools: []string{"k8s"}, Bullets: []models.Bullet{{Skills: []string{"SQL"}}}},
		},
		Languages: []models.Language{{Name: "English"}}, City: "Iași", WorkModes: []string{"hybrid"},
	}
	person := cvdoc.PersonOf(profile, time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC))
	equal(t, fmt.Sprintf("%d %v %v %v %s %v", person.Years, person.Recent, person.Titles, person.Languages, person.City, person.WorkModes),
		"4 map[kubernetes:true sql:true] [Site Reliability Engineer Analist de date SRE DevOps Engineer Software Engineer] [English] Iași [hybrid]")
	equal(t, cvdoc.PersonOf(models.Profile{}, time.Now()).Years, 0)
}
