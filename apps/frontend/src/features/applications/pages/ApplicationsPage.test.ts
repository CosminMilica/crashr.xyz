import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { button, click, mountPage, settle, useServices } from '@/test/crashr'
import ApplicationsPage from './ApplicationsPage.vue'
import { seedId } from '@/test/jobs-seed'

const text = () => document.body.textContent ?? ''
const stage = (id: string) => document.querySelector<HTMLElement>(`[data-test="stage-${id}"]`)!
const titles = (id: string) => [...stage(id).querySelectorAll('h3')].map(title => title.textContent?.trim())
const since = () => [...document.querySelectorAll('[data-test="since"]')].map(line => line.textContent?.trim())
const field = (selector: string) => document.querySelector<HTMLInputElement | HTMLTextAreaElement>(`[data-test="${selector}"] input, input[data-test="${selector}"], [data-test="${selector}"] textarea, textarea[data-test="${selector}"]`)!
async function type(element: HTMLInputElement | HTMLTextAreaElement, value: string) {
  element.value = value
  element.dispatchEvent(new Event('input', { bubbles: true }))
  await settle()
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
  vi.setSystemTime(new Date('2026-12-03T10:00:00Z'))
})

afterEach(() => {
  vi.useRealTimers()
  document.body.innerHTML = ''
})

