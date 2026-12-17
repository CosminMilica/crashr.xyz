import { describe, expect, it } from 'vitest'
import { applicationSchema, type FollowUp, type Interview } from './api/applications.schema'
import { MAX_FOLLOW_UPS, columnOf, daysUntil, followUpDue, followUpsAhead, history, nextInterview, reopenStatus, upcoming } from './stages'

const NOW = new Date('2026-12-03T10:00:00Z')
const interview = (id: string, startsAt: string, minutes = 60): Interview => ({
  id, job_id: 'job', round: 'hr', format: 'phone', starts_at: startsAt, minutes, place: null, with_whom: null, notes: null, created_at: null, updated_at: null,
})
const followUp = (id: string, sentAt: string): FollowUp => ({ id, job_id: 'job', sent_at: sentAt, channel: 'email', note: null, created_at: null })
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

  it('is due to follow up 14 days after applying, then 14 days after each follow-up, and offers No reply after the second', () => {
    expect(followUpDue(application({ applied_at: '2026-11-19T10:00:00Z' }), NOW)).toEqual({ at: new Date('2026-12-03T10:00:00Z'), sent: 0, noReply: false, picked: false })
    const once = application({ applied_at: '2026-11-06T10:00:00Z', follow_ups: [followUp('a', '2026-11-20T09:00:00Z')] })
    expect(followUpDue(once, NOW)).toMatchObject({ at: new Date('2026-12-04T09:00:00Z'), sent: 1, noReply: false })
    const twice = application({ applied_at: '2026-10-20T10:00:00Z', follow_ups: [followUp('a', '2026-11-03T09:00:00Z'), followUp('b', '2026-11-17T09:00:00Z')] })
    expect(followUpDue(twice, NOW)).toMatchObject({ at: new Date('2026-12-01T09:00:00Z'), sent: 2, noReply: true })
    expect(followUpDue(application({ applied_at: null }), NOW)).toBeNull()
  })

  it('offers only No reply once the application holds the most follow-ups the service takes', () => {
    const full = Array.from({ length: MAX_FOLLOW_UPS }, (_, i) => followUp(`${i}`, `2026-10-${String(i + 10)}T09:00:00Z`))
    expect(followUpDue(application({ status: 'interview', interview_at: '2026-11-25T10:00:00Z', follow_ups: full }), NOW)).toMatchObject({ sent: 0, noReply: true })
    expect(followUpDue(application({ status: 'contacted', remind_on: '2026-12-10', follow_ups: full }), NOW)).toMatchObject({ noReply: true, picked: true })
  })

  it('reopens a closed application at the furthest status it reached', () => {
    const closed = (fields: Record<string, unknown>) => application({ status: 'closed', outcome: 'rejected', applied_at: '2026-11-01T10:00:00Z', ...fields })
    expect(reopenStatus(closed({}))).toBe('applied')
    expect(reopenStatus(closed({ contacted_at: '2026-11-02T10:00:00Z' }))).toBe('contacted')
    expect(reopenStatus(closed({ interviews: [interview('a', '2026-11-05T09:00:00Z')] }))).toBe('interview')
    expect(reopenStatus(closed({ interview_at: '2026-11-05T09:00:00Z', offer_at: '2026-11-09T09:00:00Z' }))).toBe('offer')
  })

  it('counts from the last interview once none is planned, and never reminds while in talks or before applying', () => {
    const done = application({ status: 'interview', applied_at: '2026-11-01T10:00:00Z', interviews: [interview('a', '2026-11-30T09:00:00Z', 30)] })
    expect(followUpDue(done, NOW)).toMatchObject({ at: new Date('2026-12-14T09:30:00Z'), sent: 0 })
    expect(followUpDue({ ...done, interviews: [...done.interviews, interview('b', '2026-12-05T09:00:00Z')] }, NOW)).toBeNull()
    expect(followUpDue(application({ status: 'interview', interview_at: '2026-11-25T10:00:00Z' }), NOW)?.at).toEqual(new Date('2026-12-09T10:00:00Z'))
    expect(followUpDue(application({ status: 'interview' }), NOW)).toBeNull()
    for (const status of ['saved', 'cv_ready', 'contacted', 'offer', 'closed']) {
      expect(followUpDue(application({ status, applied_at: '2026-11-01T10:00:00Z', ...(status === 'closed' ? { outcome: 'rejected' } : {}) }), NOW)).toBeNull()
    }
  })

  it('takes the person’s own day in place of the cadence, at any status from Applied to Offer', () => {
    expect(followUpDue(application({ status: 'offer', remind_on: '2026-12-10' }), NOW)).toEqual({ at: new Date(2026, 11, 10), sent: 0, noReply: false, picked: true })
    expect(followUpDue(application({ status: 'cv_ready', remind_on: '2026-12-10' }), NOW)).toBeNull()
  })

  it('lists the follow-ups due within the coming days, overdue ones first', () => {
    const entries = [
      { id: 'later', application: application({ applied_at: '2026-12-01T10:00:00Z' }) },
      { id: 'late', application: application({ applied_at: '2026-11-20T10:00:00Z' }) },
      { id: 'far', application: application({ status: 'contacted', remind_on: '2027-02-01' }) },
      { id: 'none', application: application({ status: 'contacted' }) },
    ]
    expect(followUpsAhead(entries, NOW).map(item => item.entry.id)).toEqual(['late', 'later'])
    expect(followUpsAhead(entries, NOW, 90).map(item => item.entry.id)).toEqual(['late', 'later', 'far'])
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
    const followed = { ...app, interviews: [], follow_ups: [followUp('f', '2026-12-01T12:00:00Z')] }
    expect(history(followed).map(moment => moment.kind === 'follow_up' ? moment.followUp.id : moment.kind === 'status' ? moment.status : '')).toEqual(['interview', 'contacted', 'f', 'applied', 'saved'])
  })
})
