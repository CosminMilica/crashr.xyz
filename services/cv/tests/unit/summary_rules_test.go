package unit_test

import (
	"strings"
	"testing"

	"cv/internal/grounding"
)

func TestEverySummaryStepGetsTheSameRules(t *testing.T) {
	rules := strings.TrimSpace(grounding.SummaryRules)
	for name, prompt := range map[string]string{"write": grounding.System, "review": grounding.ReviewSystem} {
		equal(t, strings.Contains(prompt, "{{summary_rules}}"), false)
		if !strings.Contains(prompt, rules) {
			t.Fatalf("the %s prompt lacks the summary rules", name)
		}
	}
}

func TestLostResultFindsABulletThatDropsItsNumbers(t *testing.T) {
	c, _ := catalogue(t)
	evidence := []grounding.Evidence{{Theme: "Homelab", Facts: []string{"P1", "P1.B1"}}}
	dropped := grounding.Sentence{Text: "Runs a small cluster at home.", Facts: []string{"P1"}, Serves: "Homelab"}
	equal(t, c.LostResult(dropped, "P1", evidence), "P1.B1")
	equal(t, c.LostResult(grounding.Sentence{Text: "Runs 12 containers at home.", Facts: []string{"P1.B1"}}, "P1", nil), "")
	equal(t, c.LostResult(grounding.Sentence{Text: "Junior admin work.", Facts: []string{"E2"}}, "E2", nil), "")
	equal(t, c.LostResult(dropped, "", evidence), "")
}
