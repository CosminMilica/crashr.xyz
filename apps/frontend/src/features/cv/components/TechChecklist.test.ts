import { afterEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { jobSchema, type Job } from '@/features/jobs/api/jobs.schema'
import { mountPage } from '@/test/crashr'
import { CATALOG_JOBS } from '@/test/jobs-seed'
import { sampleProfile } from '@/test/profile-service'
import TechChecklist from './TechChecklist.vue'

const topics = () => [...document.querySelectorAll<HTMLElement>('[data-test="tech-topic"]')]
const topic = (skill: string) => topics().find(item => item.querySelector('span')!.textContent!.startsWith(`${skill} (`))!

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

const job = (change: Partial<Job> = {}): Job => ({ ...jobSchema.parse(CATALOG_JOBS[0]), ...change })

describe('TechChecklist', () => {
  it('lists up to ten requirements, the missing ones first, each with the first line of the ad that names it', async () => {
    const ad = job({
      nice_to_have: ['Kubernetes', 'Ansible', 'Bash'],
      qualifications: ['Hands-on Terraform experience on AWS.'],
      responsibilities: ['Develop and maintain Terraform modules.', 'Write SQL reports on Snowflake.'],
    })
    await mountPage(TechChecklist, { props: { job: ad, profile: sampleProfile() } })
    const names = topics().map(item => item.querySelector('span')!.textContent!.replace(/ \(.*\)$/, '').trim())
    expect(names).toHaveLength(10)
    expect(names.slice(0, 3)).toEqual(['Snowflake', 'Terraform', 'Infrastructure as Code'])
    expect(names).not.toContain('Bash')
    const terraform = topic('Terraform')
    expect(terraform.textContent).toContain('Hands-on Terraform experience on AWS.')
    expect(terraform.textContent).toContain('Not in your profile')
    const sql = topic('SQL')
    expect(sql.textContent).toContain('In your profile')
    expect(sql.textContent).toContain('Write SQL reports on Snowflake.')
    const rbac = topic('RBAC')
    expect(rbac.textContent).toContain('The ad names it only in its list of requirements.')
  })

  it('says when the ad lists nothing to revise, in Romanian too', async () => {
    setLocale('ro')
    await mountPage(TechChecklist, { props: { job: job({ must_have: [] }), profile: sampleProfile() } })
    expect(document.body.textContent).toContain('Listă tehnică')
    expect(document.body.textContent).toContain('Anunțul nu are cerințe de recapitulat.')
    document.body.innerHTML = ''
    await mountPage(TechChecklist, { props: { job: job(), profile: sampleProfile() } })
    expect(topics()[0]!.textContent).toContain('Nu e în profilul tău')
    expect(topic('RBAC').textContent).toContain('Anunțul o numește doar în lista de cerințe.')
  })
})
