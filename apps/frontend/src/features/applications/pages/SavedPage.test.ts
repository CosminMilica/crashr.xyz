import { afterEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { button, click, mountPage, settle, useServices } from '@/test/crashr'
import { cvApi } from '@/features/cv/api/cvApi'
import { applicationKeys } from '../composables/useApplications'
import SavedPage from './SavedPage.vue'
import { seedId } from '@/test/jobs-seed'

const text = () => document.body.textContent ?? ''
const titles = () => [...document.querySelectorAll('[data-test="saved-job"] [data-test="title"]')].map(title => title.textContent)
const all = (selector: string) => [...document.querySelectorAll(selector)].map(node => node.textContent?.trim())

afterEach(() => {
  document.body.innerHTML = ''
})

describe('SavedPage', () => {
  it('lists only the saved jobs, best match first or newest first, with what each needs', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    applications.track(seedId(4), 'saved')
    applications.track(seedId(2), 'cv_ready')
    applications.track(seedId(3), 'applied')
    await mountPage(SavedPage)
    expect(button('Best match').getAttribute('aria-pressed')).toBe('true')
    const byMatch = titles()
    expect(byMatch).toHaveLength(2)
    expect(all('[data-test="since"]')).toEqual(['25 Nov', '25 Nov'])
    expect(all('[role="columnheader"]')).toEqual(['Fit', 'Job', 'Where', 'Must-haves', 'Saved', ''])
    expect(all('[data-test="missing"]')).toContain('Missing: SnowflakeMissing: TerraformMissing: Infrastructure as Code+1')
    expect(all('[data-test="saved-summary"] dd')[0]).toBe('2')
    expect(text()).toContain('at or above your bar (4.0+)')
    expect(text()).toContain('Most missing')
    expect(button('All skill gaps').getAttribute('href')).toBe('/skills')

    await click(button('Newest'))
    expect(button('Newest').getAttribute('aria-pressed')).toBe('true')
    expect(titles()).toEqual([...byMatch].reverse())
  })

  it('moves a saved job on to CV ready once its CV is, reading only the CVs\' summaries', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    await cvApi.generate({ job_id: seedId(1), skip_roles: [], focus: [], confirmed: [], language: 'en' })
    const views: (string | null)[] = []
    server.events.on('request:start', ({ request }) => {
      const url = new URL(request.url)
      if (url.pathname === '/api/cv/v1/cvs') views.push(url.searchParams.get('view'))
    })
    await mountPage(SavedPage)
    await settle()
    expect(views).toEqual(['summary'])
    expect(applications.applications.get(seedId(1))?.status).toBe('cv_ready')
  })

  it('asks only for the job just tracked, not for every tracked job again', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    applications.track(seedId(2), 'saved')
    const { queryClient } = await mountPage(SavedPage)
    expect(titles()).toHaveLength(2)
    const asked: string[] = []
    server.events.on('request:start', ({ request }) => {
      const url = new URL(request.url)
      if (url.pathname === '/api/jobs/v1/jobs') asked.push(url.searchParams.get('ids') ?? '')
    })
    applications.track(seedId(4), 'saved')
    await queryClient.invalidateQueries({ queryKey: applicationKeys.list })
    await settle()
    expect(asked).toEqual([seedId(4)])
    expect(titles()).toHaveLength(3)
  })

  it('lists a saved job whose ad gave no requirements last, unscored and not above the bar', async () => {
    const { applications, jobs } = useServices()
    const bare = jobs.jobs.find(job => job.id === seedId(4))!
    Object.assign(bare, { must_have: [], nice_to_have: [], qualifications: [], responsibilities: [] })
    for (const id of [4, 1, 2]) applications.track(seedId(id), 'saved')
    await mountPage(SavedPage)
    const shown = titles()
    expect(shown).toHaveLength(3)
    expect(shown.at(-1)).toBe(bare.title)
    const fits = all('[data-test="saved-job"] [data-test="fit"]')
    expect(fits.at(-1)).toBe('—')
    const above = document.querySelectorAll('[data-test="saved-job"] [data-test="fit"].bg-crashr-600').length
    expect(all('[data-test="saved-summary"] dd')[1]).toBe(String(above))
  })

  it('moves a saved job whose CV got ready in the background on to Applications', async () => {
    const { applications, cvs } = useServices()
    applications.track(seedId(1), 'saved')
    applications.track(seedId(4), 'saved')
    cvs.create({ job_id: seedId(1), skip_roles: [], focus: [], confirmed: [] })
    await mountPage(SavedPage)
    await vi.waitFor(() => expect(applications.applications.get(seedId(1))?.status).toBe('cv_ready'))
    expect(applications.applications.get(seedId(4))?.status).toBe('saved')
    await vi.waitFor(() => expect(titles()).toHaveLength(1))
  })

  it('says when the saved jobs cannot be loaded, and asks for them 200 at a time', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    for (let i = 0; i < 204; i += 1) applications.track(`44444444-0000-4000-8000-${String(i).padStart(12, '0')}`, 'saved')
    const asked: number[] = []
    server.use(http.get('*/api/jobs/v1/jobs', ({ request }) => {
      asked.push((new URL(request.url).searchParams.get('ids') ?? '').split(',').length)
      return HttpResponse.json({ message: 'down' }, { status: 503 })
    }))
    await mountPage(SavedPage)
    await vi.waitFor(() => expect(text()).toContain('We could not load your saved jobs'))
    expect(asked.slice(0, 2).sort((a, b) => b - a)).toEqual([200, 5])
    expect(text()).not.toContain('Nothing saved yet')
  })

  it('prepares a CV for a saved job, or removes it', async () => {
    const { applications } = useServices()
    applications.track(seedId(4), 'saved')
    const { router } = await mountPage(SavedPage)
    expect(all('[data-test="missing"]')).toEqual(['Missing: Windows ServerMissing: Active DirectoryMissing: Networking+2'])
    expect(() => button('Best match')).toThrow()
    await click(button('Prepare CV'))
    expect(router.currentRoute.value).toMatchObject({ name: 'crashr-prep', params: { id: seedId(4) } })
    await click(button('Remove from saved'))
    expect(applications.applications.size).toBe(0)
    expect(text()).toContain('Nothing saved yet. Add a job you found, from its link or its text, and it lands here.')
    expect(button('Add a job').getAttribute('href')).toBe('/jobs/add?from=saved')
  })

  it('speaks Romanian', async () => {
    setLocale('ro')
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    applications.track(seedId(4), 'saved')
    await mountPage(SavedPage)
    expect(text()).toContain('Joburi salvate')
    expect(button('Cele mai potrivite').getAttribute('aria-pressed')).toBe('true')
    expect(button('Cele mai noi')).toBeTruthy()
    expect(all('[data-test="since"]')).toEqual(['25 nov.', '25 nov.'])
    expect(all('[role="columnheader"]')).toEqual(['Potrivire', 'Job', 'Unde', 'Obligatorii', 'Salvat', ''])
    expect(all('[data-test="missing"]')).toContain('Lipsă: SnowflakeLipsă: TerraformLipsă: Infrastructure as Code+1')
    expect(text()).toContain('peste pragul tău (4,0+)')
    expect(button('Pregătește CV-ul')).toBeTruthy()
    expect(button('Scoate din salvate')).toBeTruthy()
  })

  it('says in Romanian when nothing is saved, or every saved job has a CV', async () => {
    setLocale('ro')
    useServices()
    await mountPage(SavedPage)
    expect(text()).toContain('Încă n-ai salvat nimic.')
    expect(button('Adaugă un job').getAttribute('href')).toBe('/jobs/add?from=saved')
    document.body.innerHTML = ''

    const { applications } = useServices()
    applications.track(seedId(2), 'applied')
    await mountPage(SavedPage)
    expect(text()).toContain('Toate joburile salvate au acum CV.')
  })

  it('says every saved job has a CV once they all moved on', async () => {
    const { applications } = useServices()
    applications.track(seedId(2), 'applied')
    await mountPage(SavedPage)
    expect(text()).toContain('Every saved job has a CV now.')
  })
})
