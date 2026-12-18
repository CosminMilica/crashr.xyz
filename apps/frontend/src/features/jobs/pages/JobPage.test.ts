import { afterEach, describe, expect, it, vi } from 'vitest'
import { SCORE_VERSION } from '@/features/jobs/match'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { button, click, mountPage, settle, useServices } from '@/test/crashr'
import JobPage from './JobPage.vue'
import { seedId } from '@/test/jobs-seed'

const text = () => document.body.textContent ?? ''

afterEach(() => {
  document.body.innerHTML = ''
})

describe('JobPage', () => {
  it('shows the job, the match and lets the person save it or not', async () => {
    const { applications, cvs } = useServices()
    await mountPage(JobPage, { at: `/jobs/${seedId(2)}`, props: { id: seedId(2) } })
    expect(document.querySelector('h1')!.parentElement!.textContent).toContain('Bitdefender')
    expect([...document.querySelectorAll('[data-test="facts"] li')].map(li => li.textContent)).toEqual(['Bucharest, hybrid', 'DevOps', 'Mid', '3+ years'])
    expect(document.querySelector('[data-test="via"]')!.textContent).toBe('Sample listing, not a real posting')
    expect(text()).toContain('2.0fitPartial match. Worth a try if the role excites you.')
    expect(document.querySelector('[data-test="match-note"]')!.textContent).toBe('Based in Bucharest, hybrid. You live in Iași and are not open to relocation.')
    expect(document.querySelector('[data-test="fit-reasons"]')!.textContent).toBe('5 of 8 must-haves · place ruled out by your preferences')
    expect(document.querySelector('[data-test="skip-badge"]')!.textContent).toBe('Suggested: skip')
    expect(document.querySelector('[data-test="fit-part-match"]')!.textContent).toBe('Match with the requirements, level and role · weight 85%40%')
    expect(document.querySelector('[data-test="fit-part-place"]')!.textContent).toContain('0%')
    expect(document.querySelector('[data-test="fit-capped"]')!.textContent).toBe('Capped at 2.0: the job asks for something your profile does not show, or a place your preferences rule out.')
    expect(document.querySelector('[data-test="match-basis"]')!.textContent).toMatch(/^Based on \d+ of \d+ requirements in the ad\.$/)
    expect(text()).toContain('Why people like it here')
    expect(text()).toContain('About Bitdefender')
    expect(document.querySelector('[data-test="list-look"]')!.textContent).toContain('What we look forExperience with Kubernetes.')
    expect(text()).not.toContain('View the original ad')
    expect(button('Prepare my CV').getAttribute('href')).toBe(`/jobs/${seedId(2)}/prepare`)
    await click(button('Save for later'))
    expect(applications.applications.get(seedId(2))).toMatchObject({ status: 'saved', score: 40, fit: 2, score_version: SCORE_VERSION })
    await click(button('Saved · tap to remove'))
    expect(applications.applications.has(seedId(2))).toBe(false)
    expect(cvs.analyses).toEqual([])
  })

  it('does not score a job whose ad gave no requirements, and saves it without a score', async () => {
    const { applications, jobs } = useServices()
    Object.assign(jobs.jobs.find(job => job.id === seedId(2))!, { must_have: [], nice_to_have: [], qualifications: [], responsibilities: [] })
    await mountPage(JobPage, { at: `/jobs/${seedId(2)}`, props: { id: seedId(2) } })
    expect(document.querySelector('[data-test="fit"]')!.textContent).toBe('—fit')
    expect(text()).toContain('No score: the ad lists no requirements to compare with your profile.')
    expect(document.querySelector('[data-test="fit-reasons"]')!.textContent).toBe('Not enough in the ad to score')
    expect(document.querySelector('[data-test="skip-badge"]')).toBeNull()
    expect(document.querySelector('[data-test="fit-not-scored"]')!.textContent).toBe('Not enough in the ad to score')
    expect(document.querySelector('[data-test="fit-capped"]')).toBeNull()
    await click(button('Save for later'))
    expect(applications.applications.get(seedId(2))).toMatchObject({ status: 'saved', score: null, fit: null })
    document.body.innerHTML = ''
    setLocale('ro')
    await mountPage(JobPage, { at: `/jobs/${seedId(2)}`, props: { id: seedId(2) } })
    expect(text()).toContain('Fără notă: anunțul nu are cerințe de comparat cu profilul tău.')
    expect(document.querySelector('[data-test="fit-reasons"]')!.textContent).toBe('Anunțul nu spune destul ca să-l notăm')
    setLocale('en')
  })

  it('has Claude read an imported job once it is saved, and says when its board no longer lists it', async () => {
    const { applications, jobs, cvs } = useServices()
    Object.assign(jobs.jobs.find(job => job.id === seedId(2))!, {
      source: 'import', origin: 'greenhouse', sample: false, posted_at: null, closed_at: '2026-11-25T10:00:00Z',
    })
    await mountPage(JobPage, { at: `/jobs/${seedId(2)}`, props: { id: seedId(2) } })
    expect(document.querySelector('[data-test="via"]')!.textContent).toBe('via Greenhouse')
    expect(document.querySelector('[data-test="closed"]')?.textContent).toContain('The company no longer lists this job')
    await click(button('Save for later'))
    expect(applications.applications.get(seedId(2))?.status).toBe('saved')
    expect(cvs.analyses).toEqual([seedId(2)])
  })

  it('follows the company of a job added from its board, so its jobs come to Find jobs', async () => {
    const { jobs } = useServices()
    const added = (id: string, url: string) => jobs.jobs.push({ ...structuredClone(jobs.jobs[1]!), id, url, source: 'link', added_by_me: true, sample: false, company: 'Northwind' })
    added('11111111-0000-4000-8000-000000000001', 'https://jobs.lever.co/northwind/aa11')
    added('11111111-0000-4000-8000-000000000002', 'https://www.linkedin.com/jobs/view/42')
    added('11111111-0000-4000-8000-000000000003', 'https://job-boards.greenhouse.io/awin/jobs/1')
    jobs.boards.push({ platform: 'greenhouse', board: 'awin', company: 'Awin', followed_at: '' })

    await mountPage(JobPage, { at: '/jobs/11111111-0000-4000-8000-000000000001', props: { id: '11111111-0000-4000-8000-000000000001' } })
    await vi.waitFor(() => expect(text()).toContain('Northwind posts its jobs on Lever.'))
    await click(button('Follow Northwind'))
    expect(jobs.boards.map(board => `${board.platform}/${board.board}/${board.company}`)).toEqual(['greenhouse/awin/Awin', 'lever/northwind/Northwind'])
    expect(text()).toContain('Following Northwind. Its jobs in Romania show up in Find jobs in a few minutes.')
    document.body.innerHTML = ''

    await mountPage(JobPage, { at: '/jobs/11111111-0000-4000-8000-000000000003', props: { id: '11111111-0000-4000-8000-000000000003' } })
    await vi.waitFor(() => expect(text()).toContain('crashr brings Awin’s jobs in Romania to Find jobs.'))
    document.body.innerHTML = ''

    await mountPage(JobPage, { at: '/jobs/11111111-0000-4000-8000-000000000002', props: { id: '11111111-0000-4000-8000-000000000002' } })
    await settle()
    expect(document.querySelector('[data-test="follow-company"]')).toBeNull()
  })

  it('says when following a company fails', async () => {
    const { jobs } = useServices()
    jobs.jobs.push({ ...structuredClone(jobs.jobs[1]!), id: '11111111-0000-4000-8000-000000000001', url: 'https://jobs.ashbyhq.com/linear/1', source: 'link', added_by_me: true, company: '' })
    server.use(http.post('*/api/jobs/v1/boards', () => HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })))
    await mountPage(JobPage, { at: '/jobs/11111111-0000-4000-8000-000000000001', props: { id: '11111111-0000-4000-8000-000000000001' } })
    await vi.waitFor(() => expect(text()).toContain('This company posts its jobs on Ashby.'))
    await click(button('Follow This company'))
    await vi.waitFor(() => expect(document.querySelector('[role="alert"]')?.textContent).toContain('We could not follow This company. Try again.'))
  })

  it('says, in each language, when the person follows as many companies as crashr allows', async () => {
    const { jobs } = useServices()
    jobs.jobs.push({ ...structuredClone(jobs.jobs[1]!), id: '11111111-0000-4000-8000-000000000001', url: 'https://jobs.lever.co/northwind/aa11', source: 'link', added_by_me: true, company: 'Northwind' })
    for (let at = 0; at < 20; at += 1) jobs.boards.push({ platform: 'greenhouse', board: `board-${at}`, company: `Company ${at}`, followed_at: '' })
    await mountPage(JobPage, { at: '/jobs/11111111-0000-4000-8000-000000000001', props: { id: '11111111-0000-4000-8000-000000000001' } })
    await vi.waitFor(() => expect(text()).toContain('Northwind posts its jobs on Lever.'))
    await click(button('Follow Northwind'))
    await vi.waitFor(() => expect(document.querySelector('[role="alert"]')?.textContent).toBe('You already follow 20 companies, the most crashr allows.'))
    expect(jobs.boards).toHaveLength(20)
    setLocale('ro')
    await settle()
    expect(document.querySelector('[role="alert"]')?.textContent).toBe('Urmărești deja 20 de companii, cât permite crashr.')
  })

  it('shows what the ad asks in its own words, and what is a plus', async () => {
    const { jobs } = useServices()
    Object.assign(jobs.jobs.find(job => job.id === seedId(2))!, {
      qualifications: ['6+ years of experience working in Python;', 'Good unit test and debugging skills;'], bonuses: ['Knowledge of MongoDB;'],
    })
    await mountPage(JobPage, { at: `/jobs/${seedId(2)}`, props: { id: seedId(2) } })
    expect(document.querySelector('[data-test="list-look"]')!.textContent).toBe('What we look for6+ years of experience working in Python;Good unit test and debugging skills;')
    expect(document.querySelector('[data-test="list-look"] [data-test="have"]')).toBeTruthy()
    expect(document.querySelector('[data-test="list-look"] strong')!.textContent).toBe('Python')
    expect(document.querySelector('[data-test="list-nice"]')!.textContent).toBe('Nice to haveKnowledge of MongoDB;')
    expect(document.querySelector('[data-test="list-nice"] [data-test="have"]')).toBeNull()
    expect(text()).not.toContain('Experience with Kubernetes.')
  })

  it('shows six items of a long list, all of them on request, and marks the requirements the person meets', async () => {
    useServices()
    await mountPage(JobPage, { at: `/jobs/${seedId(2)}`, props: { id: seedId(2) } })
    const look = () => document.querySelector('[data-test="list-look"]')!
    expect(look().querySelectorAll('li')).toHaveLength(6)
    expect([...look().querySelectorAll('li')].filter(li => li.querySelector('[data-test="have"]')).map(li => li.textContent))
      .toEqual(['Experience with Docker.', 'Experience with CI/CD.', 'Experience with Linux.'])
    await click(button('Show all (8)'))
    expect(look().querySelectorAll('li')).toHaveLength(8)
    await click(button('Show less'))
    expect(look().querySelectorAll('li')).toHaveLength(6)
  })

  it('offers a new CV once one is made, and no save button', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'applied')
    await mountPage(JobPage, { at: `/jobs/${seedId(1)}`, props: { id: seedId(1) } })
    expect(button('Prepare a new CV')).toBeTruthy()
    expect(text()).not.toContain('Save for later')
  })

  it('goes back where the person came from, or to Saved', async () => {
    useServices()
    const { router } = await mountPage(JobPage, { at: `/jobs/${seedId(1)}`, props: { id: seedId(1) } })
    await click(button('Back'))
    expect(router.currentRoute.value.name).toBe('crashr-saved')
  })

  it('shows a job the person added: its source, its original ad, and only the sections it has', async () => {
    const { jobs } = useServices()
    jobs.jobs.unshift({
      ...jobs.jobs[1]!, id: 'mine', source: 'text', read_from: 'text', added_by_me: true, sample: false, url: 'https://ejobs.ro/123',
      about: '', about_company: '', perks: [], responsibilities: [], areas: [], must_have: [], nice_to_have: [], work_mode: '', city: '',
    })
    await mountPage(JobPage, { at: '/jobs/mine', props: { id: 'mine' } })
    expect(document.querySelector('[data-test="via"]')!.textContent).toBe('Added by you · from pasted text')
    expect([...document.querySelectorAll('[data-test="facts"] li')].map(li => li.textContent)).toEqual(['Location not given', 'Mid', '3+ years'])
    expect(button('View the original ad ↗').getAttribute('href')).toBe('https://ejobs.ro/123')
    for (const section of ['About the role', 'What you will do', 'What we look for', 'Why people like it here', 'About Bitdefender']) {
      expect(text()).not.toContain(section)
    }
  })

  it('says when Claude read the requirements', async () => {
    const { jobs } = useServices()
    await mountPage(JobPage, { at: `/jobs/${jobs.jobs[0]!.id}`, props: { id: jobs.jobs[0]!.id } })
    expect(document.querySelector('[data-test="requirements-from"]')).toBeNull()
    document.body.innerHTML = ''
    jobs.jobs.unshift({ ...jobs.jobs[0]!, id: 'read', requirements_from: 'analysis' })
    await mountPage(JobPage, { at: '/jobs/read', props: { id: 'read' } })
    expect(document.querySelector('[data-test="requirements-from"]')!.textContent).toBe('Requirements as Claude read them from the ad.')
  })

  it('says so for an unknown job', async () => {
    useServices()
    await mountPage(JobPage, { at: '/jobs/9', props: { id: '9' } })
    expect(text()).toContain('We could not find this job')
  })

  it('speaks Romanian: the job, its match and following its company', async () => {
    setLocale('ro')
    const { jobs } = useServices()
    jobs.jobs.push({ ...structuredClone(jobs.jobs[1]!), id: '11111111-0000-4000-8000-000000000001', url: 'https://jobs.lever.co/northwind/aa11', source: 'link', added_by_me: true, sample: false, company: 'Northwind', closed_at: '2026-11-25T10:00:00Z' })
    await mountPage(JobPage, { at: '/jobs/11111111-0000-4000-8000-000000000001', props: { id: '11111111-0000-4000-8000-000000000001' } })
    expect([...document.querySelectorAll('[data-test="facts"] li')].map(li => li.textContent)).toEqual(['Bucharest, hibrid', 'DevOps', 'Mid', '3+ ani'])
    expect(document.querySelector('[data-test="via"]')!.textContent).toBe('Adăugat de tine · dintr-un link')
    expect(text()).toContain('2,0scorPotrivire parțială. Merită încercat dacă rolul te atrage.')
    expect(document.querySelector('[data-test="match-note"]')!.textContent).toBe('Jobul e în Bucharest, hibrid. Tu locuiești în Iași și nu vrei să te muți.')
    expect(document.querySelector('[data-test="skip-badge"]')!.textContent).toBe('Sugestie: sari peste')
    expect(text()).toContain('Limitat la 2,0')
    expect(document.querySelector('[data-test="list-look"]')!.textContent).toContain('Ce căutămExperiență cu Kubernetes.')
    expect(text()).toContain('Arată tot (8)')
    for (const section of ['Despre rol', 'Ce vei face', 'De ce le place oamenilor aici', 'Despre Northwind']) expect(text()).toContain(section)
    expect(document.querySelector('[data-test="closed"]')?.textContent).toContain('Compania nu mai afișează jobul')
    expect(document.querySelector('aside')!.getAttribute('aria-label')).toBe('Potrivirea ta')
    expect(button('Vezi anunțul original ↗')).toBeTruthy()
    expect(button('Pregătește CV-ul')).toBeTruthy()
    await click(button('Salvează pentru mai târziu'))
    expect(button('Salvat · atinge ca să-l scoți')).toBeTruthy()
    await vi.waitFor(() => expect(text()).toContain('Northwind își publică joburile pe Lever.'))
    expect(text()).toContain('Urmărește compania și joburile ei din România ajung în Caută joburi')
    await click(button('Urmărește Northwind'))
    expect(text()).toContain('Urmărești Northwind. Joburile ei din România apar în Caută joburi în câteva minute.')
  })

  it('speaks Romanian when a company it cannot name fails to follow, and sends the service the same fallback', async () => {
    setLocale('ro')
    const { jobs } = useServices()
    jobs.jobs.push({ ...structuredClone(jobs.jobs[1]!), id: '11111111-0000-4000-8000-000000000001', url: 'https://jobs.ashbyhq.com/linear/1', source: 'link', added_by_me: true, company: '' })
    let sent: unknown
    server.use(http.post('*/api/jobs/v1/boards', async ({ request }) => {
      sent = await request.json()
      return HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })
    }))
    await mountPage(JobPage, { at: '/jobs/11111111-0000-4000-8000-000000000001', props: { id: '11111111-0000-4000-8000-000000000001' } })
    await vi.waitFor(() => expect(text()).toContain('Această companie își publică joburile pe Ashby.'))
    await click(button('Urmărește Această companie'))
    await vi.waitFor(() => expect(document.querySelector('[role="alert"]')?.textContent).toContain('Nu am putut urmări Această companie. Încearcă din nou.'))
    expect(sent).toMatchObject({ company: 'This company' })
  })

  it('speaks Romanian for a job it cannot find, a new CV, and Claude\'s reading', async () => {
    setLocale('ro')
    const { jobs, applications } = useServices()
    await mountPage(JobPage, { at: '/jobs/9', props: { id: '9' } })
    expect(text()).toContain('Nu am găsit jobul')
    document.body.innerHTML = ''
    jobs.jobs.find(job => job.id === seedId(1))!.requirements_from = 'analysis'
    applications.track(seedId(1), 'applied')
    await mountPage(JobPage, { at: `/jobs/${seedId(1)}`, props: { id: seedId(1) } })
    expect(document.querySelector('[data-test="requirements-from"]')!.textContent).toBe('Cerințele, așa cum le-a citit Claude din anunț.')
    expect(button('Pregătește un CV nou')).toBeTruthy()
  })
})
