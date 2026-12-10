import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SCORE_VERSION } from '@/features/jobs/match'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { button, click, input, mountPage, settle, type, useServices as useAllServices } from '@/test/crashr'
import { sampleProfile } from '@/test/profile-service'
import { SEARCH_DELAY_MS } from '../composables/useDeck'
import { useJobSearchStore } from '../stores/search'
import JobSearch from './JobSearch.vue'
import { seedId } from '@/test/jobs-seed'
import { setLocale } from '@/features/common/i18n'

const text = () => document.body.textContent ?? ''
/** A person without work preferences, so the filters start empty. */
const useServices = () => useAllServices(sampleProfile({ city: '', work_modes: [], target_seniority: [] }))
const cardTitle = () => document.querySelector('[data-test="job-card"] h2')?.textContent
const wait = async (ms: number) => {
  await new Promise(resolve => setTimeout(resolve, ms))
  await settle()
}

/** Shows the jobs, then the swipe deck. */
const showDeck = async (label: string) => {
  await click(button(label))
  await click(button('Swipe'))
}
/** The company picker's options, read by opening it with the keyboard as jsdom has no pointer capture. */
async function companies() {
  const trigger = input('Company') as unknown as HTMLElement
  trigger.focus()
  trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
  await settle()
  return [...document.querySelectorAll<HTMLElement>('[role="option"]')]
}
async function closeCompanies() {
  document.querySelector('[role="listbox"]')?.parentElement?.querySelector('input')?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
  await settle()
}
async function pickCompany(option: string) {
  const item = (await companies()).find(element => element.textContent?.trim() === option)
  if (!item) throw new Error(`No company ${option}`)
  item.click()
  await settle()
  await closeCompanies()
}
/** Picks a Posted window in its pop-up, opening it first when it is closed. */
async function pickPosted(option: string, label = 'Posted') {
  if (!document.querySelector('[data-test="posted-popup"]')) await click(input(label) as unknown as HTMLElement)
  const item = [...document.querySelectorAll<HTMLElement>('[data-test="posted-popup"] [role="option"]')].find(element => element.textContent?.trim() === option)
  if (!item) throw new Error(`No posted window ${option}`)
  await click(item)
}
/** Clicks a day in the pop-up's calendar, YYYY-MM-DD; focused first, as a pointer passing over it would highlight the range. */
async function pickDay(day: string) {
  const cell = document.querySelector<HTMLElement>(`[data-test="posted-range"] [data-value="${day}"]`)
  if (!cell) throw new Error(`No day ${day}`)
  cell.focus()
  await settle()
  await click(cell)
}
const postedValue = (label = 'Posted') => (input(label) as unknown as HTMLElement).textContent?.trim()
const rows = () => [...document.querySelectorAll('[data-test="job-tile"]')].map(row => row.getAttribute('aria-label'))

afterEach(() => {
  document.body.innerHTML = ''
  localStorage.clear()
  vi.useRealTimers()
})

