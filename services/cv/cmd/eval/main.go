// Command eval measures the CV writer on the cases in services/cv/eval
// (services/cv/eval/README.md). Run it through scripts/cv-eval.sh.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"cv/internal/claude"
	"cv/internal/eval"
	"cv/internal/identity"
	"cv/internal/upstream"
	"cv/internal/writer"
)

const usage = `usage: eval <command> [flags]
  export  -ids <job ids> [-out eval/local]       cases from the running profile and jobs services
  write   -out <run dir> [-cases dirs] [-only names]  write and lint a CV per case
  letters -run <run dir> [-cases dirs]            write and lint the letter and messages for each CV
  judge   -run <run dir> [-cases dirs]            score each CV (and letter) with the judge model
  show    -run <run dir>                          print a run's tables
  compare -a <run dir> -b <run dir> [-cases dirs] [-letters] [-facts]  blind comparison of two runs; -facts lets the judge read the person's facts`

func main() {
	if len(os.Args) < 2 {
		fail(usage)
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	casesDirs := flags.String("cases", "eval/cases,eval/local", "comma-separated case directories")
	out := flags.String("out", "", "directory to write to")
	run := flags.String("run", "", "run directory")
	a := flags.String("a", "", "first run directory")
	b := flags.String("b", "", "second run directory")
	only := flags.String("only", "", "comma-separated case names")
	ids := flags.String("ids", "", "comma-separated job ids")
	letters := flags.Bool("letters", false, "compare the letters instead of the CVs")
	withFacts := flags.Bool("facts", false, "let the judge read the person's facts and count a claim beyond them against a CV")
	_ = flags.Parse(os.Args[2:])
	// The agents service records the eval's runs for the dev tenant.
	ctx := identity.WithContext(context.Background(), identity.Dev())

	switch os.Args[1] {
	case "export":
		target := *out
		if target == "" {
			target = "eval/local"
		}
		sources, err := upstream.FromEnv()
		check(err)
		profile, _, err := sources.Profile(ctx)
		check(err)
		for _, id := range list(*ids) {
			job, _, err := sources.Job(ctx, uuid.MustParse(id))
			check(err)
			c := eval.Case{Name: eval.Slug(job.Company, job.Title), Profile: profile, Job: job}
			check(eval.SaveCase(target, c))
			fmt.Println("saved", c.Name)
		}
	case "write":
		cases := loadCases(*casesDirs, *only)
		w := writer.New(model("")).KeepAnalyses(eval.NewAnalyses()).UsePipeline(os.Getenv("CV_PIPELINE"))
		results := eval.Write(ctx, w, cases, time.Now())
		check(eval.SaveRun(*out, results))
		fmt.Print(eval.Table(results))
	case "letters":
		results, err := eval.LoadRun(*run)
		check(err)
		w := writer.New(model("")).KeepAnalyses(eval.NewAnalyses()).UsePipeline(os.Getenv("CV_PIPELINE"))
		results = eval.Letters(ctx, w, loadCases(*casesDirs, ""), results, time.Now())
		check(eval.SaveRun(*run, results))
		fmt.Print(eval.LetterTable(results))
	case "judge":
		results, err := eval.LoadRun(*run)
		check(err)
		results = eval.JudgeRun(ctx, judge(), loadCases(*casesDirs, ""), results)
		check(eval.SaveRun(*run, results))
		fmt.Print(eval.Table(results) + "\n" + eval.LetterTable(results))
	case "show":
		results, err := eval.LoadRun(*run)
		check(err)
		fmt.Print(eval.Table(results) + "\n" + eval.LetterTable(results))
	case "compare":
		first, err := eval.LoadRun(*a)
		check(err)
		second, err := eval.LoadRun(*b)
		check(err)
		cases := loadCases(*casesDirs, "")
		names := []string{}
		for _, c := range cases {
			names = append(names, c.Name)
		}
		fmt.Print(eval.CompareTable(names, eval.CompareRuns(ctx, judge(), cases, first, second, *letters, *withFacts)))
	default:
		fail(usage)
	}
}

// judge is the judge model: EVAL_JUDGE_MODEL, Opus by default, so the writer is not its own judge.
func judge() *claude.Client {
	return model(cmp.Or(strings.TrimSpace(os.Getenv("EVAL_JUDGE_MODEL")), "claude-opus-5-5"))
}

// model asks the agents service for name, or for the writer's model when name is empty.
func model(name string) *claude.Client {
	cfg, err := claude.ConfigFromEnv()
	check(err)
	cfg.Model = cmp.Or(name, cfg.Model)
	return claude.New(cfg)
}

func loadCases(dirs, only string) []eval.Case {
	cases, err := eval.LoadCases(list(dirs)...)
	check(err)
	if names := list(only); len(names) > 0 {
		kept := []eval.Case{}
		for _, c := range cases {
			for _, name := range names {
				if c.Name == name {
					kept = append(kept, c)
				}
			}
		}
		cases = kept
	}
	if len(cases) == 0 {
		fail("no cases")
	}
	return cases
}

func list(value string) []string {
	items := []string{}
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func check(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
