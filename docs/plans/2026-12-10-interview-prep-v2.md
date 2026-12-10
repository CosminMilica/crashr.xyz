# Plan: interview prep, version 2

Status: built, 2026-12-10, branch `feat/interview-prep-v2`.

Version 1 ([2026-12-09-interview-prep.md](2026-12-09-interview-prep.md)) writes one prep per job: the same list of
questions whatever the round, stories written again for every job, and questions that point to a story instead of
getting an answer. This version follows how career-ops prepares an interview (its `interview-prep`, `interview/plan`,
`practice` and `debrief` modes and its story bank), in crashr's form: every sentence still cites the profile's facts
and code still refuses what they do not hold.

## What changes

| Version 1 | Version 2 |
| --- | --- |
| One prep per job and language | One prep per round of the application. The next interview scheduled opens first; a round with no interview yet can still be prepared |
| Questions grouped by kind | Each round has its own pack: what that interviewer checks, the likely questions with an answer, the stories that fit them, questions to ask |
| A question points to a story | Each question gets an answer drafted result first: the point, why it mattered, the trade-off, what the person did. Every sentence cites facts |
| Stories written again for each job | A story bank per person: 5–10 STAR stories with a reflection, written once from the profile, edited by the person and reused. Each prep maps them to its questions as strong, partial or none |
| Missing facts listed at the end | A question with no story says which role or project could hold one and asks for it, with the same answer box and note as today |
| — | Each question says where it comes from: **from the ad** (it cites the ad's facts) or **usual for this round** |
| — | An HR-screen card written by code from the profile: the pitch, notice period and start date, salary, place and work mode against the job's, the languages the ad asks for, and the gaps between roles |
| — | A technical checklist of up to 10 topics from the ad's requirements, the missing ones first, each with the line of the ad it comes from |
| — | "I can't defend this" on any sentence: the sentence is removed, kept as a claim the person refused, and never written for them again |

## Rounds

The applications service already records each interview's round. The round picks the pack:

| Round | Who asks | What the pack holds |
| --- | --- | --- |
| `hr` | recruiter | the HR-screen card, why this company and why now, 4–6 questions. No technical depth: a screen is not a technical test |
| `technical` | peers | the checklist, 6–8 questions on the ad's stack with answers that use stories as evidence, questions about how the team works |
| `manager` | hiring manager | why this role, the first 90 days, how the person works with a team, 2–3 stories, sharp questions to ask |
| `final`, `other` | panel | 3–5 items from each of the three packs, and which proof point not to tell twice the same way |

## The HR-screen card

Written by code, not by Claude: each line comes straight from the profile and the job.

| Line | From | When the profile does not say |
| --- | --- | --- |
| Pitch, 60–90 seconds | Claude, from the person's facts and checked like every sentence | — |
| Notice period and start date | `notice_period_weeks`, `available_from` | asks for them, and links to Preferences |
| Salary | `salary_min`, currency and period: answer with a range starting there, or ask for the role's band first | says to ask for the band, and links to Preferences |
| Place and work mode | the profile's city, work modes and relocation against the job's | — |
| Languages | the languages the ad asks for against the profile's | — |
| Gaps between roles | months without a role, found from the experience dates | none listed |

## Story bank

| Part | Rule |
| --- | --- |
| Writing | one Claude run from the profile's facts: 5–10 stories, each tied to one role or project, with situation, task, action, result, reflection and the topics it fits |
| Check | every sentence passes `Check` with the story's role as its owner; a story missing a part is dropped, as today |
| Editing | the person edits any story; edits are their own words and are not checked again |
| A changed profile | a story whose cited facts changed is checked again when a prep uses it; one that fails is marked to write again and left out |
| Mapping | each prep maps the stories to its questions: strong, partial or none. Code keeps only story ids that exist |

## Data and API (cv service)

```text
services/cv/migrations/00111_interview_rounds.sql
  interview_preps: + round (hr | technical | manager | final | other); one prep per job, language and round
  stories (customer_id, id, title, owner, situation, task, action, result, reflection, topics, facts, status,
           created_at, edited_at)                                    RLS as 00105
  refused_claims (customer_id, id, text, created_at)                 RLS as 00105
```

| Method | Path | Change |
| --- | --- | --- |
| GET, POST | `/jobs/{job_id}/interview-prep` | `round` in the query and the body |
| GET | `/stories` | the person's story bank |
| POST | `/stories` | writes the bank with Claude (202, polled like the prep) |
| PUT, DELETE | `/stories/{id}` | edit or remove a story |
| POST, DELETE | `/refused-claims` | refuse a sentence, or take a refusal back |

## Web app

```text
src/features/cv/
  pages/InterviewPrepPage.vue     tabs per round; the pack of the round picked
  pages/StoriesPage.vue           the story bank: write, edit, remove
  components/HrScreenCard.vue     the card above, from the profile and the job
  components/PrepAnswer.vue       a question, its source label, its answer, its story and fit, "I can't defend this"
  components/TechChecklist.vue    up to 10 topics with their line of the ad
  messages.ts                     en + ro
```

## Build contract

Fixed before the build so the cv service and the web app are written side by side.

### Who computes what

| Part | Where |
| --- | --- |
| Questions, answers, why, questions to ask, the pitch, the story bank, the mapping of stories to questions | Claude, every sentence checked in the cv service |
| The HR card's lines (notice, start date, salary, place, languages, gaps) | the web app, from the profile and the job it already has |
| The technical checklist | the web app, from the job's must-haves and nice-to-haves, the match's missing skills first, each with the first ad line (qualifications, responsibilities, about) that names it |
| Refused claims | the cv service: kept per person, sent to Claude as claims never to write, and refused by the check (same text, compared lowercased with spaces and punctuation folded) in every later CV, letter, story and prep |

### Data (`00111_interview_rounds.sql`)

| Table | Change |
| --- | --- |
| `interview_preps` | `round` (`hr`, `technical`, `manager`, `final`, `other`; existing rows `other`); unique on `customer_id, job_id, language, round` |
| `stories` | `customer_id, id, language, title, owner, about, from_entry, situation, task, action, result, reflection, topics[], facts[], status (ok, rewrite), edited_at, created_at`; RLS as 00109 |
| `story_banks` | `customer_id, language, status (writing, ready, failed), reason, limit_until, updated_at`; one row per person and language; RLS |
| `refused_claims` | `customer_id, id, text, created_at`; unique on `customer_id, lower(text)`; RLS |

The down migration drops the three tables and the column, and puts the old unique constraint back (rows of other rounds than `other` deleted first).

### API (`docs/api/cv.md`)

| Method | Path | Body or query | Answer |
| --- | --- | --- | --- |
| GET | `/api/v1/jobs/{job_id}/interview-prep` | `language`, `round` (default `other`) | `InterviewPrep` |
| POST | `/api/v1/jobs/{job_id}/interview-prep` | `{ language, round }` | 202 `InterviewPrep` writing; the story bank is written first when the person has none in that language |
| PUT | `/api/v1/interview-prep/{id}` | `{ questions: [{ id, text, why, answer: [string] }], ask: [string], pitch: [string] }` | 200 `InterviewPrep` |
| GET | `/api/v1/stories` | `language` | `StoryBank` |
| POST | `/api/v1/stories` | `{ language }` | 202 `StoryBank` writing; stories the person edited are kept, the others replaced |
| PUT | `/api/v1/stories/{id}` | `{ title, situation, task, action, result, reflection }` | 200 `Story`, `edited_at` set, `status: ok` |
| DELETE | `/api/v1/stories/{id}` | | 204 |
| GET | `/api/v1/refused-claims` | | `[RefusedClaim]` |
| POST | `/api/v1/refused-claims` | `{ text, interview_prep_id? }` | 201 `RefusedClaim`; with a prep id the sentence is also removed from that prep's pitch and answers |
| DELETE | `/api/v1/refused-claims/{id}` | | 204 |

```text
InterviewPrep  id, job_id, language, round, status (none|writing|ready|failed), reason, limit_until, model, refused,
               pitch [string], questions [Question], stories [v1 only], ask [string], missing [Missing],
               sources {fact id: text}, edited_at, updated_at
Question       id, kind (role|technical|behavioral|gap), source (ad|round), text, why, answer [string],
               story (story id or null), fit (strong|partial|none), facts [string]
StoryBank      language, status (none|writing|ready|failed), reason, limit_until, stories [Story]
Story          id, title, from, about, situation, task, action, result, reflection, topics [string], facts [string],
               status (ok|rewrite), edited_at
RefusedClaim   id, text, created_at
```

### Checks

| Item | Rule |
| --- | --- |
| A question from the ad | its why cites a J fact (as v1) |
| A usual question for the round | its why may cite no fact; no number, missing skill or unknown tool unless a cited fact holds it |
| An answer sentence, a pitch sentence | `CheckLetter`, and not a refused claim; an answer left empty drops the answer, not the question |
| A story | as v1's stories, plus a reflection; written once per person and language, 5 to 10 |
| A question's story | an id of the person's bank, else none; `fit` none without a story |
| The pitch | only in `hr` and `final` preps; 2 to 5 sentences |
| A story whose facts changed | checked again when a prep is written; one that fails is `rewrite` and not offered to Claude |

## Not in this PR

From career-ops, left for later PRs:

1. **Practice:** a mock interview, one question at a time, with feedback on each answer: what landed, what to
   sharpen, a stronger version built only from the person's facts.
2. **Debrief:** after the real interview, the questions asked and how each went (strong, solid, gap), the priorities
   the interviewer named, and what the next round should prepare.
3. **Prep plan:** blocks of time up to the interview date, and a 15-minute card to read before the call.

crashr does not search the web, so there are no "reported by candidates" questions from Glassdoor or similar sites.

## Done when

| Check | Test |
| --- | --- |
| Grounding | Go unit: answers, stories and the pitch refused when a sentence fails `Check`; refused claims are never written again; fit ids that do not exist are dropped |
| HR card | unit, by hand: notice, start date, salary with and without a minimum, place, languages, gaps between roles |
| Data | integration: `TestRLS*` for `stories` and `refused_claims`, the rollback to 110 |
| Pages | vitest in EN and RO; Playwright in EN and RO, CSP included |
| Gates | the README gates, coverage of changed lines above 80%; nothing calls real Claude |

## Decisions

| Question | Proposal |
| --- | --- |
| A prep per round or one per job | per round: an HR screen and a technical round ask different things |
| Stories per job or per person | per person, reused; the prep only maps them |
| Who writes the HR card | code, from the profile and the job; only the pitch is Claude's |
| A question's source | "from the ad" or "usual for this round"; nothing claims to be reported by other candidates |
| Answer shape | result first: point, why it mattered, trade-off, what the person did |
| "I can't defend this" | stored per person and refused by the check in every later CV, letter and prep |
| Version 1 preps | kept and shown as the `other` round until written again |
| Practice, debrief, prep plan | later PRs, in that order |
