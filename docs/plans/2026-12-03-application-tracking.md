# Application tracking: contacts, interviews, outcomes

Design canvas: https://claude.ai/artifact/8DiZkQ1KhfLwraMz7P7QTS (board, details panel, "They contacted me", phone).

## Goal

The Applications page stops at "Applied". After that, a person can now record:

- that the employer contacted them;
- each interview, with its date, time and notes;
- how the application ended.

The page shows what comes next.

## Stages

| Status | Board column | Set by | Timestamp |
| --- | --- | --- | --- |
| `cv_ready` | CV ready | CV written (existing) | `cv_ready_at` |
| `applied` | Applied | "I applied" (existing) | `applied_at` |
| `contacted` | In talks | "They contacted me" | `contacted_at` |
| `interview` | In talks | the first interview added | `interview_at` |
| `offer` | In talks | "Got an offer" | `offer_at` |
| `closed` | Closed (hidden by default) | "Close application" + `outcome` | `closed_at` |

- `outcome`, set only with `closed`, is one of `accepted`, `declined`, `rejected`, `withdrew` or `no_reply`.
- `cv_ready` never moves a later status back. Today only `applied` is protected; the rule now covers every status after it.
- Any other change the person makes is allowed, so a mistake can be undone.
- `contacted` also stores a `channel` (`email`, `phone`, `linkedin` or `other`) and an optional note.

## Data (services/applications)

```text
services/applications/migrations/
  00103_application_tracking.sql
    applications:
      + contacted_at, interview_at, offer_at, closed_at
      + outcome, contact_channel, note
      the status CHECK gains the new statuses
  00104_interviews.sql
    interviews (customer_id, id, job_id, round, format, starts_at, minutes, place, with_whom, notes, created_at, updated_at)
      round: hr | technical | manager | final | other
      format: video | phone | onsite
      RLS policy as in 00101, and an FK to applications (customer_id, job_id) ON DELETE CASCADE
internal/models/application.go          new fields; Interview, InterviewInput
internal/services/application_service.go  Statuses, the order rule, limits
internal/data/repositories/             putApplication CASE rules; interview_repository.go
internal/routes/applications.go         the new routes
```

### Endpoints

| Method | Path | Body | Notes |
| --- | --- | --- | --- |
| PUT | `/applications/{job_id}` | `{ status, score?, score_version?, outcome?, channel?, contact_note?, at? }` | existing route; `outcome` only with `closed`, `channel` and `contact_note` only with `contacted`, `at` sets the time the status was entered |
| PUT | `/applications/{job_id}/note` | `{ note }` | the notes field in the panel, autosaved |
| GET | `/applications` | | each item also carries `interviews: [...]`, sorted by `starts_at` |
| POST | `/applications/{job_id}/interviews` | `Interview` | moves `applied`/`contacted` to `interview` |
| PUT, DELETE | `/applications/{job_id}/interviews/{id}` | `Interview` | |

- Limits: 20 interviews per application, a note of at most 4,000 characters and `place`/`with_whom` of at most 300. Over a limit the service answers 409 `too_many_entries` / 422, the existing pattern.
- `starts_at` is a timestamptz. The web app sends local time with its offset and shows it in local time.

## Web app (apps/frontend)

```text
src/features/applications/
  api/applications.schema.ts       statuses, outcome, interviewSchema, labels
  api/applicationsApi.ts           note, interview CRUD
  composables/useApplications.ts   optimistic changes for the new mutations
  composables/useTrackedJobs.ts    columns, next interview, "Up next" (the next 14 days)
  calendar.ts                      .ics for one interview and for all upcoming ones (client-side, no backend)
  pages/ApplicationsPage.vue       board: CV ready | Applied | In talks | Closed (toggle)
  components/ApplicationCard.vue   one card per column kind
  components/UpNext.vue            the interview strip
  components/ApplicationPanel.vue  USlideover: stage menu, interviews, history, notes, offer/close
  components/InterviewForm.vue     round, date/time/length, format, link or address, with, notes
  components/ContactedDialog.vue   channel, when, note, "Plan an interview now"
  messages.ts                      en + ro
src/test/applications-service.ts   the MSW mock follows the new contract
```

- History is built from the status timestamps plus the interviews; it is not a separate table.
- An `applied` card with no change for 14 days shows "Follow up or mark No reply". This is computed in the web app.
- On a phone, stage chips (the existing pattern) select the column, and Up next sits above them.
- `JobPage`, `PrepPage` and `CvPage` read the status. They show the new statuses with their labels, and "I applied" stays hidden on every status after `applied`.

## Order of work (one PR)

1. Migrations, service, repository, routes and `docs/api/applications.md`. Unit, integration and RLS tests (`TestRLS*` for `interviews`).
2. Schema, API and the MSW mock, then the board and cards.
3. Panel, interview form, contacted dialog, Up next and .ics.
4. en/ro texts, vitest, Playwright (application.spec: applied → contacted → interview → closed), and the CSP run (no inline `style`).
5. Local deploy: run `applications-migrate`, then rebuild `applications` and `frontend`.

## Out of scope

- Email or push reminders before an interview (no SMTP yet).
- Syncing with Google Calendar; the .ics download covers adding it.
- Salary or offer details as structured fields; they go in the notes.
