// Command eval measures the CV writer on the cases in services/cv/eval
// (services/cv/eval/README.md). Run it through scripts/cv-eval.sh.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"cv/internal/claude"
	"cv/internal/eval"
	"cv/internal/identity"
	"cv/internal/models"
	"cv/internal/upstream"
	"cv/internal/writer"
)

const usage = `usage: eval <command> [flags]
  export  -ids <job ids> [-out eval/local]       cases from the running profile and jobs services
  write   -out <run dir> [-cases dirs] [-only names]  write and lint a CV per case
  letters -run <run dir> [-cases dirs]            write and lint the letter and messages for each CV
  judge   -run <run dir> [-cases dirs]            score each CV (and letter) with the judge model
  show    -run <run dir>                          print a run's tables
  compare -a <run dir> -b <run dir> [-cases dirs] [-letters] [-facts]  blind comparison of two runs; -facts lets the judge read the person's facts
  analyze -out <dir> [-jobs eval/analysis/jobs.json] [-provider claude|local] [-model alias] [-limit n]  the job analysis of each job, kept per job (a run that stops resumes)
  analysis-compare -a <reference dir> -b <dir> [-jobs file] [-misses n]  how far the analyses of -b are from the reference's`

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
	jobsFile := flags.String("jobs", "eval/analysis/jobs.json", "the jobs to analyze, as the jobs service sends them")
	provider := flags.String("provider", "", "claude or local to run on that one; empty is the service's default")
	modelName := flags.String("model", "", "the model: a Claude model, or a gateway alias for a local run")
	limit := flags.Int("limit", 0, "the first n jobs only (0 for all)")
	misses := flags.Int("misses", 15, "how many jobs with differences to list")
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
	case "analyze":
		jobs := loadJobs(*jobsFile, *limit)
		if *out == "" {
			fail("analyze needs -out")
		}
		if err := eval.Analyze(ctx, model(""), *provider, *modelName, jobs, *out); err != nil {
			if errors.Is(err, eval.ErrUnavailable) {
				fail(err.Error() + ": run it again to resume")
			}
			check(err)
		}
		results, err := eval.LoadAnalyses(*out)
		check(err)
		fmt.Println(eval.AnalysisSummary(results))
	case "analysis-compare":
		jobs := loadJobs(*jobsFile, *limit)
		ref, err := eval.LoadAnalyses(*a)
		check(err)
		got, err := eval.LoadAnalyses(*b)
		check(err)
		if len(ref) == 0 || len(got) == 0 {
			fail("analysis-compare needs analyses in both -a and -b")
		}
		fmt.Print(eval.AnalysisTable(*b, eval.CompareAnalyses(jobs, ref, got)))
		for _, line := range eval.AnalysisMisses(jobs, ref, got, *misses) {
			fmt.Println(line)
		}
	default:
		fail(usage)
	}
}

func loadJobs(path string, limit int) []models.Job {
	jobs, err := eval.LoadJobs(path)
	check(err)
	if limit > 0 {
		jobs = jobs[:min(limit, len(jobs))]
	}
	if len(jobs) == 0 {
		fail("no jobs")
	}
	return jobs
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
