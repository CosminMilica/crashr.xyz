import { describe, expect, it } from 'vitest'
import { SCORE_VERSION } from '@/features/jobs/match'
import { server } from '@/shared/mocks/node'
import { serviceErrorMessage } from '@/features/common/errors'
import { setLocale } from '@/features/common/i18n'
import { applicationsServiceHandlers } from '@/test/applications-service'
import { seedId } from '@/test/jobs-seed'
import { applicationsApi } from './applicationsApi'
import { STATUS_LABELS, applicationSchema, statusSince } from './applications.schema'

describe('applicationsApi', () => {
  it('tracks a job through its statuses, with the time of each', async () => {
    server.use(...applicationsServiceHandlers().handlers)
    expect(await applicationsApi.list()).toEqual([])
    const saved = await applicationsApi.setStatus(seedId(1), 'saved')
    expect(saved).toMatchObject({ status: 'saved', saved_at: '2026-11-25T09:00:01.000Z', cv_ready_at: null, applied_at: null })
    await applicationsApi.setStatus(seedId(1), 'applied')
    const ready = await applicationsApi.setStatus(seedId(1), 'cv_ready')
    expect(ready).toMatchObject({ status: 'applied', saved_at: '2026-11-25T09:00:01.000Z', applied_at: '2026-11-25T09:00:02.000Z', cv_ready_at: '2026-11-25T09:00:03.000Z' })
    expect(await applicationsApi.setStatus(seedId(2), 'saved', { score: 72, fit: 3.5 })).toMatchObject({ score: 72, fit: 3.5, score_version: SCORE_VERSION })
    expect(saved).toMatchObject({ score: null, score_version: null, fit: null })
    expect((await applicationsApi.list()).map(item => item.job_id)).toEqual([seedId(2), seedId(1)])
    await applicationsApi.remove(seedId(1))
    await expect(applicationsApi.remove(seedId(1))).rejects.toThrow()
  })

  it('refuses a job id that is not a UUID, and an unknown status', async () => {
    server.use(...applicationsServiceHandlers().handlers)
    const refused = await applicationsApi.setStatus('1', 'saved').catch((error: unknown) => error)
    expect(await serviceErrorMessage(refused)).toBe('job_id must be a UUID')
    const unknown = await applicationsApi.setStatus(seedId(1), 'lost' as never).catch((error: unknown) => error)
    expect(await serviceErrorMessage(unknown)).toMatch(/^status must be one of/)
    await expect(applicationsApi.skip('1')).rejects.toThrow()
    await expect(applicationsApi.unskip('1')).rejects.toThrow()
    await expect(applicationsApi.remove('1')).rejects.toThrow()
  })

  it('follows an application after it was sent: contact, interviews, notes, offer and close', async () => {
    const { backend, handlers } = applicationsServiceHandlers()
    server.use(...handlers)
    await applicationsApi.setStatus(seedId(1), 'applied')
    const contacted = await applicationsApi.setStatus(seedId(1), 'contacted', undefined, { channel: 'phone', contact_note: ' Ana from HR ', at: '2026-11-24T12:00:00.000Z' })
    expect(contacted).toMatchObject({ status: 'contacted', contacted_at: '2026-11-24T12:00:00.000Z', contact_channel: 'phone', contact_note: 'Ana from HR', interviews: [] })
    expect(await applicationsApi.setStatus(seedId(1), 'cv_ready')).toMatchObject({ status: 'contacted' })

    const input = { round: 'technical', format: 'video', starts_at: '2026-12-09T13:00:00.000Z', minutes: 60, place: 'https://meet.example/x', with_whom: null, notes: null } as const
    const interview = await applicationsApi.addInterview(seedId(1), input)
    expect(interview).toMatchObject({ job_id: seedId(1), round: 'technical', place: 'https://meet.example/x', with_whom: null })
    expect((await applicationsApi.list())[0]).toMatchObject({ status: 'interview', interviews: [{ id: interview.id }] })
    expect(await applicationsApi.updateInterview(seedId(1), interview.id, { ...input, minutes: 45 })).toMatchObject({ id: interview.id, minutes: 45 })
    await applicationsApi.removeInterview(seedId(1), interview.id)
    await expect(applicationsApi.removeInterview(seedId(1), interview.id)).rejects.toThrow()
    expect(backend.interviews.get(seedId(1))).toEqual([])

    expect(await applicationsApi.saveNote(seedId(1), ' Salary talk next week ')).toMatchObject({ note: 'Salary talk next week', status: 'interview' })
    expect(await applicationsApi.setStatus(seedId(1), 'offer')).toMatchObject({ status: 'offer', outcome: null })
    expect(await applicationsApi.setStatus(seedId(1), 'closed', undefined, { outcome: 'accepted' })).toMatchObject({ status: 'closed', outcome: 'accepted' })
    expect(await applicationsApi.setStatus(seedId(1), 'applied')).toMatchObject({ status: 'applied', outcome: null })
    const noOutcome = await applicationsApi.setStatus(seedId(1), 'closed').catch((error: unknown) => error)
    expect(await serviceErrorMessage(noOutcome)).toBe('outcome goes with closed')
    await expect(applicationsApi.saveNote(seedId(2), 'x')).rejects.toThrow()
    await expect(applicationsApi.addInterview(seedId(2), input)).rejects.toThrow()
  })

  it('remembers skipped jobs until they are brought back', async () => {
    const { backend, handlers } = applicationsServiceHandlers()
    server.use(...handlers)
    await applicationsApi.skip(seedId(1), { score: 31, fit: 1.8 })
    expect(backend.skipScores.get(seedId(1))).toEqual({ score: 31, fit: 1.8, score_version: SCORE_VERSION })
    await applicationsApi.skip(seedId(2))
    await applicationsApi.skip(seedId(2))
    expect(await applicationsApi.skips()).toEqual([seedId(2), seedId(1)])
    await applicationsApi.unskip(seedId(1))
    await applicationsApi.unskip(seedId(3))
    expect(await applicationsApi.skips()).toEqual([seedId(2)])
    await applicationsApi.clearSkips()
    expect(await applicationsApi.skips()).toEqual([])
  })

  it('keeps a job under the bar anyway, with the fit it had, until the person takes it back', async () => {
    server.use(...applicationsServiceHandlers().handlers)
    expect(await applicationsApi.fitOverrides()).toEqual([])
    expect(await applicationsApi.keep(seedId(1), 3.2)).toMatchObject({ job_id: seedId(1), fit: 3.2, score_version: SCORE_VERSION })
    await applicationsApi.keep(seedId(2), 2)
    expect((await applicationsApi.fitOverrides()).map(item => item.job_id)).toEqual([seedId(2), seedId(1)])
    await applicationsApi.unkeep(seedId(2))
    await applicationsApi.unkeep(seedId(2))
    expect((await applicationsApi.fitOverrides()).map(item => item.job_id)).toEqual([seedId(1)])
    expect(await serviceErrorMessage(await applicationsApi.keep(seedId(3), 3.25).catch((error: unknown) => error))).toMatch(/^'fit' must be/)
  })
})

