import type { Insights } from './api/insights.schema'

export interface DayPoint { day: string, open: number | null, new: number | null }

/** Both series on one day axis, oldest first: open jobs where a snapshot exists, new postings where the service counted them. */
export function daySeries(trend: Insights['trend'], postings: Insights['postings']): DayPoint[] {
  const open = new Map(trend.map(point => [point.day, point.open]))
  const posted = new Map(postings.map(point => [point.day, point.new]))
  return [...new Set([...posted.keys(), ...open.keys()])].sort().map(day => ({ day, open: open.get(day) ?? null, new: posted.get(day) ?? null }))
}

/** Up to `count` evenly spread indices of `length` points, the first and the last included. */
export function tickIndices(length: number, count: number): number[] {
  if (length <= 0) return []
  if (length === 1 || count <= 1) return [length - 1]
  const steps = Math.min(count, length)
  return [...new Set(Array.from({ length: steps }, (_, index) => Math.round((index * (length - 1)) / (steps - 1))))]
}

export type Grouping = 'day' | 'week'

const pad = (n: number) => String(n).padStart(2, '0')

/** The Monday of a `YYYY-MM-DD` day's week, as `YYYY-MM-DD`. */
export function weekStart(day: string): string {
  const [year, month, date] = day.slice(0, 10).split('-').map(Number)
  const at = new Date(Date.UTC(year!, month! - 1, date!))
  at.setUTCDate(at.getUTCDate() - ((at.getUTCDay() + 6) % 7))
  return `${at.getUTCFullYear()}-${pad(at.getUTCMonth() + 1)}-${pad(at.getUTCDate())}`
}

/** The day series, or one point a week (from its Monday): the week's new postings summed, its last open count. */
export function bucketSeries(trend: Insights['trend'], postings: Insights['postings'], grouping: Grouping): DayPoint[] {
  const days = daySeries(trend, postings)
  if (grouping === 'day') return days
  const weeks = new Map<string, DayPoint>()
  for (const point of days) {
    const key = weekStart(point.day)
    const week = weeks.get(key) ?? { day: key, open: null, new: null }
    if (point.open !== null) week.open = point.open
    if (point.new !== null) week.new = (week.new ?? 0) + point.new
    weeks.set(key, week)
  }
  return [...weeks.values()]
}

/** Clean axis values from 0 to a round top at or above `high`: 0, half and the top (1, 2, 2.5 or 5 times a power of ten). */
export function niceTicks(high: number): number[] {
  const target = Math.max(1, high)
  const power = 10 ** Math.floor(Math.log10(target))
  const top = [1, 2, 2.5, 5, 10].map(step => step * power).find(value => value >= target)!
  const half = top / 2
  return Number.isInteger(half) ? [0, half, top] : [0, top]
}
