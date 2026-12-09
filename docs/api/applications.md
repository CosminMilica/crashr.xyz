# Applications API

Service: `services/applications` (Go). The browser calls `/api/applications/v1/...`; Traefik and the Vite proxy
rewrite it to `/api/v1/...` on the service. JSON is `snake_case`. Errors use the service's existing error envelope,
with `context.field` on validation errors. Every request is signed in through the gatekeeper (Keycloak); a person is a tenant, and row-level security keeps each tenant's rows from every other.

The service tracks what a person does with each job, from saving it to how the application ended, with its
interviews and a note, the jobs they skipped, and the jobs they kept anyway although their fit was under their bar.
It stores only the job's id; the job itself lives in the jobs service (`docs/api/jobs.md`), and the web app joins the
two.

## Endpoints

| Method | Path (service side) | Body | Response |
| --- | --- | --- | --- |
| GET | `/api/v1/applications` | | 200 `{ items: [Application] }`, most recently changed first |
| PUT | `/api/v1/applications/{job_id}` | `{ status, score?, score_version?, fit?, outcome?, channel?, contact_note?, at? }` | 200 `Application`: creates or updates |
| DELETE | `/api/v1/applications/{job_id}` | | 204; 404 when there is none; its interviews go with it |
| PUT | `/api/v1/applications/{job_id}/note` | `{ note }` | 200 `Application`; 404 when there is none |
| POST | `/api/v1/applications/{job_id}/interviews` | `InterviewInput` | 201 `Interview`; 404 when there is no application; 409 past 20 |
| PUT | `/api/v1/applications/{job_id}/interviews/{id}` | `InterviewInput` | 200 `Interview`: replaces every field; 404 when there is none |
| DELETE | `/api/v1/applications/{job_id}/interviews/{id}` | | 204; 404 when there is none |
| GET | `/api/v1/skips` | | 200 `{ job_ids: [string] }`, most recently skipped first |
| PUT | `/api/v1/skips/{job_id}` | none, or `{ score, score_version, fit? }` | 204; skipping twice is fine |
| DELETE | `/api/v1/skips/{job_id}` | | 204, also when it was not skipped |
| DELETE | `/api/v1/skips` | | 204: brings back every skipped job |
| GET | `/api/v1/fit-overrides` | | 200 `{ items: [FitOverride] }`, most recently kept first |
| PUT | `/api/v1/fit-overrides/{job_id}` | `{ fit, score_version }` | 200 `FitOverride`; keeping again replaces `fit` and `score_version` and moves `kept_at` |
| DELETE | `/api/v1/fit-overrides/{job_id}` | | 204, also when it was not kept |

`{job_id}` and `{id}` must be UUIDs (422 with `context.field: "job_id"` or `"id"` otherwise). The service does not check that the job
exists. Every row belongs to the caller; another person's rows are never visible or changed.

## Shape

```text
Application { job_id, status, saved_at, cv_ready_at, applied_at, contacted_at, interview_at, offer_at, closed_at,
              outcome, contact_channel, contact_note, note, created_at, updated_at, score, score_version, fit,
              interviews: [Interview] }
Interview { id, job_id, round, format, starts_at, minutes, place, with_whom, notes, created_at, updated_at }
InterviewInput { round, format, starts_at, minutes, place?, with_whom?, notes? }
FitOverride { job_id, fit, score_version, kept_at }
```

| Field | Rule |
| --- | --- |
| `status` | one of `saved`, `cv_ready`, `applied`, `contacted`, `interview`, `offer`, `closed`, in flow order (422 otherwise) |
| `saved_at` ... `closed_at` | when the application last entered that status; `null` if it never did |
| `outcome` | how a closed application ended: `accepted`, `declined`, `rejected`, `withdrew` or `no_reply`; required with `closed` and refused with any other status (422); `null` unless closed |
| `channel` (sent) / `contact_channel` | how the employer made contact: `email`, `phone`, `linkedin` or `other`; optional, sent only with `contacted` (422 otherwise) |
| `contact_note` | optional, sent only with `contacted` (422 otherwise); at most 1,000 characters |
| `at` | optional RFC 3339 time for the timestamp of the status entered ("they contacted me yesterday"); from 2000-01-01 to a day from now (422 otherwise) |
| `note` | the person's own note, at most 4,000 characters |
| `score`, `score_version` | the match score the person saw when they saved the job (0 to 100) and the version of the formula that gave it (`SCORE_VERSION` in `apps/frontend/src/features/jobs/match.ts`, 1 or more); both or neither (422 on `score` or `score_version` otherwise); `null` when none was sent |
| `fit` (decision) | the fit score shown beside the score (`docs/plans/2026-12-09-fit-score.md`): a number from 1.0 to 5.0 with at most one decimal, sent only with `score` and `score_version` (422 on `fit` otherwise); `null` when none was sent |
| `fit`, `score_version` (`FitOverride`) | both required: the fit the job had when the person kept it anyway (1.0 to 5.0, at most one decimal) and the version of the formula that gave it (1 or more); 422 on the field otherwise |
| `kept_at` | when the job was last kept anyway |
| `interviews` | always a list, sorted by `starts_at`, then `id` |
| `round` | `hr`, `technical`, `manager`, `final` or `other` |
| `format` | `video`, `phone` or `onsite` |
| `starts_at` | required RFC 3339 time with its offset, year 2000 to 2100 |
| `minutes` | 5 to 600 |
| `place`, `with_whom` | optional, at most 300 characters; `place` is an address or a meeting link |
| `notes` | optional, at most 4,000 characters |

Text fields are trimmed and an empty one is `null`; lengths count characters, not bytes. A refused field is 422 with
its name in `context.field`.

## Status rules

- A new application takes the status sent, and that status's timestamp is `at`, or now.
- Setting `cv_ready` on an application at `applied` or later keeps its status (a new CV for a job you already applied
  to) and sets `cv_ready_at`.
- Any other change is allowed, so a mistake can be undone. Entering a status the application is not already in sets
  that status's timestamp to `at`, or now; sending the status it is already in keeps it, and `at` is ignored. Every
  other timestamp is kept.
- `closed` stores the `outcome`; sending `closed` again replaces it, and leaving `closed` clears it.
- `contacted` replaces `contact_channel` and `contact_note` (`null` when not sent); later statuses keep them.
- POST of an interview moves an application at `saved`, `cv_ready`, `applied` or `contacted` to `interview` and sets
  `interview_at`; `interview`, `offer` and `closed` stay. Deleting an interview does not move the status back.
- An application holds at most 20 interviews: one more is 409 `CONSTRAINT_VIOLATION` with
  `context: { reason: "too_many_entries", limit: 20 }`.
- The note changes nothing but `note` and `updated_at`.
- `updated_at` moves on every PUT of the application or its note and every POST of an interview, so the list order
  follows the latest change.
- DELETE removes the application, its timestamps and interviews; saving the job again starts over.
- A score is kept only with `saved`: a later status keeps the score of the save, and saving again with a score
  replaces it. A skip keeps its score the same way; skipping again without one keeps the earlier score.
- `fit` goes with the score: it is taken and kept exactly when the score is, so saving or skipping again with a score
  and no `fit` leaves `fit` `null`.
- A fit override is independent of applications and skips: saving, skipping or deleting the job leaves it, and
  deleting the override changes nothing else.
