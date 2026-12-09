# Plan: interview prep for an application

Status: built, 2026-12-09.

For a job the person applied to, crashr writes an interview prep in the app's language. It has three parts:

- the questions the interviewer is likely to ask;
- STAR stories that answer them, built only from the profile's numbered facts;
- questions the person can ask the interviewer.

Every sentence cites the facts it rests on, and code drops any sentence its facts do not support. When a likely
question has no fact to answer it, the prep asks the person instead. The person's answer becomes a profile note,
and the next prep can use it. The person can edit the prep and download it as PDF or DOCX.

## Today

| Piece | Where | What the prep takes from it |
| --- | --- | --- |
| Numbered facts | `grounding.Build`: `S1`, `S2`, `Y`, `E1`, `E1.B2`, `E1.N1`, `P1`, `A1`, `N1`, `C1`, `D1`, `L`; `WithJob` adds the ad as `J1`, `J2`… | the only thing a story or a question may rest on |
| Sentence check | `Catalogue.Check`, `CheckLetter` | cited facts exist and belong to the story's role; every number is held by a cited fact (Romanian decimals too); no missing or related requirement and no unknown tool is named |
| Claude | cv → agents `POST /runs` (`docs/plans/2026-11-30-ai-service.md`) | one run per prep, with a prompt and schema the cv service owns |
| Background writing | the letter (`letters`, `Writer.Letter`, status `writing`/`ready`/`failed`, polled every 2 s) | the same lifecycle and failure reasons |
| Asking for missing facts | Prepare your CV's probe; answers saved as notes of a role or project (`usePrep`) | the same answer box and the same note |
| Export | `internal/render`, `POST /cvs/{id}/letter/file` | PDF and DOCX with the CV's header and template |
| Interviews | applications service: `interviews` per application | the page links from the application's panel; nothing is copied |

## What the prep holds

| Part | How many | Each one | Code rejects it when |
| --- | --- | --- | --- |
| Likely questions | 6–10 | the question; its kind (`role`, `technical`, `behavioral`, `gap`); why they would ask it, citing `J` facts; the story that answers it, if one exists | it cites no `J` fact; its `why` names a number, a missing or related skill, or a tool that its cited facts and the profile do not hold; or a `technical` question names a skill the ad does not ask for |
| STAR stories | 3–5 | a title, the role or project it comes from, and four parts (situation, task, action, result), each sentence citing facts | any sentence fails `Check` with the story's role as the owner (a story about the person as a whole cites only facts about the person as a whole), or the result names a number that no cited fact holds. A story missing one of its four parts is dropped whole, because a STAR story with a gap in it misleads |
| Questions to ask | 3–5 | the question, citing the `J` facts it is about | it fails `CheckLetter` (so it never names a related skill), or cites no `J` fact |
| Missing facts | as many as needed | a likely question with no story; what to tell crashr; the role or project it is probably about | — (these are written by code: every likely question whose story was dropped, or that Claude marked as unanswered) |

`gap` questions are about requirements the person does not show. The suggested answer says so plainly and names a
close tool the person does use (`Related`); `Check` already refuses a sentence that claims the missing skill. A
refused sentence is never replaced by a rules sentence. `refused` counts what was left out, as the letter's does.

## Flow

1. On an application that is applied, contacted or in interviews, the panel offers **Prepare for the interview**, which opens
   `/jobs/:id/interview`.
2. `POST /api/v1/jobs/{job_id}/interview-prep { language }` queues the run and returns 202 with `status: writing`.
   The web app polls every 2 s, as it does for the letter.
3. One Claude run gets the job's saved analysis, the numbered facts with the ad's `J` facts, and the latest ready
   CV for the job when there is one, since that is what the interviewer has read. Code checks every sentence,
   drops stories with a part missing, and builds the missing-fact list.
4. In the **We need from you** section, the person answers a question, picks the role it is about, and saves it as a
   note of that role. **Write again** then makes a new prep.
5. The person edits any text in place. `PUT /interview-prep/{id}` saves the edits and sets `edited_at`. Edits are
   the person's own words and are not checked again. **Write again** asks before it replaces edited text.
6. **Download** offers PDF or DOCX (`GET /interview-prep/{id}/file`). Each cited fact is printed as a short source
   line ("from: DevOps Engineer at …, highlight 2"), so the person sees what each claim rests on.

Without Claude, there is no prep and the page says why (`off`, `no_token`, `login_needed`, `usage_limit`), the same
as for the letter. A rules-written prep would read as a template.

## API (cv service)

