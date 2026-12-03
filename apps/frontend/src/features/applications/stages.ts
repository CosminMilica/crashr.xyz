import { APPLICATION_STATUSES, enteredAt, type Application, type ApplicationStatus, type Interview } from './api/applications.schema'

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

/** How long after applying with no answer the card asks whether to follow up. */
export const QUIET_DAYS = 14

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

/** Whether an application has waited `QUIET_DAYS` or more since it was sent, with no answer recorded. */
export function quiet(application: Pick<Application, 'status' | 'applied_at'>, now = new Date()) {
  const applied = enteredAt(application, 'applied')
  return application.status === 'applied' && applied !== null && now.getTime() - applied.getTime() >= QUIET_DAYS * DAY
}

/** One line of an application's history. */
export type Moment =
  | { kind: 'status', status: ApplicationStatus, at: Date }
  | { kind: 'interview', interview: Interview, at: Date }

/** What happened to an application, newest first: the statuses it went through and its interviews. */
export function history(application: Application): Moment[] {
  const statuses: Moment[] = APPLICATION_STATUSES.flatMap((status) => {
    const at = enteredAt(application, status)
    return at && (status !== 'interview' || !application.interviews.length) ? [{ kind: 'status' as const, status, at }] : []
  })
  const interviews: Moment[] = application.interviews.map(interview => ({ kind: 'interview' as const, interview, at: startOf(interview) }))
  return [...statuses, ...interviews].sort((a, b) => b.at.getTime() - a.at.getTime())
}
