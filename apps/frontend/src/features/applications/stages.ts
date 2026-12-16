import { APPLICATION_STATUSES, enteredAt, type Application, type ApplicationStatus, type FollowUp, type Interview } from './api/applications.schema'

/** The board's columns, in order. */
export const COLUMNS = ['cv_ready', 'applied', 'in_talks', 'closed'] as const
export type Column = (typeof COLUMNS)[number]

/** The column an application sits in; a saved job has none. */
export function columnOf(status: ApplicationStatus): Column | null {
  if (status === 'saved') return null
  if (status === 'contacted' || status === 'interview' || status === 'offer') return 'in_talks'
  return status
}

const DAY = 24 * 60 * 60 * 1000

/** Days from applying, from a follow-up or from the last interview to the next follow-up. */
export const FOLLOW_UP_DAYS = 14

/** Follow-ups with no answer after which the card offers to mark the application as no reply. */
export const FOLLOW_UPS_BEFORE_NO_REPLY = 2

/** The follow-ups an application holds at most; the service refuses one more. */
export const MAX_FOLLOW_UPS = 10

/** How far ahead Up next looks. */
export const UP_NEXT_DAYS = 14

export const startOf = (interview: Pick<Interview, 'starts_at'>) => new Date(interview.starts_at)
const endOf = (interview: Pick<Interview, 'starts_at' | 'minutes'>) => new Date(startOf(interview).getTime() + interview.minutes * 60_000)

/** The application's next interview that has not ended yet, or null. */
export function nextInterview(application: Pick<Application, 'interviews'>, now = new Date()): Interview | null {
  return application.interviews.find(interview => endOf(interview) > now) ?? null
}

/** The interviews of every application that end after now and start within `days`, soonest first. */
export function upcoming<T extends { application: Pick<Application, 'interviews' | 'status'> }>(entries: T[], now = new Date(), days = UP_NEXT_DAYS) {
  const until = now.getTime() + days * DAY
  return entries
    .filter(entry => entry.application.status !== 'closed')
    .flatMap(entry => entry.application.interviews
      .filter(interview => endOf(interview) > now && startOf(interview).getTime() <= until)
      .map(interview => ({ entry, interview })))
    .sort((a, b) => a.interview.starts_at.localeCompare(b.interview.starts_at))
}

/** Whole days from now to the interview's day, by the calendar: 0 today, 1 tomorrow. */
export function daysUntil(at: Date, now = new Date()) {
  const day = (date: Date) => Date.UTC(date.getFullYear(), date.getMonth(), date.getDate())
  return Math.round((day(at) - day(now)) / DAY)
}

/**
 * When the next follow-up is due and how many were sent since applying or the last interview; `noReply` when it is
 * time to mark the application as no reply instead, `picked` for the person's own day.
 */
export interface Due { at: Date, sent: number, noReply: boolean, picked: boolean }

type Followed = Pick<Application, 'status' | 'applied_at' | 'interview_at' | 'interviews' | 'follow_ups' | 'remind_on'>

/**
 * The application's next follow-up: `FOLLOW_UP_DAYS` after applying, or after the last interview once none is planned,
 * and as long after each follow-up since; the person's own day in place of that. Null at a status with no reminder.
 * At `MAX_FOLLOW_UPS` it is always `noReply`, since no follow-up can be added.
 */
export function followUpDue(application: Followed, now = new Date()): Due | null {
  if (!['applied', 'contacted', 'interview', 'offer'].includes(application.status)) return null
  const full = application.follow_ups.length >= MAX_FOLLOW_UPS
  if (application.remind_on) return { at: new Date(`${application.remind_on}T00:00`), sent: 0, noReply: full, picked: true }
  let from = application.status === 'applied' ? enteredAt(application, 'applied') : null
  if (application.status === 'interview') {
    if (application.interviews.some(interview => endOf(interview) > now)) return null
    const ends = application.interviews.map(interview => endOf(interview).getTime())
    from = ends.length ? new Date(Math.max(...ends)) : enteredAt(application, 'interview')
  }
  if (!from) return null
  const start = from.getTime()
  const since = application.follow_ups.map(followUp => new Date(followUp.sent_at).getTime()).filter(at => at >= start)
  const last = Math.max(start, ...since)
  return { at: new Date(last + FOLLOW_UP_DAYS * DAY), sent: since.length, noReply: full || since.length >= FOLLOW_UPS_BEFORE_NO_REPLY, picked: false }
}

/** The follow-ups due by `days` from now, overdue ones first, of the applications that have one. */
export function followUpsAhead<T extends { application: Followed }>(entries: T[], now = new Date(), days = UP_NEXT_DAYS) {
  return entries
    .flatMap((entry) => {
      const due = followUpDue(entry.application, now)
      return due && daysUntil(due.at, now) <= days ? [{ entry, due }] : []
    })
    .sort((a, b) => a.due.at.getTime() - b.due.at.getTime())
}

/** One line of an application's history. */
export type Moment =
  | { kind: 'status', status: ApplicationStatus, at: Date }
  | { kind: 'interview', interview: Interview, at: Date }
  | { kind: 'follow_up', followUp: FollowUp, at: Date }

/** What happened to an application, newest first: the statuses it went through, its interviews and follow-ups. */
export function history(application: Application): Moment[] {
  const statuses: Moment[] = APPLICATION_STATUSES.flatMap((status) => {
    const at = enteredAt(application, status)
    return at && (status !== 'interview' || !application.interviews.length) ? [{ kind: 'status' as const, status, at }] : []
  })
  const interviews: Moment[] = application.interviews.map(interview => ({ kind: 'interview' as const, interview, at: startOf(interview) }))
  const followUps: Moment[] = application.follow_ups.map(followUp => ({ kind: 'follow_up' as const, followUp, at: new Date(followUp.sent_at) }))
  return [...statuses, ...interviews, ...followUps].sort((a, b) => b.at.getTime() - a.at.getTime())
}

/** The status a closed application goes back to: the furthest it reached before it was closed. */
export function reopenStatus(application: Pick<Application, 'contacted_at' | 'interview_at' | 'offer_at' | 'interviews'>): ApplicationStatus {
  if (application.offer_at) return 'offer'
  if (application.interview_at || application.interviews.length) return 'interview'
  return application.contacted_at ? 'contacted' : 'applied'
}
