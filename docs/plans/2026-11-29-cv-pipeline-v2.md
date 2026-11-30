# Plan: a CV writer built from small steps

Status: phases 0 to 2 merged (#64, #65, #67): v2 is more honest and cleaner than v1 and behind on relevance; the fact-aware compare is on feat/cv-eval-fact-compare, 2026-11-30.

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
    pipeline.go        the steps, their order, concurrency, the trace, skills by code
    polish.go          check per sentence, repair (2 rounds), the review's order and rewrites
    prompts/           plan.md  summary.md  entry.md  repair.md  review.md  shared.md, and their schemas
  grounding/
    catalogue.go  check.go  numbers.go      unchanged: the facts and the checks; Plan gains angle and projects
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

## Phase 1 (v2 without repair or review, 2026-11-29)

| Measure | v1 | v2 |
| --- | --- | --- |
| Audit `honest` / `angle` | 4.13 / 4.13 | 4.38 / 4.50 |
| Summary figures | 0 | 0 |
| Judge mean | 4.00 | 3.90 |
| Style findings per sentence | 0.14 | 0.36 (`tools`, `ing-tail`: v1's review fixes them, v2 has none yet) |
| Seconds per CV | 126 | 56 |
| Blind compare | | v1 4, v2 1, tie 3 (v1 ahead on human and readable) |

The plan step makes the CV more honest; the review it does not have yet is what v1 is ahead on. Two fixes came out of
the run, with eMAG's cases re-run after them (honest / angle 3 / 2 → 5 / 4 and 4 / 4 with a whole summary):

- With no `direct` evidence among the first priorities, the plan's angle said the job's work as the person's ("cuts
  cloud cost by finding what drives the bill"). The angle now leads with the person's core work and names the work
  next to the job's with the verb the facts use.
- `Check` refused "Master's in Cybersecurity" because Cybersecurity is a requirement the person does not list. A
  missing requirement is now allowed when a cited fact names it, as an unknown tool already was (v1 too).

## Phase 2 (check, repair, review, 2026-11-29)

| Measure | v1 | v2, phase 1 | v2, phase 2 |
| --- | --- | --- | --- |
| Audit `honest` / `angle` | 4.13 / 4.13 | 4.38 / 4.50 | 4.63 / 4.50 |
| Style findings per sentence | 0.14 | 0.36 | 0.08 |
| Refused sentences per CV | 0.1 | 0.1 | 0 |
| Summary figures | 0 | 0 | 0 |
| Judge mean | 4.00 | 3.90 | 3.90 |
| Seconds per CV | 126 | 56 | 79 |
| Blind compare | | v1 4, v2 1, tie 3 | v1 7, v2 0, tie 1 |

A first phase 2 run lost the compare on relevance and evidence (judge 3.75); the entry and review prompts now say
proven work in the job's words where the evidence is direct or partial, and a summary over 330 characters or 3
sentences is flagged (`long-summary`). That brought the judge level with v1 and kept the audit, but not the compare.

The two CV sets are built alike (78 and 79 bullets, 46 and 49 with numbers, five bullets in the first role). v2 keeps
the qualifiers the facts give ("application excluded", "once its health check was corrected") and drops what they
do not ("the Cloudflare rules that blocked it"); v1's bolder lines win a comparison whose judge never sees the facts.
`compare -facts` gives the judge the person's facts and counts a claim beyond them against the CV. On the same runs
it moves v1 7, v2 0, tie 1 to v1 3, v2 0, tie 5: about half of v1's lead was its stretches. What is left is relevance
(v1 5, tie 3): the one-call writer arranges the whole CV around the job's first priorities, and v2's entries, each
written alone, do not.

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
