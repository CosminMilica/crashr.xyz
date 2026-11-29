import { afterEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { mountPage, settle, useServices } from '@/test/crashr'
import { useJobSearchStore } from '@/features/jobs/stores/search'
import { seedId } from '@/test/jobs-seed'
import { sampleProfile } from '@/test/profile-service'
import SkillGapsPage from './SkillGapsPage.vue'

const text = () => document.body.textContent ?? ''
const section = (id: string) => document.querySelector(`[data-test="gaps-${id}"]`)?.textContent ?? ''

afterEach(() => {
  document.body.innerHTML = ''
})

describe('SkillGapsPage', () => {
  it('lists what the saved jobs ask for and the profile lacks, the most asked first', async () => {
    const profile = sampleProfile()
    profile.skills.push('Azure')
    const { applications } = useServices(profile)
    applications.track(seedId(1), 'saved')
    applications.track(seedId(2), 'cv_ready')
    applications.track(seedId(4), 'applied')
    const { router } = await mountPage(SkillGapsPage)
    expect(section('missing')).toMatch(/^Not in your profile \d+TerraformAsked in 2 of 3 saved jobs, always a must-have\.DevOps Engineer · Bitdefender/)
    expect(section('missing')).toContain('Windows ServerAsked in 1 of 3 saved jobs, always a must-have.System Administrator · Carpathia Systems')
    expect(section('missing')).not.toContain('AWS')
    expect(section('close')).toContain('AWSYou know Azure (cloud infrastructure).Asked in 1 of 3 saved jobs')
    const link = [...document.querySelectorAll('a')].find(item => item.textContent?.trim() === 'Snowflake Administrator DevOps · Capgemini Romania')!
    expect(link.getAttribute('href')).toBe(`/jobs/${seedId(1)}`)
    expect(text()).toContain('Learned one? Add it to your profile and it leaves this list.')
    await router.push(link.getAttribute('href')!)
    expect(router.currentRoute.value.name).toBe('crashr-job')
  })

  it('speaks Romanian', async () => {
    setLocale('ro')
    const profile = sampleProfile()
    profile.skills.push('Azure')
    const { applications } = useServices(profile)
    applications.track(seedId(1), 'saved')
    applications.track(seedId(2), 'cv_ready')
    applications.track(seedId(4), 'applied')
    await mountPage(SkillGapsPage)
    expect(text()).toContain('Competențe lipsă')
    expect(section('missing')).toMatch(/^Nu apar în profilul tău \d+TerraformCerută în 2 din 3 joburi salvate, mereu obligatorie\./)
    expect(section('close')).toMatch(/^Apropiate de ce știi \d+AWSȘtii Azure \(cloud infrastructure\)\.Cerută în 1 din 3 joburi salvate/)
    expect(text()).toContain('Ai învățat una? Adaug-o în profilul tău și dispare din listă.')
  })

  it('says in Romanian when there is nothing to show', async () => {
    setLocale('ro')
    useServices()
    await mountPage(SkillGapsPage)
    expect(text()).toContain('Salvează întâi câteva joburi.')
    document.body.innerHTML = ''

    const { applications, jobs } = useServices(sampleProfile({ skills: ['Python', 'Git', 'Docker'] }))
    const job = jobs.jobs.find(item => item.id === seedId(1))!
    job.must_have = ['Python', 'Git']
    job.nice_to_have = ['Docker']
    applications.track(seedId(1), 'saved')
    await mountPage(SkillGapsPage)
    expect(text()).toContain('Profilul tău acoperă toate cerințele joburilor salvate.')
  })

  it('says when the saved jobs cannot be loaded', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    server.use(http.get('*/api/jobs/v1/jobs', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await mountPage(SkillGapsPage)
    await vi.waitFor(() => expect(text()).toContain('We could not load your saved jobs'))
    expect(text()).not.toContain('Save a few jobs first')
  })

  it('asks for saved jobs first, and says when the profile covers them all', async () => {
    useServices()
    await mountPage(SkillGapsPage)
    expect(text()).toContain('Save a few jobs first.')
    document.body.innerHTML = ''

    const { applications, jobs } = useServices(sampleProfile({ skills: ['Python', 'SQL', 'Git', 'Linux', 'Docker', 'CI/CD', 'Bash', 'Monitoring'] }))
    const job = jobs.jobs.find(item => item.id === seedId(1))!
    job.must_have = ['Python', 'Git']
    job.nice_to_have = ['Docker']
    applications.track(seedId(1), 'saved')
    await mountPage(SkillGapsPage)
    expect(text()).toContain('Your profile covers every requirement of your saved jobs.')
  })

  it('names the skills that would open the most of the jobs Find jobs finds, even with nothing saved', async () => {
    const { jobs } = useServices(sampleProfile({ city: '', target_seniority: [] }))
    jobs.jobs.find(item => item.id === seedId(2))!.must_have = ['k8s', 'Docker', 'Linux']
    jobs.jobs.find(item => item.id === seedId(3))!.must_have = ['Kubernetes', 'Python']
    const { router } = await mountPage(SkillGapsPage)
    expect(text()).toContain('Save a few jobs first.')
    const market = section('market')
    expect(market).toContain('Skills that would open the most jobsFrom the jobs your Find jobs filters find: IT · Anywhere in Romania. Change filters')
    const cards = [...document.querySelectorAll('[data-test="unlock"]')].map(item => item.textContent)
    expect(cards[0]).toBe('KubernetesA must-have in 2 of 4 jobs.You would match 2 more jobs.Software Engineer · AmazonDevOps Engineer · Bitdefender')
    expect(cards.length).toBeLessThanOrEqual(10)
    expect(cards.some(card => /^(Networking|Backup|Infrastructure as Code|Virtualization)/.test(card ?? ''))).toBe(false)
    expect(cards.find(card => card?.startsWith('Terraform'))).toBe('TerraformA must-have in 1 of 4 jobs.Snowflake Administrator DevOps · Capgemini Romania')
    const link = [...document.querySelectorAll('[data-test="gaps-market"] a')].find(item => item.textContent?.trim() === 'Change filters')!
    await router.push(link.getAttribute('href')!)
    expect(router.currentRoute.value.name).toBe('crashr-jobs')
  })

  it('reads the jobs with Find jobs’ filters, set from the profile as Find jobs sets them', async () => {
    const { jobs } = useServices()
    await mountPage(SkillGapsPage)
    expect(section('market')).toContain('Iași + remote · Mid')
    expect(section('market')).toContain('Your Find jobs filters find no jobs right now.')
    const search = useJobSearchStore()
    search.location = ''
    search.level = 'Any'
    for (const job of jobs.jobs) job.must_have = ['Python']
    await settle()
    expect(section('market')).toContain('You have every must-have these jobs ask for.')
  })

  it('says when the market jobs cannot be loaded, and speaks Romanian', async () => {
    setLocale('ro')
    useServices(sampleProfile({ city: '', target_seniority: [] }))
    await mountPage(SkillGapsPage)
    expect(section('market')).toMatch(/^Competențele care ți-ar deschide cele mai multe joburiDin joburile pe care le găsesc filtrele tale din Caută joburi/)
    expect(section('market')).toContain('Obligatorie în 2 din 4 joburi.')
    document.body.innerHTML = ''

    server.use(http.get('*/api/jobs/v1/jobs', () => HttpResponse.json({ message: 'down' }, { status: 503 })))
    await mountPage(SkillGapsPage)
    await vi.waitFor(() => expect(section('market')).toContain('Nu am putut încărca joburile din Caută joburi'))
  })
})
