import { afterEach, describe, expect, it, vi } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { server } from '@/shared/mocks/node'
import { button, click, hold, input, mountPage, settle, track, type, useServices } from '@/test/crashr'
import { seedId } from '@/test/jobs-seed'
import { CV_POLL_LIMIT_MS, cvPollDelay } from '../composables/useCv'
import PrepPage from './PrepPage.vue'

const text = () => document.body.textContent ?? ''
const generateButton = () => button(/^(Generate CV|Generează CV-ul)/)
const alert = () => document.querySelector('[role="alert"]')?.textContent
const gap = (title: string) =>
  [...document.querySelectorAll<HTMLElement>('[data-test="gap"]')].find(element => element.querySelector('h3')?.textContent === title)!
const within = (root: HTMLElement, name: string) =>
  [...root.querySelectorAll<HTMLButtonElement>('button')].find(element => (element.getAttribute('aria-label') ?? element.textContent?.trim()) === name)!
const request = { job_id: '', skip_roles: [], focus: [], confirmed: [], language: 'en' as const }

/** The CVs asked for, each with the profile as the service had it then. */
function watchGenerate(profile: { experience: { notes: unknown[] }[], additional_info: string[] }) {
  const sent: { notes: unknown[], info: string[] }[] = []
  server.events.on('request:start', ({ request: asked }) => {
    if (asked.method === 'POST' && new URL(asked.url).pathname.endsWith('/api/cv/v1/cvs')) {
      sent.push({ notes: structuredClone(profile.experience[0]!.notes), info: [...profile.additional_info] })
    }
  })
  return sent
}

const open = (id = seedId(1)) => mountPage(PrepPage, { at: `/jobs/${id}/prepare`, props: { id } })

