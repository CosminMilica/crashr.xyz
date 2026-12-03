import { afterEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { useJobSearchStore } from '@/features/jobs/stores/search'
import { button, choose, click, hold, input, mountPage, settle, track, useServices } from '@/test/crashr'
import { sampleProfile } from '@/test/profile-service'
import TrendsPage from './TrendsPage.vue'

const text = () => document.body.textContent ?? ''
const part = (id: string) => document.querySelector(`[data-test="${id}"]`)?.textContent ?? ''
const rows = (id: string, selector = 'li') => [...document.querySelectorAll(`[data-test="${id}"] ${selector}`)].map(item => item.textContent?.trim())
const days = (n: number) => Array.from({ length: n }, (_, index) => ({ day: `2026-11-${String(29 - n + index).padStart(2, '0')}`, open: 700 + index * 10, new: 5, closed: 1 }))

/** The picker's options, read by opening it with the keyboard. */
async function positions() {
  const trigger = input('Position') as unknown as HTMLElement
  trigger.focus()
  trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await settle()
  const options = [...document.querySelectorAll('[role="option"]')].map(item => item.textContent?.trim())
  trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
  await settle()
  return options
}

function asked() {
  const seen: string[] = []
  server.events.on('request:start', ({ request }) => {
    const url = new URL(request.url)
    if (url.pathname.endsWith('/insights')) seen.push(url.search)
  })
  return seen
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('TrendsPage', () => {
  it('opens on the busiest position of the person’s fields, with what it asks for and what to learn next', async () => {
    useServices()
    const seen = asked()
    await mountPage(TrendsPage, { at: '/trends' })
    expect(seen).toEqual(['?days=90', '?area=DevOps&days=90'])
    expect(text()).toContain('Market trends')
    expect(part('kpi-open')).toBe('Open jobs2')
    expect(part('kpi-new')).toBe('New this week1')
    expect(part('kpi-closed')).toBe('Closed this week0')
    expect(part('kpi-share')).toBe('Of all open jobs50%2 of 4 open jobs')
    expect(part('have-of')).toBe('You have 5 of the top 10')
    expect(rows('skills-tools', '[data-test="skill"]')).toEqual([
      'Python100%+1You have it', 'Terraform100%+1Missing', 'AWS50%+1Missing', 'Docker50%+1You have it',
      'Git50%You have it', 'Kubernetes50%+1Missing', 'Linux50%+1You have it', 'RBAC50%Missing', 'Snowflake50%Missing', 'SQL50%You have it',
    ])
    expect(rows('learn-next', 'ol li')).toEqual(['TerraformAsked in 2 of 2 jobs', 'AWSAsked in 1 of 2 jobs', 'KubernetesAsked in 1 of 2 jobs'])
    expect(rows('kinds-of-work')).toEqual(['CI/CD 100%', 'Monitoring 100%', 'Infrastructure as Code 50%'])
    expect(part('roles')).toBe('Roles in DevOpsDevOps2Most common titlesDevOps Engineer1Snowflake Administrator DevOps1')
    expect(document.querySelector('[data-test="open-panel"]')).toBeNull()
    expect(rows('trend-legend')).toEqual(['New postings'])
    expect(document.querySelector(['trend', 'kpis', 'learn-next', 'skills-tools', 'kinds-of-work', 'roles', 'level-location'].map(id => `[data-test="${id}"] [style]`).join(', '))).toBeNull()
    expect([...document.querySelectorAll('section[data-test]')].map(item => item.getAttribute('data-test'))).toEqual(['trend', 'skills-tools', 'level-location', 'learn-next', 'roles', 'kinds-of-work'])
    expect(['skills-tools', 'learn-next', 'level-location', 'roles'].map(id => document.querySelector(`[data-test="${id}"]`)?.className.match(/\border-(\d)\b/)?.[1])).toEqual(['1', '2', '3', '4'])
    expect(document.querySelector('[data-test="skills-scroll"]')?.className).toContain('overflow-y-auto')
    expect(document.querySelector('[data-test="roles-list"]')?.className).not.toContain('overflow')
    expect(document.querySelector('[data-test="skills-tools"]')?.className).toContain('md:h-[27rem]')
    expect(text()).not.toContain('Compare positions')
    expect(text()).not.toContain('Skill trends')
  })

  it('splits a position into its role families, the titles in none of them last, and keeps its five most common titles', async () => {
    const { jobs } = useServices()
    const titles = ['Cloud Engineer', 'Cloud Architect', 'Site Reliability Engineer', 'Release Manager', 'Platform Engineer', 'Build Engineer']
    titles.forEach((title, index) => jobs.jobs.push({ ...structuredClone(jobs.jobs[1]!), id: `00000000-0000-4000-8000-1${index}`, title, must_have: ['Linux'], areas: ['DevOps'] }))
    await mountPage(TrendsPage, { at: '/trends' })
    expect(rows('families')).toEqual(['Cloud2', 'DevOps2', 'Platform1', 'SRE1', 'Other titles2'])
    expect(document.querySelectorAll('[data-test="families"] svg')).toHaveLength(5)
    expect(rows('titles')).toHaveLength(5)
    expect(document.querySelector('[data-test="roles"] [style]')).toBeNull()
  })

  it('shows the position’s level, work mode and top cities', async () => {
    const { jobs } = useServices()
    jobs.jobs[0]!.level = ''
    await mountPage(TrendsPage, { at: '/trends' })
    expect(rows('levels')).toEqual(['Mid150%', 'Not stated150%'])
    expect(rows('work-modes')).toEqual(['Hybrid150%', 'On-site150%'])
    expect(rows('cities')).toEqual(['Bucharest1', 'Iași1'])
    const parts = [...document.querySelectorAll('[data-test="levels"] rect')]
    expect(parts.map(part => [part.getAttribute('class'), Number(part.getAttribute('width')).toFixed(1)])).toEqual([['fill-crashr-400', '49.6'], ['fill-ink-600', '49.6']])
    expect(document.querySelector('[data-test="level-location"] [style]')).toBeNull()
  })

  it('opens on the position in the address, else on Find jobs’ one area', async () => {
    useServices()
    await mountPage(TrendsPage, { at: '/trends?area=Backend' })
    expect(part('kpi-open')).toBe('Open jobs1')
    expect(part('roles')).toBe('Roles in BackendJava1Most common titlesSoftware Engineer1')
    document.body.innerHTML = ''

    useServices()
    await mountPage(TrendsPage, { at: '/trends' })
    useJobSearchStore().areas = ['Data']
    await settle()
    expect(part('roles')).toContain('Roles in Data')
    useJobSearchStore().areas = ['Data', 'Backend']
    await settle()
    expect(part('roles')).toContain('Roles in DevOps')
  })

  it('offers the person’s fields’ positions with their counts, and every field on request', async () => {
    useServices()
    const { router } = await mountPage(TrendsPage, { at: '/trends' })
    const options = await positions()
    expect(options.slice(0, 5)).toEqual(['All positions · 4', 'DevOps · 2', 'Backend · 1', 'Data · 1', 'Sysadmin · 1'])
    expect(options).toHaveLength(14)
    expect(options).not.toContain('Payables (AP) · 0')
    await choose('Position', 'Sysadmin · 1')
    expect(router.currentRoute.value.query.area).toBe('Sysadmin')
    expect(part('roles')).toBe('Roles in SysadminSystem Administrator1')
    await click(document.querySelector<HTMLElement>('[role="switch"]')!)
    const all = await positions()
    expect(all).toHaveLength(36)
    expect(all[0]).toBe('All positions · 4')
    expect(all).toContain('Payables (AP) · 0')
  })

  it('follows the position in the address, and says when one has no jobs', async () => {
    useServices()
    const { router } = await mountPage(TrendsPage, { at: '/trends' })
    await router.replace({ query: { area: 'Backend' } })
    await settle()
    expect(part('kpi-open')).toBe('Open jobs1')
    expect(part('learn-next')).toContain('Java')
    await router.replace({ query: { area: 'Payables' } })
    await settle()
    expect(part('position-empty')).toContain('No open jobs in this position right now.')
    const toggle = document.querySelector<HTMLButtonElement>('[role="switch"]')!
    expect(toggle.getAttribute('aria-checked')).toBe('true')
    expect(toggle.disabled).toBe(true)
  })

  it('shows a person with every field all positions, without the toggle', async () => {
    useServices(sampleProfile({ domains: [] }))
    await mountPage(TrendsPage, { at: '/trends' })
    expect(await positions()).toHaveLength(36)
    expect(document.querySelector('[role="switch"]')).toBeNull()
  })

  it('opens what to learn for the position', async () => {
    useServices()
    const { router } = await mountPage(TrendsPage, { at: '/trends' })
    await click(button('See the roadmap'))
    expect(router.currentRoute.value.name).toBe('crashr-learn')
    expect(router.currentRoute.value.query.area).toBe('DevOps')
  })

  it('takes the person to Find jobs filtered to the position', async () => {
    useServices()
    const { router } = await mountPage(TrendsPage, { at: '/trends' })
    await click(button('See DevOps jobs'))
    expect(router.currentRoute.value.name).toBe('crashr-jobs')
    const search = useJobSearchStore()
    expect(search.areas).toEqual(['DevOps'])
    expect(search.domain).toBe('it')
    expect(search.stage).toBe('deck')
  })

  it('says when the person has every top tool', async () => {
    useServices(sampleProfile({ skills: ['Python', 'Terraform', 'AWS', 'Docker', 'Git', 'Kubernetes', 'Linux', 'RBAC', 'Snowflake', 'SQL'] }))
    await mountPage(TrendsPage, { at: '/trends' })
    expect(part('have-of')).toBe('You have 10 of the top 10')
    expect(part('learn-next')).toContain('You have every top tool DevOps jobs ask for.')
  })

  it('draws open jobs and new postings as two panels over the same days', async () => {
    const { jobs } = useServices()
    jobs.trend.push(...days(8))
    await mountPage(TrendsPage, { at: '/trends' })
    expect(part('trend')).toMatch(/^Job trends · DevOps/)
    expect(rows('trend-legend')).toEqual(['Open jobs', 'New postings'])
    expect(document.querySelector('[data-test="open-soon"]')).toBeNull()
    expect(document.querySelector('[data-test="open-panel"] path')).not.toBeNull()
    expect(document.querySelectorAll('[data-test="new-panel"] [data-test="bar"]')).toHaveLength(2)
    expect(document.querySelectorAll('[data-test="tick"]')).toHaveLength(5)
    expect([...document.querySelectorAll('[data-test="tick"]')].map(item => item.textContent).at(0)).toBe('31 Aug')
    expect([...document.querySelectorAll('[data-test="tick"]')].map(item => item.textContent).at(-1)).toBe('28 Nov')
    expect(text()).not.toContain('No. of jobs')
    expect(document.querySelectorAll('[data-test="trend"] tbody tr')).toHaveLength(90)
    expect(document.querySelector('[data-test="trend"] div.sr-only > table')).not.toBeNull()
    expect(part('trend-readout')).toBe('28 Nov: 770 open jobs · 0 new postings')
    const chart = document.querySelector<HTMLElement>('[data-test="trend-chart"]')!
    chart.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true }))
    await settle()
    expect(part('trend-readout')).toBe('27 Nov: 760 open jobs · 0 new postings')
    chart.dispatchEvent(new PointerEvent('pointermove', { clientX: 10, bubbles: true }))
    chart.getBoundingClientRect = () => ({ left: 0, width: 600, top: 0, height: 100, right: 600, bottom: 100, x: 0, y: 0, toJSON: () => ({}) })
    chart.dispatchEvent(new PointerEvent('pointermove', { clientX: 0, bubbles: true }))
    await settle()
    expect(part('trend-readout')).toBe('31 Aug: 0 new postings')
    expect(document.querySelectorAll('[data-test="new-panel"] rect')).toHaveLength(1)
    chart.dispatchEvent(new PointerEvent('pointerleave'))
    await settle()
    expect(part('trend-readout')).toBe('28 Nov: 770 open jobs · 0 new postings')
  })

  it('sums the postings by week, and asks for another period', async () => {
    const { jobs } = useServices()
    jobs.trend.push(...days(8))
    const asked = track('get', /\/api\/jobs\/v1\/insights$/)
    await mountPage(TrendsPage, { at: '/trends' })
    const daily = document.querySelectorAll('[data-test="trend"] tbody tr').length
    await click(button('Weeks'))
    const weeks = document.querySelectorAll('[data-test="trend"] tbody tr')
    expect(weeks.length).toBeLessThan(daily)
    expect(weeks.length).toBeGreaterThanOrEqual(13)
    expect(part('trend-readout')).toMatch(/^Week of \d{1,2} [A-Z][a-z]{2}: 770 open jobs · \d+ new postings$/)
    expect(rows('trend-legend')).toEqual(['New postings a week'])
    expect(document.querySelector('[data-test="open-panel"]')).toBeNull()
    expect(button('Weeks').getAttribute('aria-pressed')).toBe('true')

    await click(button('30 days'))
    await vi.waitFor(() => expect(asked.seen.length).toBeGreaterThan(0))
    expect(button('30 days').getAttribute('aria-pressed')).toBe('true')
    asked.stop()
  })

  it('shows the whole market under All positions', async () => {
    useServices()
    const { router } = await mountPage(TrendsPage, { at: '/trends' })
    await choose('Position', 'All positions · 4')
    expect(router.currentRoute.value.query.area).toBe('all')
    expect(part('trend')).toMatch(/^Job trends · All positions/)
    expect(part('all-hint')).toContain('The whole market crashr imports')
    expect(part('kpi-open')).toBe('Open jobs4')
    expect(part('kpi-positions')).toMatch(/^Positions with open jobs\d+in \d+ fields?$/)
    expect(document.querySelector('[data-test="kpi-share"]')).toBeNull()
    expect(part('skills-tools')).toMatch(/^Skills the jobs ask for/)
    expect(document.querySelector('[data-test="learn"]')).toBeNull()
    await click(button('See all jobs'))
    expect(router.currentRoute.value.name).toBe('crashr-jobs')
  })

  it('shows only the postings until the open jobs line has seven days, and leaves out postings the service does not send', async () => {
    const { jobs } = useServices()
    jobs.trend.push(...days(6))
    await mountPage(TrendsPage, { at: '/trends' })
    expect(document.querySelector('[data-test="open-panel"]')).toBeNull()
    expect(rows('trend-legend')).toEqual(['New postings'])
    expect(document.querySelector('[data-test="new-panel"]')).not.toBeNull()
    document.body.innerHTML = ''

    jobs.trend.unshift(...days(7).slice(0, 1))
    server.use(http.get('*/api/jobs/v1/insights', ({ request }) => {
      const answer = jobs.insights(new URL(request.url).searchParams).body as Record<string, unknown>
      return HttpResponse.json({ ...answer, postings: undefined })
    }))
    await mountPage(TrendsPage, { at: '/trends' })
    expect(document.querySelector('[data-test="new-panel"]')).toBeNull()
    expect(rows('trend-legend')).toEqual(['Open jobs'])
    expect(document.querySelectorAll('[data-test="tick"]').length).toBeGreaterThan(0)
  })

  it('waits, fails and says when there is nothing yet', async () => {
    useServices()
    const gate = hold('get', '*/api/jobs/v1/insights')
    await mountPage(TrendsPage, { at: '/trends' })
    expect(document.querySelector('.animate-pulse')).not.toBeNull()
    gate.release()
    document.body.innerHTML = ''

    server.use(http.get('*/api/jobs/v1/insights', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await mountPage(TrendsPage, { at: '/trends' })
    expect(text()).toContain('We could not load the market trends')
    document.body.innerHTML = ''

    server.use(http.get('*/api/jobs/v1/insights', () => HttpResponse.json({ as_of: '2026-11-28T17:00:00Z', open: 0, new_7d: 0, closed_7d: 0, areas: [], skills: [], trend: [] })))
    await mountPage(TrendsPage, { at: '/trends' })
    expect(part('trends-empty')).toContain('No imported jobs yet')
  })

  it('speaks Romanian', async () => {
    setLocale('ro')
    useServices()
    await mountPage(TrendsPage, { at: '/trends' })
    expect(text()).toContain('Tendințe pe piață')
    expect(part('kpi-share')).toBe('Din toate joburile deschise50%2 din 4 joburi deschise')
    expect(part('have-of')).toBe('Ai 5 din primele 10')
    expect(part('learn-next')).toContain('Cerută în 2 din 2 joburi')
    expect(part('roles')).toMatch(/^Roluri în DevOps/)
    expect(part('trend')).toMatch(/^Evoluția joburilor/)
    expect(part('trend-readout')).toBe('28 nov.: 0 anunțuri noi')
    expect(part('level-location')).toMatch(/^Nivel și locație/)
    expect(rows('work-modes')).toEqual(['Hibrid150%', 'La birou150%'])
  })
})