describe('JobSearch in swipe view', () => {
  beforeEach(() => localStorage.setItem('hoply.jobs.view', 'swipe'))

  it('filters the jobs, then shows the deck best match first', async () => {
    useServices()
    await mountPage(JobSearch)
    expect(button('Show 4 jobs')).toBeTruthy()
    await click(button('Bucharest'))
    expect(button('Bucharest').getAttribute('aria-pressed')).toBe('true')
    expect(button('Show 2 jobs')).toBeTruthy()
    await click(button('Backend'))
    await click(button('Senior'))
    expect(button('No jobs match yet').disabled).toBe(true)
    await click(button('Reset filters'))
    await type(input('What'), 'devops')
    await wait(SEARCH_DELAY_MS + 50)
    await showDeck('Show 2 jobs')
    expect(text()).toContain('“devops” · IT · Anywhere')
    expect(text()).toContain('2 jobs left')
    expect(cardTitle()).toBe('DevOps Engineer')
    await click(button('Filters'))
    expect(text()).toContain('Field of work')
    expect(text()).toContain('Filters for IT')
    await click(button('4+'))
    expect(button('4+').getAttribute('aria-pressed')).toBe('true')
    await click(button(/^Show \d+ jobs?$/))
    expect(text()).toContain('“devops” · IT · Anywhere in Romania · Fit 4+')
  })

  it('narrows the deck to the jobs posted in a window before showing it', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-11-24T12:00:00Z'))
    useServices()
    await mountPage(JobSearch)
    expect(text()).toContain('Posted')
    await pickPosted('Past day')
    expect(postedValue()).toContain('Past day')
    await showDeck('Show 1 job')
    expect(text()).toContain('1 job left')
    expect(text()).toContain('Past day')
    await click(button('Filters'))
    await pickPosted('Custom range')
    expect(button('Show 4 jobs')).toBeTruthy()
    await pickDay('2026-11-22')
    await pickDay('2026-11-23')
    expect(document.querySelector('[data-test="posted-popup"]')).toBeNull()
    expect(button('Show 2 jobs')).toBeTruthy()
    expect(postedValue()).toMatch(/^\d+ .+ – \d+ .+$/)
    expect(useJobSearchStore().summary).toMatch(/Posted \d+ .+ – \d+ .+/)
    await click(button('Reset filters'))
    expect(postedValue()).toContain('Any time')
  })

  it('narrows the deck to the companies picked before showing it', async () => {
    useServices()
    await mountPage(JobSearch)
    expect(text()).toContain('Company')
    await pickCompany('Bitdefender · 1')
    expect(useJobSearchStore().companies).toEqual(['Bitdefender'])
    await showDeck('Show 1 job')
    expect(text()).toContain('1 job left')
    expect(cardTitle()).toBe('DevOps Engineer')
    expect(text()).toContain('IT · Anywhere in Romania · Bitdefender')
  })

  it('shows a job a company posts in several cities once, and leaves it once one is decided', async () => {
    const { applications, jobs } = useServices()
    const devops = jobs.jobs.find(job => job.id === seedId(2))!
    jobs.jobs.push({ ...structuredClone(devops), id: '22222222-0000-4000-8000-000000000001', city: 'Iași' })
    await mountPage(JobSearch)
    await showDeck('Show 4 jobs')
    expect(text()).toContain('4 jobs left')
    await click(button('Save this job'))
    await wait(260)
    expect(applications.applications.has(seedId(2)) || applications.applications.has('22222222-0000-4000-8000-000000000001')).toBe(true)
    expect(text()).toContain('3 jobs left')
    expect(cardTitle()).not.toBe('DevOps Engineer')
  })

  it('saves, skips and undoes, until everything is seen', async () => {
    const { applications, jobs, cvs } = useServices()
    jobs.jobs.find(job => job.id === seedId(2))!.source = 'import'
    await mountPage(JobSearch)
    await showDeck('Show 4 jobs')
    expect(cardTitle()).toBe('DevOps Engineer')
    const fit = Number.parseFloat(document.querySelector('[data-test="fit"]')!.textContent!.replace('~', ''))

    await click(button('Save this job'))
    await wait(260)
    expect(applications.applications.get(seedId(2))).toMatchObject({ status: 'saved', score: expect.any(Number), fit, score_version: SCORE_VERSION })
    expect(cvs.analyses).toEqual([seedId(2)])
    expect(text()).toContain('Saved · DevOps Engineer')
    await click(button('Undo'))
    expect(applications.applications.has(seedId(2))).toBe(false)
    expect(cardTitle()).toBe('DevOps Engineer')

    await click(button('Skip this job'))
    await wait(260)
    expect(applications.skipScores.get(seedId(2))).toEqual({ score: expect.any(Number), fit, score_version: SCORE_VERSION })
    expect(text()).toContain('Skipped · DevOps Engineer')
    await click(button('Undo'))
    expect(applications.skips.length).toBe(0)

    for (let i = 0; i < 4; i += 1) {
      await click(button('Skip this job'))
      await wait(260)
    }
    expect(text()).toContain('You are all caught up')
    await click(button('Bring back skipped jobs'))
    expect(applications.skips.length).toBe(0)
    expect(cardTitle()).toBeTruthy()
  })

  it('hides the undo after a while', async () => {
    useServices()
    await mountPage(JobSearch)
    await showDeck('Show 4 jobs')
    vi.useFakeTimers()
    button('Save this job').click()
    await vi.advanceTimersByTimeAsync(300)
    expect(text()).toContain('Saved · DevOps Engineer')
    await vi.advanceTimersByTimeAsync(3600)
    vi.useRealTimers()
    await settle()
    expect(text()).not.toContain('Saved · DevOps Engineer')
  })

  it('opens Prepare your CV on Tailor CV, and the job on Details', async () => {
    const { applications } = useServices()
    const { router } = await mountPage(JobSearch)
    await showDeck('Show 4 jobs')
    await click(button('Details'))
    expect(router.currentRoute.value).toMatchObject({ name: 'crashr-job', params: { id: seedId(2) } })
    await router.push('/jobs')
    await settle()
    await click(button('Tailor CV'))
    await wait(260)
    expect(router.currentRoute.value).toMatchObject({ name: 'crashr-prep', params: { id: seedId(2) } })
    expect(applications.applications.get(seedId(2))?.status).toBe('saved')
  })

  it('reacts to swipes and taps on the card', async () => {
    useServices()
    const { router } = await mountPage(JobSearch)
    await showDeck('Show 4 jobs')
    const card = () => document.querySelector<HTMLElement>('[data-test="job-card"]')!
    const pointer = (type: string, x: number, y: number) => {
      const event = new MouseEvent(type, { bubbles: true, clientX: x, clientY: y }) as unknown as PointerEvent
      card().dispatchEvent(event)
    }
    const swipe = async (dx: number, dy: number) => {
      pointer('pointerdown', 200, 300)
      pointer('pointermove', 200 + dx, 300 + dy)
      await settle(1)
      pointer('pointerup', 200 + dx, 300 + dy)
      await wait(260)
    }
    await swipe(30, 0)
    expect(cardTitle()).toBe('DevOps Engineer')
    await swipe(150, 0)
    expect(text()).toContain('Saved · DevOps Engineer')
    await swipe(-150, 0)
    expect(text()).toContain('Skipped · ')
    pointer('pointermove', 0, 0)
    pointer('pointerup', 0, 0)
    pointer('pointerdown', 200, 300)
    pointer('pointerup', 200, 300)
    await settle()
    expect(router.currentRoute.value.name).toBe('crashr-job')
    await router.push('/jobs')
    await settle()
    await swipe(0, -200)
    expect(router.currentRoute.value.name).toBe('crashr-prep')
  })

  it('fills the filters from the person’s preferences, once', async () => {
    useAllServices(sampleProfile({ city: 'Bucharest', work_modes: ['hybrid', 'onsite'], target_seniority: ['mid'] }))
    await mountPage(JobSearch)
    expect(document.querySelector<HTMLInputElement>('input[placeholder="City or country"]')!.value).toBe('Bucharest')
    expect(button('Include remote').getAttribute('aria-pressed')).toBe('false')
    expect(button('Mid').getAttribute('aria-pressed')).toBe('true')
    expect(button('Show 2 jobs')).toBeTruthy()
    await click(button('Reset filters'))
    await click(button('Show 4 jobs'))
    await click(button('Filters'))
    expect(button('Show 4 jobs')).toBeTruthy()
  })

  it('leaves a level the filters do not have, and several seniorities, alone', async () => {
    useAllServices(sampleProfile({ city: '', work_modes: ['remote'], target_seniority: ['lead'] }))
    await mountPage(JobSearch)
    expect(button('Any').getAttribute('aria-pressed')).toBe('true')
    expect([...document.querySelectorAll('button')].some(item => item.textContent?.trim() === 'Include remote')).toBe(false)
    await click(button('Iași'))
    expect(button('Include remote').getAttribute('aria-pressed')).toBe('true')
    await click(button('Include remote'))
    expect(button('Include remote').getAttribute('aria-pressed')).toBe('false')
  })

  it('reminds the person of their market, searches their country, and offers to add a job', async () => {
    useAllServices(sampleProfile({ city: '', country: 'Romania', work_modes: ['hybrid'], target_seniority: [] }))
    await mountPage(JobSearch)
    expect(document.querySelector('[data-test="market-note"]')!.textContent).toContain('From your profile: Romania · hybrid · not relocating. Change it in Profile.')
    expect(button('Anywhere in Romania').getAttribute('aria-pressed')).toBe('true')
    expect(button(/^Add a job from a link or its text/).getAttribute('href')).toBe('/jobs/add')
    await click(button('Show 4 jobs'))
    expect(text()).toContain('IT · Anywhere in Romania')
    expect(() => button('Add a job')).toThrow()
  })

  it('searches anywhere without a country, and finds nothing in another one', async () => {
    useAllServices(sampleProfile({ city: '', country: 'Moldova', work_modes: [], target_seniority: [] }))
    await mountPage(JobSearch)
    expect(document.querySelector('[data-test="market-note"]')!.textContent).toContain('Moldova')
    expect(button('No jobs match yet').disabled).toBe(true)
  })

  it('says so when jobs cannot be loaded', async () => {
    useServices()
    server.use(http.get('*/api/jobs/v1/jobs', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await mountPage(JobSearch)
    useJobSearchStore().stage = 'deck'
    await settle()
    expect(text()).toContain('We could not load jobs')
  })
})

describe('JobSearch in grid view', () => {
  it('shows the jobs as a grid by default, best match first, a page at a time, and remembers the view', async () => {
    const { jobs, applications } = useServices()
    const devops = jobs.jobs.find(job => job.id === seedId(2))!
    for (let i = 0; i < 26; i += 1) jobs.jobs.push({ ...structuredClone(devops), id: `33333333-0000-4000-8000-${String(i).padStart(12, '0')}`, title: `Platform Engineer ${i}` })
    const { router } = await mountPage(JobSearch)
    await settle()
    expect(button('Grid').getAttribute('aria-pressed')).toBe('true')
    expect(document.querySelector('[data-test="job-card"]')).toBeNull()
    expect(rows()).toHaveLength(24)
    expect(rows()[0]).toBe('DevOps Engineer at Bitdefender')
    await click(button('Show 6 more'))
    expect(rows()).toHaveLength(30)

    await click(button('Save'))
    expect(applications.applications.get(seedId(2))?.status).toBe('saved')
    expect(text()).toContain('Saved · DevOps Engineer')
    expect(rows()).toHaveLength(29)
    await click(button('Undo'))
    expect(applications.applications.has(seedId(2))).toBe(false)
    expect(rows()[0]).toBe('DevOps Engineer at Bitdefender')

    await click(button('Skip'))
    expect(text()).toContain('Skipped · DevOps Engineer')
    expect(rows()).not.toContain('DevOps Engineer at Bitdefender')
    await click(document.querySelector<HTMLButtonElement>('[data-test="job-tile"] button')!)
    expect(router.currentRoute.value.name).toBe('crashr-job')
    await router.push('/jobs')
    await settle()
    await click(button('Details'))
    expect(router.currentRoute.value.name).toBe('crashr-job')
    await router.push('/jobs')
    await settle()
    await click(button('Tailor CV'))
    expect(router.currentRoute.value.name).toBe('crashr-prep')

    await router.push('/jobs')
    await settle()
    await click(button('Swipe'))
    expect(localStorage.getItem('hoply.jobs.view')).toBe('swipe')
    expect(cardTitle()).toBeTruthy()
  })

  it('sorts and filters the grid by fit, suggests a skip under the person\'s bar, and keeps a job anyway', async () => {
    const { jobs, applications } = useServices()
    jobs.jobs.forEach((job, index) => { job.posted_at = `2026-11-${10 + index}T09:00:00Z` })
    await mountPage(JobSearch)
    await settle()
    const fits = () => [...document.querySelectorAll('[data-test="job-tile"] [data-test="fit"]')].map(tile => Number.parseFloat(tile.textContent!.replace('~', '')))
    const all = fits()
    expect(all).toHaveLength(4)
    expect(all).toEqual([...all].sort((a, b) => b - a))
    expect(all.some(fit => fit >= 4) && all.some(fit => fit < 4)).toBe(true)
    const under = all.filter(fit => fit < 4).length
    expect(document.querySelectorAll('[data-test="skip-badge"]')).toHaveLength(under)
    expect(document.querySelector('[data-test="fit-reasons"]')!.textContent).toMatch(/must-haves/)

    await click(button('Newest'))
    expect(rows()[0]).toBe(`${jobs.jobs[3]!.title} at ${jobs.jobs[3]!.company}`)
    await click(button('Best fit'))
    expect(fits()).toEqual(all)

    await click(button('4+'))
    expect(fits()).toEqual(all.filter(fit => fit >= 4))
    await click(button('My bar (4.0+)'))
    expect(fits()).toEqual(all.filter(fit => fit >= 4))
    await click(button('Any fit'))

    const tile = [...document.querySelectorAll<HTMLElement>('[data-test="job-tile"]')].find(item => item.querySelector('[data-test="skip-badge"]'))!
    const id = jobs.jobs.find(job => `${job.title} at ${job.company}` === tile.getAttribute('aria-label'))!.id
    await click(tile.querySelector<HTMLButtonElement>('[data-test="keep"]')!)
    await settle()
    expect(applications.fitOverrides.get(id)).toMatchObject({ job_id: id, score_version: SCORE_VERSION })
    expect(document.querySelectorAll('[data-test="skip-badge"]')).toHaveLength(under - 1)
    expect(tile.querySelector('[data-test="kept"]')!.textContent).toBe('Kept anyway')
    await click(button('3+'))
    await click(button('4+'))
    expect(rows()).toContain(tile.getAttribute('aria-label'))

    await click(button('Any fit'))
    const keptTile = [...document.querySelectorAll<HTMLElement>('[data-test="job-tile"]')].find(item => item.getAttribute('aria-label') === tile.getAttribute('aria-label'))!
    await click(keptTile.querySelector<HTMLButtonElement>('[data-test="unkeep"]')!)
    await settle()
    expect(applications.fitOverrides.has(id)).toBe(false)
    expect(document.querySelectorAll('[data-test="skip-badge"]')).toHaveLength(under)
  })

  it('puts a job whose ad gave no requirements after the scored ones, unscored, out of the fit filters, and skips it without a score', async () => {
    const { jobs, applications } = useServices()
    const devops = jobs.jobs.find(job => job.id === seedId(2))!
    const bare = { ...structuredClone(devops), id: '44444444-0000-4000-8000-000000000001', title: 'Specialitatea boli infecțioase', company: 'Spitalul Județean',
      must_have: [], nice_to_have: [], qualifications: [], responsibilities: [], city: '', work_mode: '' as const }
    jobs.jobs.push(bare)
    await mountPage(JobSearch)
    await settle()
    const label = `${bare.title} at ${bare.company}`
    expect(rows()).toHaveLength(5)
    expect(rows().at(-1)).toBe(label)
    const tile = () => [...document.querySelectorAll<HTMLElement>('[data-test="job-tile"]')].find(item => item.getAttribute('aria-label') === label)
    expect(tile()!.querySelector('[data-test="fit"]')!.textContent).toBe('—')
    expect(tile()!.querySelector('[data-test="fit-reasons"]')!.textContent).toBe('Not enough in the ad to score')
    expect(tile()!.querySelector('[data-test="skip-badge"]')).toBeNull()
    for (const floor of ['3+', '4+', 'My bar (4.0+)']) {
      await click(button(floor))
      expect(rows()).not.toContain(label)
    }
    await click(button('Any fit'))
    await click(tile()!.querySelector<HTMLButtonElement>('[aria-label="Skip"]')!)
    await settle()
    expect(applications.skips).toContain(bare.id)
    expect(applications.skipScores.has(bare.id)).toBe(false)
  })

  it('suggests a skip only under the bar the person set', async () => {
    useAllServices(sampleProfile({ city: '', work_modes: [], target_seniority: [], fit_threshold: 1 }))
    await mountPage(JobSearch)
    await settle()
    expect(rows()).toHaveLength(4)
    expect(document.querySelector('[data-test="skip-badge"]')).toBeNull()
    expect(button('My bar (1.0+)')).toBeTruthy()
  })

  it('says when a job could not be kept, and still suggests the skip', async () => {
    const { applications } = useServices()
    server.use(http.put('*/api/applications/v1/fit-overrides/:id', () => HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })))
    await mountPage(JobSearch)
    await settle()
    const badges = document.querySelectorAll('[data-test="skip-badge"]').length
    await click(document.querySelector<HTMLButtonElement>('[data-test="keep"]')!)
    await settle()
    expect(document.querySelector('[role="alert"]')!.textContent).toBe('Could not keep the job. Try again.')
    expect(document.querySelectorAll('[data-test="skip-badge"]')).toHaveLength(badges)
    expect(applications.fitOverrides.size).toBe(0)
  })

  it('shows a view remembered from before the grid as the grid', async () => {
    useServices()
    localStorage.setItem('hoply.jobs.view', 'list')
    await mountPage(JobSearch)
    await settle()
    expect(button('Grid').getAttribute('aria-pressed')).toBe('true')
    expect(rows()).toHaveLength(4)
  })

  it('says when the grid is all seen, and brings skipped jobs back', async () => {
    const { applications } = useServices()
    for (const n of [1, 2, 3, 4] as const) applications.skips.push(seedId(n))
    await mountPage(JobSearch)
    await settle()
    expect(text()).toContain('You are all caught up')
    const store = useJobSearchStore()
    store.query = 'devops'
    await click(button('Reset filters'))
    expect(store.query).toBe('')
    await click(button('Bring back skipped jobs'))
    expect(rows()).toHaveLength(4)
  })

  it('presses the chip of the profile’s city, whatever its spelling', async () => {
    useAllServices(sampleProfile({ city: 'București', work_modes: [], target_seniority: [] }))
    await mountPage(JobSearch)
    await settle()
    expect(button('Bucharest').getAttribute('aria-pressed')).toBe('true')
    expect(button('Iași').getAttribute('aria-pressed')).toBe('false')
  })

  it('says when the service sent only the newest of the jobs found', async () => {
    const { jobs } = useServices()
    server.use(http.get('*/api/jobs/v1/jobs', ({ request }) => {
      const answer = jobs.list(new URL(request.url).searchParams).body as { items: unknown[] }
      return HttpResponse.json({ ...answer, total: 900 })
    }))
    await mountPage(JobSearch)
    await settle()
    expect(text()).toContain('4 jobs left, from the newest 4 of 900: narrow the filters to see the rest')
  })

  it('filters the grid by when the jobs were posted, the company counts with it', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-11-24T12:00:00Z'))
    const { jobs } = useServices()
    jobs.jobs.find(job => job.id === seedId(4))!.posted_at = '2026-10-01T08:00:00Z'
    await mountPage(JobSearch)
    expect(rows()).toHaveLength(4)
    await pickPosted('Past 2 weeks')
    expect(rows()).toHaveLength(3)
    expect(text()).toContain('3 jobs left')
    expect((await companies()).map(item => item.textContent?.trim())).not.toContain('Carpathia Systems · 1')
    await closeCompanies()
    await pickPosted('Custom range')
    expect(rows()).toHaveLength(4)
    await pickDay('2026-11-01')
    await pickDay('2026-11-30')
    expect(rows()).toHaveLength(3)
    await click(input('Posted') as unknown as HTMLElement)
    await click(button('Clear dates'))
    expect(rows()).toHaveLength(4)
    await click(button('Reset filters'))
    expect(useJobSearchStore().postedFilter).toEqual({ window: 'any', from: '', to: '' })
  })

  it('picks companies from the bar above the grid, counting each job once, and keeps a pick other filters leave out', async () => {
    const { jobs } = useServices()
    const devops = jobs.jobs.find(job => job.id === seedId(2))!
    jobs.jobs.push({ ...structuredClone(devops), id: '22222222-0000-4000-8000-000000000001', city: 'Iași' })
    jobs.jobs.push({ ...structuredClone(devops), id: '22222222-0000-4000-8000-000000000002', title: 'Site Reliability Engineer', company: ' bitdefender' })
    await mountPage(JobSearch)
    expect(rows()).toHaveLength(5)
    expect((await companies()).map(item => item.textContent?.trim())).toEqual([
      'Bitdefender · 2', 'Amazon · 1', 'Capgemini Romania · 1', 'Carpathia Systems · 1',
    ])
    await closeCompanies()
    await pickCompany('Bitdefender · 2')
    expect(rows()).toHaveLength(2)
    expect(text()).toContain('2 jobs left')
    await pickCompany('Amazon · 1')
    expect(rows()).toHaveLength(3)
    await click(button('Cluj-Napoca'))
    expect(rows()).toHaveLength(0)
    expect(useJobSearchStore().companies).toEqual(['Bitdefender', 'Amazon'])
    expect((await companies()).map(item => item.textContent?.trim())).toEqual(['Carpathia Systems · 1', 'Amazon · 0', 'Bitdefender · 0'])
    await closeCompanies()
    await click(button('Reset filters'))
    expect(useJobSearchStore().companies).toEqual([])
    expect(rows()).toHaveLength(5)
  })

  it('filters from the bar above the grid, and offers to add a job', async () => {
    useServices()
    await mountPage(JobSearch)
    await settle()
    expect(document.querySelector('[data-test="filter-bar"]')).toBeTruthy()
    expect(rows()).toHaveLength(4)
    await click(button('Bucharest'))
    expect(rows()).toHaveLength(2)
    expect(button('Include remote').getAttribute('aria-pressed')).toBe('true')
    await click(button('Include remote'))
    await click(button('Backend'))
    expect(rows()).toEqual(['Software Engineer at Amazon'])
    await click(button('Senior'))
    expect(text()).toContain('You are all caught up')
    await click(button('Reset filters'))
    await type(document.querySelector<HTMLInputElement>('input[placeholder="Job title, skill or company"]')!, 'devops')
    expect(rows()).toHaveLength(4)
    await wait(SEARCH_DELAY_MS + 50)
    expect(rows()).toHaveLength(2)
    expect(() => button('Filters')).toThrow()
  })
})

