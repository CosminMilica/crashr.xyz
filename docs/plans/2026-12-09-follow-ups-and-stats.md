# Plan: follow-ups and application stats

Status: built, 2026-12-09.

Statuses, their dates, interviews and outcomes already exist
([application tracking](2026-12-03-application-tracking.md)). This adds two things:

- **Follow-up tracker.** When to follow up on each application, 7 days after applying by default, and a record of the
  follow-ups sent.
- **Stats page.** The funnel from saved to offer, how long answers take, how applications ended, and which kinds of
  application got answers.

There is no Claude in either. Every number is a count of the person's own applications.

## Today

| Piece | Where | What this plan does with it |
| --- | --- | --- |
| Status dates, interviews, outcome, `fit` and `score` at save | `services/applications`, `Application` | the input of every count |
| "No reply for 14 days. Follow up, or mark it as no reply." | `stages.ts` `quiet`, `QUIET_DAYS`, `ApplicationCard` | replaced by the follow-up cadence below |
| The follow-up message | the CV's letter, `follow_up` tab in `LetterCard` | the card links to it; no new text is written |
| Up next | `UpNext.vue`, interviews in the next 14 days | also lists the follow-ups due |
| Bars | `insights/components/ShareBar.vue`, `StackBar.vue` | reused on the stats page |
| History | `stages.ts` `history`, from the status dates and interviews | gains the follow-ups |

## Follow-ups

When one is due is computed in the web app (`stages.ts` `followUpDue`), the way `quiet` is today:

| Status | Due |
| --- | --- |
| `applied` | 7 days after `applied_at`, then 7 days after each follow-up. Once 7 days have passed after the second follow-up with no answer, the card offers "Mark as no reply" in place of a third |
| `interview` | 7 days after the last interview ends, once no other interview is planned; the same two-follow-up cadence, counted from that interview |
| `contacted`, `offer` | no reminder: the conversation is under way |
| `saved`, `cv_ready`, `closed` | never |

- `remind_on`, a date the person picks ("Remind me on…"), takes the place of the computed date for any status from
  `applied` to `offer`. Clearing it brings the cadence back. Recording a follow-up or closing the application clears it.
- **Card:** "Follow up today", or "Follow-up due 3 days ago", in place of the 14-day block. It has three actions:
  - "I followed up";
  - "Open the message", which goes to the CV's follow-up tab and is shown when the job has a ready CV;
  - "Mark as no reply", as today.
- **Up next:** the follow-ups due within its 14 days, overdue ones first, before the interviews.
- **Panel:** a Follow-ups section with:
  - the ones sent;
  - "I followed up", asking when (today by default), how (email, LinkedIn, phone, other) and an optional note;
  - "Remind me on".

  History shows each follow-up.

## Data (services/applications)

```text
migrations/00106_follow_ups.sql
  follow_ups (customer_id, id, job_id, sent_at, channel, note, created_at)
    channel: email | linkedin | phone | other
    FK (customer_id, job_id) → applications ON DELETE CASCADE; RLS as in 00104
  applications + remind_on DATE
```

| Method | Path | Body | Response |
| --- | --- | --- | --- |
| POST | `/api/v1/applications/{job_id}/follow-ups` | `{ channel, sent_at?, note? }` | 201 `FollowUp`; 404 no application; 409 `not_sent` at `saved`, `cv_ready` or `closed`; 409 `too_many_entries` past 10; 422 bad field |
| DELETE | `/api/v1/applications/{job_id}/follow-ups/{id}` | | 204; 404 |
| PUT | `/api/v1/applications/{job_id}/remind` | `{ remind_on: "YYYY-MM-DD" \| null }` | 200 `Application`; 404; 409 `not_sent` as above; 422 a day before yesterday or more than 366 days ahead, in UTC, which leaves room for every time zone |

```text
Application gains  remind_on | null, follow_ups: [FollowUp] (sorted by sent_at)
FollowUp           { id, job_id, sent_at, channel, note | null, created_at }
```

- `sent_at` is in the same range as `at`, from 2000-01-01 to a day from now. `note` is at most 1,000 characters.
- A follow-up never changes the status. It moves `updated_at` and clears `remind_on`, and so does entering `closed`.

