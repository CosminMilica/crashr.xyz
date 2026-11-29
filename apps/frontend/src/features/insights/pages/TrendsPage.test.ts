import { afterEach, describe, expect, it } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { useJobSearchStore } from '@/features/jobs/stores/search'
import { button, choose, click, hold, input, mountPage, settle, useServices } from '@/test/crashr'
import { sampleProfile } from '@/test/profile-service'
import TrendsPage from './TrendsPage.vue'

const text = () => document.body.textContent ?? ''
const part = (id: string) => document.querySelector(`[data-test="${id}"]`)?.textContent ?? ''
const rows = (id: string, selector = 'li') => [...document.querySelectorAll(`[data-test="${id}"] ${selector}`)].map(item => item.textContent?.trim())
const days = (n: number) => Array.from({ length: n }, (_, index) => ({ day: `2026-11-${String(index + 10).padStart(2, '0')}`, open: 700 + index * 10, new: 5, closed: 1 }))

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
      'Python100%You have it', 'Terraform100%Missing', 'AWS50%Missing', 'Docker50%You have it', 'Git50%You have it',
      'Kubernetes50%Missing', 'Linux50%You have it', 'RBAC50%Missing', 'Snowflake50%Missing', 'SQL50%You have it',
    ])
    expect(rows('learn-next', 'ol li')).toEqual(['TerraformAsked in 2 of 2 jobs', 'AWSAsked in 1 of 2 jobs', 'KubernetesAsked in 1 of 2 jobs'])
    expect(rows('kinds-of-work')).toEqual(['CI/CD 100%', 'Monitoring 100%', 'Infrastructure as Code 50%'])
    expect(part('roles')).toBe('Roles in DevOpsDevOps2Most common titlesDevOps Engineer1Snowflake Administrator DevOps1')
    expect(rows('compare', 'button')).toEqual(['DevOps2+1 this week', 'Backend1+1 this week', 'Data1', 'Sysadmin1+1 this week'])
    expect(document.querySelector('[data-test="compare"] [aria-current="true"]')?.textContent).toContain('DevOps')
    expect(part('trend-soon')).toBe('Trends build from the first snapshot, taken on 28 November 2026. Come back in a week to see how the market moves.')
    expect(document.querySelector(['kpis', 'learn-next', 'skills-tools', 'kinds-of-work', 'roles', 'compare', 'trend'].map(id => `[data-test="${id}"] [style]`).join(', '))).toBeNull()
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
    expect(options.slice(0, 4)).toEqual(['DevOps · 2', 'Backend · 1', 'Data · 1', 'Sysadmin · 1'])
    expect(options).toHaveLength(13)
    expect(options).not.toContain('Payables (AP) · 0')
    await choose('Position', 'Sysadmin · 1')
    expect(router.currentRoute.value.query.area).toBe('Sysadmin')
    expect(part('roles')).toBe('Roles in SysadminSystem Administrator1')
    await click(document.querySelector<HTMLElement>('[role="switch"]')!)
    const all = await positions()
    expect(all).toHaveLength(35)
    expect(all).toContain('Payables (AP) · 0')
  })

  it('switches position from the comparison, and says when one has no jobs', async () => {
    useServices()
    const { router } = await mountPage(TrendsPage, { at: '/trends' })
    await click(button(/^Backend1/))
    expect(router.currentRoute.value.query.area).toBe('Backend')
    expect(part('kpi-open')).toBe('Open jobs1')
    expect(document.querySelector('[data-test="compare"] [aria-current="true"]')?.textContent).toContain('Backend')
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
    expect(await positions()).toHaveLength(35)
    expect(document.querySelector('[role="switch"]')).toBeNull()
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

  it('draws the open jobs per day from a week of snapshots, and notes the first day before that', async () => {
    const { jobs } = useServices()
    jobs.trend.push(...days(3))
    await mountPage(TrendsPage, { at: '/trends' })
    expect(part('trend-soon')).toContain('taken on 10 November 2026')
    document.body.innerHTML = ''

    jobs.trend.push(...days(8).slice(3))
    await mountPage(TrendsPage, { at: '/trends' })
    const chart = document.querySelector<HTMLElement>('[data-test="trend-chart"]')!
    expect(document.querySelector('[data-test="trend-soon"]')).toBeNull()
    expect(part('trend-readout')).toBe('17 Nov: 770 open jobs')
    expect(document.querySelectorAll('[data-test="trend"] tbody tr')).toHaveLength(8)
    chart.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true }))
    await settle()
    expect(part('trend-readout')).toBe('16 Nov: 760 open jobs')
    chart.dispatchEvent(new PointerEvent('pointermove', { clientX: 10, bubbles: true }))
    chart.getBoundingClientRect = () => ({ left: 0, width: 700, top: 0, height: 100, right: 700, bottom: 100, x: 0, y: 0, toJSON: () => ({}) })
    chart.dispatchEvent(new PointerEvent('pointermove', { clientX: 0, bubbles: true }))
    await settle()
    expect(part('trend-readout')).toBe('10 Nov: 700 open jobs')
    expect(document.querySelectorAll('[data-test="trend-chart"] line')).toHaveLength(3)
    expect(document.querySelector('[data-test="trend"] [style]')).toBeNull()
    chart.dispatchEvent(new PointerEvent('pointerleave'))
    await settle()
    expect(part('trend-readout')).toBe('17 Nov: 770 open jobs')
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
    expect(part('trend-soon')).toContain('28 noiembrie 2026')
  })
})
