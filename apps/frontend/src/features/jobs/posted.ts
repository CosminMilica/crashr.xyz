import type { JobCard } from './api/jobs.schema'

export const POSTED_WINDOWS = ['any', 'day', 'week', 'two-weeks', 'month', 'custom'] as const
export type PostedWindow = (typeof POSTED_WINDOWS)[number]

/** When the jobs were posted: a window back from now, or custom days (`YYYY-MM-DD`, either may be empty). */
export interface PostedFilter { window: PostedWindow, from: string, to: string }

const DAYS: Partial<Record<PostedWindow, number>> = { 'day': 1, 'week': 7, 'two-weeks': 14, 'month': 30 }
const DAY_MS = 86_400_000

/** A `YYYY-MM-DD` day's first or last millisecond in local time; null for an empty or unreadable day. */
function localDay(day: string, end: boolean): number | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day)
  if (!match) return null
  const [, year, month, date] = match.map(Number) as [number, number, number, number]
  return end ? new Date(year, month - 1, date, 23, 59, 59, 999).getTime() : new Date(year, month - 1, date).getTime()
}

/** Whether custom days are in order; an empty one always is. */
export const validRange = (from: string, to: string) => !from || !to || from <= to

/** When a job was posted: its board's date, else when crashr first saw it; null without either. */
export function postedTime(job: Pick<JobCard, 'posted_at' | 'created_at'>): number | null {
  const time = Date.parse(job.posted_at || job.created_at)
  return Number.isNaN(time) ? null : time
}

/**
 * The jobs posted in the window. 'any' keeps every job; any other window drops the jobs without a date. Custom
 * days in the wrong order filter nothing until they are fixed, so the person sees their error, not an empty list.
 */
export function byPosted<T extends Pick<JobCard, 'posted_at' | 'created_at'>>(jobs: T[], filter: PostedFilter, now: Date): T[] {
  if (filter.window === 'any') return jobs
  if (filter.window === 'custom' && !validRange(filter.from, filter.to)) return jobs
  const days = DAYS[filter.window]
  const from = days ? now.getTime() - days * DAY_MS : localDay(filter.from, false)
  const to = days ? null : localDay(filter.to, true)
  return jobs.filter((job) => {
    const time = postedTime(job)
    return time !== null && (from === null || time >= from) && (to === null || time <= to)
  })
}
