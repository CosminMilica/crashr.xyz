package unit_test

import (
	"testing"

	"cv/internal/cvdoc"
	"cv/internal/models"
)

func keywordChecks(t *testing.T, must, nice []string, document models.CvDocument) map[string]models.AtsCheck {
	t.Helper()
	job := cvdoc.ReadJob(models.Job{Title: "DevOps Engineer", MustHave: must, NiceToHave: nice})
	profile := models.Profile{Skills: []string{"Terraform", "FluxCD", "Kubernetes", "Python", "Docker"}}
	checks := map[string]models.AtsCheck{}
	ids := []string{}
	for _, check := range cvdoc.AtsChecks(document, job, profile, models.CvRequest{}, now) {
		checks[check.ID] = check
		ids = append(ids, check.ID)
	}
	equal(t, ids[6:10], []string{"keywords", "keywords_top", "keywords_missing", "keywords_in_context"})
	return checks
}

func TestKeywordChecksCountTheRequirementsThePersonHolds(t *testing.T) {
	document := models.CvDocument{
		Headline: "DevOps Engineer",
		Summary:  "Builds AWS infrastructure with Terraform and delivers it through GitOps with FluxCD.",
		Skills:   []string{"Terraform", "FluxCD", "Kubernetes", "Python"},
		Experience: []models.RoleSection{{Role: "DevOps Engineer", Bullets: []string{
			"Migrated 30 services to Kubernetes.", "Wrote the runbooks.", "Automated reports with Python."}}},
	}
	checks := keywordChecks(t, []string{"Terraform", "Argo CD", "Kubernetes", "Python"}, []string{"Docker", "Ansible"}, document)

	equal(t, checks["keywords"], models.AtsCheck{ID: "keywords", OK: false, N: 4, Of: 5, Items: []string{"Docker"},
		Label: "Your requirements in the CV: 4 of 5", Hint: "Left out: Docker."})
	equal(t, checks["keywords_top"].Label, "Your must-haves in the top third: 3 of 4")
	equal(t, checks["keywords_top"].OK, true)
	equal(t, checks["keywords_top"].Items, []string{"Python"})
	equal(t, checks["keywords_missing"].Label, "Requirements your profile does not show: 1")
	equal(t, checks["keywords_missing"].OK, true)
	equal(t, checks["keywords_missing"].Items, []string{"Ansible"})
	equal(t, checks["keywords_in_context"].Label, "Keywords used in sentences, not only listed: 2 of 4")

	document.Skills = append(document.Skills, "Docker")
	all := keywordChecks(t, []string{"Terraform", "Argo CD", "Kubernetes", "Python"}, []string{"Docker"}, document)
	equal(t, all["keywords"].OK, true)
	equal(t, all["keywords"].Items, []string(nil))
	equal(t, all["keywords_missing"].N, 0)
}

func TestACloseToolCountsAsHeldAndNamesTheRequirement(t *testing.T) {
	named := models.CvDocument{Skills: []string{"FluxCD"}}
	checks := keywordChecks(t, []string{"Argo CD"}, nil, named)
	equal(t, checks["keywords"].Label, "Your requirements in the CV: 1 of 1")
	equal(t, checks["keywords_missing"].Items, []string(nil))

	byCategory := keywordChecks(t, []string{"Argo CD"}, nil, models.CvDocument{Experience: []models.RoleSection{{
		Bullets: []string{"Delivered every service through GitOps."}}}})
	equal(t, byCategory["keywords"].N, 1)
}

func TestTopThirdNeedsHalfOfTheMustHavesOrAllOfTwo(t *testing.T) {
	top := func(must []string, summary string) models.AtsCheck {
		return keywordChecks(t, must, nil, models.CvDocument{Summary: summary, Experience: []models.RoleSection{{
			Bullets: []string{"Wrote the runbooks.", "Ran the on-call.", "Automated reports with Python."}}}})["keywords_top"]
	}
	two := top([]string{"Terraform", "Python"}, "Builds infrastructure with Terraform.")
	equal(t, []any{two.OK, two.N, two.Of, two.Items}, []any{false, 1, 2, []string{"Python"}})
	equal(t, top([]string{"Terraform", "Python"}, "Terraform and Python.").OK, true)
	equal(t, top([]string{"Terraform", "Kubernetes", "Python", "Docker"}, "Terraform and Kubernetes.").OK, true)
	equal(t, top([]string{"Terraform", "Kubernetes", "Python", "Docker"}, "Terraform.").OK, false)
	equal(t, top([]string{"Ansible"}, "").OK, true)
}
