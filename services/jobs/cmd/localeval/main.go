// Command localeval measures a model at reading the requirements of the ad lines the skills dictionary leaves unread
// (docs/plans/2026-12-02-local-llm.md, phase 2). Run it through scripts/local-eval.sh.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"jobs/internal/extract"
	"jobs/internal/localread"
)

// The gate of phase 2: a model that reads the lines at least this well is used.
const (
	gatePrecision = 0.90
	gateRecall    = 0.70
)

func main() {
	labels := flag.String("labels", "tests/unit/testdata/local-llm/requirements.json", "the labeled lines")
	out := flag.String("out", "eval/runs/requirements", "where each alias keeps its results (JSON lines, resumed when run again)")
	aliases := flag.String("aliases", "tiny,fast,fast-alt", "gateway aliases to measure, comma separated")
	provider := flag.String("provider", "local", "provider the agents service runs the lines on")
	limit := flag.Int("limit", 0, "read only the first N unread lines (0 reads all)")
	misses := flag.Int("misses", 20, "how many lines with misses to print per alias")
	system := flag.String("system", "", "a file with another system prompt to try (default: the one the service uses)")
	part := flag.String("part", "all", "which unread lines to read: train (even), val (odd) or all")
	flag.Parse()
	if err := run(*labels, *out, *aliases, *provider, *system, *part, *limit, *misses); err != nil {
		fmt.Fprintln(os.Stderr, "localeval:", err)
		os.Exit(1)
	}
}

func run(labelsPath, out, aliases, provider, systemPath, part string, limit, misses int) error {
	lines, err := localread.LoadLabeled(labelsPath)
	if err != nil {
		return err
	}
	unread, err := localread.Part(localread.Unread(lines, extract.Skills()), part)
	if err != nil {
		return err
	}
	system := ""
	if systemPath != "" {
		raw, err := os.ReadFile(systemPath)
		if err != nil {
			return err
		}
		system = string(raw)
	}
	if limit > 0 && limit < len(unread) {
		unread = unread[:limit]
	}
	fmt.Printf("%d lines, %d unread by the dictionary\n\n", len(lines), len(unread))
	cfg, err := localread.AgentsConfigFromEnv()
	if err != nil {
		return err
	}
	agents := localread.NewAgents(cfg)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	fmt.Println(localread.Header)
	var report []string
	for _, alias := range strings.Split(aliases, ",") {
		alias = strings.TrimSpace(alias)
		path := filepath.Join(out, alias+".jsonl")
		done, err := localread.LoadResults(path)
		if err != nil {
			return err
		}
		reader := localread.NewReader(agents, provider, alias)
		if system != "" {
			reader = reader.WithSystem(system)
		}
		runErr := localread.Run(context.Background(), reader, unread, done, func(r localread.Result) error {
			return localread.Keep(path, r)
		})
		eval := localread.Evaluate(unread, done)
		verdict := "below the gate"
		if eval.Passes(gatePrecision, gateRecall) {
			verdict = "passes the gate"
		}
		fmt.Println(eval.Row(alias), " ", verdict)
		for _, miss := range localread.Misses(unread, done, misses) {
			report = append(report, alias+": "+miss)
		}
		if runErr != nil {
			return runErr
		}
	}
	fmt.Printf("\ngate: precision >= %.2f and recall >= %.2f on the lines the dictionary leaves unread\n\n", gatePrecision, gateRecall)
	fmt.Println(strings.Join(report, "\n"))
	return nil
}
