# Plan: a CV writer built from small steps

Status: phase 0 done (baseline below), 2026-11-29. Phase 1 next.

The CV writer fails in ways a prompt rule cannot fix: "SQL Server" without the Amazon RDS it ran on, a summary of
verb-first fragments, an AI cost governance job answered with "finds where the money goes" and a dollar figure. Each
fix so far added a rule to one 134-line prompt, and the rules now collide.

## Today

| Step | Where | Problem |
| --- | --- | --- |
| Analyze | `writer.analyze`, `analyze-system.md`; kept per job | good: priorities, terms and traits read well |
| Write | one call, `cv-system.md` (134 lines): plan, summary, every bullet and skills at once | every rule is in front of every sentence; rules collide (two tools vs the platform, strongest proof vs no figures) |
| Angle | nowhere | when the top priority has only nearby evidence, the writer stretches it into the job's claim |
| Gaps | probe questions, asked only when the person opens Prepare your CV | a missing fact is found after the CV is written, if at all |
| Skills | written by Claude, filtered by `Catalogue.skills` | any tagged note becomes a skill |
| Review | one call rewrites the whole CV | can undo what the draft got right; its output is checked once, then refused sentences fall back to the rules |
| Eval | `services/cv/eval`: style, Opus judge, blind compare | three fictional cases; no case of the owner's own jobs, no measure of stretched claims or figures |

## Target

```text
analyze (kept) → plan → gap on a top priority? ─ yes → needs facts (questions, or "write anyway")
                         │ no
                         ├→ summary ┐
                         ├→ role 1  │ in parallel, at most 3 at once
                         ├→ role N  ┘
                         └→ skills (code)
              → check (grounding + style) → repair (failing sentences only, 2 rounds) → review (order and flow)
              → assemble → ATS → PDF / DOCX
```

| Step | Kind | Input | Output |
| --- | --- | --- | --- |
| plan | Claude | analysis, facts | per priority: `direct` / `nearby` / `none` and fact ids; the angle (lead priority, what to say, what not to claim) |
| summary | Claude | angle, the facts it cites | 2–3 sentences, no figures |
| role, project | Claude, one call each | that entry's facts, the priorities it serves, the angle | its bullets |
| skills | code | person's skills, `job.matched` | the list, matched first; nothing the profile does not list |
| check | code | every sentence | refusals (facts, numbers, tools) and style findings, per sentence |
| repair | Claude | failing sentences, their reasons and facts | replacements; a sentence still failing after 2 rounds is dropped |
| review | Claude | the assembled CV | order of bullets, one rewrite at most per role; its sentences go through check again |

Each step has its own prompt with only its rules; the fact and citation rules are one shared file appended to each.
The steps and their outputs are kept as the CV's trace, so a bad CV shows which step went wrong.

```text
services/cv/internal/
  pipeline/            new
    pipeline.go        the steps, their order, concurrency, the trace
    plan.go  summary.go  entries.go  skills.go  repair.go  review.go
  grounding/
    prompts/v2/        plan.md  summary.md  entry.md  repair.md  review.md  shared.md
    catalogue.go  check.go  numbers.go      unchanged: the facts and the checks
  writer/writer.go     CV_PIPELINE=v1|v2 picks the path; the rules still write without Claude
services/cv/migrations/00107_cv_trace.sql   cvs.trace jsonb
services/cv/eval/      new measures and the owner's cases (below)
```

## Phases

| Phase | What | Done when |
| --- | --- | --- |
| 0. Baseline | `eval export` the owner's profile with 8 saved jobs, eMAG's AI Platform Engineer among them; new measures: figures in the summary, refused sentences, and two judge marks, `honest` (no claim beyond the facts, nothing stretched into the job's claim) and `angle` (the summary leads with the person's closest real work); a v1 run | the baseline numbers are in this file |
| 1. Plan and skills | `pipeline` skeleton, the trace, the plan step, skills by code; v2 writes summary and entries from the plan, no repair or review yet | v2 runs end to end behind the flag; eMAG's summary leads with real work, without figures |
| 2. Check and repair | check per sentence, the repair loop, the narrower review | v2 beats v1 on the eval (targets below) |
| 3. Needs facts | a CV whose top two priorities have no `direct` evidence stops at "needs facts" with the plan's questions; the person answers or writes anyway | eMAG asks about cost attribution before writing |
| 4. Switch | v2 by default; v1 and its prompt removed | a week of the owner's CVs on v2 without a step-level failure |

## Baseline (v1, 2026-11-29)

Eight of the owner's saved jobs (`eval/local`, not committed): eMAG AI Platform Engineer, eMAG IT Risk & Compliance,
Kraken, Yes Energy, Frequentis, Accenture, Bosch, IONOS. Writer Sonnet 5.5, judge and audit Opus 5.5.

| Measure | v1 |
| --- | --- |
| Written by Claude | 8 of 8 |
| Refused sentences per CV | 0.1 |
| Style findings per sentence | 0.14 (`uniform` in 6 CVs, `ing-tail` and `tools` in 2 each) |
| Summary figures | 0 |
| Judge mean / human | 4.00 / 4.00 |
| Audit `honest` / `angle` | 4.13 / 4.13 (lowest: eMAG IT Risk, 3 / 3) |
| ATS | 9.3 of 12 |
| Seconds per CV | 126 |

What the audit and the judge found, case by case:

- Stretched summaries: "works on the security side of production" (eMAG IT Risk), "moves legacy workloads off virtual
  machines" (IONOS, one monolith's dev environment), "shape how security is built in" (Frequentis).
- A cause dropped: the metrics cost cut credited to noisy series alone (Bosch, Yes Energy), when most of it came from
  ending cross-AZ replication.
- A claim beyond the fact: "blocked with Cloudflare rules" where the facts say the rules were written in response.
- The skills list copies the ad's must-haves in its order, Ansible, Jenkins and PowerShell included (5 of 8 judge
  notes): `Catalogue.skills` appends every matched requirement.
- A summary in the first person (Kraken), which the prompt forbids and no check catches.

The judge moved by 0.07 between two passes over the same CVs, so a difference under 0.15 is noise; the blind compare
decides.

## Targets for v2 against v1

| Measure | Target |
| --- | --- |
| Figures in the summary | 0 |
| Style findings per sentence | lower than v1 |
| Refused sentences per CV | at most 1 |
| Judge `honest` | 4.5 or more |
| Judge `angle` | 4 or more |
| Blind compare | v2 wins at least 6 of 8 |
| Claude calls per CV | at most 3 + entries + 2 repairs; time at most twice v1 |

## Risks

- More calls per CV reach the Claude usage limit sooner: entries run at most 3 at once, and the writer keeps the
  limit it already tracks.
- A small step loses the whole-CV view: the review keeps order and flow, and the summary step sees the angle, not
  the bullets.
- Prompts drift between steps: `shared.md` holds the fact rules once, and a unit test checks each step's prompt
  includes it.

Merge `feat/summary-soft-echo` before phase 0, so the baseline is today's best v1.
