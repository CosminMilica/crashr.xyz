import type { Application } from '@/features/applications/api/applications.schema'
import { history, type Moment } from '@/features/applications/stages'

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

/** One day of the grid: how much happened, as a level from 0 to 3, and whether it had an interview. */
export interface Day { date: Date, count: number, level: 0 | 1 | 2 | 3, interview: boolean }

const dayKey = (date: Date) => `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`
const levelOf = (count: number): Day['level'] => (count === 0 ? 0 : count === 1 ? 1 : count <= 3 ? 2 : 3)

/** The last `weeks` weeks as columns from Monday to Sunday, this week last; the days after today are left out. */
export function activityWeeks(moments: Pick<Moment, 'kind' | 'at'>[], weeks: number, now: Date): Day[][] {
  const days = new Map<string, { count: number, interview: boolean }>()
  for (const moment of moments) {
    const day = days.get(dayKey(moment.at)) ?? { count: 0, interview: false }
    day.count += 1
    day.interview ||= moment.kind === 'interview'
    days.set(dayKey(moment.at), day)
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
