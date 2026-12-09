# Plan: adding many job links at once

Status: built, 2026-12-09.

The person pastes a list of job links, or any text with links in it. crashr reads them in the background, one row per
link with its progress, and either the job it added, how well it fits, or why it could not be read. The person saves or
skips each job, as on Find jobs. Reading pages and calling Claude are bounded per person, so a long list cannot run up
cost.

## Today

| Piece | Where | What the batch does with it |
| --- | --- | --- |
| Reading a link | jobs `POST /jobs/read`: board APIs, JSON-LD, page text, then the rules; no Claude; failures `login_required`, `no_job_data`, `fetch_failed`, `too_large`, `blocked_address` | the same reader, per link, server side |
| Adding a job | jobs `POST /jobs` from the checked draft; the web app then saves it and asks for Claude's analysis | the batch adds the draft as read; the person saves it from the list |
| Fit | the web app's `scoreJob`, from the requirements and the profile | shown on each added job |
| Claude's analysis | cv `POST /jobs/{job_id}/analysis`: one background run per request, no limit | gets a per-person queue and a daily cap, for every caller |
| Imported jobs | analysed when the person saves them (`analyzeImported`) | batch jobs are analysed the same way, on save |

## How a batch runs

```text
paste → POST /jobs/batch {urls} → rows queued
worker (jobs service): per person 2 links at a time, 4 in the whole service
  link → read → JobInput valid?  ─ yes → same link already visible to the person? → exists (that job)
                                 │                                                 → added  (new job, added_by_me)
                                 └ no  → failed (reason)
web app polls every 2 s while running: progress, rows, fit of each added job
Save on a row → application saved with its score and fit → POST /jobs/{id}/analysis (queued, capped)
```

- At most 50 links a batch, and one batch running per person. Lines that are not `http`/`https` links are dropped
  before sending, and the same link twice counts once.
- A failed row offers "Paste the ad", which opens Add a job on the text tab with the link filled in. `login_required`
  says the site needs a login (LinkedIn): the bookmarklet or pasting the text works there.
- The batch is kept until the person starts another one or clears it. A restart puts the rows that were being read
  back in the queue.

## Claude, bounded

Reading costs no Claude. Claude reads a batch job only when the person saves it, as for imported jobs. Every analysis
request, from any page, goes through one queue in the cv service:

| Limit | Value | Past it |
| --- | --- | --- |
| Analyses running for one person | 1 at a time, the others wait in order | — |
| Analyses running in the cv service | 2 at a time | — |
| Analyses asked for by one person in 24 hours | 30 | `POST /jobs/{id}/analysis` answers `{ status: "limited", until }`; the job keeps the rules' requirements, and Claude reads it when the person prepares a CV for it |

The 24-hour count is kept in `analysis_requests` (cv), so a restart does not reset it. CV writing, questions, the
letter and the interview prep are not counted: the person asks for each one.

## Data

```text
services/jobs/migrations/00118_link_batches.sql
  link_batches (customer_id, subject, id, created_at, finished_at)
  batch_links  (customer_id, batch_id, position, url, status, reason, job_id, updated_at)
    status: queued | reading | added | exists | failed
    FK (customer_id, batch_id) → link_batches ON DELETE CASCADE; RLS on both, as 00107
  link_batches_recover(): the restart's only query across people, as jobs_unchecked (00115)
services/cv/migrations/00110_analysis_requests.sql
  analysis_requests (customer_id, job_id, requested_at); RLS as 00105
```

| Method | Path | Body | Response |
| --- | --- | --- | --- |
| POST | `/api/v1/jobs/batch` (jobs) | `{ urls: [string] }` | 202 `Batch`; 409 `batch_running`; 422 `urls` empty, over 50, or a link that is not `http`/`https` (`context.index`) |
| GET | `/api/v1/jobs/batch` (jobs) | | 200 `Batch`; 404 when there is none |
| DELETE | `/api/v1/jobs/batch` (jobs) | | 204: clears the batch; a running one stops after the links being read |
| POST | `/api/v1/jobs/{job_id}/analysis` (cv) | | 202 `{ status: pending \| unavailable \| limited, until? }` |

```text
Batch     { id, status: running | done, created_at, finished_at | null,
            counts: { queued, reading, added, exists, failed }, links: [BatchLink] }
BatchLink { position, url, status, reason | null, job_id | null }
```

## Web app

```text
src/features/jobs/
  pages/AddJobPage.vue          a third tab, "Several links": textarea, "N links found", Read them
  components/LinkBatch.vue      progress bar and count, one row per link: status, title · company, fit, Save, Skip,
                                Open, or the reason and "Paste the ad"; Clear
  composables/useLinkBatch.ts   query (polls while running), start, clear
  api/jobsApi.ts, jobs.schema   batch calls and shapes
  messages.ts                   en + ro
src/features/cv/api/cvApi.ts    analyze() reads `limited`
src/test/jobs-service.ts        the MSW mock reads links from the seed
```

## Done when

| Check | Test |
| --- | --- |
| Batch | Go unit: link parsing and limits, each status, duplicates, a failure per reason, the per-person and service-wide concurrency (fake reader), the restart putting `reading` rows back |
| Data | integration: repository, `TestRLS*` for both tables, rollback to 117; cv: `analysis_requests` RLS, rollback to 109 |
| Claude | cv unit: one analysis at a time per person, two in the service, the 30th and the 31st request, `limited` with `until`; nothing calls real Claude |
| Pages | vitest: pasting text with links, progress, each row state, Save and Skip, Paste the ad, Clear, EN and RO |
| Flow | Playwright in EN and RO: five links (added, one already in crashr, one behind a login, one unreadable), progress to done, one saved |
| Gates | the README gates, coverage of changed lines above 80%, docs/api/jobs.md and cv.md, the README Status table |

## Decisions

| Question | Proposal |
| --- | --- |
| Where the batch runs | in the jobs service, which already reads links; the page can be closed |
| When Claude reads a batch job | when the person saves it, not when it is added |
| Limits | 50 links, 1 batch at a time; reading 2 links per person and 4 in all; Claude 1 analysis per person and 2 in all, 30 a day per person |
| A link already in crashr | not added twice: the row points to the job that exists |
| Review before adding | none per link: the draft is added as read, and the person checks it on the job page; a draft that fails `JobInput` is a failed row |
| How long a batch is kept | until the next batch or Clear |
