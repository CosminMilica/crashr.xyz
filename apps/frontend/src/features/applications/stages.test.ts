import { describe, expect, it } from 'vitest'
import { applicationSchema, type Interview } from './api/applications.schema'
import { columnOf, daysUntil, history, nextInterview, quiet, upcoming } from './stages'

const NOW = new Date('2026-12-03T10:00:00Z')
const interview = (id: string, startsAt: string, minutes = 60): Interview => ({
  id, job_id: 'job', round: 'hr', format: 'phone', starts_at: startsAt, minutes, place: null, with_whom: null, notes: null, created_at: null, updated_at: null,
})
const application = (fields: Record<string, unknown>) => applicationSchema.parse({ job_id: 'job', status: 'applied', ...fields })

describe('stages', () => {
  it('puts every status after Applied in In talks, and a saved job nowhere', () => {
    expect(['saved', 'cv_ready', 'applied', 'contacted', 'interview', 'offer', 'closed'].map(status => columnOf(status as never)))
      .toEqual([null, 'cv_ready', 'applied', 'in_talks', 'in_talks', 'in_talks', 'closed'])
  })

  it('finds the next interview, counting one still going on', () => {
    const app = application({ interviews: [interview('a', '2026-12-03T09:30:00Z'), interview('b', '2026-12-09T13:00:00Z')] })
    expect(nextInterview(app, NOW)?.id).toBe('a')
    expect(nextInterview(app, new Date('2026-12-03T10:31:00Z'))?.id).toBe('b')
    expect(nextInterview(app, new Date('2026-12-10T00:00:00Z'))).toBeNull()
  })

  it('lists the interviews of the coming days, soonest first, leaving out closed applications', () => {
    const entries = [
      { application: application({ status: 'interview', interviews: [interview('late', '2026-12-30T09:00:00Z'), interview('b', '2026-12-09T13:00:00Z')] }) },
      { application: application({ status: 'interview', interviews: [interview('a', '2026-12-05T09:00:00Z'), interview('past', '2026-12-01T09:00:00Z')] }) },
      { application: application({ status: 'closed', outcome: 'rejected', interviews: [interview('closed', '2026-12-04T09:00:00Z')] }) },
    ]
    expect(upcoming(entries, NOW).map(item => item.interview.id)).toEqual(['a', 'b'])
    expect(upcoming(entries, NOW, 60).map(item => item.interview.id)).toEqual(['a', 'b', 'late'])
  })

  it('counts days by the calendar', () => {
    expect(daysUntil(new Date(2026, 11, 3, 23), new Date(2026, 11, 3, 1))).toBe(0)
    expect(daysUntil(new Date(2026, 11, 4, 0, 30), new Date(2026, 11, 3, 23))).toBe(1)
    expect(daysUntil(new Date(2026, 11, 9, 9), new Date(2026, 11, 3, 9))).toBe(6)
  })

  it('asks about an application sent 14 days ago with no answer', () => {
    expect(quiet(application({ applied_at: '2026-11-19T10:00:00Z' }), NOW)).toBe(true)
    expect(quiet(application({ applied_at: '2026-11-20T10:00:01Z' }), NOW)).toBe(false)
    expect(quiet(application({ status: 'contacted', applied_at: '2026-11-01T10:00:00Z' }), NOW)).toBe(false)
    expect(quiet(application({ applied_at: null }), NOW)).toBe(false)
  })

  it('tells the history newest first, with the interviews instead of the move to Interview', () => {
    const app = application({
      status: 'interview',
      saved_at: '2026-11-28T09:00:00Z',
      applied_at: '2026-12-01T09:00:00Z',
      contacted_at: '2026-12-02T09:00:00Z',
      interview_at: '2026-12-02T10:00:00Z',
      interviews: [interview('a', '2026-12-09T13:00:00Z')],
    })
    expect(history(app).map(moment => (moment.kind === 'status' ? moment.status : moment.interview.id))).toEqual(['a', 'contacted', 'applied', 'saved'])
    expect(history({ ...app, interviews: [] }).map(moment => (moment.kind === 'status' ? moment.status : ''))).toEqual(['interview', 'contacted', 'applied', 'saved'])
  })
})
