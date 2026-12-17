import { afterEach, describe, expect, it, vi } from 'vitest'
import { SAMPLE_CV_IMPORT } from '@/test/cv-service'
import { button, click, mountPage, settle, useServices } from '@/test/crashr'
import ProfilePage from '../pages/ProfilePage.vue'

const text = () => document.body.textContent ?? ''

async function upload(file: File) {
  const picker = document.querySelector<HTMLInputElement>('[data-test="cv-import-file"]')!
  Object.defineProperty(picker, 'files', { value: [file], configurable: true })
  picker.dispatchEvent(new Event('change'))
  await settle()
  await settle()
}

const cv = (size = 2048) => new File([new Uint8Array(size)], 'cv.pdf', { type: 'application/pdf' })

function item(label: string) {
  const found = [...document.querySelectorAll<HTMLElement>('[data-test="cv-import-item"]')].find(element => element.textContent?.includes(label))
  return found!.querySelector<HTMLButtonElement>('button[role="checkbox"]')!
}

afterEach(() => {
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('CvImport', () => {
  it('reads a CV, shows what it adds and adds only what is ticked', async () => {
    const { profile, cvs } = useServices()
    await mountPage(ProfilePage)
    const picker = document.querySelector<HTMLInputElement>('[data-test="cv-import-file"]')!
    const opened = vi.spyOn(picker, 'click').mockImplementation(() => {})
    await click(button('Import from CV'))
    expect(opened).toHaveBeenCalledTimes(1)

    await upload(cv())
    expect(cvs.imports).toEqual([2048])
    expect(document.querySelector('[data-test="cv-import-review"]')).not.toBeNull()
    expect(document.querySelectorAll('[data-test="cv-import-item"]')).toHaveLength(8)
    expect(document.querySelector('[data-test="cv-import-current"]')!.textContent).toBe('Now: DevOps Engineer')
    expect(document.querySelector('[data-test="cv-import-known"]')!.textContent).toContain('6 things from the CV are already in your profile.')
    expect(button('Add 6 to my profile')).toBeTruthy()

    await click(item('Terraform'))
    await click(item('English'))
    await click(button('Add 6 to my profile'))
    await settle()

    expect(profile.skills).toContain('Kubernetes')
    expect(profile.skills).not.toContain('Terraform')
    expect(profile.experience.map(role => role.company)).toContain('Nord Data')
    expect(profile.projects.map(project => project.name)).toEqual(['kubetidy'])
    expect(profile.certifications.map(c => c.name)).toEqual(['Certified Kubernetes Administrator'])
    expect(profile.languages.map(l => `${l.name} ${l.level}`).sort()).toEqual(['English C2', 'German B1', 'Romanian Native'])
    expect(profile.headline).toBe('DevOps Engineer')
    expect(text()).toContain('Added 6 things to your profile.')
    expect(document.querySelector('[data-test="cv-import-review"]')).toBeNull()
  })

  it('replaces a value only when it is ticked', async () => {
    const { profile } = useServices()
    await mountPage(ProfilePage)
    await upload(cv())
    await click(item('Headline'))
    await click(button('Add 7 to my profile'))
    await settle()
    expect(profile.headline).toBe('Senior DevOps Engineer')
  })

  it('says when there is nothing new or the CV cannot be read', async () => {
    useServices(undefined, { cvImport: { status: 'ready', draft: { ...SAMPLE_CV_IMPORT.draft!, headline: 'DevOps Engineer', skills: ['Python'], experience: [], projects: [], certifications: [], languages: [] } } })
    await mountPage(ProfilePage)
    await upload(cv())
    expect(document.querySelector('[data-test="cv-import-nothing"]')).not.toBeNull()
    expect((button('Pick something to add') as HTMLButtonElement).disabled).toBe(true)
    await click(button('Cancel'))

    await upload(cv(0))
    expect(document.querySelector('[data-test="cv-import-problem"]')!.textContent).toContain('crashr could not read this file')
    expect(button('Choose another file')).toBeTruthy()
  })

  it('says why the model cannot read it now', async () => {
    useServices(undefined, { cvImport: { status: 'failed', reason: 'usage_limit', until: '2026-12-17T15:30:00Z' } })
    await mountPage(ProfilePage)
    await upload(cv())
    expect(document.querySelector('[data-test="cv-import-problem"]')!.textContent).toContain('The model is resting until')
  })

  it('refuses a file over 5 MB without sending it', async () => {
    const { cvs } = useServices()
    await mountPage(ProfilePage)
    await upload(cv(5 * 1024 * 1024 + 1))
    expect(cvs.imports).toEqual([])
    expect(text()).toContain('The CV must be at most 5 MB.')
  })
})
