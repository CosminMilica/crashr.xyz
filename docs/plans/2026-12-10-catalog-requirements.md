# Plan: requirements for catalog jobs whose ad the rules could not read

Status: built, 2026-12-10, branch `feat/read-requirements`.

Since #108 a job with no requirements read is not scored. 281 open catalog jobs are in that state. Most have an ad
(Avature, Workday, posturi.gov.ro and others, 600–2,300 characters), written as prose without the headings the rules
look for. ANOFM listings carry about 100 characters (a title and an employer): nothing to read, so they stay not
scored.

## What changes

| Today | After |
| --- | --- |
| Claude reads an ad only when a person asks for a job's analysis (capped at 30 a day per person) | A background reader in the cv service also reads catalog jobs with an ad and no requirements, a few at a time |
| An analysis's requirements are taken as Claude wrote them | Each requirement carries a quote from the ad; code keeps it only when the quote is in the ad's text |
| A catalog job with an unreadable ad stays at "—" | Its requirements come from the analysis (shared by everyone, as today), so it gets a fit |

## Decisions

| Question | Decision |
| --- | --- |
| Which jobs | open catalog and imported jobs (no owner), requirements from the rules, none read, ad text of at least 300 characters, not tried in the last 7 days |
| How many | at most `CATALOG_READS_PER_DAY` (default 40) a day across the app, one at a time, only when Claude is available and no person's analysis is waiting. The 200 jobs waiting today take about 5 days |
| Order | newest first |
| A failed or empty reading | the job is marked tried and waits 7 days; it stays not scored |
| Who keeps what | the jobs service keeps `read_tried_at` on the job and lists the candidates; the cv service reads and writes back as today |
| Quotes | every analysis, not only the catalog's: a requirement without a quote found in the ad (folded, whitespace collapsed) is dropped; an analysis left with none sets no requirements. Kept analyses are not read again |

## Contract

| Side | What |
| --- | --- |
| jobs | migration: `jobs.read_tried_at timestamptz` |
| jobs | `GET /api/v1/jobs/unread?limit=N` (the cv service only, as `PUT /jobs/{id}/requirements`): the candidates above, newest first, as jobs |
| jobs | `PUT /api/v1/jobs/{id}/read-tried` (the cv service only): sets `read_tried_at = now()` |
| cv | `analyze.schema.json`: each requirement gains `quote`; `ParseAnalysis` keeps a requirement only when its quote is in the job's ad text (about, responsibilities, qualifications and the other ad fields) |
| cv | a catalog reader in the worker: every 15 minutes, while under the day's cap and Claude is available and idle, takes the next candidate, analyzes it (`Writer.Analyze`), marks it tried. The day's count survives restarts |

## Done when

| Check | Test |
| --- | --- |
| Quotes | Go unit: a requirement with a quote not in the ad is dropped; none left sets no requirements |
| Reader | Go unit with fakes: the cap, idle-only, marks tried on failure, newest first |
| jobs | integration: the candidates query (owner, open, rules, empty, length, 7 days), `read_tried_at`, the service-only routes |
| Gates | the README gates; tests use the fake CLI |

## As built

| Point | Built |
| --- | --- |
| Ad text | jobs: about, responsibilities and qualifications for the 300-character floor; cv checks quotes against every ad field the job carries |
| Matching a quote | folded (no diacritics, lower case, words joined by one space), at least 2 characters, found as whole words |
| Kept analyses | version 1 analyses are used as they are; new ones are version 2 and checked |
| A changed ad | clears `read_tried_at`, so it is read again |
| Start | the reader waits a minute after start, then reads until the cap, one at a time, then every 15 minutes |
| Relabelling (from #108) | now at the start of each import run, so a rule fix reaches stored jobs at deploy instead of after every board |

