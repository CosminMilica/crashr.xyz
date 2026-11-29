package unit_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"jobs/internal/extract"
)

// adFixture is a real ad as the importer's reader produced it, with the requirements a person read in it: canonical
// skill names, the dictionary's where it has one.
type adFixture struct {
	Source    string   `json:"source"`
	Language  string   `json:"language"`
	URL       string   `json:"url"`
	BuiltFrom string   `json:"built_from"`
	Title     string   `json:"title"`
	Company   string   `json:"company"`
	Text      string   `json:"text"`
	Must      []string `json:"must"`
	Nice      []string `json:"nice"`
}

type tally struct{ ads, hits, extra, missed int }

func (t tally) precision() float64 { return ratio(t.hits, t.hits+t.extra) }
func (t tally) recall() float64    { return ratio(t.hits, t.hits+t.missed) }

func ratio(a, b int) float64 {
	if b == 0 {
		return 1
	}
	return float64(a) / float64(b)
}

// extractionBaseline is the precision and recall the rules reached when the fixtures were last measured, overall and
// per language; a change that reads worse fails.
type extractionBaseline struct {
	Precision float64                       `json:"precision"`
	Recall    float64                       `json:"recall"`
	Languages map[string]map[string]float64 `json:"languages"`
}

func loadAdFixtures(t *testing.T) map[string]adFixture {
	t.Helper()
	paths, err := filepath.Glob("testdata/extraction/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no extraction fixtures: %v", err)
	}
	ads := map[string]adFixture{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var ad adFixture
		if err := json.Unmarshal(raw, &ad); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		ads[strings.TrimSuffix(filepath.Base(path), ".json")] = ad
	}
	return ads
}

func foldedSet(names ...[]string) map[string]string {
	set := map[string]string{}
	for _, list := range names {
		for _, name := range list {
			set[extract.Fold(name)] = name
		}
	}
	return set
}

func TestExtractionQuality(t *testing.T) {
	ads := loadAdFixtures(t)
	names := make([]string, 0, len(ads))
	for name := range ads {
		names = append(names, name)
	}
	sort.Strings(names)

	groups := map[string]tally{}
	missed, extra, unknown := map[string]int{}, map[string]int{}, map[string]int{}
	for _, name := range names {
		ad := ads[name]
		got := extract.Read(ad.Text, extract.Hints{Title: ad.Title, Company: ad.Company})
		want, read := foldedSet(ad.Must, ad.Nice), foldedSet(got.MustHave, got.NiceToHave)
		for _, phrase := range extract.Candidates(ad.Text) {
			unknown[phrase]++
		}
		score := tally{ads: 1}
		for key, skill := range want {
			if _, ok := read[key]; ok {
				score.hits++
			} else {
				score.missed++
				missed[skill]++
			}
		}
		for key, skill := range read {
			if _, ok := want[key]; !ok {
				score.extra++
				extra[skill]++
			}
		}
		for _, group := range []string{"all", "source " + ad.Source, "language " + ad.Language} {
			g := groups[group]
			groups[group] = tally{g.ads + 1, g.hits + score.hits, g.extra + score.extra, g.missed + score.missed}
		}
	}
	overall := groups["all"]

	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var table strings.Builder
	fmt.Fprintf(&table, "\n%-26s %4s %9s %7s\n", "group", "ads", "precision", "recall")
	for _, key := range keys {
		g := groups[key]
		fmt.Fprintf(&table, "%-26s %4d %9.3f %7.3f\n", key, g.ads, cut(g.precision()), cut(g.recall()))
	}
	t.Log(table.String())
	t.Logf("most missed: %s", top(missed, 25))
	t.Logf("most read but not asked: %s", top(extra, 15))
	t.Logf("unknown candidates: %s", top(unknown, 30))

	raw, err := os.ReadFile("testdata/extraction_baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	var baseline extractionBaseline
	if err := json.Unmarshal(raw, &baseline); err != nil {
		t.Fatal(err)
	}
	checkFloor(t, "precision", overall.precision(), baseline.Precision)
	checkFloor(t, "recall", overall.recall(), baseline.Recall)
	for language, floor := range baseline.Languages {
		g := groups["language "+language]
		checkFloor(t, language+" precision", g.precision(), floor["precision"])
		checkFloor(t, language+" recall", g.recall(), floor["recall"])
	}
}

// cut drops a measure's digits after the third decimal, as the baseline records it.
func cut(measure float64) float64 { return math.Floor(measure*1000) / 1000 }

// checkFloor fails when a measure, cut like the baseline, is below its baseline.
func checkFloor(t *testing.T, name string, got, floor float64) {
	t.Helper()
	if cut(got) < floor {
		t.Errorf("%s fell to %.3f, below the baseline %.3f in testdata/extraction_baseline.json", name, cut(got), floor)
	}
}

// top lists the n most counted names, most first, then by name.
func top(counts map[string]int, n int) string {
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if counts[names[i]] != counts[names[j]] {
			return counts[names[i]] > counts[names[j]]
		}
		return names[i] < names[j]
	})
	parts := []string{}
	for _, name := range names[:min(n, len(names))] {
		parts = append(parts, fmt.Sprintf("%s (%d)", name, counts[name]))
	}
	return strings.Join(parts, ", ")
}
