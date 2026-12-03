package unit_test

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"cv/internal/cvdoc"
	"cv/internal/models"
)

var notAlnum = regexp.MustCompile(`[^a-z0-9]`)

func folded(name string) string {
	return notAlnum.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "")
}

func readSkillMap(t *testing.T) (placed map[string]bool, own []string) {
	t.Helper()
	var skillMap struct {
		Same   [][]string          `json:"same"`
		Covers map[string][]string `json:"covers"`
		Close  []struct {
			Category string   `json:"category"`
			Tools    []string `json:"tools"`
		} `json:"close"`
		Own []string `json:"own"`
	}
	readJSON(t, "../../internal/cvdoc/skillmap.json", &skillMap)
	placed = map[string]bool{}
	for _, group := range skillMap.Same {
		for _, name := range group {
			placed[folded(name)] = true
		}
	}
	for umbrella, tools := range skillMap.Covers {
		placed[folded(umbrella)] = true
		for _, tool := range tools {
			placed[folded(tool)] = true
		}
	}
	for _, family := range skillMap.Close {
		placed[folded(family.Category)] = true
		for _, tool := range family.Tools {
			placed[folded(tool)] = true
		}
	}
	return placed, skillMap.Own
}

func jobSkills(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../../jobs/internal/extract/skills.json")
	if err != nil {
		t.Fatal(err)
	}
	var vocabulary []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &vocabulary); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(vocabulary))
	for _, skill := range vocabulary {
		names = append(names, skill.Name)
	}
	return names
}

// Every skill the jobs service reads from an ad must have a place in the skill map: a name of a skill, an umbrella
// and the tools that prove it, a family of close tools, or `own` when only the skill itself proves it. A new skill
// in services/jobs/internal/extract/skills.json fails here until it is placed.
func TestEveryJobSkillHasAPlaceInTheSkillMap(t *testing.T) {
	placed, own := readSkillMap(t)
	owned := map[string]bool{}
	for _, name := range own {
		owned[folded(name)] = true
	}
	unplaced := []string{}
	for _, name := range jobSkills(t) {
		if !placed[folded(name)] && !owned[folded(name)] {
			unplaced = append(unplaced, name)
		}
	}
	if len(unplaced) > 0 {
		t.Fatalf("place these job skills in services/cv/internal/cvdoc/skillmap.json (same, covers, close or own), "+
			"then copy it to apps/frontend/src/features/jobs/skillmap.json: %s", strings.Join(unplaced, ", "))
	}
	vocabulary := map[string]bool{}
	for _, name := range jobSkills(t) {
		vocabulary[folded(name)] = true
	}
	for _, name := range own {
		if placed[folded(name)] {
			t.Errorf("%q is in own and elsewhere in the skill map: keep it in one place", name)
		}
		if !vocabulary[folded(name)] {
			t.Errorf("%q is in own but the jobs service no longer reads it from ads: drop it", name)
		}
	}
}

func TestToolsProveTheUmbrellasAdsAskFor(t *testing.T) {
	has := func(requirement string, skills ...string) bool {
		return len(cvdoc.MatchJob(cvdoc.ReadJob(models.Job{MustHave: []string{requirement}}), skills).Matched) == 1
	}
	equal(t, has("Databases", "MongoDB"), true)
	equal(t, has("Database", "RDS"), true)
	equal(t, has("NoSQL databases", "Redis"), true)
	equal(t, has("Unit testing", "Vitest"), true)
	equal(t, has("Test automation", "Playwright"), true)
	equal(t, has("Security", "trivy"), true)
	equal(t, has("LLMs", "Claude"), true)
	equal(t, has("OpenID Connect", "Keycloak"), true)
	equal(t, has("HTML", "React"), true)
	equal(t, has("CSS", "Vue"), true)
	equal(t, has("Oracle Database", "Oracle"), true)
	equal(t, has("Vue.js", "Vue"), true)
	equal(t, has("HashiCorp Vault", "Vault"), true)
	equal(t, has("Databases", "Excel"), false)
	equal(t, has("Java", "JavaScript"), false)
}

func TestMatchingSkillsAddLanguagesAndFieldsOfStudy(t *testing.T) {
	profile := models.Profile{Skills: []string{"Python"},
		Languages: []models.Language{{Name: "English", Level: "C1"}},
		Education: []models.Education{{Level: "master", Field: "Cybersecurity"}}}
	matching := cvdoc.MatchingSkills(profile)
	equal(t, slices.Contains(matching, "English") && slices.Contains(matching, "Cybersecurity"), true)
	equal(t, slices.Contains(cvdoc.KnownSkills(profile), "English"), false)
	job := cvdoc.ReadJob(models.Job{Title: "Engineer", MustHave: []string{"English", "Cybersecurity", "Java"}})
	asked := []string{}
	for _, gap := range cvdoc.Questions(job, profile, now).Gaps {
		asked = append(asked, gap.Skill)
	}
	equal(t, asked, []string{"Java"})
}
