import { describe, expect, it } from 'vitest'
import type { Application } from '@/features/applications/api/applications.schema'
import { activityWeeks, happenings, longestRun } from './activity'

const application = (fields: Partial<Application>): Application => ({
  job_id: 'j1', status: 'applied', saved_at: null, cv_ready_at: null, applied_at: null, contacted_at: null, interview_at: null, offer_at: null,
  closed_at: null, created_at: null, updated_at: null, outcome: null, contact_channel: null, contact_note: null, note: null, interviews: [],
  follow_ups: [], remind_on: null, score: null, score_version: null, fit: null, ...fields,
})
const interview = (id: string, startsAt: string) => ({
  id, job_id: 'j1', round: 'hr' as const, format: 'video' as const, starts_at: startsAt, minutes: 30, place: null, with_whom: null, notes: null, created_at: null, updated_at: null,
})

describe('activity', () => {
  const now = new Date(2026, 11, 16, 12)

  it('lists what happened up to now, newest first, and leaves out interviews still ahead', () => {
    const entry = { application: application({
      saved_at: new Date(2026, 11, 1).toISOString(),
      applied_at: new Date(2026, 11, 3).toISOString(),
      interviews: [interview('i1', new Date(2026, 11, 10).toISOString()), interview('i2', new Date(2026, 11, 20).toISOString())],
    }) }
    expect(happenings([entry], now).map(item => item.moment.kind === 'status' ? item.moment.status : item.moment.kind)).toEqual(['interview', 'applied', 'saved'])
    expect(happenings([entry], now)[0]!.entry).toBe(entry)
  })

  it('lays the days out a week per column, Monday first, up to today, with levels and interview days', () => {
    const moments = [
      { kind: 'applications' as const, at: new Date(2026, 11, 14, 9) },
      { kind: 'interviews' as const, at: new Date(2026, 11, 14, 15) },
      ...Array.from({ length: 4 }, () => ({ kind: 'applications' as const, at: new Date(2026, 11, 15, 10) })),
      { kind: 'applications' as const, at: new Date(2026, 11, 16, 8) },
    ]
    const weeks = activityWeeks(moments, 2, now)
    expect(weeks).toHaveLength(2)
    expect(weeks[0]).toHaveLength(7)
    expect(weeks[0]![0]!.date).toEqual(new Date(2026, 11, 7))
    expect(weeks[1]!.map(day => day.date.getDate())).toEqual([14, 15, 16])
    expect(weeks[1]!.map(day => [day.count, day.level, day.interview])).toEqual([[2, 2, true], [4, 3, false], [1, 1, false]])
    expect(weeks[0]!.every(day => day.level === 0 && !day.interview)).toBe(true)
  })

  it('finds the longest run of days with something done', () => {
    expect(longestRun([1, 1, 0, 2, 3, 1, 0].map(count => ({ count })))).toBe(3)
    expect(longestRun([])).toBe(0)
  })
})
