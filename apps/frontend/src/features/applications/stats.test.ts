import { describe, expect, it } from 'vitest'
import { applicationSchema, type Application } from './api/applications.schema'
import { applicationStats, enough, reached } from './stats'

const NOW = new Date('2026-12-09T12:00:00Z')
let next = 0
const app = (fields: Record<string, unknown>): Application => applicationSchema.parse({ job_id: `job-${next += 1}`, status: 'applied', created_at: '2026-11-01T09:00:00Z', ...fields })
const interview = (startsAt: string) => ({ id: startsAt, job_id: 'j', round: 'hr', format: 'video', starts_at: startsAt, minutes: 30 })
const followUp = (sentAt: string) => ({ id: sentAt, job_id: 'j', sent_at: sentAt, channel: 'email' })

/** Twelve applications with counts known by hand. */
function sample(): Application[] {
  next = 0
  return [
    app({ status: 'saved', saved_at: '2026-12-01T09:00:00Z', created_at: '2026-12-01T09:00:00Z' }),
    app({ status: 'cv_ready', cv_ready_at: '2026-12-02T09:00:00Z', fit: 4.2 }),
    app({ applied_at: '2026-12-01T09:00:00Z', cv_ready_at: '2026-11-30T09:00:00Z', fit: 4.5 }),
    app({ applied_at: '2026-11-20T09:00:00Z', fit: 4.1, follow_ups: [followUp('2026-11-27T09:00:00Z')] }),
    app({ status: 'contacted', applied_at: '2026-11-10T09:00:00Z', contacted_at: '2026-11-12T09:00:00Z', cv_ready_at: '2026-11-09T09:00:00Z', fit: 4.8 }),
    app({ status: 'interview', applied_at: '2026-11-01T09:00:00Z', contacted_at: '2026-11-05T09:00:00Z', interview_at: '2026-11-05T10:00:00Z', interviews: [interview('2026-11-10T09:00:00Z')], fit: 4.0 }),
    app({ status: 'offer', applied_at: '2026-10-01T09:00:00Z', interview_at: '2026-10-07T09:00:00Z', offer_at: '2026-10-20T09:00:00Z', interviews: [interview('2026-10-09T09:00:00Z')], fit: 3.5 }),
    app({ status: 'closed', outcome: 'accepted', applied_at: '2026-09-01T09:00:00Z', interview_at: '2026-09-11T09:00:00Z', offer_at: '2026-09-20T09:00:00Z', closed_at: '2026-09-25T09:00:00Z', fit: 3.2 }),
    app({ status: 'closed', outcome: 'rejected', applied_at: '2026-11-15T09:00:00Z', closed_at: '2026-11-18T09:00:00Z', fit: 2.5 }),
    app({ status: 'closed', outcome: 'rejected', applied_at: '2026-10-15T09:00:00Z', interview_at: '2026-10-20T09:00:00Z', interviews: [interview('2026-10-22T09:00:00Z')], closed_at: '2026-10-30T09:00:00Z', fit: 2.0 }),
    app({ status: 'closed', outcome: 'no_reply', applied_at: '2026-10-01T09:00:00Z', closed_at: '2026-11-01T09:00:00Z', follow_ups: [followUp('2026-10-08T09:00:00Z')] }),
    app({ status: 'closed', outcome: 'withdrew', cv_ready_at: '2026-10-01T09:00:00Z', closed_at: '2026-10-02T09:00:00Z' }),
  ]
}