## Stats

The page is `/applications/stats`, linked from the Applications page header, so the menu stays as it is. It is
computed in the web app (`applications/stats.ts`, pure functions) from three things:

- every application, including those whose job is gone;
- the skips;
- the jobs, for the groups.

The period is the last 30 days, the last 90 days, or all time (the default). An application counts in it by the day it
was sent, or, if it was never sent, by the day it was saved.

| Section | What | Rule |
| --- | --- | --- |
| Funnel | Saved, CV ready, Applied, Answered, Interview, Offer, Accepted: each a count, and from Answered on a share of Applied; the skipped jobs under it, for all time only, as a skip has no date | a stage counts every application that entered it or a later one. Answered is `contacted`, `interview` or `offer`, or closed as `rejected`, `declined` or `accepted` |
| Time to an answer | median days from applying to the first answer, and to the first interview | only applications with both dates, shown with how many; under 3 says "Too few to tell" |
| How they ended | closed applications by outcome. Rejections are split into before an interview and after one; no-replies into followed up or not | counts |
| What got answers | the answer rate and the interview rate by fit at save (under 3, 3–4, 4–5), level, work mode, tailored CV or not (`cv_ready_at` before `applied_at`), and followed up or not | a group with under 5 applications says "Too few to tell" instead of a rate. Each rate is shown as "3 of 8", never as a percentage alone. The page never says why; a line under the section says these are counts of the person's own applications, not causes |

The charts follow the dataviz skill. They are single-series horizontal bars from the app's tokens, with labels in text
tokens and the numbers written out, so the page reads without the bars. Applications whose job is gone count in the
funnel, the times and the endings. In the groups they are left out, and a line says how many were.

## Web app (apps/frontend)

```text
src/features/applications/
  api/applications.schema.ts        followUpSchema, remind_on, follow_ups, CHANNELS
  api/applicationsApi.ts            addFollowUp, deleteFollowUp, remind
  composables/useApplications.ts    optimistic mutations for the three
  stages.ts                         followUpDue (replaces quiet), history with follow-ups, upcoming with follow-ups
  stats.ts                          funnel, times, endings, groups
  components/ApplicationCard.vue    the follow-up block
  components/FollowUpDialog.vue     when, how, note
  components/CountBar.vue          one bar in SVG (the CSP refuses inline styles)
  components/ApplicationPanel.vue   Follow-ups section, Remind me on
  components/UpNext.vue             follow-up cards
  pages/StatsPage.vue               the four sections, period filter
  messages.ts                       en + ro
src/features/cv/pages/CvPage.vue    ?letter=follow_up opens the letter on its follow-up tab
src/app/router/index.ts             crashr-stats at applications/stats
src/test/applications-service.ts    the MSW mock follows the new contract
```

## Done when

| Check | Test |
| --- | --- |
| Cadence | unit: each row of the table above, `remind_on` overriding it, a follow-up and closing clearing it, "Mark as no reply" after the second follow-up |
| Contract | Go unit and integration: the three routes, 404/409/422, the cascade on delete, `TestRLS*` for `follow_ups`, rollback to 105 |
| Stats | unit: every section on a fixed set of applications with known counts, the "Too few to tell" thresholds, the period, a job that is gone |
| Pages | vitest: card block, dialog, panel, Up next, stats page in EN and RO |
| Flow | Playwright in EN and RO: an application 8 days old shows the follow-up, it is recorded, it shows in history, and the stats page counts it |
| Gates | the README gates, coverage of changed lines above 80%, docs/api/applications.md, the README Status table |

## Decisions

| Question | Proposal |
| --- | --- |
| Reminders by email or push | no: in the app only, as the tracking plan said (no SMTP yet) |
| The default | 7 days, two follow-ups, then "Mark as no reply"; it replaces the 14-day block. It is a fixed rule with a date per application, not a setting |
| `contacted` and `offer` | no automatic reminder; "Remind me on" works there |
| Where stats are computed | in the web app, like the history: no endpoint and no new table |
| Small numbers | rates need 5 applications in the group, medians 3; below that, "Too few to tell" |
| The message | the CV letter's follow-up text, already checked against the profile; nothing new is written |
| Menu | the stats page sits under Applications |
