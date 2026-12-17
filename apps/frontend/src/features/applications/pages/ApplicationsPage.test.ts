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
/** Switches to Up next or to the board. */
const show = (view: 'next' | 'board') => click(document.querySelector<HTMLElement>(`[data-test="view-${view}"]`)!)
/** Shows one stage of the list, or the active ones. */
const filter = (id: string) => click(document.querySelector<HTMLElement>(`[data-test="filter-${id}"]`)!)
/** Opens a row's menu in `scope` and picks `item`, or returns it when `pick` is false. */
async function fromMenu(scope: HTMLElement, item: string, pick = true) {
  const trigger = scope.querySelector<HTMLElement>('[aria-label="More actions"]')!
  trigger.focus()
  trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await settle()
  const entry = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find(element => element.textContent?.trim() === item)!
  if (pick) await click(entry)
  return entry
}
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
    await show('board')
    expect(titles('cv_ready')).toHaveLength(1)
    expect(titles('applied')).toHaveLength(1)
    expect(text()).not.toContain('Snowflake Administrator DevOps')
    expect(since()).toEqual(['CV ready 25 Nov', 'Applied 25 Nov · waiting for a reply'])
    expect(text()).toContain('2 applications open, 0 in talks.')
    expect(button('Active 2').getAttribute('aria-pressed')).toBe('true')
    expect(document.querySelector('[data-test="stage-closed"]')).toBeNull()

    await filter('applied')
    expect(router.currentRoute.value.query).toEqual({ view: 'board', stage: 'applied' })
    expect(button('Applied 1').getAttribute('aria-pressed')).toBe('true')
    expect(document.querySelector('[data-test="stage-cv_ready"]')).toBeNull()
    expect(titles('applied')).toHaveLength(1)

    await filter('cv_ready')
    await click(button('View CV'))
    expect(router.currentRoute.value.name).toBe('crashr-cv')

    await show('board')
    await click(button('I applied'))
    expect(applications.applications.get(seedId(2))?.status).toBe('applied')
    await vi.waitFor(() => expect(titles('applied')).toHaveLength(2))
    expect(document.querySelector('[data-test="stage-cv_ready"]')).toBeNull()
    await filter('cv_ready')
    expect(stage('cv_ready').textContent).toContain('No CV waiting to be sent.')
  })

  it('records the contact and an interview, and shows it in Up next and on the card', async () => {
    vi.setSystemTime(new Date('2026-12-10T10:00:00Z'))
    const { applications, jobs } = useServices()
    applications.track(seedId(3), 'applied')
    const job = jobs.jobs.find(item => item.id === seedId(3))!
    await mountPage(ApplicationsPage)
    expect(document.querySelector('[data-test="up-next-follow-up"]')?.textContent).toContain(`Follow up · ${job.company}`)
    expect(document.querySelector('[data-test="up-next-day"]')?.textContent).toContain('1 day late')

    await show('board')
    expect(stage('applied').querySelector('[data-test="follow-up"]')?.textContent).toContain('Follow-up due 1 day ago.')
    await fromMenu(stage('applied'), 'They contacted me')
    expect(document.querySelector('[data-test="contacted-dialog"]')).not.toBeNull()
    expect(text()).toContain(`${job.title} · ${job.company}`)
    await click(button('Phone'))
    await type(document.querySelector<HTMLTextAreaElement>('[data-test="contacted-dialog"] textarea')!, 'Ana from HR called')
    await click(button('Save'))
    await vi.waitFor(() => expect(applications.applications.get(seedId(3))).toMatchObject({ status: 'contacted', contact_channel: 'phone', contact_note: 'Ana from HR called' }))

    await vi.waitFor(() => expect(document.querySelector('[data-test="interview-form"]')).not.toBeNull())
    await click(button('Save interview'))
    expect(text()).toContain('Pick a date and a time.')
    await type(field('interview-date'), '2026-12-12')
    await type(field('interview-time'), '11:00')
    await click(button('Technical'))
    await click(button('Save interview'))
    await vi.waitFor(() => expect(applications.interviews.get(seedId(3))).toHaveLength(1))
    expect(applications.interviews.get(seedId(3))![0]).toMatchObject({ round: 'technical', format: 'video', minutes: 60 })
    expect(applications.applications.get(seedId(3))?.status).toBe('interview')

    await show('next')
    await vi.waitFor(() => expect(document.querySelector('[data-test="up-next"]')?.textContent).toContain(`Technical interview · ${job.company}`))
    expect(document.querySelector('[data-test="up-next-follow-up"]')).toBeNull()
    expect(document.querySelector('[data-test="up-next"]')?.textContent).toContain('in 2 days')
    await show('board')
    await vi.waitFor(() => expect(titles('in_talks')).toContain(job.title))
    expect(stage('in_talks').querySelector('[data-test="next-interview"]')?.textContent).toContain('Technical interview · Video')
    expect(stage('in_talks').textContent).toContain('0 of 1 interview done')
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
    await vi.waitFor(() => expect(button('Closed 1')).toBeTruthy())
    await filter('closed')
    expect(titles('closed')).toContain(job.title)
    await click(button(job.title))
    expect(document.querySelector('[data-test="prepare-interview"]')).toBeNull()
  })

  it('asks for a follow-up two weeks after applying, records it with a reminder, and keeps closed ones aside', async () => {
    vi.setSystemTime(new Date('2026-12-17T10:00:00Z'))
    const { applications, jobs } = useServices()
    applications.track(seedId(3), 'cv_ready', 'applied')
    applications.track(seedId(4), 'applied', 'closed')
    const job = jobs.jobs.find(item => item.id === seedId(3))!
    await mountPage(ApplicationsPage)
    await show('board')
    const due = () => stage('applied').querySelector<HTMLElement>('[data-test="follow-up"]')
    expect(due()?.textContent).toContain('Follow-up due 8 days ago.')
    expect((await fromMenu(stage('applied'), 'Open the message', false)).getAttribute('href')).toBe(`/jobs/${seedId(3)}/cv?letter=follow_up`)
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await settle()
    expect(document.querySelector('[data-test="stage-closed"]')).toBeNull()
    await filter('closed')
    expect(stage('closed').textContent).toContain('Rejected')
    await filter('active')

    await click(button('I followed up'))
    expect(document.querySelector('[data-test="follow-up-dialog"]')).not.toBeNull()
    expect(text()).toContain(`${job.title} · ${job.company}`)
    await click(button('LinkedIn'))
    await type(document.querySelector<HTMLInputElement>('[data-test="follow-up-dialog"] input[type="date"]')!, '2026-12-09')
    await type(document.querySelector<HTMLTextAreaElement>('[data-test="follow-up-dialog"] textarea')!, 'Asked Ana for an update')
    await click(button('Save'))
    await vi.waitFor(() => expect(applications.followUps.get(seedId(3))).toHaveLength(1))
    expect(applications.followUps.get(seedId(3))![0]).toMatchObject({ channel: 'linkedin', sent_at: new Date('2026-12-09T12:00').toISOString(), note: 'Asked Ana for an update' })
    await vi.waitFor(() => expect(due()).toBeNull())
    await show('next')
    expect(document.querySelector('[data-test="up-next-day"]')?.textContent).toContain('in 6 days')
    await show('board')

    await click(button(job.title))
    const panel = () => document.querySelector<HTMLElement>('[data-test="follow-ups"]')!
    expect(panel().textContent).toContain('LinkedIn · 9 Dec')
    expect(panel().textContent).toContain('Asked Ana for an update')
    expect(panel().querySelector('[data-test="next-follow-up"]')?.textContent).toBe('Next follow-up: 23 Dec.')
    expect(document.querySelector('[data-test="history"]')?.textContent).toContain('Followed up · LinkedIn · 9 Dec')

    await type(field('remind-on'), '2026-12-20')
    await vi.waitFor(() => expect(applications.applications.get(seedId(3))?.remind_on).toBe('2026-12-20'))
    await vi.waitFor(() => expect(panel().querySelector('[data-test="next-follow-up"]')?.textContent).toBe('Next follow-up: 20 Dec.'))
    await click(button('Back to every 14 days'))
    await vi.waitFor(() => expect(applications.applications.get(seedId(3))?.remind_on).toBeNull())

    await click(button('Remove follow-up'))
    await vi.waitFor(() => expect(applications.followUps.get(seedId(3))).toHaveLength(0))
    await vi.waitFor(() => expect(due()?.textContent).toContain('Follow-up due 8 days ago.'))
    await fromMenu(stage('applied'), 'Mark as no reply')
    await vi.waitFor(() => expect(applications.applications.get(seedId(3))).toMatchObject({ status: 'closed', outcome: 'no_reply' }))
    await vi.waitFor(() => expect(button('Closed 2')).toBeTruthy())
  })

  it('offers No reply after two follow-ups, and says when a follow-up or a reminder cannot be saved', async () => {
    vi.setSystemTime(new Date('2026-12-17T10:00:00Z'))
    const { applications, jobs } = useServices()
    applications.track(seedId(3), 'applied')
    applications.followUps.set(seedId(3), ['2026-11-27T09:00:00Z', '2026-12-02T09:00:00Z'].map((sentAt, i) => ({
      id: `00000000-0000-4000-9000-00000000000${i}`, job_id: seedId(3), sent_at: sentAt, channel: 'email', note: null, created_at: sentAt,
    })))
    const job = jobs.jobs.find(item => item.id === seedId(3))!
    await mountPage(ApplicationsPage)
    expect(document.querySelector('[data-test="up-next-follow-up"]')!.textContent).toContain('Mark as no reply')
    await show('board')
    const due = () => stage('applied').querySelector<HTMLElement>('[data-test="follow-up"]')!
    expect(due().textContent).toContain('No answer after 2 follow-ups. Mark it as no reply?')
    expect(due().textContent).not.toContain('Open the message')
    expect(button('Mark as no reply')).toBeTruthy()

    server.use(http.post('*/api/applications/v1/applications/:jobId/follow-ups', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await fromMenu(stage('applied'), 'I followed up')
    await click(button('Save'))
    await vi.waitFor(() => expect(document.querySelector('[data-test="follow-up-dialog"] [role="alert"]')?.textContent).toBe('We could not save the follow-up.'))
    await click(button('Cancel'))

    server.use(http.put('*/api/applications/v1/applications/:jobId/remind', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await click(button(job.title))
    await type(field('remind-on'), '2026-12-20')
    await vi.waitFor(() => expect(document.querySelector('[data-test="follow-ups"] [role="alert"]')?.textContent).toBe('We could not save the reminder.'))
  })

  it('marks an application as no reply from Up next and from its row once follow-ups ran out', async () => {
    vi.setSystemTime(new Date('2026-12-17T10:00:00Z'))
    const { applications } = useServices()
    for (const id of [3, 4]) {
      applications.track(seedId(id), 'applied')
      applications.followUps.set(seedId(id), ['2026-11-27T09:00:00Z', '2026-12-02T09:00:00Z'].map((sentAt, i) => ({
        id: `00000000-0000-4000-9000-0000000000${id}${i}`, job_id: seedId(id), sent_at: sentAt, channel: 'email', note: null, created_at: sentAt,
      })))
    }
    await mountPage(ApplicationsPage)
    const upNext = [...document.querySelectorAll<HTMLElement>('[data-test="up-next-follow-up"]')]
    expect(upNext).toHaveLength(2)
    await click([...upNext[0]!.querySelectorAll('button')].find(item => item.textContent?.includes('Mark as no reply'))!)
    await vi.waitFor(() => expect([seedId(3), seedId(4)].filter(id => applications.applications.get(id)?.outcome === 'no_reply')).toHaveLength(1))
    await show('board')
    await click(button('Mark as no reply'))
    await vi.waitFor(() => expect([seedId(3), seedId(4)].map(id => applications.applications.get(id))).toEqual([
      expect.objectContaining({ status: 'closed', outcome: 'no_reply' }),
      expect.objectContaining({ status: 'closed', outcome: 'no_reply' }),
    ]))
  })

  it('opens on Up next when something is due, keeps the view picked in the address, and says when nothing is next', async () => {
    const { applications } = useServices()
    applications.track(seedId(2), 'cv_ready')
    applications.track(seedId(3), 'applied')
    const { router } = await mountPage(ApplicationsPage, { at: '/applications' })
    const selected = () => [...document.querySelectorAll('[role="tab"]')].filter(tab => tab.getAttribute('aria-selected') === 'true').map(tab => tab.textContent)
    expect(selected()).toEqual(['Up next1'])
    expect(document.querySelector('[data-test="up-next-follow-up"]')).not.toBeNull()
    expect(document.querySelector('[data-test="stage-applied"]')).toBeNull()
    expect(document.querySelector('[role="tablist"]')!.getAttribute('aria-label')).toBe('View')
    expect(document.querySelector('[data-test="filter-closed"]')).toBeNull()

    await show('board')
    expect(selected()).toEqual(['All applications2'])
    expect(router.currentRoute.value.query.view).toBe('board')
    expect(document.querySelector('[data-test="up-next-follow-up"]')).toBeNull()
    expect(titles('applied')).toHaveLength(1)
    expect(button('Closed 0')).toBeTruthy()

    await router.replace({ query: { view: 'next' } })
    await settle()
    expect(selected()).toEqual(['Up next1'])
    await click(button('Stats'))
  })

  it('opens on the board when nothing is due, and Up next points back to it', async () => {
    const { applications } = useServices()
    applications.track(seedId(2), 'cv_ready')
    const { router } = await mountPage(ApplicationsPage, { at: '/applications' })
    expect(titles('cv_ready')).toHaveLength(1)
    await show('next')
    expect(document.querySelector('[data-test="up-next-empty"]')!.textContent).toContain('Nothing to follow up and no interview coming up.')
    await click(button('See all applications'))
    expect(router.currentRoute.value.query.view).toBe('board')
    expect(titles('cv_ready')).toHaveLength(1)
  })

  it('lists every application of a stage as a row, with no box of its own to scroll', async () => {
    const { applications } = useServices()
    for (const id of [1, 2, 3, 4] as const) applications.track(seedId(id), 'cv_ready')
    await mountPage(ApplicationsPage)
    const cards = document.querySelector<HTMLElement>('[data-test="cards-cv_ready"]')!
    expect(cards.querySelectorAll(':scope > li')).toHaveLength(4)
    expect(cards.className).not.toContain('overflow-y-auto')
    expect(document.querySelector('[data-test="stage-applied"]')).toBeNull()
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
    vi.setSystemTime(new Date('2026-12-10T10:00:00Z'))
    const { applications } = useServices()
    applications.track(seedId(2), 'cv_ready')
    applications.track(seedId(3), 'applied')
    await mountPage(ApplicationsPage)
    setLocale('ro')
    await vi.waitFor(() => expect(text()).toContain('Aplicări'))
    expect(document.querySelector('[data-test="view-next"]')!.textContent).toBe('Urmează1')
    await show('board')
    expect(document.querySelector('[data-test="view-board"]')!.textContent).toBe('Toate aplicările2')
    expect(text()).toContain('De la CV-ul gata până la răspuns. 2 aplicări deschise, 0 în discuții.')
    expect(since()).toEqual(['CV gata pe 25 nov.', 'Aplicat pe 25 nov. · aștepți răspuns'])
    expect(button('Active 2').getAttribute('aria-pressed')).toBe('true')
    expect(button('Închise 0')).toBeTruthy()
    expect(button('Am aplicat')).toBeTruthy()
    expect(button('Vezi CV-ul')).toBeTruthy()
    expect(stage('applied').querySelector('[data-test="follow-up"]')?.textContent).toContain('Trebuia să revii acum 1 zi.')
    expect(button('Am revenit')).toBeTruthy()
    expect(button('Statistici').getAttribute('href')).toBe('/applications/stats')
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
