package unit_test

import (
	"testing"

	"cv/internal/grounding"
	"cv/internal/models"
)

func verbCatalogue(facts map[string]string) grounding.Catalogue {
	c := grounding.Catalogue{Language: "en", Facts: map[string]grounding.Fact{}}
	for id, text := range facts {
		c.Facts[id] = grounding.Fact{ID: id, Text: text, Owner: "E1"}
	}
	c.Facts["J1"] = grounding.Fact{ID: "J1", Text: "Lead the platform team.", Owner: "job"}
	return c
}

func TestVerbLevels(t *testing.T) {
	for text, want := range map[string]int{
		"Used Terraform for the AWS accounts.":                  1,
		"Helped the team with on-call.":                         1,
		"Worked on the billing service.":                        1,
		"Migrated 30 services to EKS.":                          2,
		"Deployed and unified the pipelines.":                   2,
		"Planned the cut-over.":                                 2,
		"Led the migration.":                                    3,
		"Spearheaded the observability work.":                   3,
		"Co-founded the platform guild.":                        3,
		"Own the CI/CD platform.":                               3,
		"The pipelines I own run 55 services.":                  3,
		"Chosen to lead the migration.":                         3,
		"Leading the platform team.":                            3,
		"Managed a team of 4 engineers.":                        3,
		"Managed the AWS accounts.":                             2,
		"Built our own runners.":                                2,
		"Kubernetes clusters for 30 services.":                  0,
		"Lead time went down by half.":                          0,
		"A service used by 40 teams.":                           0,
		"Am folosit Terraform pentru conturile AWS.":            1,
		"Am lucrat la serviciul de facturare.":                  1,
		"Am implementat pipeline-urile de CI.":                  2,
		"Am gestionat conturile AWS.":                           2,
		"Am gestionat echipa de 4 ingineri.":                    3,
		"Am condus migrarea.":                                   3,
		"Am coordonat lansarea.":                                2,
		"Am fost responsabilă de platforma de observabilitate.": 3,
		"Am inițiat migrarea.":                                  3,
	} {
		if got := grounding.Level(text, "en"); got != want {
			t.Errorf("Level(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestCheckRefusesAVerbStrongerThanTheCitedFacts(t *testing.T) {
	c := verbCatalogue(map[string]string{
		"E1.B1": "Used Terraform for the AWS accounts.",
		"E1.B2": "Led the migration to EKS.",
		"E1.B3": "Kubernetes clusters for 30 services.",
		"E1.B4": "Managed the AWS accounts.",
		"E1.B5": "Managed a team of 4 engineers.",
		"E1.B6": "Am folosit Terraform pentru conturile AWS.",
		"E1.B7": "Am condus migrarea pe EKS.",
	})
	check := func(text string, facts ...string) string {
		return c.Check(grounding.Sentence{Text: text, Facts: facts}, "E1")
	}
	equal(t, check("Led the Terraform work for the AWS accounts.", "E1.B1"), "claims led, the cited facts say used")
	equal(t, check("Led the migration to EKS.", "E1.B2"), "")
	equal(t, check("Led the EKS migration.", "E1.B1", "E1.B2"), "")
	equal(t, check("Migrated Kubernetes clusters for 30 services.", "E1.B3"), "")
	equal(t, check("Owned Kubernetes clusters for 30 services.", "E1.B3"), "claims owned, the cited facts say no ownership")
	equal(t, check("Provisioned the AWS accounts with Terraform.", "E1.B1"), "claims provisioned, the cited facts say used")
	equal(t, check("Managed a team on the AWS accounts.", "E1.B4"), "claims managed, the cited facts say managed")
	equal(t, check("Managed a team of 4 engineers.", "E1.B5"), "")
	equal(t, check("Managed the Kubernetes clusters for 30 services.", "E1.B3"), "")
	equal(t, check("Am condus munca pe Terraform pentru conturile AWS.", "E1.B6"), "claims condus, the cited facts say folosit")
	equal(t, check("Am condus migrarea pe EKS.", "E1.B7"), "")
	equal(t, check("Am implementat clusterele Kubernetes pentru 30 de servicii.", "E1.B3"), "")
	equal(t, check("Spearheading the Terraform work for the AWS accounts.", "E1.B6"), "claims spearheading, the cited facts say folosit")

	letter := verbCatalogue(map[string]string{})
	equal(t, letter.Check(grounding.Sentence{Text: "You need someone to lead the platform team.", Facts: []string{"J1"}}, ""), "")
}

func TestVerbRuleKeepsTheCatalogueFacts(t *testing.T) {
	managed := 3
	profile := models.Profile{Experience: []models.Experience{{ID: "r1", Role: "DevOps Engineer", Company: "Verde Cloud", Start: "2022-03",
		PeopleManaged: &managed, Bullets: []models.Bullet{{Text: "Used Terraform for the AWS accounts."}}}}}
	c := grounding.Build(profile, engineJob(t, 0), request(), now)
	equal(t, c.Check(grounding.Sentence{Text: "Managed a team of 3 people.", Facts: []string{"E1"}}, "E1"), "")
	equal(t, c.Check(grounding.Sentence{Text: "Led the AWS accounts work.", Facts: []string{"E1.B1"}}, "E1"),
		"claims led, the cited facts say used")
}

func TestCoordinatingAndInitiatingReadTheSameInEnglishAndRomanian(t *testing.T) {
	for _, tc := range []struct {
		text string
		want int
	}{
		{"Coordinated a team of 4 engineers", 3},
		{"Coordinated the release calendar", 2},
		{"Am coordonat echipa de 4 ingineri", 3},
		{"Am coordonat calendarul de lansări", 2},
		{"Initiated the move to Kubernetes", 3},
		{"Am inițiat mutarea pe Kubernetes", 3},
		{"Chosen to coordinate a team of 3 developers", 3},
	} {
		if got := grounding.Level(tc.text, "en"); got != tc.want {
			t.Errorf("%q: level %d, want %d", tc.text, got, tc.want)
		}
	}
}