describe('applications schema', () => {
  it('reads missing or null times as null', () => {
    expect(applicationSchema.parse({ job_id: 'x', status: 'saved', saved_at: null, applied_at: '' })).toMatchObject({
      saved_at: null, cv_ready_at: null, applied_at: null, created_at: null, updated_at: null,
    })
  })

  it('says since when the job has its status', () => {
    const base = { saved_at: '2026-11-25T09:00:00Z', cv_ready_at: '2026-11-26T09:00:00Z', applied_at: '2026-12-02T09:00:00Z' }
    expect(statusSince({ ...base, status: 'saved' })).toBe('Saved 25 Nov')
    expect(statusSince({ ...base, status: 'cv_ready' })).toBe('CV ready 26 Nov')
    expect(statusSince({ ...base, status: 'applied' })).toBe('Applied 2 Dec')
    expect(statusSince({ ...base, status: 'applied', applied_at: null })).toBe('')
    expect(statusSince({ ...base, status: 'saved', saved_at: 'soon' })).toBe('')
  })

  it('names the statuses and their dates in Romanian', () => {
    expect({ ...STATUS_LABELS }).toEqual({
      saved: 'Saved', cv_ready: 'CV ready', applied: 'Applied', contacted: 'Contacted', interview: 'Interview', offer: 'Offer', closed: 'Closed',
    })
    setLocale('ro')
    expect({ ...STATUS_LABELS }).toEqual({
      saved: 'Salvat', cv_ready: 'CV gata', applied: 'Aplicat', contacted: 'Contactat', interview: 'Interviu', offer: 'Ofertă', closed: 'Închis',
    })
    const base = { saved_at: '2026-11-25T09:00:00Z', cv_ready_at: '2026-11-26T09:00:00Z', applied_at: '2026-12-02T09:00:00Z' }
    expect(statusSince({ ...base, status: 'saved' })).toBe('Salvat pe 25 nov.')
    expect(statusSince({ ...base, status: 'cv_ready' })).toBe('CV gata pe 26 nov.')
    expect(statusSince({ ...base, status: 'applied' })).toBe('Aplicat pe 2 dec.')
  })
})
