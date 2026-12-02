package unit_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode"

	"jobs/internal/extract"
)

// The labels in testdata/local-llm were written by Claude, from the 50 jobs of the match score eval
// (apps/frontend/src/test/match-eval) and 240 titles of the catalogue; the owner spot-checked a sample
// (docs/plans/2026-12-02-local-llm.md). The rules read the same text, and this test says how far they are from the
// labels. A model that reads the same lines is held to the same measures.

var (
	labelKinds   = []string{"skill", "certification", "language", "degree", "years", "trait", "other"}
	labelDomains = []string{"it", "banking", "accounting", "finance", "insurance", "hr"}
)

type labeledItem struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type labeledLine struct {
	ID      string        `json:"id"`
	JobID   string        `json:"job_id"`
	Section string        `json:"section"`
	Line    string        `json:"line"`
	Items   []labeledItem `json:"items"`
}

type labeledTitle struct {
	Title   string   `json:"title"`
	Domains []string `json:"domains"`
}

type localBaseline struct {
	LineRead       float64 `json:"line_read"`
	ItemRecall     float64 `json:"item_recall"`
	ItemPrecision  float64 `json:"item_precision"`
	TitleExact     float64 `json:"title_exact"`
	TitlePrecision float64 `json:"title_precision"`
	TitleRecall    float64 `json:"title_recall"`
}

func readJSON(t *testing.T, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// words folds a skill name to its words, so "CI/CD" and "ci cd" are one name.
func words(name string) string {
	folded := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#' {
			return r
		}
		return ' '
	}, extract.Fold(name))
	return " " + strings.Join(strings.Fields(folded), " ") + " "
}

// sameSkill is whether two names are one skill: equal, or one is whole words of the other ("REST" in "REST APIs").
func sameSkill(a, b string) bool {
	wa, wb := words(a), words(b)
	return wa == wb || strings.Contains(wa, wb) || strings.Contains(wb, wa)
}

func TestLocalGroundTruthIsWellFormed(t *testing.T) {
	var lines []labeledLine
	var titles []labeledTitle
	readJSON(t, "testdata/local-llm/requirements.json", &lines)
	readJSON(t, "testdata/local-llm/titles.json", &titles)
	if len(lines) < 700 || len(titles) < 200 {
		t.Fatalf("labels went missing: %d lines, %d titles", len(lines), len(titles))
	}
	ids := map[string]bool{}
	for _, line := range lines {
		if line.ID == "" || ids[line.ID] || strings.TrimSpace(line.Line) == "" || (line.Section != "qualifications" && line.Section != "bonuses") {
			t.Errorf("bad line %+v", line)
		}
		ids[line.ID] = true
		for _, item := range line.Items {
			if !slices.Contains(labelKinds, item.Kind) || strings.TrimSpace(item.Name) == "" {
				t.Errorf("%s: bad item %+v", line.ID, item)
			}
		}
	}
	seen := map[string]bool{}
	for _, title := range titles {
		if strings.TrimSpace(title.Title) == "" || seen[title.Title] {
			t.Errorf("bad or repeated title %q", title.Title)
		}
		seen[title.Title] = true
		for _, domain := range title.Domains {
			if !slices.Contains(labelDomains, domain) {
				t.Errorf("%q: unknown domain %q", title.Title, domain)
			}
		}
	}
}

