# CV API

Service: `services/cv` (Go). The browser calls `/api/cv/v1/...`; Traefik and the Vite proxy rewrite it to
`/api/v1/...` on the service. JSON is `snake_case`. Errors use the service's error envelope, with `context.field` on
validation errors. Every request is signed in through the gatekeeper (Keycloak); a person is a tenant, and row-level security keeps each tenant's rows from every other. The cv service calls profile and jobs with the gatekeeper's service tokens for the
tenant it works for.

The service asks the questions for a job and writes CVs tailored to it. It reads the profile from the profile service
(`GET /api/v1/profiles/me`) and the job from the jobs service (`GET /api/v1/jobs/{id}`), and keeps a snapshot of both
in each CV, so later edits never change a CV already made. Writing is asynchronous: a CV is queued, written by a worker
in the service, then checked. The worker writes with Claude when the service is connected (`docs/claude-setup.md`),
else with the rules engine (`docs/plans/2026-11-25-cv-service.md`, §4–6).

## Endpoints

| Method | Path (service side) | Body | Response |
| --- | --- | --- | --- |
| GET | `/api/v1/jobs/{job_id}/questions` | | 200 `PrepQuestions`; 404 unknown job; 503 profile or jobs unavailable |
| POST | `/api/v1/jobs/{job_id}/analysis` | | 202 `{ status: pending \| unavailable \| incomplete \| limited, until?, questions: [] }`; 404 unknown job; 503 jobs unavailable |
| GET | `/api/v1/jobs/{job_id}/probe` | | 200 `Probe`; 404 unknown job; 503 profile or jobs unavailable |
| GET | `/api/v1/probe` | | 200 `Probe` for the whole profile; 503 profile unavailable |
| POST | `/api/v1/cvs` | `CvRequest` | 202 `Cv` with `status: queued`, or the CV already waiting for the job and language; 404 unknown job; 409 profile incomplete or too many CVs waiting; 422 invalid body; 503 profile or jobs unavailable |
| GET | `/api/v1/cvs` | query `job_id` (optional), `view` (optional: `summary`) | 200 `{ items: [Cv] }`, newest first; with `view=summary`, `{ items: [CvSummary] }`; 422 bad `job_id` or `view` |
| GET | `/api/v1/cvs/{id}` | | 200 `Cv`; 404 |
| GET | `/api/v1/cvs/{id}/file` | query `format` (`pdf` or `docx`), `version` (`tailored`, the default, or `profile`), `template` (`classic`, the default, `modern` or `elegant`) | 200 the file as an attachment named `file_name` (`.docx` for DOCX); 409 not ready; 422 bad `format`, `version` or `template`; 503 PDF printer unavailable |
| PUT | `/api/v1/cvs/{id}/tailored` | `TailoredEdit` | 200 `Cv` with the person's text, a new `ats` and `edited_at`; 404; 409 not ready; 422 a role or project added or left out without `*_entries`, a bad entry, or a field over its limit; 503 profile unavailable when an entry is added from it |
| GET | `/api/v1/cvs/{id}/profile-entries` | | 200 `ProfileEntries` from the current profile; 404; 409 not ready; 503 profile unavailable |
| GET | `/api/v1/cvs/{id}/letter` | | 200 `Letter`; 404 |
| POST | `/api/v1/cvs/{id}/letter` | `{ recruiter? }` (at most 80 characters) | 202 `Letter` with `status: writing`, or `failed` without Claude; 404; 409 not ready; 422 bad `recruiter` |
| POST | `/api/v1/cvs/{id}/letter/file` | `{ text }` (1–8000 characters), query `format` (`pdf` or `docx`), `template` | 200 the cover letter as an attachment named like `file_name` with `Cover_Letter` for `CV`; 404; 409 not ready; 422 bad `format`, `template` or `text`; 503 PDF printer unavailable |
| DELETE | `/api/v1/cvs/{id}` | | 204; 404 |
| GET | `/api/v1/jobs/{job_id}/interview-prep` | query `language` (`en`, the default, or `ro`), `round` (`hr`, `technical`, `manager`, `final` or `other`, the default) | 200 `InterviewPrep`; `status: none` and `id: null` when there is none; 422 bad `language` or `round` |
| POST | `/api/v1/jobs/{job_id}/interview-prep` | `{ language, round }` | 202 `InterviewPrep` with `status: writing` (or the one already writing for the job, language and round); the story bank is written first when the person has no story in the language; `failed` with a `reason` at once without Claude; 404 unknown job; 409 profile incomplete; 422 bad `language` or `round`; 503 profile or jobs unavailable |
| PUT | `/api/v1/interview-prep/{id}` | `InterviewPrepEdit` | 200 `InterviewPrep` with the person's text and `edited_at`; 404; 409 not ready; 422 an unknown id, a pitch in a prep of another round than `hr` or `final`, or a field over its limit |
| GET | `/api/v1/interview-prep/{id}/file` | query `format` (`pdf` or `docx`), `template` (as the CV's) | 200 attachment `<Name>_Interview_<Company>.pdf` (`.docx` for DOCX); 404; 409 not ready; 422 bad `format` or `template`; 503 PDF printer unavailable |
| DELETE | `/api/v1/interview-prep/{id}` | | 204; 404 |
| GET | `/api/v1/stories` | query `language` (`en`, the default, or `ro`) | 200 `StoryBank`; `status: none` and no stories when it was never written; 422 bad `language` |
| POST | `/api/v1/stories` | `{ language }` | 202 `StoryBank` with `status: writing` (or the bank already being written); stories the person edited are kept, the others replaced; `failed` with a `reason` at once without Claude; 409 profile incomplete; 422 bad `language`; 503 profile unavailable |
| PUT | `/api/v1/stories/{id}` | `StoryEdit` | 200 `Story` with `edited_at` and `status: ok`; 404; 422 a field empty or over its limit |
| DELETE | `/api/v1/stories/{id}` | | 204; 404 |
| GET | `/api/v1/jobs/{job_id}/practice` | query `language` (`en`, the default, or `ro`), `round` (as the prep's, `other` the default) | 200 `PracticeSession`, the newest for the job, language and round; `status: none` and `id: null` when there is none; 422 bad `language` or `round` |
| POST | `/api/v1/jobs/{job_id}/practice` | `{ language, round }` | 201 `PracticeSession` with `status: asking`; 409 no ready prep of the round (`context.reason: prep_not_ready`); 422 bad `language` or `round` |
| GET | `/api/v1/practice/{id}/messages` | query `after` (a number, 0 the default) | 200 `PracticeMessages`, the messages after `after`; 404; 422 bad `after` |
| POST | `/api/v1/practice/{id}/actions` | `PracticeAction` | 202 `{ status, last_seq }`; 404; 409 an action the status does not allow, or the session moved on; 422 another `version`, no `action`, another `surfaceId`, an unknown `name`, or an `answer` empty or over 3,000 characters; 503 profile or jobs unavailable |
| GET | `/api/v1/refused-claims` | | 200 `[RefusedClaim]`, oldest first |
| POST | `/api/v1/refused-claims` | `{ text, interview_prep_id? }` | 201 `RefusedClaim`, the one already kept when the same text was refused before; with a prep id, the sentence is also taken out of that prep's pitch and answers; 404 unknown prep; 409 prep not ready; 422 empty `text` or over 1,000 characters |
| DELETE | `/api/v1/refused-claims/{id}` | | 204; 404 |
| GET | `/api/v1/writer` | | 200 `WriterStatus` |
| POST | `/api/v1/cv-imports` | the CV's file as the body, a PDF or a DOCX of at most 5 MB | 200 `CvImport`; 409 an import of the caller still running; 422 another type, over 5 MB, or no text to read (a scanned PDF) |

`{job_id}`, `{id}`, `job_id` and `CvRequest.job_id` must be UUIDs (422 with `context.field` otherwise). Every CV,
interview prep, story, refused claim and practice session belongs to the caller; another person's are never visible or
changed.

## Shapes

```text
PrepQuestions { job_id, base_score, base_fit, role_similarity, covered: [skill], gaps: [{ skill, ask, example }], related: [{ skill, via: [skill], category, note }],
                responsibilities: [{ index, text, question, prefill }] }
CvRequest     { job_id, skip_roles: [experience id], focus: [skill] (at most 3; empty takes the first three matched),
                confirmed: [int] (indexes of the key responsibilities the person confirmed), language: "en" | "ro" (default "en") }
Cv            { id, job_id, status, created_at, updated_at, job_title, company, file_name,
                highlights: [skill] | null, profile: CvDocument | null, tailored: CvDocument | null,
                ats: { passed, total, checks: [{ id, ok, label, hint, n?, of?, title? }] } | null, preview: { from, to } | null,
                written_by: "claude" | "rules" | null, model, refused, rules_reason, limit_until | null }
CvSummary     { id, job_id, status, created_at, updated_at, job_title, company }
WriterStatus  { writer: "claude" | "rules", model, state, limit_until | null }
Probe         { status: "ready" | "pending" | "unavailable" | "incomplete", questions: [{ theme, question, why, example, about, place, choices: [string] }] }
CvDocument    { name, headline, contact: [string], links: [string], summary, skills: [string],
                experience: [{ role, meta, bullets: [string] }], projects: [{ name, meta, bullets: [string] }],
                education: [{ degree, meta }], certifications: [string], languages, additional: [string],
                language: "en" | "ro" (its headings follow it) }
CvImport      { status: "ready" | "failed", reason?, until?, draft?: ProfileDraft }
ProfileDraft  { name, headline, about, email, phone, github, linkedin, city, country, skills: [string],
                experience: [{ role, company, location, start, end, tools: [string], bullets: [{ text, result }] }],
                projects: [{ name, role, url, start, end, tools: [string], bullets: [{ text, result }] }],
                education: [{ level, field, degree, school, start_year, end_year }],
                certifications: [{ name, issuer, issued, expires, credential_id, url }], languages: [{ name, level }] }
ProfileEntries { experience: [{ id, role, meta, bullets: [string] }], projects: [{ id, name, meta, bullets: [string] }],
                 education: [{ id, degree, meta }] }
```

| Field | Rule |
| --- | --- |
| `status` | `queued`, `writing`, `checking`, `ready` or `failed` |
| `highlights`, `profile`, `tailored`, `ats` | set when `status` is `ready`; `null` before |
| `preview` | the first highlight of the first role kept, before and after the rewrite; set from `checking` on, `null` when no role has a highlight |
| `written_by` | who wrote the tailored version, once `ready`. The profile version is always the rules' |
| `model` | the Claude model, when `written_by` is `claude` |
| `refused` | how many of Claude's sentences the checks replaced with the rules' rewrite of the facts they cited (left out on a Romanian CV, as the rules write English) |
| `rules_reason` | why the rules wrote it: `off`, `no_token`, `login_needed`, `usage_limit` or `claude_failed`; empty for Claude |
| `limit_until` | with `usage_limit`: when Claude is available again |
| `WriterStatus.state` | `ok`, `off`, `no_token`, `login_needed` or `usage_limit` (`docs/claude-setup.md`) |
| `file_name` | `<Name>_CV_<Company>.pdf`, every run of characters other than letters and digits replaced by `_`; `CV_<Company>.pdf` without a name |

`CvSummary` has only those fields of `Cv`, with the same names and types: `GET /cvs?view=summary` lists the CVs
without what was written. Any other `view` answers 422 `VALIDATION_FAILED` with `context: { field: "view" }`.

A CV the worker is writing when the service stops goes back to `queued`; the service waits up to 15 seconds for it
before it exits. While it writes a CV the worker touches it (`updated_at`) every minute. A CV in `writing` or
`checking` untouched for 5 minutes, by a service that crashed, goes back to `queued` too, or `failed` after 3 tries.
Keeping a written CV is tried 4 times, even while the service stops. A CV that cannot be written is `failed`; the web
app offers to try again.

## Importing a CV

`POST /cv-imports` reads the uploaded CV into text (a PDF's first 10 pages, a DOCX's paragraphs, at most 30,000
characters) and asks the model, task `profile-import`, to sort it into the profile's sections. The answer keeps only
what the text backs: a name, company, school, project, certification, skill or tool the text does not have is dropped,
and so is a sentence whose numbers or most of whose words are not in it. Dates that are not `YYYY-MM` (years `YYYY`)
are emptied, an education level outside the profile's list becomes `other`, and a language without a CEFR level or
`Native` is left out. Nothing is written to the profile and nothing is kept: the web app shows the draft, and writes
what the person ticks through the profile service. The model is asked once, for at most 200 seconds. A failed import
has the `reason` of `rules_reason` and, for `usage_limit`, `until`. One import runs at a time per person: an upload
while one is read answers 409 before the file is read. A PDF that takes too much work to read (too many operators or
glyph widths, or more than 10 seconds) answers 422 like a file that is not a CV; a font's widths past 65,536 are not
read.

## Waiting CVs

A CV is waiting while it is `queued`, `writing` or `checking`. `POST /cvs` for a job and `language` that already have
a waiting CV queues nothing: it answers 202 with that CV, the same shape as a new one, so the web app follows it like
one it just asked for. A person has at most 2 CVs waiting; a request past that answers 409 `CONSTRAINT_VIOLATION`
with `context: { reason: "cv_queue_full", limit: 2 }` (a request for a job already waiting still returns its CV). The
check and the insert hold a lock per person, so requests sent at once cannot pass it together.

The worker takes turns between people: it takes the oldest queued CV of the person whose last CV it took longest
ago (people never served first), and a CV of a person it is already writing for only when no one else waits.

## Reading the job

The requirements to write around are `must_have` then `nice_to_have`. With Claude, they are the analysis's: it reads
the skills the ad asks for as a person lists them on a CV, `must` or `nice` (a plus, preferred, or only part of the
stack), and leaves out practices, qualities and the field itself. A new analysis writes them back to the job
(`PUT /jobs/{id}/requirements` in the jobs service), so the match and Prepare your CV use them too. The web app asks
for the analysis in the background when a job is added (`POST /jobs/{job_id}/analysis`); otherwise it runs with the
first CV or the first questions. Background work (the analysis, Claude's questions, the letter) calls the jobs and
profile services for the person who asked, as the worker does for each CV. An analysis is read once per job: it is
kept with a version, and a kept one is used as it is even when it found no requirements. Only one kept before the
version existed, and without requirements, is read again. When a kept analysis is used for a job that still says
`requirements_from: rules`, its requirements are written back once more (once per job while the service runs), so a
job whose first write-back failed catches up. The key responsibilities asked about are the
job's first four `responsibilities`. A job without a `product` is "products" in the summary.

Analyses asked for through `POST /jobs/{job_id}/analysis` wait in one queue, in the order they were asked: at most 1
runs at a time for a person and 2 in the whole service; the others wait (a person's next one waits for their own, and
other people's go first meanwhile). A request for a job whose analysis is already waiting or running answers
`pending` and is not counted again. A person may ask for at most 30 analyses in any 24 hours; past that the answer is
`{ status: "limited", until, questions: [] }`, where `until` (RFC 3339, UTC) is when the oldest request of the window
turns 24 hours old, and nothing starts. Only requests that start an analysis count: not `unavailable`, `incomplete`,
a job already waiting, or a job already on `requirements_from: analysis` (its analysis is kept, so no Claude call is
made). The count is kept in `analysis_requests` (migration `00110_analysis_requests.sql`, one row per request, the
person's rows older than 24 hours pruned on the next request), so a restart does not reset it. CVs, questions,
letters and interview preps are not counted.

Each requirement the analysis reads carries `quote`, the ad's words that ask for it. Code keeps a requirement only
when its quote, folded (lower case, no diacritics, its letters and digits in words joined by one space) and at least 2
characters long, is in the ad folded the same way, as whole words: the title, `about`, `about_company`, `product`,
`responsibilities`, `qualifications`, `bonuses`, `must_have` and `nice_to_have`. An analysis left with none writes no
requirements back, and the job stays as the rules read it. New analyses are kept with version 2 and checked again when
used; those kept with version 1, read before quotes were asked for, are used as they were. The evaluation
(`internal/eval`) measures Claude's own reading, before the check.

A background reader also reads the ads of catalog jobs (no owner) whose ad the rules read no requirement from. Every
15 minutes, and while it can, it takes the newest job the jobs service lists (`GET /jobs/unread`), skipping one a
person's analysis is reading, analyzes it as above, then marks it tried (`PUT /jobs/{id}/read-tried`) so it waits a
week whatever the reading gave. It reads one ad at a time, at most `CATALOG_READS_PER_DAY` (default 40; 0 turns it off)
in any 24 hours, and only while Claude can be asked and no person's analysis is waiting or running. A reading that
fails because Claude stopped being available is neither counted nor marked. A job whose analysis is already kept asks
Claude nothing: it is marked tried but not counted (no row in `catalog_reads`). Its reads are kept in `catalog_reads`
(migration `00113_catalog_reads.sql`, one row per read with its outcome, `read` or `failed`, and the requirements kept
and dropped; rows older than 30 days pruned on the next read), so a restart does not reset the count. Catalog jobs
belong to no person, so the reader calls the jobs service with the nil tenant and the table has no tenant, like
`job_analyses`.

The person's skills are the profile's `skills`, the `tools` of every role and project, and the `skills` of every
highlight and note. A requirement is matched against them through `services/cv/internal/cvdoc/skillmap.json` (the web
app holds an identical copy, checked by a test):

- covered when the person has it under any of its names ("Argo CD", "ArgoCD") or has a tool that proves it
  (GitHub Actions proves CI/CD, Docker proves Containers, Terraform proves Infrastructure as Code);
- related when they have a tool of the same kind (FluxCD for Argo CD: both GitOps). Related requirements are not
  asked as gaps, and the CV never names them: it shows their kind ("GitOps delivery with FluxCD");
- missing otherwise.

`base_score` is the match Find jobs shows for the job (`cvdoc.ScoreJob`, a port of the web app's `matchJob` with a
person): a must-have weighs twice a nice-to-have and a related requirement half; a skill no role of the last 3 years
shows counts 0.7; each requirement line the skills dictionary did not read counts as met by half; every score starts
from an even 50% worth 10 weight units; it is then lowered for missing years, an outgrown level and a role away
from the person's, scaled by how close the ad reads to the person's target roles (`role_similarity`, asked of the
jobs service with the profile's `target_roles`; the score is left as it is when the jobs service has none yet; the
value used comes back as `role_similarity`, null for none, and the web app scores the answers with it), and capped at 40% for a required language or certification the profile lacks, or a place its
preferences rule out. Both sides read the same cases (`apps/frontend/src/test/match-eval/match-cases.json`), and
`services/cv/internal/cvdoc/areas.json` is a copy of the web app's, checked by a test. Covered, gaps and related
stay the skills alone, so a language the profile does not list is never claimed in the CV.

`base_fit` is the fit (1.0 to 5.0) Find jobs shows beside the match (`cvdoc.FitOf`, a port of the web app's `fitOf`):
the match weighs 0.85, the place 0.10 and the profile's target levels and fields 0.05, a part the profile or the ad
says nothing about is left out and the rest reweighed, the result goes through a fixed curve onto 1 to 5, and it is
capped at 2.0 when the match is capped. It is `null` when the ad gave no requirements: such a job is not scored. The
same shared cases hold its `fits`. See
[the fit score plan](../plans/2026-12-09-fit-score.md).

## Writing

The CV comes in two versions from one snapshot: `profile` as the profile reads, and `tailored`:

- the summary names the headline, the years of experience (from the earliest role's start month), the focus skills,
  the second sentence of `about`, and the job and company;
- the headline adds the focus skills;
- the skills list starts with the matched skills;
- each bullet uses the job's terms and verbs and names at most two matched tools of that role that fit its wording;
  bullets are ordered by keyword hits, then by having a number, and the first role keeps 7, the others 3;
- roles in `skip_roles` are left out.

Facts the person confirms in Prepare your CV live in the profile (highlights or additional information), not in the
request. Dates print as `MM/YYYY – Present` (`Prezent` in Romanian, with `Emis` and `Expiră` on certifications), bullets as their text followed by their result, education as its degree
title, else its level and field. The contact line carries the city and country.

## ATS checks

Fourteen checks run on the tailored version: layout and headings, email and phone, location, month-and-year dates on
every role kept, the job title in the summary, the job's requirements (below), responsibilities mirrored, action
verbs, results with numbers, and length.

A requirement is held when the job page shows it as matched: the person has the skill, or a close tool
(`cvdoc.MatchJob`). A requirement held through a close tool counts as named when the CV names that tool or their
category, since the CV never names the requirement itself.

| Check | `n` of `of` | Passes when | `items` |
| --- | --- | --- | --- |
| `keywords` | held requirements the skills or the bullets name, of the held ones | all are named | the held ones left out |
| `keywords_top` | held must-haves in the headline, the summary or the first role's first two bullets, of the held must-haves | at least half, or all when there are at most two | the held must-haves not there |
| `keywords_missing` | requirements not held (`n` only) | always | the requirements not held |
| `keywords_in_context` | held requirements the bullets name, of the held ones named | at least 60% | |

## Written by Claude

Claude gets the job as data and the profile as numbered facts (`E1.B2` is the second highlight of the first role
kept). It returns the summary, the bullets of each role and project and the order of the skills. Every sentence
cites the facts it rests on. The code keeps a sentence only when:

- it cites facts that exist and, for a bullet, belong to that role or project;
- every number in it has the value of a number in the facts it cites (below);
- it names none of the job's requirements the profile does not show, nor a tool the person knows only an
  equivalent of, under any of their names in `skillmap.json` ("k8s" is Kubernetes, "Postgres" PostgreSQL, "Go"
  Golang, "JS" JavaScript);
- it names no tool of `skillmap.json` that the person does not show (as a skill or through a tool that proves it,
  EKS for Kubernetes) unless a fact it cites names it. A tool name that is also a word ("Go", "React", "Helm") counts
  only capitalized and not as the sentence's first word, so "go live" or "React to alerts" name no tool;
- a bullet does not name the company being applied to;
- its strongest verb claims no more than its cited facts about the person (below);
- it is at most 300 characters.

Verbs have three levels, in English and Romanian, matched as whole words without case or diacritics
(`grounding.Level`):

| Level | Verbs |
| --- | --- |
| 1, took part | helped, assisted, supported, contributed, participated, collaborated, worked on, was involved, used (not "used by"); ajutat, sprijinit, contribuit, participat, colaborat, lucrat la, folosit, utilizat |
| 2, did | the action verbs of `cvdoc` not in 1 or 3, in the past ("migrated", "ran") and after "to", "I" or "we" or at the start ("Run the clusters"); managed, coordinated, gestionat and coordonat without people; implementat, construit, migrat, automatizat, administrat and the like |
| 3, owned | led, headed, owned, directed, spearheaded, oversaw, architected, founded, initiated and their forms; leading, leads or heads followed by "a", "the", "team" and the like; own, lead, head after "I", "we", "to" or at the start before an object ("Own the CI platform", not "Lead time"); managed, coordinated, gestionat or coordonat with team, engineers, people, echipa, oameni and the like within four words; condus, initiat, fost responsabil |

The sentence's highest level is at most the highest level of the facts about the person it cites; a fact with none
of these verbs ("Kubernetes clusters for 30 services") counts as 2. The job's facts do not count. A sentence that
claims more is refused as "claims led, the cited facts say used", or "the cited facts say no ownership" when none of
them has a verb. It holds wherever `grounding.Check` runs: CVs, letters and messages, the prep's pitch and answers,
stories and practice's stronger answer. What landed and what to sharpen in practice feedback, and a prep question's
why, have checks of their own and do not apply it.

Numbers are compared by value. Thousands may be separated by ",", "." or a space ("180,000", "180.000", "180 000"),
"1.5k", "2M", "2 million" or "1,5 mii" are multiplied out, and "1500" and "1,500" are one number. In the sentence, a
single separator before exactly three digits is read in the CV's language: "1,500" is 1500 in English and 1.5 in
Romanian, "1.500" the reverse. In the facts, which may be in either language, it is read as thousands. A number also
passes when it is written exactly as in a cited fact, or with "." and "," swapped. A version such as 3.12.1 only
matches as written.

A sentence that fails is replaced with the rules' rewrite of the fact it cites, or dropped. A role or project
Claude leaves out keeps the rules' bullets. Name, contact, dates, companies, education and the profile version
always come from the profile. The ATS checks run on the final text.

## Files

The PDF is the CV as HTML (`internal/render/html.go`) printed by Gotenberg's Chromium on A4 (`GOTENBERG_URL`).
The DOCX is written by the service (`internal/render/docx.go`), with Word's own Title, Heading 1, Heading 2 and List
Bullet styles. Both are one column with standard headings, real text, and no tables, images or text boxes, in the
order of the web app's CV paper. A section with nothing in it is left out.

The templates (`internal/render/templates.go`) change only type, color and alignment, never the text or its order:

| Template | Look | PDF font | DOCX font |
| --- | --- | --- | --- |
| `classic` | black, uppercase headings over a rule | Liberation Sans (Arial) | Arial |
| `modern` | blue name and headings, a bar beside each heading | Carlito (Calibri) | Calibri |
| `elegant` | serif, centered header, headings between two thin rules | Caladea (Cambria) | Cambria |

The web app shows the CV in the template the person picked and remembers it in the browser.

## Claude's questions

`GET /jobs/{job_id}/probe` returns what Claude would ask to make the CV stronger for the job: questions about the
person's facts that best prove the job's priorities but lack a result or scale, about priorities the facts barely
touch, and about the traits the ad stresses (`prompts/probe-system.md`). The first call starts asking in the
background and answers `pending`; the web app asks again every two seconds until `ready`. The questions are written
in the person's app language (the profile's `app_language`, English when empty). They are kept per person and job for
the facts and the language as they were, and asked again when either changes. `unavailable` means Claude cannot
be asked now (no token, a usage limit, a failure); it is tried again after five minutes. `about` is the fact or role
the question is about, `place` where an answer goes (`experience:<id>`, `projects:<id>` or `other`); the web app saves
answers as notes there.

`choices` are up to four answers the person can pick instead of typing, offered when the answer is a count, a size,
a frequency or a before and after: non-overlapping ranges in the person's field ("Covers 5–20 AWS accounts"). People
rarely know the exact figure, and an honest range is a fact the CV can use; a picked choice is saved as a note like a
typed answer.

`GET /probe` asks the same way for the whole profile, once for every job (`prompts/profile-probe-system.md`): results,
scale or frequency for the facts every CV leans on (the current role's highlights and notes, the strongest projects).
They are kept like a job's questions, under no job, and the web app shows them on the profile page as "Make every CV
stronger".

The texts the rules write are in English, with what the web app needs to word them in its own language: a gap's
`skill`, a related requirement's `skill`, `via` and `category`, a responsibility's `text`, and each ATS check's `id`
(`layout`, `headings`, `contact`, `location`, `dates`, `title`, `keywords`, `keywords_top`, `keywords_missing`,
`keywords_in_context`, `responsibilities`, `verbs`, `numbers`, `pages`) with its counts `n` of `of`, the job's
`title` and the requirements it names in `items`. A check the web app does not know shows
its `label` and `hint`.

## A profile complete enough for Claude

Claude is asked nothing for a profile that says too little: it would spend tokens on questions and CVs with nothing
to stand on. A profile is ready when it passes at least 60% of the web app's completeness checks
(`apps/frontend/src/features/profile/readiness.ts`; `cvdoc.Readiness` counts the same 13) and has a role or a project
with a highlight (`cvdoc.ReadyForClaude`). Until then:

- `GET /probe`, `GET /jobs/{job_id}/probe` and `POST /jobs/{job_id}/analysis` answer the status `incomplete`;
- `POST /cvs`, and `POST /cvs/{id}/letter` for a CV written from such a profile, answer 409 `CONSTRAINT_VIOLATION` with
  `context: { reason: "profile_incomplete", percent, needed: 60 }`.

The web app keeps the same rule: Prepare your CV and the letter show how complete the profile is, what to add next and
a button to the profile, and the profile page says when its questions will come.

## Cover letter and messages

`POST /cvs/{id}/letter` asks Claude, in the background, for four texts written from a ready CV: a cover letter, a
LinkedIn connection note, a message to the recruiter for right after applying, and a follow-up for a week later
(`prompts/letter-system.md`). The web app asks again every two seconds while it is `writing`.

```text
Letter      { status: none | writing | ready | failed, recruiter, texts: LetterTexts | null, model, refused,
              reason: "" | off | no_token | login_needed | usage_limit | claude_failed, limit_until, updated_at }
LetterTexts { cover_letter, connection_note, message: { subject, body }, follow_up: { subject, body } }
```

- One Claude call reads the job's kept analysis, the CV as it will be sent, how it was tailored and the numbered
  facts, plus what the ad says about the role and the company as facts `J1`, `J2`…
- Each sentence passes the CV's checks (cited facts, their numbers, no missing or related requirement or unknown
  tool named), with the company allowed and the job title never counted as a claim. A sentence that cites any of the
  person's facts takes its numbers and tools only from those: the ad's numbers and tools hold only in a sentence that
  cites nothing but `J` facts, so "I bring 5 years of Python" cannot borrow the ad's "5 years". Clichés ("passionate", "team player", "I am
  writing to"…) and exclamation marks fail. A failed sentence is left out; a subject that fails is replaced by
  "Application for <title>". `refused` counts what was left out.
- The greetings and sign-offs are the code's: "Dear <recruiter>," or "Dear <company> hiring team,", "Hi <first
  name>," in the messages, and the person's name. The connection note is cut, sentence by sentence, to LinkedIn's
  300 characters.
- A letter left `writing` by a service that stopped reads as `failed` after five minutes. Without Claude there is no
  letter: a rules letter would read as a template.
- The person can edit every text on the page; the edits are not saved. `POST /cvs/{id}/letter/file` prints the
  letter they send with the CV's header, the date and the CV's template.

## Interview prep

`POST /jobs/{job_id}/interview-prep` asks Claude, in the background, for the prep of one round of the job's interviews
in the language asked (`prompts/interview-system.md`): the questions that interviewer is likely to ask, each with an
answer and the story of the person's bank that fits it, the questions the person can ask and, for `hr` and `final`, a
pitch. The web app asks again every two seconds while it is `writing`
([the plan](../plans/2026-12-10-interview-prep-v2.md)).

```text
InterviewPrep     { id | null, job_id, language: "en" | "ro", round: hr | technical | manager | final | other,
                    status: none | writing | ready | failed,
                    reason: "" | off | no_token | login_needed | usage_limit | claude_failed, limit_until | null,
                    model, refused, pitch: [string], questions: [Question], stories: [V1Story], ask: [string],
                    missing: [Missing], sources: { fact id: text }, edited_at | null, updated_at | null }
Question          { id: "q1", kind: role | technical | behavioral | gap, source: ad | round, text, why,
                    answer: [string], story: story id | null, fit: strong | partial | none, facts: [fact id] }
V1Story           { id: "s1", title, from, about, situation, task, action, result, facts: [fact id] }
Missing           { question, about, hint }
InterviewPrepEdit { questions: [{ id, text, why, answer?: [string] }], ask: [string], pitch?: [string] }
StoryBank         { language, status: none | writing | ready | failed, reason, limit_until | null, stories: [Story] }
Story             { id, title, from, about, situation, task, action, result, reflection, topics: [topic],
                    facts: [fact id], sources: { fact id: text }, status: ok | rewrite, edited_at | null }
StoryEdit         { title, situation, task, action, result, reflection }
RefusedClaim      { id, text, created_at }
```

- There is one prep per job, language and round, kept in `interview_preps`. It is written from the current profile,
  not a CV's snapshot. One Claude call reads the round, the job's kept analysis, the numbered facts with the ad's `J`
  facts, the newest ready CV for the job (in the prep's language when there is one) and the person's stories, which
  it knows as `b1`, `b2`…; that CV's close skills are named the way it names them.
- The round picks the pack: `hr` 4–6 questions without technical depth and the pitch; `technical` 6–8 questions on
  the ad's stack; `manager` why this role, the first 90 days and teamwork; `final` and `other` some of each, and
  `final` the pitch. Preps written before rounds are `other` and keep their own `stories` (`V1Story`), shown as
  written; their questions have no `source` and `fit: none`.
- Code checks what Claude wrote (`grounding.AssembleInterview`, rules in `docs/cv-writing.md`) and leaves out what
  fails; nothing is replaced. A question from the `ad` must cite a `J` fact in its `why`; a question usual for the
  `round` may cite none. Either is left out when its `why` cites an unknown fact, a number no cited fact holds, a
  missing or related requirement no cited fact names, or a tool neither the profile nor a cited fact shows, or when a
  `technical` question names a skill-map tool the ad neither requires nor names. Each answer sentence and pitch
  sentence passes the letter's checks and is not a refused claim; an answer left empty keeps its question. A story id
  not in the bank is dropped, and `fit` is `none` without a story. The pitch is kept only in an `hr` or `final` prep,
  with 2 to 5 sentences left. A question to ask must cite a `J` fact and pass the letter's checks. `refused` counts
  what was left out.
- Limits: a question over 300 characters, a `why` over 500, a question to ask over 300, past 12 questions, 5 answer
  sentences, 5 pitch sentences or 6 questions to ask is refused whole, never cut.
- `missing` lists every likely question without a story, then the questions Claude marked as unanswerable from the
  facts; `about` is the profile reference of the role or project that could hold one (`experience:<id>`,
  `projects:<id>`, or ""), and `hint` says what kind of fact would answer it. `sources` holds the text of every fact
  cited.
- `POST` replaces the prep kept for the job, language and round, its edits included, and keeps its `id`; while one is
  being written it answers that one. When the person has no story in the language, the bank is written first, in the
  same run; a bank that cannot be written leaves the prep without stories. Without Claude it answers `failed` at once
  (`off`, `no_token`, `usage_limit` with `limit_until`) and keeps nothing; `login_needed` and `claude_failed` come
  from the run. A prep left `writing` by a service that stopped reads as `failed` (`claude_failed`) after seventeen
  minutes (ten for the prep, seven for the bank).
- `PUT` saves the person's words as `edited`, not checked again, and the API returns them in place of what was
  written, with `edited_at`. Ids stay and the order is the one sent; a question left out is removed. A question sent
  without `answer` keeps its answer, and an edit without `pitch` keeps the pitch. Text is trimmed and empty sentences
  dropped. An answer holds at most 8 sentences and the pitch 5, each at most 500 characters. An id the prep does not
  show, an id sent twice, an empty question, a non-empty pitch outside `hr` and `final`, or a field over its limit is
  422 on `questions`, `pitch` or `ask`. `missing`, `sources` and a version 1 prep's stories stay as written.
- `GET /interview-prep/{id}/file` prints the prep as shown, with the header of the CV it was written with (else the
  profile's) in the CV's template: the pitch, the likely questions with why they are asked, the answer and the title
  of the story that fits, a version 1 prep's stories, and the questions to ask, with Romanian headings for `ro`.

### Story bank

- `POST /stories` asks Claude (`prompts/stories-system.md`) for up to 10 STAR stories in all from the person's facts,
  beside the stories they edited, which are kept; the other stories are replaced. Each story comes from one role or
  project, every sentence passes the CV's check for that entry's bullet, and a story with any of its five parts
  (`situation`, `task`, `action`, `result`, `reflection`) left empty, a part over 1,000 characters, or a title over
  120 characters or failing the check is left out whole. `topics` are among `leadership`, `teamwork`, `conflict`, `failure`, `pressure`,
  `ownership`, `delivery`, `problem_solving`, `learning`, `communication`.
- `sources` keeps the text of each fact a story cites. When a prep is written, a story the person did not edit is
  offered only while its role or project is still in the profile and each cited fact still says the same; one that
  does not, or that holds a refused claim, is marked `rewrite` and left out until the bank is written again. Its fact
  ids are renumbered to the profile's current ones. An edited story is the person's words and is always offered.
- `PUT /stories/{id}` keeps the person's words with `edited_at` and `status: ok`; a title is 1 to 120 characters, the
  four STAR parts 1 to 1,000 and the reflection at most 1,000. A bank left `writing` by a service that stopped reads
  as `failed` after seven minutes.

### Refused claims

- "I can't defend this": `POST /refused-claims` keeps a sentence the person refuses, its spaces folded. It is sent to
  Claude as a claim never to write in every later CV, letter, story bank and prep, and the checks refuse a sentence
  with the same text, compared lowercased with spaces and punctuation folded: a CV bullet refused that way is not
  replaced by the rules' version when that version is a refused claim too. A text refused twice is kept once.
- With `interview_prep_id`, the prep must be ready; each sentence of its pitch and answers with the same text is taken
  out and the prep saved as an edit. `DELETE` takes a refusal back.

## Practice

A mock interview over one round's ready prep, drawn with [A2UI](https://a2ui.org/) v1.0
([the plan](../plans/2026-12-09-a2ui.md)): the server sends the messages that draw the screen, the web app draws them
with its own components and sends back the button taps as A2UI actions. Every message is built by code from checked
data; Claude never writes the layout.

```text
PracticeSession  { id | null, job_id, language, round, status: none | asking | thinking | feedback | failed | done,
                   reason: "" | off | no_token | login_needed | usage_limit | claude_failed, current, total, last_seq,
                   created_at | null, updated_at | null }
PracticeMessages { status, reason, last_seq, messages: [{ seq, message: A2UI message }] }
PracticeAction   { version: "1.0", action: { name: submit_answer | skip | next | retry | finish, surfaceId,
                   sourceComponentId, timestamp, context: { answer? } } }
```

- `POST` copies up to 8 questions of the round's ready prep (as the person edited it) into a new session and writes
  `createSurface` and the first question. `current` is the index of the question asked (`total` once done); `last_seq`
  is the number of the newest message. Each start is a new session; `GET` answers the newest.
- Actions, by status: `submit_answer` while `asking`; `skip` while `asking` or `failed`; `next` after `feedback`;
  `retry` after `failed`, with the answer sent before; `finish` at any time but `thinking`. Nothing is taken once
  `done`. `skip` and `next` on the last question, and `finish`, end the session with the summary.
- `submit_answer` reads `context.answer`, trimmed, 1 to 3,000 characters, and sets the session `thinking`. Claude
  (`prompts/practice-system.md`) reads the question, the answer, the profile's facts with the ad's, the job's kept
  analysis, the newest ready CV for the job, the story bank (stories marked `rewrite` or whose facts changed left out)
  and the refused claims. Code checks the feedback (`grounding.AssemblePractice`): the verdict is `strong`, `solid` or
  `gap`; `landed` and `sharpen` keep at most 3 sentences each of at most 300 characters, without a refused claim and
  without a number neither the answer nor a fact they cite holds; `stronger` keeps at most 5 sentences, each passing
  the letter's checks as a prep's answer does. Feedback with an unknown verdict or no `stronger` sentence left is asked
  for again once, then the session is `failed` with `claude_failed`. Without Claude it is `failed` with the reason.
- A session left `thinking` by a service that stopped reads as `failed` (`claude_failed`) after ten minutes, and its
  failed screen is written then.
- The page asks for the messages after the last `seq` it drew, every 1.5 seconds while the session is `thinking`.

### Practice surface

`surfaceId` is `practice-{id}` and `catalogId` `crashr.xyz:practice/v1`. Each screen is one `updateComponents` with
the whole tree from `root`; the question screen also sends `updateDataModel { path: "/answer", value: "" }`. The
server never writes under `/labels`: the web app fills `/labels/submit`, `skip`, `next`, `retry`, `finish`, `answer`
and `answerPlaceholder` with its own words. The submit button sends `context: { answer: { "@path": "/answer" } }`.

| Screen | Tree under `root` (a `Column`) | Buttons |
| --- | --- | --- |
| question | `PracticeQuestion`, `TextField` `answer` (`longText`, bound to `/answer`) | `submit` (primary), `skip`, `finish` |
| thinking | `PracticeQuestion`, a `Card` with the answer as `Text`, `PracticeStatus { state: thinking }` | none |
| failed | as thinking, `PracticeStatus { state: failed, reason }` | `retry` (primary), `skip`, `finish` |
| feedback | as thinking, `AnswerFeedback` | `next` (primary), `finish` |
| summary | `PracticeSummary` | none |

```text
PracticeQuestion { number, total, text, why, source?: ad | round }
AnswerFeedback   { verdict: strong | solid | gap, landed: [string], sharpen: [string], stronger: [string] }
PracticeStatus   { state: thinking | failed, reason? }
PracticeSummary  { items: [{ number, text, verdict: strong | solid | gap | skipped }] }
```

Buttons are a `Row` `actions` of `Button`s with ids `submit`, `skip`, `next`, `retry` and `finish`; each one's child is
a `Text` `<id>_label` bound to `/labels/<id>`, and its action is `{ event: { name, context } }` with the action names
above (`submit_answer` for `submit`). The catalog also has `Divider`; `a2ui.Validate` checks every message against it:
known components and properties only, enums, ids once, a `root`, every child sent, and no data written under `/labels`.

## Editing a tailored CV

`TailoredEdit` is `{ headline, summary, skills: [string], experience: [[string]], projects: [[string]], additional:
[string], sections?, experience_order?, projects_order?, photo?, contact?, links? }`: the person's own wording, the bullets of each role and
project in the CV's order (one list per role and project, none added or left out). `sections` orders the sections
(`summary`, `skills`, `experience`, `projects`, `education`, `certifications`, `languages`, `additional`, each at most
once; the ones left out follow in that order) and is kept as `CvDocument.sections`, which the files and the web app
follow; `experience_order` and `projects_order` list each role's or project's index once, in its new place. `photo`
turns the person's photo on or off for the CV, kept as `CvDocument.photo` (off for a new CV); a file of a CV with it on
reads the photo from the profile service (`GET /profiles/me/photo`) and puts it in the header, square, beside the name,
or leaves it out when the person has none, and answers 503 when the profile service cannot be reached. `contact`
(email, phone, place) and `links` (GitHub, LinkedIn and the like), at most 5 of 200 characters each, replace the CV's
own when sent; left out, they stay. The name and each entry's title and dates stay as written. Text is trimmed and empty entries dropped; the limits are 160
characters for the headline, 1200 for the summary, 40 skills of 60, 12 bullets of 400 per role or project and 10
additional lines of 300.

`experience_entries`, `project_entries` and `education_entries` (each `[{ cv?, profile?, bullets? }]`, at most 30)
are a section's whole list in its final order; when one is sent, even empty (the section removed), the section's
`experience` and `experience_order` (`projects` and `projects_order`) are ignored. Each entry names exactly one of `cv`,
the index of an entry in the CV, or `profile`, the id of an entry in the current profile, each at most once (422 on
that field otherwise). A CV entry keeps its title and meta; a profile entry is printed as `profile-entries` shows it,
and the profile is read only when an entry names one. Roles and projects take `bullets` with the limits above; schools
have none. `GET /cvs/{id}/profile-entries` lists the current profile's roles, projects and schools as a CV prints them,
in the profile's order, the bullets as the profile reads. The ATS check runs again on the new text, except
`responsibilities`, which rests on the facts each written sentence cited and keeps its result. Files use the edited
text. `Cv.edited_at` is when it was last edited, `null` for a CV as written.

