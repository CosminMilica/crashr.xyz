import { afterEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { setLocale } from '@/features/common/i18n'
import { server } from '@/shared/mocks/node'
import { button, click, hold, input, mountPage, sectionToggle, settle, track, type, useServices } from '@/test/crashr'
import { emptyProfile, sampleProfile } from '@/test/profile-service'
import PreferencesPage from '@/features/onboarding/pages/PreferencesPage.vue'
import ProfilePage from '../pages/ProfilePage.vue'

const pressed = (name: string) => button(name).getAttribute('aria-pressed')
const text = () => document.body.textContent ?? ''
const submit = async (label: string) => {
  input(label).closest('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await settle()
}
const languages = (count: number) => Array.from({ length: count }, (_, at) => ({ id: `l${at}`, name: `Language ${at}`, level: 'B2' }))
const roles = (count: number) => sampleProfile().experience.concat(Array.from({ length: count - 2 }, (_, at) => ({ ...sampleProfile().experience[1]!, id: `x${at}` })))

afterEach(() => {
  document.body.innerHTML = ''
})

describe('profile changes made one after another', () => {
  it('keeps quick toggles, shows them at once and sends them in order', async () => {
    const { profile } = useServices(emptyProfile())
    await mountPage(ProfilePage)
    await click(sectionToggle('Work preferences'))
    const patching = hold('patch', '*/api/profile/v1/profiles/me')
    await click(button('Remote'))
    await click(button('On-site'))
    await click(button('Senior'))
    expect([pressed('Remote'), pressed('On-site'), pressed('Senior')]).toEqual(['true', 'true', 'true'])
    expect(profile.work_modes).toEqual([])

    patching.release()
    await vi.waitFor(() => expect(profile.target_seniority).toEqual(['senior']))
    await settle()
    expect(profile.work_modes).toEqual(['remote', 'onsite'])
    expect([pressed('Remote'), pressed('On-site'), pressed('Senior')]).toEqual(['true', 'true', 'true'])
  })

  it('puts a refused change back', async () => {
    const { profile } = useServices(emptyProfile())
    await mountPage(ProfilePage)
    await click(sectionToggle('Work preferences'))
    server.use(http.patch('*/api/profile/v1/profiles/me', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await click(button('Remote'))
    await settle()
    expect(pressed('Remote')).toBe('false')
    expect(profile.work_modes).toEqual([])
  })

  it('asks for the profile again when a change failed while another was waiting', async () => {
    const { profile } = useServices(emptyProfile())
    await mountPage(ProfilePage)
    await click(sectionToggle('Work preferences'))
    let calls = 0
    let failFirst!: () => void
    const firstHeld = new Promise<void>((resolve) => { failFirst = resolve })
    server.use(http.patch('*/api/profile/v1/profiles/me', async () => {
      calls += 1
      if (calls === 1) {
        await firstHeld
        return HttpResponse.json({ message: 'down' }, { status: 503 })
      }
    }))
    const reads = track('get', /\/api\/profile\/v1\/profiles\/me$/)
    await click(button('Remote'))
    await click(button('On-site'))
    failFirst()
    await vi.waitFor(() => expect(reads.seen).toHaveLength(1))
    await settle()
    expect(profile.work_modes).toEqual(['remote', 'onsite'])
    expect([pressed('Remote'), pressed('On-site')]).toEqual(['true', 'true'])
  })

  it('removes two skills in a row', async () => {
    const { profile } = useServices()
    await mountPage(ProfilePage)
    await click(sectionToggle('Skills'))
    const putting = hold('put', '*/api/profile/v1/profiles/me/skills')
    await click(button('Remove Python'))
    await click(button('Remove SQL'))
    expect(() => button('Remove SQL')).toThrow()
    putting.release()
    await vi.waitFor(() => expect(profile.skills).toEqual(['Git', 'Linux', 'Docker', 'CI/CD', 'Bash', 'Monitoring']))
  })

  it('keeps quick changes to the fields of work', async () => {
    const { profile } = useServices(sampleProfile({ domains: ['it', 'finance'] }))
    await mountPage(PreferencesPage, { at: '/preferences' })
    const patching = hold('patch', '*/api/profile/v1/profiles/me')
    await click(document.querySelector<HTMLButtonElement>('[data-test="domain-finance"]')!)
    await click(document.querySelector<HTMLButtonElement>('[data-test="domain-banking"]')!)
    patching.release()
    await vi.waitFor(() => expect(profile.domains).toEqual(['it', 'banking']))
  })

  it('keeps every note removed from a role, and a change to the role saved meanwhile', async () => {
    const { profile } = useServices()
    profile.experience[1]!.notes = [{ text: 'Kept backups honest', skills: [] }]
    await mountPage(ProfilePage)
    const putting = hold('put', '*/api/profile/v1/profiles/me/experience/:id')
    await click(button(/^Junior system administrator/))
    await click(button('Remove note 1 of Junior system administrator'))
    expect(document.body.textContent).not.toContain('Kept backups honest')
    putting.release()
    await vi.waitFor(() => expect(profile.experience[1]!.notes).toEqual([]))
  })
})

describe('adding to the profile', () => {
  it('adds a language once however often Add is pressed', async () => {
    const { profile } = useServices()
    await mountPage(ProfilePage)
    await click(sectionToggle('Languages'))
    const posting = hold('post', '*/api/profile/v1/profiles/me/languages')
    await type(input('Language'), 'German')
    await submit('Language')
    await submit('Language')
    expect(input('Language').closest('form')!.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(true)
    posting.release()
    await vi.waitFor(() => expect(profile.languages.map(item => item.name)).toEqual(['Romanian', 'English', 'German']))
    await settle()
    expect(posting.seen).toHaveLength(1)
    expect(document.body.textContent).toContain('German')
  })

  it('adds a role once however often Save is pressed', async () => {
    const { profile } = useServices()
    await mountPage(ProfilePage)
    await click(button('+ Add a role'))
    const posting = hold('post', '*/api/profile/v1/profiles/me/experience')
    await type(input('Role'), 'Platform engineer')
    await submit('Role')
    await submit('Role')
    posting.release()
    await vi.waitFor(() => expect(profile.experience).toHaveLength(3))
    await settle()
    expect(posting.seen).toHaveLength(1)
  })

  it('says when a list is full, in each language', async () => {
    useServices(sampleProfile({ languages: languages(10), experience: roles(30) }))
    await mountPage(ProfilePage)
    await click(sectionToggle('Languages'))
    await type(input('Language'), 'German')
    await submit('Language')
    await vi.waitFor(() => expect(text()).toContain('This list holds at most 10 entries. Remove one to add another.'))

    await click(button('+ Add a role'))
    await type(input('Role'), 'Platform engineer')
    await submit('Role')
    await vi.waitFor(() => expect([...document.querySelectorAll('[role="alert"]')].map(item => item.textContent))
      .toContain('This list holds at most 30 entries. Remove one to add another.'))

    setLocale('ro')
    await settle()
    await submit('Limbă')
    await vi.waitFor(() => expect(text()).toContain('Lista poate avea cel mult 10 intrări. Șterge una ca să adaugi alta.'))
  })
})
