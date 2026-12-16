import { t } from '@/features/common/i18n'
import { shortDate, type Application } from '@/features/applications/api/applications.schema'
import { history, type Moment } from '@/features/applications/stages'
import type { Job } from '@/features/jobs/api/jobs.schema'

/** How many weeks each period of the activity grid shows. */
export const ACTIVITY_WEEKS = { '3m': 13, '6m': 26, '1y': 52 } as const
export type ActivityPeriod = keyof typeof ACTIVITY_WEEKS

/** One thing that happened to one of the person's applications. */
export interface Happening<T> { entry: T, moment: Moment }

/** Everything that happened to the entries' applications up to `now`, newest first. */
export function happenings<T extends { application: Application }>(entries: T[], now: Date): Happening<T>[] {
  return entries
    .flatMap(entry => history(entry.application).filter(moment => moment.at <= now).map(moment => ({ entry, moment })))
    .sort((a, b) => b.moment.at.getTime() - a.moment.at.getTime())
}

/** How a step of the history is coloured, from least to most telling. */
export const TONES = ['saved', 'cv', 'sent', 'answered', 'closed', 'interview', 'offer'] as const
export type Tone = (typeof TONES)[number]

/** One line of the person's history, as the history list and the grid's tooltips show it. */
export interface HistoryRow {
  key: string
  kind: 'applications' | 'interviews'
  tone: Tone
  icon: string
  title: string
  job: string
  company: string
  role: string
  jobId: string
  date: string
  at: Date
}

const STATUS_TONES = { saved: 'saved', cv_ready: 'cv', applied: 'sent', contacted: 'answered', interview: 'interview', offer: 'offer', closed: 'closed' } as const

const ICONS = {
  saved: 'i-lucide-bookmark',
  cv_ready: 'i-lucide-file-text',
  applied: 'i-lucide-send',
  contacted: 'i-lucide-message-circle',
  interview: 'i-lucide-calendar',
  offer: 'i-lucide-party-popper',
  closed: 'i-lucide-circle-check',
}

/** A happening as one line of history: what happened and to which job. */
export function historyRow({ entry, moment }: Happening<{ job: Pick<Job, 'id' | 'title' | 'company'>, application: Application }>): HistoryRow {
  const { job, application } = entry
  const words = t.value.applications
  const base = { at: moment.at, jobId: job.id, job: `${job.title} · ${job.company}`, company: job.company, role: job.title, date: shortDate(moment.at) }
  if (moment.kind === 'interview') {
    return { ...base, key: `i-${moment.interview.id}`, kind: 'interviews', tone: 'interview', icon: ICONS.interview, title: words.panel.historyInterview(words.roundTitles[moment.interview.round], words.formats[moment.interview.format]) }
  }
  if (moment.kind === 'follow_up') {
    return { ...base, key: `f-${moment.followUp.id}`, kind: 'applications', tone: 'sent', icon: 'i-lucide-reply', title: words.panel.historyFollowUp(words.channels[moment.followUp.channel]) }
  }
  const outcome = moment.status === 'closed' && application.outcome ? ` · ${words.outcomes[application.outcome]}` : ''
  const tone = moment.status === 'closed' && application.outcome === 'accepted' ? 'offer' : STATUS_TONES[moment.status]
  return { ...base, key: `s-${job.id}-${moment.status}`, kind: 'applications', tone, icon: ICONS[moment.status], title: `${words.status[moment.status]}${outcome}` }
}

/** One day of the grid: how much happened, as a level from 0 to 3, and whether it had an interview. */
export interface Day { date: Date, count: number, level: 0 | 1 | 2 | 3, interview: boolean }

/** The same key for every moment of one local day. */
export const dayKey = (date: Date) => `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`
const levelOf = (count: number): Day['level'] => (count === 0 ? 0 : count === 1 ? 1 : count <= 3 ? 2 : 3)

/** The last `weeks` weeks as columns from Monday to Sunday, this week last; the days after today are left out. */
export function activityWeeks(rows: Pick<HistoryRow, 'kind' | 'at'>[], weeks: number, now: Date): Day[][] {
  const days = new Map<string, { count: number, interview: boolean }>()
  for (const row of rows) {
    const day = days.get(dayKey(row.at)) ?? { count: 0, interview: false }
    day.count += 1
    day.interview ||= row.kind === 'interviews'
    days.set(dayKey(row.at), day)
  }
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const first = new Date(today)
  first.setDate(today.getDate() - ((today.getDay() + 6) % 7) - 7 * (weeks - 1))
  return Array.from({ length: weeks }, (_, week) => Array.from({ length: 7 }, (_, weekday) =>
    new Date(first.getFullYear(), first.getMonth(), first.getDate() + 7 * week + weekday))
    .filter(date => date <= today)
    .map((date) => {
      const day = days.get(dayKey(date))
      return { date, count: day?.count ?? 0, level: levelOf(day?.count ?? 0), interview: day?.interview ?? false }
    }))
}

/** The most days in a row with something done. */
export function longestRun(days: Pick<Day, 'count'>[]): number {
  let best = 0
  let run = 0
  for (const day of days) {
    run = day.count ? run + 1 : 0
    best = Math.max(best, run)
  }
  return best
}

/** One day of the history: its jobs, each with that day's steps oldest first, and the day's most telling tone. */
export interface HistoryDay { key: string, date: Date, tone: Tone, count: number, jobs: { jobId: string, company: string, role: string, steps: HistoryRow[] }[] }

/** The rows, newest first, as days newest first; in a day the job moved last comes first. */
export function historyDays(rows: HistoryRow[]): HistoryDay[] {
  const days: HistoryDay[] = []
  for (const row of rows) {
    let day = days.at(-1)
    if (!day || day.key !== dayKey(row.at)) {
      day = { key: dayKey(row.at), date: row.at, tone: row.tone, count: 0, jobs: [] }
      days.push(day)
    }
    day.count += 1
    if (TONES.indexOf(row.tone) > TONES.indexOf(day.tone)) day.tone = row.tone
    const job = day.jobs.find(item => item.jobId === row.jobId)
    if (job) job.steps.unshift(row)
    else day.jobs.push({ jobId: row.jobId, company: row.company, role: row.role, steps: [row] })
  }
  return days
}
