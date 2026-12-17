import { afterEach, describe, expect, it, vi } from 'vitest'
import { server } from '@/shared/mocks/node'
import { click, button, hold, mountPage, settle, type, useServices } from '@/test/crashr'
import { jobsServiceHandlers } from '@/test/jobs-service'
import { sampleProfile } from '@/test/profile-service'
import { jobsApi, PAGE_LIMIT } from '../api/jobsApi'
import { SEARCH_DELAY_MS } from '../composables/useDeck'
import JobSearch from './JobSearch.vue'

const text = () => document.body.textContent ?? ''
const rows = () => document.querySelectorAll('[data-test="job-tile"]').length
const whereField = () => document.querySelector<HTMLInputElement>('input[placeholder="City or country"]')!
const person = () => sampleProfile({ city: '', work_modes: [], target_seniority: [] })

/** The searches Find jobs sends, by their query. */
function searches() {
  const sent: URLSearchParams[] = []
  server.events.on('request:start', ({ request }) => {
    const url = new URL(request.url)
    if (request.method === 'GET' && url.pathname === '/api/jobs/v1/jobs') sent.push(url.searchParams)
  })
  return sent
}

afterEach(() => {
  document.body.innerHTML = ''
  localStorage.clear()
  vi.useRealTimers()
})

describe('Find jobs, its requests', () => {
  it('asks for every job the filters find, a page at a time, and ranks them all', async () => {
    const { jobs } = useServices(person())
    const seed = jobs.jobs[1]!
    for (let at = 0; at < 2 * PAGE_LIMIT + 30; at += 1) {
      jobs.jobs.push({ ...structuredClone(seed), id: `44444444-0000-4000-8000-${String(at).padStart(12, '0')}`, title: `Engineer ${at}`, company: `Company ${at}` })
    }
    const sent = searches()
    await mountPage(JobSearch)
    await settle()
    expect(sent.map(params => [params.get('limit'), params.get('offset')])).toEqual([[String(PAGE_LIMIT), null], [String(PAGE_LIMIT), String(PAGE_LIMIT)], [String(PAGE_LIMIT), String(2 * PAGE_LIMIT)]])
    expect(Number(/([\d,]+) jobs left/.exec(text())![1]!.replace(/,/g, ''))).toBeGreaterThan(2 * PAGE_LIMIT)
    expect(text()).not.toContain('narrow the filters')
    expect(rows()).toBeGreaterThan(0)
  })

  it('filters the typed search in the browser, as the service would, without asking it again', async () => {
    const { jobs } = useServices(person())
    jobs.jobs[0]!.title = 'Inginer Rețele Ștefănești'
    await mountPage(JobSearch)
    await settle()
    const sent = searches()
    vi.useFakeTimers()
    const field = document.querySelector<HTMLInputElement>('input[aria-label="What"]')!
    for (const value of ['r', 're', 'retele stef']) {
      field.value = value
      field.dispatchEvent(new Event('input', { bubbles: true }))
      await vi.advanceTimersByTimeAsync(50)
    }
    await vi.advanceTimersByTimeAsync(SEARCH_DELAY_MS)
    vi.useRealTimers()
    await settle()
    expect(sent).toHaveLength(0)
    expect(rows()).toBe(1)
    expect(document.querySelector('[data-test="job-tile"]')!.getAttribute('aria-label')).toContain('Inginer Rețele Ștefănești')
  })

  it('searches the typed location once the typing pauses, and a city chip at once', async () => {
    useServices(person())
    await mountPage(JobSearch)
    await settle()
    const sent = searches()
    const where = whereField()
    vi.useFakeTimers()
    for (const value of ['B', 'Bu', 'Buc']) {
      where.value = value
      where.dispatchEvent(new Event('input', { bubbles: true }))
      await vi.advanceTimersByTimeAsync(50)
    }
    expect(sent).toHaveLength(0)
    expect(where.value).toBe('Buc')
    await vi.advanceTimersByTimeAsync(SEARCH_DELAY_MS)
    expect(sent.map(params => params.get('city'))).toEqual(['Buc'])
    vi.useRealTimers()

    await click(button('Iași'))
    expect(sent.map(params => params.get('city'))).toEqual(['Buc', 'Iași'])
    expect(whereField().value).toBe('Iași')
    expect(rows()).toBe(1)
  })

  it('asks for the jobs of Romanian companies only, and back', async () => {
    useServices(person())
    await mountPage(JobSearch)
    await settle()
    const sent = searches()
    await click(button('Romanian companies'))
    await settle()
    expect(sent.map(params => params.get('romanian'))).toEqual(['true'])
    expect(button('Romanian companies').getAttribute('aria-pressed')).toBe('true')
    expect(rows()).toBe(1)
    expect(document.querySelector('[data-test="job-tile"]')!.getAttribute('aria-label')).toContain('Bitdefender')
    await click(button('Romanian companies'))
    await settle()
    expect(sent.at(-1)!.has('romanian')).toBe(false)
    expect(rows()).toBe(4)
  })

  it('still searches a location typed just before the filters close', async () => {
    localStorage.setItem('hoply.jobs.view', 'swipe')
    useServices(person())
    await mountPage(JobSearch)
    await settle()
    const where = whereField()
    where.value = 'Bucharest'
    where.dispatchEvent(new Event('input', { bubbles: true }))
    await click(button(/^Show \d+ jobs$/))
    await settle()
    expect(text()).toContain('Bucharest + remote')
  })

  it('stops a search the person no longer waits for', async () => {
    server.use(...jobsServiceHandlers().handlers)
    hold('get', '*/api/jobs/v1/jobs')
    const controller = new AbortController()
    const answer = jobsApi.list({}, { signal: controller.signal })
    controller.abort()
    await expect(answer).rejects.toThrow()
  })

  it('finds the jobs of a typed query and location together', async () => {
    useServices(person())
    await mountPage(JobSearch)
    await settle()
    await type(whereField(), 'Iași')
    await new Promise(resolve => setTimeout(resolve, SEARCH_DELAY_MS + 50))
    await settle()
    expect(rows()).toBe(1)
    expect(document.querySelector('[data-test="job-tile"]')!.getAttribute('aria-label')).toContain('Capgemini')
  })
})