describe('application stats', () => {
  it('counts every stage an application entered or passed, the skips for all time only', () => {
    const stats = applicationStats(sample(), new Map(), 'all', NOW, 4)
    expect(stats.total).toBe(12)
    expect(stats.funnel).toEqual([
      { stage: 'saved', count: 12 },
      { stage: 'cv_ready', count: 11 },
      { stage: 'applied', count: 9 },
      { stage: 'answered', count: 6 },
      { stage: 'interview', count: 4 },
      { stage: 'offer', count: 2 },
      { stage: 'accepted', count: 1 },
    ])
    expect(stats.skipped).toBe(4)
    expect(applicationStats(sample(), new Map(), '30', NOW, 4).skipped).toBeNull()
  })

  it('takes the medians of the days to the first answer and the first interview, and says too few under three', () => {
    const stats = applicationStats(sample(), new Map(), 'all', NOW)
    // Answers after 2, 4, 6, 10, 3 and 5 days; interviews after 9, 8, 10 and 7 days.
    expect(stats.toAnswer).toEqual({ days: 5, n: 6 })
    expect(stats.toInterview).toEqual({ days: 9, n: 4 })
    const two = applicationStats(sample().slice(4, 6), new Map(), 'all', NOW)
    expect(two.toAnswer).toEqual({ days: null, n: 2 })
  })

  it('splits how they ended: rejections before or after an interview, no replies with or without a follow-up', () => {
    const { endings } = applicationStats(sample(), new Map(), 'all', NOW)
    expect(endings).toEqual({
      total: 5,
      outcomes: { accepted: 1, declined: 0, rejected: 2, withdrew: 1, no_reply: 1 },
      rejectedBeforeInterview: 1,
      rejectedAfterInterview: 1,
      noReplyFollowedUp: 1,
      noReplyNotFollowedUp: 0,
    })
  })

  it('groups the applications sent that settled, leaving the ones whose job is gone out of level and work mode', () => {
    const applications = sample()
    const jobs = new Map(applications.slice(2, 8).map((item, i) => [item.job_id, { level: i % 2 ? 'senior' as const : 'mid' as const, work_mode: 'remote' as const }]))
    const stats = applicationStats(applications, jobs, 'all', NOW)
    const group = (dimension: string) => stats.groups.find(item => item.dimension === dimension)!.groups
    expect(group('fit')).toEqual([
      { key: 'high', applied: 3, answered: 2, interviewed: 1 },
      { key: 'mid', applied: 2, answered: 2, interviewed: 2 },
      { key: 'low', applied: 2, answered: 2, interviewed: 1 },
    ])
    expect(group('level')).toEqual([{ key: 'mid', applied: 2, answered: 2, interviewed: 1 }, { key: 'senior', applied: 3, answered: 2, interviewed: 2 }])
    expect(group('work_mode')).toEqual([{ key: 'remote', applied: 5, answered: 4, interviewed: 3 }])
    expect(group('tailored')).toEqual([{ key: 'yes', applied: 1, answered: 1, interviewed: 0 }, { key: 'no', applied: 7, answered: 5, interviewed: 4 }])
    expect(group('followed_up')).toEqual([{ key: 'yes', applied: 2, answered: 0, interviewed: 0 }, { key: 'no', applied: 6, answered: 6, interviewed: 4 }])
    expect(stats.jobsGone).toBe(3)
    expect(enough({ applied: 4 })).toBe(false)
    expect(enough({ applied: 5 })).toBe(true)
  })

  it('leaves an application sent under SETTLE_DAYS ago out of the groups until it is answered or closed', () => {
    const fresh = { applied_at: '2026-12-01T09:00:00Z', fit: 4.5 }
    const groups = (application: Application) => applicationStats([application], new Map(), 'all', NOW).groups.find(item => item.dimension === 'fit')!.groups
    expect(groups(app(fresh))).toEqual([])
    expect(groups(app({ ...fresh, status: 'contacted', contacted_at: '2026-12-03T09:00:00Z' }))).toEqual([{ key: 'high', applied: 1, answered: 1, interviewed: 0 }])
    expect(groups(app({ ...fresh, status: 'closed', outcome: 'no_reply', closed_at: '2026-12-05T09:00:00Z' }))).toEqual([{ key: 'high', applied: 1, answered: 0, interviewed: 0 }])
    expect(groups(app({ ...fresh, applied_at: '2026-11-25T09:00:00Z' }))).toEqual([{ key: 'high', applied: 1, answered: 0, interviewed: 0 }])
  })

  it('keeps the applications sent in the period, by the day they were sent or else the day they were saved', () => {
    const stats = applicationStats(sample(), new Map(), '30', NOW)
    expect(stats.total).toBe(5)
    expect(stats.funnel.find(row => row.stage === 'applied')!.count).toBe(4)
    expect(applicationStats(sample(), new Map(), '90', NOW).total).toBe(11)
  })

  it('counts an application moved on without its Applied date as sent', () => {
    const skipped = app({ status: 'interview', interview_at: '2026-12-01T09:00:00Z' })
    expect(reached(skipped, 'applied')).toBe(true)
    expect(reached(skipped, 'offer')).toBe(false)
    expect(applicationStats([skipped], new Map(), '30', NOW).total).toBe(1)
  })
})
