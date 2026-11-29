import { describe, expect, it } from 'vitest'
import { byPosted, postedTime, validRange, type PostedFilter } from './posted'

const now = new Date(2026, 10, 24, 12, 0)
const at = (days: number, hours = 0) => new Date(now.getTime() - days * 86_400_000 - hours * 3_600_000).toISOString()
const job = (id: string, created_at: string, posted_at: string | null = null) => ({ id, created_at, posted_at })
const jobs = [
  job('hour', at(0, 1)),
  job('day', at(1)),
  job('day+', at(1, 1)),
  job('week', at(7)),
  job('2weeks', at(14)),
  job('month', at(30)),
  job('old', at(1), at(40)),
  job('none', ''),
]
const ids = (filter: Partial<PostedFilter>) => byPosted(jobs, { window: 'any', from: '', to: '', ...filter }, now).map(item => item.id)

describe('the posted filter', () => {
  it('reads the board’s date first, then when crashr saw the job', () => {
    expect(postedTime(job('a', at(1), at(3)))).toBe(Date.parse(at(3)))
    expect(postedTime(job('a', at(1)))).toBe(Date.parse(at(1)))
    expect(postedTime(job('a', 'nope'))).toBeNull()
  })

  it('keeps the jobs of each window back from now, its edge included, and only any time keeps undated ones', () => {
    expect(ids({})).toEqual(jobs.map(item => item.id))
    expect(ids({ window: 'day' })).toEqual(['hour', 'day'])
    expect(ids({ window: 'week' })).toEqual(['hour', 'day', 'day+', 'week'])
    expect(ids({ window: 'two-weeks' })).toEqual(['hour', 'day', 'day+', 'week', '2weeks'])
    expect(ids({ window: 'month' })).toEqual(['hour', 'day', 'day+', 'week', '2weeks', 'month'])
  })

  it('keeps custom days whole in local time, an empty bound open', () => {
    expect(ids({ window: 'custom', from: '2026-11-23', to: '2026-11-23' })).toEqual(['day', 'day+'])
    expect(ids({ window: 'custom', from: '2026-11-17' })).toEqual(['hour', 'day', 'day+', 'week'])
    expect(ids({ window: 'custom', to: '2026-10-25' })).toEqual(['month', 'old'])
    expect(ids({ window: 'custom' })).toEqual(jobs.slice(0, -1).map(item => item.id))
  })

  it('filters nothing while the custom days are in the wrong order', () => {
    expect(validRange('2026-11-20', '2026-11-10')).toBe(false)
    expect(validRange('2026-11-10', '2026-11-10')).toBe(true)
    expect(validRange('', '2026-11-10')).toBe(true)
    expect(ids({ window: 'custom', from: '2026-11-20', to: '2026-11-10' })).toEqual(jobs.map(item => item.id))
  })
})
