import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { setLocale } from '@/features/common/i18n'
import { server } from '@/shared/mocks/node'
import { button, click, mountPage, settle, useServices } from '@/test/crashr'
import { seedId } from '@/test/jobs-seed'
import { emptyProfile } from '@/test/profile-service'
import ProfileSummaryPage from './ProfileSummaryPage.vue'

const text = () => document.body.textContent ?? ''
const within = (test: string) => document.querySelector<HTMLElement>(`[data-test="${test}"]`)!
const tiles = () => [...within('summary-stats').querySelectorAll('dt')].map(term => `${term.textContent?.trim()} ${term.nextElementSibling?.textContent?.trim()}`)
const rows = () => [...document.querySelectorAll('[data-test="history-row"]')].map(row => row.querySelector('b')?.textContent?.trim())

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date('2026-12-03T10:00:00Z'))
})

afterEach(() => {
  vi.useRealTimers()
  setLocale('en')
  document.body.innerHTML = ''
})

describe('ProfileSummaryPage', () => {
  it('sums up the person, their applications, what is next and their history', async () => {
    const { applications, jobs } = useServices()
    applications.track(seedId(1), 'saved')
    applications.track(seedId(2), 'applied', 'contacted')
    applications.track(seedId(3), 'applied')
    applications.interviews.set(seedId(2), [
      { id: 'past', job_id: seedId(2), round: 'hr', format: 'video', starts_at: '2026-12-01T09:00:00Z', minutes: 30, place: null, with_whom: null, notes: null, created_at: '2026-11-26T09:00:00Z', updated_at: '2026-11-26T09:00:00Z' },
      { id: 'ahead', job_id: seedId(2), round: 'technical', format: 'video', starts_at: '2026-12-05T09:00:00Z', minutes: 60, place: null, with_whom: null, notes: null, created_at: '2026-11-26T09:00:00Z', updated_at: '2026-11-26T09:00:00Z' },
    ])
    const company = jobs.jobs.find(item => item.id === seedId(2))!.company
    await mountPage(ProfileSummaryPage)

    expect(within('profile-name').tagName).toBe('H1')
    expect(button('Edit my details').getAttribute('href')).toBe('/profile/details')
    expect(tiles()).toEqual(['Applications sent 2+2 in the last 30 days', 'Answered 150% of those sent', 'Interviews 11 coming up', 'Offers 0'])
    expect(within('summary-funnel').textContent).toContain('Saved')
    expect(button('See your stats').getAttribute('href')).toBe('/applications/stats')

    expect(within('up-next').textContent).toContain(`Technical interview · ${company}`)
    expect(within('up-next').textContent).toContain('Follow up')
    expect(within('summary-bring').textContent).toContain('Monitoring')
    expect(within('summary-bring').textContent).toContain('DevOps EngineerVerde Cloud')
    expect(button('Change these in My details').getAttribute('href')).toBe('/profile/details')

    expect(within('activity-summary').textContent).toBe('5 things done in the last 26 weeks · longest run 1 day')
    expect(document.querySelectorAll('[data-test="activity-interview"]')).toHaveLength(1)
    await click(within('activity-3m'))
    expect(within('activity-summary').textContent).toContain('in the last 13 weeks')

    expect(rows()).toEqual(['HR call · Video', 'Applied', 'Contacted', 'Applied', 'Saved'])
    expect(document.querySelector('[data-test="profile-history"] h3')?.textContent).toBe('December 2026')
    await click(within('history-interviews'))
    expect(rows()).toEqual(['HR call · Video'])
    expect(button('Interviews 1').getAttribute('aria-pressed')).toBe('true')
  })

  it('records a follow-up from Up next', async () => {
    const { applications } = useServices()
    applications.track(seedId(3), 'applied')
    await mountPage(ProfileSummaryPage)
    await click(button('I followed up'))
    expect(document.querySelector('[data-test="follow-up-dialog"]')).not.toBeNull()
    await click(button('Email'))
    await click(button('Save'))
    await vi.waitFor(() => expect(applications.followUps.get(seedId(3))).toHaveLength(1))
    await vi.waitFor(() => expect(document.querySelector('[data-test="follow-up-dialog"]')).toBeNull())
  })

  it('says when a follow-up cannot be saved', async () => {
    const { applications } = useServices()
    applications.track(seedId(3), 'applied')
    server.use(http.post('*/api/applications/v1/applications/:jobId/follow-ups', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await mountPage(ProfileSummaryPage)
    await click(button('I followed up'))
    await click(button('Email'))
    await click(button('Save'))
    await vi.waitFor(() => expect(text()).toContain('We could not save the follow-up.'))
  })

  it('shows all the history on asking, and the open job from Up next', async () => {
    const { applications } = useServices()
    for (let id = 1; id <= 4; id += 1) applications.track(seedId(id), 'saved', 'cv_ready', 'applied')
    const { router } = await mountPage(ProfileSummaryPage)
    expect(rows()).toHaveLength(10)
    await click(button('See all history'))
    expect(rows()).toHaveLength(12)
    expect(document.querySelector('[data-test="profile-history"]')?.textContent).not.toContain('See all history')
    await click(within('up-next').querySelector('h3 button')!)
    await settle()
    expect(router.currentRoute.value.name).toBe('crashr-job')
  })

  it('points to jobs while nothing happened yet, and to My details from an empty profile', async () => {
    useServices(emptyProfile())
    await mountPage(ProfileSummaryPage)
    expect(within('profile-name').textContent).toBe('Your profile')
    expect(within('summary-nothing-next')).not.toBeNull()
    expect(document.querySelector('[data-test="summary-funnel"]')).toBeNull()
    expect(text()).toContain('Your history starts when you save a job.')
    expect(button('Find jobs').getAttribute('href')).toBe('/jobs')
    expect(within('activity-summary').textContent).toBe('0 things done in the last 26 weeks · longest run 0 days')
  })

  it('speaks Romanian', async () => {
    setLocale('ro')
    const { applications } = useServices()
    applications.track(seedId(3), 'applied')
    await mountPage(ProfileSummaryPage)
    expect(button('Editează-ți datele').getAttribute('href')).toBe('/profile/details')
    expect(within('activity-summary').textContent).toBe('1 lucru făcut în ultimele 26 de săptămâni · cel mai lung șir: 1 zi')
    expect(text()).toContain('Istoric')
  })

  it('says when the profile cannot be loaded', async () => {
    useServices()
    server.use(http.get('*/api/profile/v1/profiles/me', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await mountPage(ProfileSummaryPage)
    expect(text()).toContain('We could not load your profile')
  })
})