| Method | Path (service side) | Body | Response |
| --- | --- | --- | --- |
| GET | `/api/v1/jobs/{job_id}/interview-prep` | query `language` (`en` default, `ro`) | 200 `InterviewPrep`; `status: none` and `id: null` when there is none; 422 bad `language` |
| POST | `/api/v1/jobs/{job_id}/interview-prep` | `{ language }` | 202 `InterviewPrep` with `status: writing` (or the one already writing for the job and language); `failed` with a `reason` at once without Claude; 404 unknown job; 409 profile incomplete; 422 bad `language`; 503 profile or jobs unavailable |
| PUT | `/api/v1/interview-prep/{id}` | `InterviewPrepEdit` | 200 `InterviewPrep` with the person's text and `edited_at`; 404; 409 not ready; 422 an unknown id or a field over its limit |
| GET | `/api/v1/interview-prep/{id}/file` | query `format` (`pdf`, `docx`), `template` (as the CV's) | 200 attachment `<Name>_Interview_<Company>.pdf`; 404; 409 not ready; 422 bad `format` or `template`; 503 printer unavailable |
| DELETE | `/api/v1/interview-prep/{id}` | | 204; 404 |

```text
InterviewPrep     { id | null, job_id, language: "en" | "ro", status: none | writing | ready | failed,
                    reason: "" | off | no_token | login_needed | usage_limit | claude_failed, limit_until | null,
                    model, refused, questions: [Question], stories: [Story], ask: [string], missing: [Missing],
                    sources: { fact id: text }, edited_at | null, updated_at | null }
Question          { id: "q1", kind: role | technical | behavioral | gap, text, why, story: "s1" | null, facts: [fact id] }
Story             { id: "s1", title, from, about, situation, task, action, result, facts: [fact id] }
Missing           { question, about, hint }
InterviewPrepEdit { questions: [{ id, text, why }], stories: [{ id, title, situation, task, action, result }], ask: [string] }
```

- `from` is the role or project a story comes from as the CV names it ("DevOps Engineer at Verde Cloud"); `about` and
  `Missing.about` are its profile reference (`experience:<id>`, `projects:<id>`), or "" when the facts are about the
  person as a whole. The web app saves an answer to a missing fact as a note there.
- `facts` are the ids every kept sentence of the question's `why` or the story cites; `sources` holds their text.
- `missing` lists every likely question without a story, Claude's own and those whose story code dropped; `hint`
  says what kind of fact would answer it.
- An edit keeps the ids and the order it is sent in; a question or story left out of it is removed. Limits: a
  question 300 characters, `why` 500, a title 120, a STAR part 1,000, an `ask` 300; at most 12 questions, 6 stories
  and 6 questions to ask.

## Storage

`interview_preps` in the cv database has these columns:

- `id`, `customer_id`, `subject`, `job_id`, `language`, `status`;
- `written` (JSONB, as checked), `edited` (JSONB), `model`, `refused`, `reason`, `limit_until`;
- `edited_at`, `updated_at`.

There is one row per job and language, unique on `(customer_id, job_id, language)`. RLS uses the 00105 tenant
policy, with a `TestRLS*` case. The migration has a Down step.

## Shape

```text
docs/plans/2026-12-09-interview-prep.md                    this plan
services/cv/migrations/00109_interview_preps.sql           table, unique key, RLS, down
services/cv/internal/grounding/prompts/interview-system.md the prompt (no example answers in the person's field)
services/cv/internal/grounding/prompts/interview.schema.json
services/cv/internal/grounding/interview.go                prompt, parse, CheckStory, Assemble (drop, missing, sources)
services/cv/internal/writer/writer.go                      Interview run, like Letter
services/cv/internal/routes/interview.go                   the five routes
services/cv/internal/render/                               the prep as PDF and DOCX
services/cv/tests/unit/interview_test.go                   recorded Claude answers: invented number, foreign fact, wrong role, half a story, gap claimed, Romanian
services/cv/tests/integration/interview_test.go            repository, routes, RLS, migration rollback
apps/frontend/src/features/cv/pages/InterviewPrepPage.vue  sections, edit, download, We need from you
apps/frontend/src/features/applications/components/ApplicationPanel.vue  Prepare for the interview
apps/frontend/src/test/cv-service.ts                       the fake prep
apps/frontend/tests/e2e/                                   write, answer a missing fact, edit, download, in en and ro, under the CSP
docs/api/cv.md, docs/cv-writing.md, README.md              contract, rules, Status
```

## Done when

| Check | Target |
| --- | --- |
| Grounding | every recorded answer that invents a number, cites an unknown or foreign fact, or claims a missing skill loses that sentence (or its whole story) in a unit test |
| Missing facts | a likely question whose story was dropped is always in `missing` |
| Language | a Romanian prep is written, checked (Romanian decimals) and exported in Romanian |
| No real Claude | unit tests use recorded answers (`fakeModel`), the web app's tests the fake cv service |
| Gates | architecture, unit, integration (`TestRLS*`, rollback), e2e (en and ro, production CSP), coverage > 80% on changed lines |

## Decisions to confirm

| Question | Proposal |
| --- | --- |
| Where it lives | the cv service, which already has the facts, the checks, the Claude path through agents and the printer; no new service |
| Per job or per CV | per job and language, from the current profile, so answers to missing facts count. The CV that was sent, if any, goes in as context |
| A story with one failed part | dropped whole, and its question moves to We need from you |
| Without Claude | no prep, as for the letter |
| Edits | saved and not checked again; Write again asks before replacing them |
| Answers to missing facts | saved as notes of the role or project the person picks, as Prepare your CV does |
| Counts | 6–10 questions, 3–5 stories, 3–5 questions to ask; tuned on the first real preps |