afterEach(() => {
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('Prepare your CV, generating', () => {
  it('waits for an answer still being saved, then asks for the CV once', async () => {
    const { profile, applications } = useServices()
    applications.track(seedId(1), 'saved')
    const sent = watchGenerate(profile)
    await open()
    const saving = hold('put', '*/api/profile/v1/profiles/me/experience/:id')
    await type(input('Your experience with Terraform'), 'Wrote modules for 3 environments')
    await click(within(gap('Terraform'), 'Add to my CV'))
    await click(generateButton())
    expect(sent).toHaveLength(0)
    expect(generateButton().disabled).toBe(true)
    await click(generateButton())

    saving.release()
    await vi.waitFor(() => expect(sent).toHaveLength(1))
    await settle()
    expect(sent).toHaveLength(1)
    expect(sent[0]!.notes).toEqual([{ text: 'Wrote modules for 3 environments', skills: ['Terraform'] }])
  })

  it('saves the extra lines first, also when they were only typed, and only once when the field was left', async () => {
    const { profile, applications } = useServices()
    applications.track(seedId(1), 'saved')
    const sent = watchGenerate(profile)
    await open()
    const field = input('Anything else that makes you a better fit?')
    let patching = hold('patch', '*/api/profile/v1/profiles/me')
    field.value = 'Certified Kubernetes Administrator'
    field.dispatchEvent(new Event('input', { bubbles: true }))
    await click(generateButton())
    expect(patching.seen).toHaveLength(1)
    expect(sent).toHaveLength(0)
    patching.release()
    await vi.waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]!.info).toEqual(['Certified Kubernetes Administrator'])
    await click(button('Back to questions'))

    patching = hold('patch', '*/api/profile/v1/profiles/me')
    await type(input('Anything else that makes you a better fit?'), 'Certified Kubernetes Administrator\nSpeaks at meetups')
    await click(generateButton())
    expect(patching.seen).toHaveLength(1)
    patching.release()
    await vi.waitFor(() => expect(sent).toHaveLength(2))
    expect(sent[1]!.info).toEqual(['Certified Kubernetes Administrator', 'Speaks at meetups'])
  })

  it('asks less and less often, then stops after three minutes and says the CV could not be written', async () => {
    const { applications } = useServices(undefined, { writing: 1_000_000 })
    applications.track(seedId(1), 'saved')
    await open()
    const polls = track('get', /\/api\/cv\/v1\/cvs\/[^/]+$/)
    vi.useFakeTimers()
    generateButton().click()
    await vi.advanceTimersByTimeAsync(20_000)
    const fast = polls.seen.length
    expect(fast).toBeGreaterThanOrEqual(18)
    await vi.advanceTimersByTimeAsync(40_000)
    expect(polls.seen.length - fast).toBeLessThan(20)
    await vi.advanceTimersByTimeAsync(CV_POLL_LIMIT_MS - 60_000 + 1000)
    expect(text()).toContain('Prepare your CV')
    expect(alert()).toBe('We could not write this CV. Try again.')
    const stopped = polls.seen.length
    await vi.advanceTimersByTimeAsync(60_000)
    expect(polls.seen.length).toBe(stopped)
    expect(applications.applications.get(seedId(1))?.status).toBe('saved')
  })

  it('goes back to the questions on request, and stops asking for the CV', async () => {
    const { applications } = useServices(undefined, { writing: 1_000_000 })
    applications.track(seedId(1), 'saved')
    await open()
    const polls = track('get', /\/api\/cv\/v1\/cvs\/[^/]+$/)
    vi.useFakeTimers()
    generateButton().click()
    await vi.advanceTimersByTimeAsync(3000)
    expect(text()).toContain('Tailoring your CV')
    button('Back to questions').click()
    await vi.advanceTimersByTimeAsync(50)
    const stopped = polls.seen.length
    await vi.advanceTimersByTimeAsync(10_000)
    expect(polls.seen.length).toBe(stopped)
    expect(text()).toContain('Prepare your CV')
    expect(alert()).toBeUndefined()
  })

  it('follows the CV already being written for the job', async () => {
    const { cvs, applications } = useServices(undefined, { writing: 1_000_000 })
    applications.track(seedId(1), 'saved')
    const first = cvs.create({ ...request, job_id: seedId(1) }).body as { id: string }
    await open()
    const polls = track('get', /\/api\/cv\/v1\/cvs\/[^/]+$/)
    await click(generateButton())
    await vi.waitFor(() => expect(polls.seen.length).toBeGreaterThan(0))
    expect(polls.seen[0]).toBe(`/api/cv/v1/cvs/${first.id}`)
    expect(cvs.cvs).toHaveLength(1)
    await click(button('Back to questions'))
  })

  it('says, in each language, that too many CVs are being written', async () => {
    const { cvs, applications } = useServices(undefined, { writing: 1_000_000 })
    applications.track(seedId(1), 'saved')
    cvs.create({ ...request, job_id: seedId(2) })
    cvs.create({ ...request, job_id: seedId(3) })
    await open()
    await click(generateButton())
    await vi.waitFor(() => expect(alert()).toBe('You already have 2 CVs being written. Wait for one to finish, then try again.'))
    expect(text()).toContain('Prepare your CV')
    setLocale('ro')
    await click(generateButton())
    await vi.waitFor(() => expect(alert()).toBe('Ai deja 2 CV-uri în lucru. Așteaptă să se termine unul, apoi încearcă din nou.'))
    expect(cvs.cvs).toHaveLength(2)
  })

  it('says “Back to questions” in Romanian', async () => {
    const { applications } = useServices(undefined, { writing: 1_000_000 })
    applications.track(seedId(1), 'saved')
    setLocale('ro')
    await open()
    await click(generateButton())
    await vi.waitFor(() => expect(text()).toContain('Îți adaptăm CV-ul'))
    await click(button('Înapoi la întrebări'))
    expect(text()).toContain('Pregătește CV-ul')
  })
})

describe('cvPollDelay', () => {
  it('asks every second at first, then less often, up to every ten seconds', () => {
    expect(cvPollDelay(0)).toBe(1000)
    expect(cvPollDelay(19_999)).toBe(1000)
    expect(cvPollDelay(40_000)).toBe(3000)
    expect(cvPollDelay(170_000)).toBe(10_000)
  })
})
