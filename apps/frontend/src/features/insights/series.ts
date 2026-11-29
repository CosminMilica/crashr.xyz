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