describe('JobSearch by field of work', () => {
  /** A person who picked IT and Accounting, with an accounts payable job next to the four IT ones. */
  function twoFields() {
    const services = useAllServices(sampleProfile({ city: '', work_modes: [], target_seniority: [], domains: ['it', 'accounting'] }))
    services.jobs.jobs.push({ ...structuredClone(services.jobs.jobs[0]!), id: '33333333-0000-4000-8000-000000000001', title: 'Accounts Payable Specialist',
      areas: ['Payables'], domains: ['accounting'] })
    return services
  }

  it('shows the fields the person picked as tabs, each with its own areas, and keeps the search in them', async () => {
    twoFields()
    await mountPage(JobSearch)
    expect(button('All').getAttribute('aria-pressed')).toBe('true')
    expect(text()).toContain('Pick a field above to filter by its areas.')
    expect(text()).toContain('5 jobs left')
    expect(document.querySelector('[data-test="domain-filter"] a')).toBeNull()
    expect(document.querySelector('[data-test="change-fields"]')?.getAttribute('href')).toBe('/preferences')
    expect(document.querySelector('[data-test="change-fields"]')?.getAttribute('aria-label')).toBe('Change your fields')

    await click(button('Accounting'))
    expect(button('Accounting').getAttribute('aria-pressed')).toBe('true')
    expect(text()).toContain('Filters for Accounting')
    expect(text()).toContain('1 job left')
    await click(button('Payables (AP)'))
    expect(button('Payables (AP)').getAttribute('aria-pressed')).toBe('true')
    expect(text()).toContain('1 job left')

    await click(button('IT'))
    expect(text()).toContain('Filters for IT')
    expect(button('Backend').getAttribute('aria-pressed')).toBe('false')
    expect(text()).toContain('4 jobs left')
    await click(button('Reset filters'))
    expect(button('All').getAttribute('aria-pressed')).toBe('true')
  })

  it('leaves a field the person no longer picks', async () => {
    twoFields()
    await mountPage(JobSearch)
    await click(button('Accounting'))
    const search = useJobSearchStore()
    search.domains = ['it']
    await settle()
    expect(search.domain).toBe('')
    expect(search.shownDomain).toBe('it')
    expect(document.querySelector('[data-test="domain-filter"] [aria-pressed]')).toBeTruthy()
  })

  it('speaks Romanian', async () => {
    twoFields()
    setLocale('ro')
    await mountPage(JobSearch)
    expect(button('Toate').getAttribute('aria-pressed')).toBe('true')
    expect(text()).toContain('Caută joburi')
    expect(text()).toContain('5 joburi rămase')
    await click(button('Contabilitate'))
    expect(text()).toContain('Filtre pentru Contabilitate')
    expect(button('Furnizori (AP)')).toBeTruthy()
    expect(text()).toContain('1 job rămas')
    expect(button('Oricare').getAttribute('aria-pressed')).toBe('true')
    await click(button('București'))
    expect(button('București').getAttribute('aria-pressed')).toBe('true')
    await click(button('Oriunde în Romania'))
    expect(useJobSearchStore().summary).toBe('Contabilitate · Oriunde în Romania')
    expect(input('Companie').textContent).toContain('Orice companie')
    await pickPosted('Interval personalizat', 'Publicat')
    expect(document.querySelector('[data-test="posted-range"]')).not.toBeNull()
    expect(button('Șterge datele')).toBeTruthy()
    await pickPosted('Ultima lună', 'Publicat')
    expect(useJobSearchStore().summary).toBe('Contabilitate · Oriunde în Romania · Ultima lună')
    await pickPosted('Oricând', 'Publicat')
    useJobSearchStore().companies = ['A', 'B']
    expect(useJobSearchStore().summary).toBe('Contabilitate · Oriunde în Romania · 2 companii')
  })
})
