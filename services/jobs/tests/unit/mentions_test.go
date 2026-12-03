package unit_test

import (
	"strings"
	"testing"

	"jobs/internal/apperrors"
	"jobs/internal/extract"
	"jobs/internal/identity"
	"jobs/internal/models"
	"jobs/internal/services"
)

func TestMentionsFindTheSkillsAPersonNamesButNotWhatTheySayTheyHaveNotDone(t *testing.T) {
	mentions := extract.Skills().Mentions([]string{
		"Run production Kubernetes for a SaaS product built on microservices. Traced incidents to their source.",
		"I haven't used Jenkins in production; my CI/CD work is on GitHub Actions.",
		"Set up backups in Terraform.\nNu am folosit Ansible.",
	})
	skills := map[string]string{}
	for _, mention := range mentions {
		skills[mention.Skill] = mention.Text
	}
	if skills["Microservices"] != "Run production Kubernetes for a SaaS product built on microservices" {
		t.Fatalf("microservices: %q", skills["Microservices"])
	}
	for _, said := range []string{"Kubernetes", "Terraform"} {
		if _, ok := skills[said]; !ok {
			t.Errorf("%s is named and not found: %v", said, skills)
		}
	}
	for _, denied := range []string{"Jenkins", "Ansible"} {
		if _, ok := skills[denied]; ok {
			t.Errorf("%s is in a sentence that says it was not used: %v", denied, skills)
		}
	}
	if mentions[0].Skill != "Kubernetes" {
		t.Errorf("the first mention is the first skill named: %v", mentions)
	}
}

func TestFindSkillsNeedsASubjectAndBoundsItsTexts(t *testing.T) {
	jobs := services.NewJobService(nil, nil)
	person := identity.IdentityContext{Subject: "u1"}
	found, err := jobs.FindSkills(person, models.SkillsRequest{Texts: []string{"Built dashboards in Grafana."}})
	if err != nil || len(found.Mentions) != 1 || found.Mentions[0].Skill != "Grafana" || found.Mentions[0].Text != "Built dashboards in Grafana" {
		t.Fatalf("found %+v, %v", found, err)
	}
	empty, err := jobs.FindSkills(person, models.SkillsRequest{})
	if err != nil || empty.Mentions == nil || len(empty.Mentions) != 0 {
		t.Fatalf("no texts: %+v, %v", empty, err)
	}
	if _, err := jobs.FindSkills(identity.IdentityContext{}, models.SkillsRequest{}); !hasCode(err, apperrors.AuthRequired) {
		t.Errorf("no subject: %v", err)
	}
	if _, err := jobs.FindSkills(person, models.SkillsRequest{Texts: []string{strings.Repeat("a", 4001)}}); !hasCode(err, apperrors.ValidationFailed) {
		t.Errorf("a text too long: %v", err)
	}
	if _, err := jobs.FindSkills(person, models.SkillsRequest{Texts: make([]string, 401)}); !hasCode(err, apperrors.ValidationFailed) {
		t.Errorf("too many texts: %v", err)
	}
}

func hasCode(err error, code apperrors.Code) bool {
	typed, ok := err.(*apperrors.Error)
	return ok && typed.Code == code
}
