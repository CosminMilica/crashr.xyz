package unit_test

import (
	"strings"
	"testing"

	"cv/internal/cvdoc"
	"cv/internal/grounding"
	"cv/internal/models"
	"cv/internal/style"
)

func TestStyleFindsWhatReadsMachineMade(t *testing.T) {
	document := models.CvDocument{
		Summary: "DevOps Engineer with 2 years of experience running Kubernetes, Terraform, Helm and Grafana. Builds robust platforms.",
		Skills:  []string{"Kubernetes", "FluxCD", "Flux CD", "GitHub Actions"},
		Experience: []models.RoleSection{{Role: "DevOps Engineer", Bullets: []string{
			"Run monitoring with Prometheus, Loki and Grafana, ensuring uptime.",
			"Run clusters on AWS, delivering 50+ microservices.",
			"Run CI on GitHub Actions for every team, including the data team.",
			"Run the on-call rota and write the runbooks for it.",
		}}},
		Projects: []models.ProjectSection{{Name: "Home lab", Bullets: []string{"Built a small cluster at home to learn eBPF."}}},
	}
	report := style.Lint(document, []string{"Prometheus", "Loki", "Grafana", "AWS", "Terraform", "Helm", "GitHub"})
	equal(t, report.Sentences, 7)
	equal(t, report.ByRule, map[string]int{style.Tools: 2, style.IngTail: 2, style.Stock: 2, style.SameStart: 1, style.Uniform: 1,
		style.Formula: 1, style.Figures: 1, style.DoubleSkill: 1, style.SumTools: 1})
	found := map[string]string{}
	for _, finding := range report.Findings {
		found[finding.Rule+" "+finding.Where] = finding.Text
	}
	equal(t, found[`tools role "DevOps Engineer" bullet 1`], "names 3 tools: Prometheus, Grafana, Loki")
	equal(t, found[`ing-tail role "DevOps Engineer" bullet 2`], ", delivering")
	equal(t, found["double-skill skills"], "FluxCD and Flux CD")
	equal(t, found["formula summary"], "DevOps Engineer with 2 years of experience running Kubernetes")
	equal(t, strings.HasPrefix(found[`same-start role "DevOps Engineer" bullet 3; role "DevOps Engineer" bullet 4`], `4 bullets start with "run"`), true)
	equal(t, found["figures summary"], "2")
	equal(t, report.Score, 1.71)

	clean := style.Lint(models.CvDocument{Summary: "Platform engineer for a payments company.", Experience: []models.RoleSection{{Role: "x",
		Bullets: []string{"Cut deploys from an hour to ten minutes.", "Moved 40 services to Kubernetes without downtime, one team at a time."}}}}, nil)
	equal(t, clean.Findings, []style.Finding{})
	equal(t, clean.Score, 0.0)
	equal(t, style.Lint(models.CvDocument{}, nil).Score, 0.0)
	equal(t, cvdoc.SameSkill("Argo CD", "ArgoCD"), true)
	equal(t, cvdoc.SameSkill("Helm", "Docker"), false)
}

func TestTheReviewGetsTheStyleFindingsAndSkillsAreNamedOnce(t *testing.T) {
	c, job := catalogue(t)
	prompt := c.ReviewPrompt(job, request(), c.Known, nil, syntheticAnswer(t), []style.Finding{{Where: "summary", Rule: style.Formula, Text: "x"}})
	equal(t, strings.Contains(prompt, `"rule":"formula"`), true)
	equal(t, strings.Contains(c.Prompt(job, request(), c.Known, nil), `"style"`), false)

	dup := grounding.Catalogue{Facts: map[string]grounding.Fact{}, Known: []string{"FluxCD", "Flux CD", "Helm"}, Matched: []string{"Flux CD"}}
	answer := grounding.Answer{Skills: []string{"FluxCD", "Flux CD", "Helm"}}
	document, _ := dup.Assemble(answer, job, models.CvDocument{})
	equal(t, document.Skills, []string{"FluxCD", "Helm"})
}

func TestStyleReadsLettersWithoutTheirGreetings(t *testing.T) {
	texts := models.LetterTexts{
		CoverLetter: "Dear Acme hiring team,\n\nI am excited to apply. I run Kubernetes, Terraform and Helm daily, delivering releases.\n\n" +
			"Your platform team needs faster releases.\n\nKind regards,\nAna Pop",
		ConnectionNote: "Hi Ana, I applied for the role and would love the opportunity to connect.",
		Message:        models.Message{Subject: "Application", Body: "Hi Ana,\n\nI applied today. Could we talk?\n\nBest regards,\nAna Pop"},
		FollowUp:       models.Message{Subject: "Following up", Body: "Hello,\n\nJust checking in on my application.\n\nBest regards,\nAna Pop"},
	}
	report := style.LintLetter(texts, []string{"Kubernetes", "Terraform", "Helm"})
	equal(t, report.Sentences, 7)
	equal(t, report.ByRule, map[string]int{style.Stock: 3, style.Tools: 1, style.IngTail: 1})
	clean := style.LintLetter(models.LetterTexts{CoverLetter: "Dear team,\n\nYour releases take a day. Mine take an hour.\n\nKind regards,\nAna"}, nil)
	equal(t, clean.Findings, []style.Finding{})
	equal(t, clean.Sentences, 2)
}