func TestLocalGroundTruthBaselineOfTheRules(t *testing.T) {
	var lines []labeledLine
	var titles []labeledTitle
	var baseline localBaseline
	readJSON(t, "testdata/local-llm/requirements.json", &lines)
	readJSON(t, "testdata/local-llm/titles.json", &titles)
	readJSON(t, "testdata/local-llm_baseline.json", &baseline)

	dictionary := extract.Skills()
	requirementLines, readLines := 0, 0
	skillItems, foundItems, hits, extra := 0, 0, 0, 0
	unread := map[string]int{}
	for _, line := range lines {
		var wanted []string
		for _, item := range line.Items {
			if item.Kind == "skill" || item.Kind == "certification" {
				wanted = append(wanted, item.Name)
			}
		}
		found := dictionary.Find(line.Line)
		if len(wanted) > 0 {
			requirementLines++
			if len(found) > 0 {
				readLines++
			}
		}
		for _, name := range wanted {
			skillItems++
			if slices.ContainsFunc(found, func(f string) bool { return sameSkill(f, name) }) {
				foundItems++
			} else {
				unread[name]++
			}
		}
		for _, f := range found {
			if slices.ContainsFunc(line.Items, func(item labeledItem) bool { return sameSkill(f, item.Name) }) {
				hits++
			} else {
				extra++
			}
		}
	}
	lineRead := ratio(readLines, requirementLines)
	itemRecall := ratio(foundItems, skillItems)
	itemPrecision := ratio(hits, hits+extra)

	perDomain := map[string][3]int{}
	exact, tp, fp, fn := 0, 0, 0, 0
	var disagreements []string
	for _, title := range titles {
		got := extract.Classify(title.Title).Domains
		if slices.Equal(got, sortedDomains(title.Domains)) {
			exact++
		} else {
			disagreements = append(disagreements, fmt.Sprintf("%q rules %v labels %v", title.Title, got, title.Domains))
		}
		for _, domain := range labelDomains {
			in, want := slices.Contains(got, domain), slices.Contains(title.Domains, domain)
			c := perDomain[domain]
			switch {
			case in && want:
				c[0]++
				tp++
			case in:
				c[1]++
				fp++
			case want:
				c[2]++
				fn++
			}
			perDomain[domain] = c
		}
	}
	titleExact, titlePrecision, titleRecall := ratio(exact, len(titles)), ratio(tp, tp+fp), ratio(tp, tp+fn)

	var table strings.Builder
	fmt.Fprintf(&table, "\nrequirement lines: %d, read by the dictionary %d (%.3f)\n", requirementLines, readLines, lineRead)
	fmt.Fprintf(&table, "skill and certification items: %d, found %d (recall %.3f); dictionary names on the lines: %d, labeled %d (precision %.3f)\n",
		skillItems, foundItems, itemRecall, hits+extra, hits, itemPrecision)
	fmt.Fprintf(&table, "titles: %d, domains equal %d (%.3f), precision %.3f, recall %.3f\n", len(titles), exact, titleExact, titlePrecision, titleRecall)
	fmt.Fprintf(&table, "%-11s %4s %4s %4s\n", "domain", "tp", "fp", "fn")
	for _, domain := range labelDomains {
		c := perDomain[domain]
		fmt.Fprintf(&table, "%-11s %4d %4d %4d\n", domain, c[0], c[1], c[2])
	}
	t.Log(table.String())
	t.Logf("labeled skills the dictionary does not read: %s", top(unread, 40))
	sort.Strings(disagreements)
	t.Logf("titles where the rules and the labels differ (%d): %s", len(disagreements), strings.Join(disagreements[:min(len(disagreements), 40)], "; "))

	checkFloor(t, "line_read", lineRead, baseline.LineRead)
	checkFloor(t, "item_recall", itemRecall, baseline.ItemRecall)
	checkFloor(t, "item_precision", itemPrecision, baseline.ItemPrecision)
	checkFloor(t, "title_exact", titleExact, baseline.TitleExact)
	checkFloor(t, "title_precision", titlePrecision, baseline.TitlePrecision)
	checkFloor(t, "title_recall", titleRecall, baseline.TitleRecall)
}

// sortedDomains orders domains as the rules list them.
func sortedDomains(domains []string) []string {
	out := slices.Clone(domains)
	slices.SortFunc(out, func(a, b string) int { return slices.Index(labelDomains, a) - slices.Index(labelDomains, b) })
	return out
}
