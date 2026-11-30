import { afterEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { cvApi } from '../api/cvApi'
import { profileApi } from '@/features/profile/api/profileApi'
import { button, click, input, mountPage, settle, type, useServices } from '@/test/crashr'
import CvEditPage from './CvEditPage.vue'
import CvPage from './CvPage.vue'
import { seedId } from '@/test/jobs-seed'

const text = () => document.body.textContent ?? ''
const request = { job_id: seedId(1), skip_roles: [], focus: [], confirmed: [], language: 'en' as const }
const at = `/jobs/${seedId(1)}/cv/edit`
const props = { id: seedId(1) }
const paper = () => document.querySelector('[data-print-root]')!

/** Records the bodies of the PUT requests sent while `run` runs. */
async function sending(run: () => Promise<void>) {
  const sent: unknown[] = []
  const record = ({ request: call }: { request: Request }) => {
    if (call.method === 'PUT') void call.clone().json().then(body => sent.push(body))
  }
  server.events.on('request:start', record)
  await run()
  await settle()
  server.events.removeListener('request:start', record)
  return sent
}

afterEach(() => {
  document.body.innerHTML = ''
  localStorage.clear()
  vi.restoreAllMocks()
})

describe('CvEditPage', () => {
  it('lets the person reword the tailored CV, keeps it, goes back and says so', async () => {
    const { cvs } = useServices()
    await cvApi.generate(request)
    const { router } = await mountPage(CvEditPage, { at, props })
    expect(text()).toContain('For Snowflake Administrator DevOps at Capgemini Romania')
    expect(document.querySelector('[data-test="unsaved"]')).toBeNull()
    const firstRole = cvs.cvs[0]!.cv.tailored!.experience[0]!
    const firstSkill = cvs.cvs[0]!.cv.tailored!.skills[0]!
    const sent = await sending(async () => {
      await type(input('Summary'), 'DevOps engineer who keeps releases moving for a data team.')
      expect(document.querySelector('[data-test="unsaved"]')).not.toBeNull()
      expect(paper().textContent).toContain('DevOps engineer who keeps releases moving for a data team.')
      await type(input(`Bullet 1 of ${firstRole.role}`), 'Wrote the CI pipelines every service ships through.')
      await click(button(`Remove bullet 2 of ${firstRole.role}`))
      await click(button(`Remove ${firstSkill}`))
      await type(input('Add a skill'), 'Ansible, Helm')
      await click(button('Save'))
    })

    expect(router.currentRoute.value).toMatchObject({ name: 'crashr-cv', params: props })
    const edit = sent[0] as { summary: string, skills: string[], experience: string[][] }
    expect(edit.summary).toBe('DevOps engineer who keeps releases moving for a data team.')
    expect(edit.experience[0]).toHaveLength(firstRole.bullets.length - 1)
    expect(edit.skills).not.toContain(firstSkill)
    expect(edit.skills.slice(-2)).toEqual(['Ansible', 'Helm'])

    document.body.innerHTML = ''
    await mountPage(CvPage, { at: `/jobs/${seedId(1)}/cv`, props })
    expect(paper().textContent).toContain('Wrote the CI pipelines every service ships through.')
    expect(document.querySelector('[data-test="written-by"]')!.textContent).toContain('You edited it since.')
  })

  it('goes back to the CV without saving on Cancel', async () => {
    useServices()
    await cvApi.generate(request)
    const { router } = await mountPage(CvEditPage, { at, props })
    const sent = await sending(async () => {
      await type(input('Summary'), 'Not kept.')
      await click(button('Cancel'))
    })
    expect(sent).toEqual([])
    expect(router.currentRoute.value.name).toBe('crashr-cv')
  })

  it('moves sections, roles and bullets, and the live preview follows', async () => {
    const { cvs } = useServices()
    await cvApi.generate(request)
    await mountPage(CvEditPage, { at, props })
    const tailored = cvs.cvs[0]!.cv.tailored!
    const [firstRole, secondRole] = tailored.experience
    const sections = document.querySelector('[data-test="sections"]')!
    const cards = [...sections.children].filter(card => card.matches('[data-sortable-item]'))
    expect(cards.map(card => card.querySelector('h2')!.textContent)).toEqual(['Summary', 'Skills', 'Experience', 'Education', 'Languages', 'Additional information'])
    expect(cards.every(card => card.lastElementChild!.matches('[data-drag-handle]'))).toBe(true)
    const up = async (label: string) => {
      button(label).dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }))
      await settle()
    }
    const sent = await sending(async () => {
      await up('Move Experience')
      await up('Move Experience')
      await up('Move Experience')
      if (secondRole) await up(`Move ${secondRole.role}`)
      await up(`Move Bullet 2 of ${firstRole!.role}`)
      const headings = [...paper().querySelectorAll('h2')].map(heading => heading.textContent)
      expect(headings.slice(0, 2)).toEqual(['Experience', 'Summary'])
      const roles = [...paper().querySelectorAll('h3')].map(heading => heading.textContent)
      if (secondRole) expect(roles.slice(0, 2)).toEqual([secondRole.role, firstRole!.role])
      await click(button('Save'))
    })

    const edit = sent[0] as { sections: string[], experience_order: number[], experience: string[][] }
    expect(edit.sections.slice(0, 2)).toEqual(['experience', 'summary'])
    expect(edit.sections).toHaveLength(8)
    if (secondRole) expect(edit.experience_order.slice(0, 2)).toEqual([1, 0])
    expect(edit.experience[0]!.slice(0, 2)).toEqual([firstRole!.bullets[1], firstRole!.bullets[0]])
  })

  it('folds every role but the first, and opens one on a click', async () => {
    const { cvs } = useServices()
    await cvApi.generate(request)
    await mountPage(CvEditPage, { at, props })
    const roles = cvs.cvs[0]!.cv.tailored!.experience
    const toggles = [...document.querySelectorAll<HTMLButtonElement>('[data-section="experience"] h3 button')]
    expect(toggles.map(toggle => toggle.getAttribute('aria-expanded'))).toEqual(roles.map((_, index) => String(index === 0)))
    if (roles[1]) {
      expect(toggles[1]!.textContent).toContain(`${roles[1].bullets.length} bullet`)
      await click(toggles[1]!)
      expect(toggles[1]!.getAttribute('aria-expanded')).toBe('true')
    }
  })

  it('includes the profile photo only when the person turns it on', async () => {
    URL.createObjectURL = vi.fn(() => 'blob:photo')
    URL.revokeObjectURL = vi.fn()
    useServices()
    await cvApi.generate(request)
    await mountPage(CvEditPage, { at, props })
    const toggle = () => document.querySelector<HTMLButtonElement>('[data-test="photo-toggle"] [role="switch"]')!
    expect(toggle().disabled).toBe(true)
    expect(text()).toContain('Add a photo in your profile')
    document.body.innerHTML = ''

    await profileApi.putPhoto(new Blob(['me'], { type: 'image/jpeg' }))
    await mountPage(CvEditPage, { at, props })
    expect(toggle().disabled).toBe(false)
    expect(text()).toContain('Many UK and US recruiters')
    expect(document.querySelector('[data-test="cv-photo"]')).toBeNull()
    const sent = await sending(async () => {
      await click(toggle())
      expect(document.querySelector<HTMLImageElement>('[data-test="cv-photo"]')!.src).toBe('blob:photo')
      await click(button('Save'))
    })
    expect(sent[0]).toMatchObject({ photo: true })
  })

  it('says so when an edit cannot be saved, and stays', async () => {
    useServices()
    await cvApi.generate(request)
    const { router } = await mountPage(CvEditPage, { at, props })
    server.use(http.put('*/api/cv/v1/cvs/:id/tailored', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await click(button('Save'))
    await settle()
    expect(text()).toContain('We could not save your changes. Try again.')
    expect(router.currentRoute.value.name).toBe('crashr-cv-edit')
  })

  it('goes back to the CV page when there is no tailored CV to edit', async () => {
    useServices()
    const { router } = await mountPage(CvEditPage, { at, props })
    await settle()
    expect(router.currentRoute.value.name).toBe('crashr-cv')
  })
})