describe('ApplicationsPage', () => {
  it('shows the jobs with a CV by stage, and marks one as applied', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    applications.track(seedId(2), 'cv_ready')
    applications.track(seedId(3), 'applied')
    const { router } = await mountPage(ApplicationsPage)
    expect(titles('cv_ready')).toHaveLength(1)
    expect(titles('applied')).toHaveLength(1)
    expect(text()).not.toContain('Snowflake Administrator DevOps')
    expect(since()).toEqual(['CV ready 25 Nov', 'Applied 25 Nov · waiting for a reply'])
    expect(text()).toContain('2 applications open, 0 in talks.')
    expect(button('CV ready 1').getAttribute('aria-pressed')).toBe('true')
    expect(stage('applied').classList.contains('hidden')).toBe(true)
    expect(stage('closed').classList.contains('min-[900px]:hidden')).toBe(true)

    await click(button('Applied 1'))
    expect(stage('applied').classList.contains('hidden')).toBe(false)
    expect(stage('cv_ready').classList.contains('hidden')).toBe(true)

    await click(button('View CV'))
    expect(router.currentRoute.value.name).toBe('crashr-cv')

    await click(button('I applied'))
    expect(applications.applications.get(seedId(2))?.status).toBe('applied')
    await vi.waitFor(() => expect(titles('applied')).toHaveLength(2))
    expect(stage('cv_ready').textContent).toContain('No CV waiting to be sent.')
  })

  it('records the contact and an interview, and shows it in Up next and on the card', async () => {
    const { applications, jobs } = useServices()
    applications.track(seedId(3), 'applied')
    const job = jobs.jobs.find(item => item.id === seedId(3))!
    await mountPage(ApplicationsPage)
    expect(document.querySelector('[data-test="up-next"]')).toBeNull()

    await click(button('They contacted me'))
    expect(document.querySelector('[data-test="contacted-dialog"]')).not.toBeNull()
    expect(text()).toContain(`${job.title} · ${job.company}`)
    await click(button('Phone'))
    await type(document.querySelector<HTMLTextAreaElement>('[data-test="contacted-dialog"] textarea')!, 'Ana from HR called')
    await click(button('Save'))
    await vi.waitFor(() => expect(applications.applications.get(seedId(3))).toMatchObject({ status: 'contacted', contact_channel: 'phone', contact_note: 'Ana from HR called' }))

    await vi.waitFor(() => expect(document.querySelector('[data-test="interview-form"]')).not.toBeNull())
    await click(button('Save interview'))
    expect(text()).toContain('Pick a date and a time.')
    await type(field('interview-date'), '2026-12-05')
    await type(field('interview-time'), '11:00')
    await click(button('Technical'))
    await click(button('Save interview'))
    await vi.waitFor(() => expect(applications.interviews.get(seedId(3))).toHaveLength(1))
    expect(applications.interviews.get(seedId(3))![0]).toMatchObject({ round: 'technical', format: 'video', minutes: 60 })
    expect(applications.applications.get(seedId(3))?.status).toBe('interview')

    await vi.waitFor(() => expect(document.querySelector('[data-test="up-next"]')?.textContent).toContain(`Technical interview · ${job.company}`))
    expect(document.querySelector('[data-test="up-next"]')?.textContent).toContain('in 2 days')
    await vi.waitFor(() => expect(titles('in_talks')).toContain(job.title))
    expect(stage('in_talks').querySelector('[data-test="next-interview"]')?.textContent).toContain('Technical interview · Video')
    expect(stage('in_talks').textContent).toContain('Contacted 25 Nov · Phone')
    expect(document.querySelector('[data-test="history"]')?.textContent).toContain('Contacted 25 Nov')
  })

  it('saves the notes when the field is left, and closes an application with its outcome', async () => {
    const { applications, jobs } = useServices()
    applications.track(seedId(3), 'applied', 'contacted')
    const job = jobs.jobs.find(item => item.id === seedId(3))!
    await mountPage(ApplicationsPage)
    await click(button(job.title))
    expect(button('Prepare for the interview').getAttribute('href')).toBe(`/jobs/${seedId(3)}/interview`)
    const notes = field('notes')
    await type(notes, 'Salary talk next week')
    notes.dispatchEvent(new Event('blur'))
    await vi.waitFor(() => expect(applications.applications.get(seedId(3))?.note).toBe('Salary talk next week'))

    await click(button('Got an offer'))
    await vi.waitFor(() => expect(applications.applications.get(seedId(3))?.status).toBe('offer'))
    await click(button('Close application'))
    await click(button('Offer accepted'))
    await vi.waitFor(() => expect(applications.applications.get(seedId(3))).toMatchObject({ status: 'closed', outcome: 'accepted' }))
    await vi.waitFor(() => expect(titles('closed')).toContain(job.title))
    expect(button('Show closed (1)')).toBeTruthy()
    await click(button('Show closed (1)'))
    await click(button(job.title))
    expect(document.querySelector('[data-test="prepare-interview"]')).toBeNull()
  })

  it('asks about an application with no answer for two weeks, and keeps closed ones aside', async () => {
    vi.setSystemTime(new Date('2026-12-10T10:00:00Z'))
    const { applications } = useServices()
    applications.track(seedId(3), 'applied')
    applications.track(seedId(4), 'applied', 'closed')
    await mountPage(ApplicationsPage)
    expect(stage('applied').querySelector('[data-test="quiet"]')?.textContent).toContain('No reply for 14 days.')
    expect(stage('closed').textContent).toContain('Rejected')
    await click(button('Show closed (1)'))
    expect(stage('closed').classList.contains('min-[900px]:flex')).toBe(true)
    await click(button('Hide closed'))

    await click(button('No reply'))
    await vi.waitFor(() => expect(applications.applications.get(seedId(3))).toMatchObject({ status: 'closed', outcome: 'no_reply' }))
    await vi.waitFor(() => expect(button('Show closed (2)')).toBeTruthy())
  })

  it('shows every card of a column in a box that scrolls on a wide screen', async () => {
    const { applications } = useServices()
    for (const id of [1, 2, 3, 4] as const) applications.track(seedId(id), 'cv_ready')
    await mountPage(ApplicationsPage)
    const cards = document.querySelector<HTMLElement>('[data-test="cards-cv_ready"]')!
    expect(cards.querySelectorAll('article')).toHaveLength(4)
    expect(cards.className).toContain('min-[900px]:overflow-y-auto')
    expect(document.querySelector('[data-test="cards-applied"]')).toBeNull()
    expect(text()).not.toMatch(/Show \d+ more/)
  })

  it('points to Saved while nothing has a CV yet', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    await mountPage(ApplicationsPage)
    expect(text()).toContain('No applications yet. Prepare a CV for a saved job and it shows up here.')
    expect(button('Go to saved jobs').getAttribute('href')).toBe('/saved')
    expect(text()).toContain('Applications')
  })

  it('speaks Romanian, and switches language live', async () => {
    const { applications } = useServices()
    applications.track(seedId(2), 'cv_ready')
    applications.track(seedId(3), 'applied')
    await mountPage(ApplicationsPage)
    setLocale('ro')
    await vi.waitFor(() => expect(text()).toContain('Aplicări'))
    expect(text()).toContain('De la CV-ul gata până la răspuns. 2 aplicări deschise, 0 în discuții.')
    expect(since()).toEqual(['CV gata pe 25 nov.', 'Aplicat pe 25 nov. · aștepți răspuns'])
    expect(button('CV gata 1').getAttribute('aria-pressed')).toBe('true')
    expect(button('Am aplicat')).toBeTruthy()
    expect(button('Vezi CV-ul')).toBeTruthy()
    expect(button('M-au contactat')).toBeTruthy()
    expect(stage('applied').getAttribute('aria-label')).toBe('Aplicat')
    setLocale('en')
    await vi.waitFor(() => expect(button('I applied')).toBeTruthy())
  })

  it('points to Saved in Romanian while nothing has a CV yet', async () => {
    setLocale('ro')
    useServices()
    await mountPage(ApplicationsPage)
    expect(text()).toContain('Încă nu ai aplicări. Pregătește un CV pentru un job salvat și apare aici.')
    expect(button('Mergi la joburile salvate').getAttribute('href')).toBe('/saved')
  })

  it('says when the applications cannot be loaded', async () => {
    const { applications } = useServices()
    applications.track(seedId(2), 'cv_ready')
    server.use(http.get('*/api/jobs/v1/jobs', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await mountPage(ApplicationsPage)
    await vi.waitFor(() => expect(text()).toContain('We could not load your applications'))
  })
})