func TestStyleCountsToolsNotKindsOfWork(t *testing.T) {
	document := models.CvDocument{Experience: []models.RoleSection{{Role: "DevOps Engineer", Bullets: []string{
		"GitOps delivery with FluxCD and security scanning in every CI/CD pipeline.",
		"Run metrics, logs and traces on Prometheus, Loki and Tempo.",
	}}}}
	report := style.Lint(document, []string{"GitOps", "FluxCD", "Security", "CI/CD", "Prometheus", "Loki", "Tempo", "Monitoring"})
	equal(t, report.ByRule, map[string]int{style.Tools: 1})
	equal(t, report.Findings[0].Where, `role "DevOps Engineer" bullet 2`)
	equal(t, cvdoc.IsPractice("Incident management"), true)
	equal(t, cvdoc.IsPractice("Kubernetes"), false)
}

func TestStyleFindsASummaryOfVerbFirstFragments(t *testing.T) {
	stacked := models.CvDocument{Summary: "Own CI/CD, deployments and incident response for a SaaS product on AWS. Wrote the infrastructure-as-code " +
		"module that provisions SQL Server. Traced a production intrusion through web, VPN and cloud audit logs. Master's in Cybersecurity."}
	report := style.Lint(stacked, nil)
	equal(t, report.ByRule[style.Fragments], 1)
	equal(t, report.Findings[len(report.Findings)-1].Text, "3 sentences start with a bare verb: Own, Wrote, Traced")

	prose := models.CvDocument{Summary: "DevOps engineer who keeps a SaaS platform on AWS shipping and running, from CI/CD to incident response. " +
		"When production was breached, traced the attack through web, VPN and cloud logs to its entry point."}
	equal(t, style.Lint(prose, nil).ByRule[style.Fragments], 0)
	romanian := models.CvDocument{Summary: "Am construit platforma CI/CD. Am investigat o intruziune în producție."}
	equal(t, style.Lint(romanian, nil).ByRule[style.Fragments], 0)
}

func TestStyleCountsWhereAToolRunsAsItsContextNotAsATool(t *testing.T) {
	bounded := models.CvDocument{Experience: []models.RoleSection{{Role: "DevOps Engineer", Bullets: []string{
		"Wrote the OpenTofu module that provisions SQL Server on Amazon RDS for AWS accounts."}}}}
	equal(t, style.Lint(bounded, []string{"OpenTofu", "SQL Server", "Amazon RDS", "AWS"}).ByRule[style.Tools], 0)
	listed := models.CvDocument{Experience: []models.RoleSection{{Role: "DevOps Engineer", Bullets: []string{
		"Wrote modules with OpenTofu, Terragrunt and Helm for SQL Server on Amazon RDS."}}}}
	equal(t, style.Lint(listed, []string{"OpenTofu", "Terragrunt", "Helm", "SQL Server", "Amazon RDS"}).ByRule[style.Tools], 1)
}

func TestStyleKeepsFiguresOutOfTheSummary(t *testing.T) {
	priced := models.CvDocument{Summary: "DevOps engineer who cut a metrics stack from $2.8k to under $0.5k a month, a 80% drop, across 30+ services."}
	report := style.Lint(priced, nil)
	equal(t, report.ByRule[style.Figures], 1)
	equal(t, report.Findings[len(report.Findings)-1].Text, "$2.8k, $0.5k, 80%, 30+")
	named := models.CvDocument{Summary: "Platform engineer who keeps data on S3 and EC2 and runs K8s for a payments team."}
	equal(t, style.Lint(named, nil).ByRule[style.Figures], 0)
}

func TestStyleKeepsTheSummaryShort(t *testing.T) {
	long := models.CvDocument{Summary: "DevOps engineer who owns CI/CD. Also runs monitoring. Pipelines build what changed. Traced an intrusion."}
	equal(t, style.Lint(long, nil).ByRule[style.Long], 1)
	equal(t, len(style.Summary(long.Summary, nil)), 1)
	short := models.CvDocument{Summary: "DevOps engineer who owns CI/CD for a SaaS product. Traced an intrusion to its entry point."}
	equal(t, style.Lint(short, nil).ByRule[style.Long], 0)
}

func TestStyleKeepsToolListsOutOfTheSummary(t *testing.T) {
	known := []string{"Terraform", "Terragrunt", "Prometheus", "AWS", "EKS", "CI/CD"}
	listed := "DevOps engineer who builds AWS infrastructure with Terraform and Terragrunt and runs production EKS clusters."
	report := style.Lint(models.CvDocument{Summary: listed}, known)
	equal(t, report.ByRule[style.SumTools], 1)
	equal(t, len(style.Summary(listed, known)), 1)
	angle := "DevOps engineer who keeps production on AWS running, from CI/CD to incident response, with Terraform underneath."
	equal(t, style.Lint(models.CvDocument{Summary: angle}, known).ByRule[style.SumTools], 0)
	equal(t, style.Lint(models.CvDocument{Experience: []models.RoleSection{{Role: "x", Bullets: []string{listed}}}}, known).ByRule[style.SumTools], 0)
}

func TestStyleCountsPlatformsAndFirstPersonInTheSummary(t *testing.T) {
	known := []string{"Kubernetes", "AWS", "Terraform"}
	two := "DevOps engineer running production Kubernetes platforms on AWS."
	equal(t, style.Lint(models.CvDocument{Summary: two}, known).ByRule[style.SumTools], 0)
	three := "DevOps engineer running Kubernetes on AWS, provisioned with Terraform."
	equal(t, style.Lint(models.CvDocument{Summary: three}, known).ByRule[style.SumTools], 1)
	mine := "DevOps engineer who keeps services running. I like calm on-call weeks."
	equal(t, style.Lint(models.CvDocument{Summary: mine}, nil).ByRule[style.FirstPerson], 1)
	equal(t, len(style.Summary(mine, nil)), 1)
	equal(t, style.Lint(models.CvDocument{Summary: mine, Language: "ro"}, nil).ByRule[style.FirstPerson], 0)
}
