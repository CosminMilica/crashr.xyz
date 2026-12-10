import { afterEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { jobSchema, type Job } from '@/features/jobs/api/jobs.schema'
import type { Profile } from '@/features/profile/api/profile.schema'
import { mountPage } from '@/test/crashr'
import { CATALOG_JOBS } from '@/test/jobs-seed'
import { sampleProfile } from '@/test/profile-service'
import HrScreenCard from './HrScreenCard.vue'

const part = (name: string) => document.querySelector<HTMLElement>(`[data-test="hr-${name}"]`)!

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

const job = (change: Partial<Job> = {}): Job => ({ ...jobSchema.parse(CATALOG_JOBS[0]), ...change })

function profileWith(change: Partial<Profile> = {}): Profile {
  return { ...sampleProfile(), ...change }
}

const gapped = (profile: Profile): Profile => ({
  ...profile,
  experience: [
    { ...profile.experience[0]!, start: '2022-03', end: '' },
    { ...profile.experience[1]!, start: '2020-09', end: '2021-06' },
  ],
})

async function show(profile: Profile, ad = job()) {
  await mountPage(HrScreenCard, { props: { job: ad, profile } })
}

describe('HrScreenCard', () => {
  it('reads notice, start date, a salary range, place, languages and gaps from the profile and the ad', async () => {
    const ad = job({ qualifications: ['Fluent English; German at B2 level is required.'], work_mode: 'hybrid' })
    await show(gapped(profileWith({ available_from: '2027-03', salary_min: 8000, salary_currency: 'RON', salary_period: 'month' })), ad)
    expect(part('notice').textContent).toContain('Your notice period is 4 weeks.')
    expect(part('notice').textContent).toContain('You can start from March 2027.')
    expect(part('salary').textContent).toContain('Answer with a range that starts at 8,000 RON per month.')
    expect(part('place').textContent).toContain('The job: Iași, hybrid.')
    expect(part('place').textContent).toContain('You: Iași, remote / hybrid.')
    expect(part('place').textContent).toContain('It fits what you want.')
    expect(part('languages').textContent).toContain('English: you list C1.')
    expect(part('languages').textContent).toContain('German: not in your profile. Expect to be asked.')
    expect(part('gaps').textContent).toContain('July 2021 – February 2022: 8 months between Bonbon Labs and Verde Cloud. Have a short reason ready.')
  })

  it('asks for the notice and the salary band when the profile does not say, and links to Preferences', async () => {
    await show(profileWith({ notice_period_weeks: null, available_from: '' }))
    expect(part('notice').textContent).toContain('Your profile does not say your notice period or when you can start.')
    expect(part('notice').querySelector('a')!.getAttribute('href')).toBe('/preferences')
    expect(part('salary').textContent).toContain('Ask for the role\'s salary band first.')
    expect(part('salary').querySelector('a')!.textContent).toBe('Set it in Preferences')
    expect(part('languages').textContent).toBe('LanguagesThe ad names no language.')
    expect(part('gaps').textContent).toContain('No gap of more than 3 months between your roles.')
  })

  it('says when the place does not fit what the person wants', async () => {
    await show(profileWith({ city: 'Cluj-Napoca', work_modes: ['remote'], open_to_relocation: false }))
    expect(part('place').textContent).toContain('The job: Iași, on-site.')
    expect(part('place').textContent).toContain('You: Cluj-Napoca, remote.')
    expect(part('place').textContent).not.toContain('It fits what you want.')
    document.body.innerHTML = ''
    await show(profileWith({ city: '', work_modes: [] }))
    expect(part('place').textContent).toContain('Your profile does not say where or how you want to work.')
  })

  it('finds the languages an ad names in Romanian, and shows the card in Romanian', async () => {
    setLocale('ro')
    const ad = job({ qualifications: ['Limba engleză la nivel avansat', 'Limba germană constituie un avantaj'], responsibilities: ['Vorbit fluent limba franceză'] })
    await show(gapped(profileWith({ salary_min: 8000, salary_currency: 'RON', salary_period: 'month', open_to_relocation: true })), ad)
    expect(part('notice').textContent).toContain('Preavizul tău e de 4 săptămâni.')
    expect(part('salary').textContent).toContain('Răspunde cu un interval care pornește de la 8.000 RON pe lună.')
    expect(part('place').textContent).toContain('deschis la relocare')
    expect(part('languages').textContent).toContain('Engleză: ai trecut C1.')
    expect(part('languages').textContent).toContain('Germană: nu e în profilul tău.')
    expect(part('languages').textContent).toContain('Franceză: nu e în profilul tău.')
    expect(part('gaps').textContent).toContain('iulie 2021 – februarie 2022: 8 luni între Bonbon Labs și Verde Cloud.')
  })
})
