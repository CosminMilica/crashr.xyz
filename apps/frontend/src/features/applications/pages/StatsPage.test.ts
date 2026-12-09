import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { button, click, mountPage, useServices } from '@/test/crashr'
import { seedId } from '@/test/jobs-seed'
import StatsPage from './StatsPage.vue'

const text = () => document.body.textContent ?? ''
/** The text of a part of the page, its pieces joined by spaces as they read. */
function part(id: string) {
  const root = document.querySelector(`[data-test="${id}"]`)
  if (!root) return ''
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  const pieces: string[] = []
  while (walker.nextNode()) pieces.push(walker.currentNode.textContent ?? '')
  return pieces.join(' ').replace(/\s+/g, ' ').trim()
}
/** Jobs no longer listed: the jobs service does not know them. */
const gone = (n: number) => `00000000-0000-4000-8000-00000000ab0${n}`

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date('2026-12-10T10:00:00Z'))
})

afterEach(() => {
  vi.useRealTimers()
  setLocale('en')
  document.body.innerHTML = ''
})

/** Seven applications, five of them sent and three of those for jobs that are gone, and a skipped job. */
function track() {
  const { applications } = useServices()
  applications.track(seedId(1), 'saved')
  applications.track(seedId(2), 'cv_ready')
  applications.track(seedId(3), 'cv_ready', 'applied')
  applications.track(seedId(4), 'applied', 'contacted')
  applications.track(gone(1), 'applied', 'closed')
  applications.track(gone(2), 'applied')
  applications.track(gone(3), 'applied')
  applications.skip(gone(4))
  return applications
}

describe('StatsPage', () => {
  it('counts the funnel, the time to an answer, the endings and what got answers', async () => {
    track()
    await mountPage(StatsPage)
    await vi.waitFor(() => expect(part('stats-funnel')).toContain('Funnel'))
    expect(part('funnel-saved')).toBe('Saved 7')
    expect(part('funnel-cv_ready')).toBe('CV ready 6')
    expect(part('funnel-applied')).toBe('Applied 5')
    expect(part('funnel-answered')).toBe('Answered 2 · 40% of applied')
    expect(part('funnel-accepted')).toBe('Accepted 0 · 0% of applied')
    expect(part('stats-skipped')).toBe('You skipped 1 job.')
    expect(part('time-answer')).toBe('First answer Too few to tell')
    expect(part('ending-rejected')).toBe('Rejected 1 1 before an interview · 0 after interviews')
    expect(part('group-followed_up')).toBe('Followed up No 2 of 5 answered · 0 of 5 got an interview')
    expect(part('group-tailored')).toBe('Tailored CV Yes Too few to tell No Too few to tell')
    expect(part('stats-groups')).toContain('3 applications are left out of level and work mode: the job is no longer listed.')
    expect(part('stats-groups')).toContain('Counts of your own applications, not causes.')
    expect(document.querySelector('[data-test="group-fit"]')).toBeNull()
    expect(button('Applications').getAttribute('href')).toBe('/applications')
  })

  it('keeps the applications of the period, and counts the skips for all time only', async () => {
    vi.setSystemTime(new Date('2027-02-01T10:00:00Z'))
    track()
    await mountPage(StatsPage)
    await vi.waitFor(() => expect(part('funnel-saved')).toBe('Saved 7'))
    expect(button('All time').getAttribute('aria-pressed')).toBe('true')
    await click(button('Last 30 days'))
    expect(part('stats-empty')).toBe('No applications in this period.')
    await click(button('Last 90 days'))
    expect(part('funnel-saved')).toBe('Saved 7')
    expect(document.querySelector('[data-test="stats-skipped"]')).toBeNull()
  })

  it('says when there is nothing to count and when the applications cannot be loaded', async () => {
    useServices()
    await mountPage(StatsPage)
    await vi.waitFor(() => expect(part('stats-empty')).toBe('No applications in this period.'))
    document.body.innerHTML = ''

    const applications = track()
    expect(applications.applications.size).toBe(7)
    server.use(http.get('*/api/jobs/v1/jobs', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await mountPage(StatsPage)
    await vi.waitFor(() => expect(text()).toContain('We could not load your applications'))
  })

  it('speaks Romanian', async () => {
    setLocale('ro')
    track()
    await mountPage(StatsPage)
    await vi.waitFor(() => expect(part('stats-funnel')).toContain('Pâlnia'))
    expect(text()).toContain('Statistici aplicări')
    expect(part('funnel-answered')).toBe('Cu răspuns 2 · 40% din aplicate')
    expect(part('stats-skipped')).toBe('Ai sărit peste 1 job.')
    expect(part('group-followed_up')).toBe('Ai revenit Nu 2 din 5 cu răspuns · 0 din 5 cu interviu')
    expect(part('time-answer')).toBe('Primul răspuns Prea puține ca să spunem')
    expect(button('De la început').getAttribute('aria-pressed')).toBe('true')
  })
})
