import { afterEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import {
  byFit, curve, DEFAULT_THRESHOLD, FIT_CAP, FIT_CURVE, FIT_WEIGHTS, fitLevel, fitOf, fitReasons, passesFit, placePart, preferencesPart, reaches, scoreJob, seenOf, suggestSkip,
} from './fit'
import type { Person } from './match'

const match = (score: number, extra: Partial<Parameters<typeof fitOf>[1]> = {}) => ({ score, read: 6, unread: 0, rough: false, hard: [], place: '', ...extra })
const home = { city: 'București', work_modes: ['remote', 'hybrid'] as ('remote' | 'hybrid' | 'onsite')[], open_to_relocation: true }

afterEach(() => setLocale('en'))

describe('the fit curve', () => {
  it('runs from 0 to 1, rises at every anchor and clamps outside', () => {
    expect(curve(0)).toBe(0)
    expect(curve(1)).toBe(1)
    expect(curve(-1)).toBe(0)
    expect(curve(2)).toBe(1)
    for (let i = 1; i < FIT_CURVE.length; i++) expect(FIT_CURVE[i]![1]).toBeGreaterThan(FIT_CURVE[i - 1]![1])
    expect(curve(0.55)).toBeCloseTo(0.75)
    expect(curve(0.475)).toBeCloseTo(0.525)
  })

  it('has weights that add up to 1', () => {
    expect(Object.values(FIT_WEIGHTS).reduce((sum, weight) => sum + weight, 0)).toBeCloseTo(1)
  })
})

describe('the place part', () => {
  it('is 1 where and how the person works, less elsewhere, 0 when ruled out, unknown without a place on either side', () => {
    const person = { place: home }
    expect(placePart({ city: 'Bucharest', work_mode: 'hybrid' }, { place: '' }, person)).toBe(1)
    expect(placePart({ city: 'Cluj-Napoca', work_mode: 'remote' }, { place: '' }, person)).toBe(1)
    expect(placePart({ city: 'Cluj-Napoca', work_mode: 'hybrid' }, { place: '' }, person)).toBe(0.75)
    expect(placePart({ city: 'București', work_mode: 'onsite' }, { place: '' }, person)).toBe(0.5)
    expect(placePart({ city: 'Iași', work_mode: 'onsite' }, { place: 'Based in Iași' }, person)).toBe(0)
    expect(placePart({ city: '', work_mode: '' }, { place: '' }, person)).toBeNull()
    expect(placePart({ city: 'Iași', work_mode: 'hybrid' }, { place: '' }, {})).toBeNull()
  })
})

describe('the preferences part', () => {
  it('counts a level next to the wanted one, not two away, and the fields, each only when both sides name it', () => {
    expect(preferencesPart({ level: 'senior' }, { levels: ['mid'] })).toBe(1)
    expect(preferencesPart({ level: 'lead' }, { levels: ['junior', 'mid'] })).toBe(0)
    expect(preferencesPart({ level: '', title: 'Principal Engineer' }, { levels: ['principal'] })).toBe(1)
    expect(preferencesPart({ level: 'junior' }, { levels: ['intern'] })).toBe(1)
    expect(preferencesPart({ level: '', years_required: 8 }, { levels: ['junior'] })).toBe(0)
    expect(preferencesPart({ level: '' }, { levels: ['mid'] })).toBeNull()
    expect(preferencesPart({ domains: ['finance'] }, { domains: ['it'] })).toBe(0)
    expect(preferencesPart({ level: 'mid', domains: ['finance'] }, { levels: ['mid'], domains: ['it'] })).toBe(0.5)
    expect(preferencesPart({ domains: ['it', 'finance'] }, { domains: ['finance'] })).toBe(1)
    expect(preferencesPart({}, {})).toBeNull()
  })

  it('reads the level from the ad, its title or its years', () => {
    expect(fitLevel({ level: 'mid' })).toBe('mid')
    expect(fitLevel({ level: '', years_required: 5 })).toBe('senior')
    expect(fitLevel({ level: '', years_required: 1 })).toBe('junior')
    expect(fitLevel({ level: '', years_required: 3 })).toBe('mid')
    expect(fitLevel({ level: '', years_required: 9 })).toBe('lead')
    expect(fitLevel({})).toBe('')
  })
})

describe('fitOf', () => {
  it('weighs the match, the place and the preferences, leaving out what nothing says', () => {
    const person: Pick<Person, 'place' | 'levels' | 'domains'> = { place: home, levels: ['mid'], domains: ['it'] }
    const all = fitOf({ city: 'Bucharest', work_mode: 'hybrid', level: 'mid', domains: ['it'] }, match(60), person)
    expect(all.raw).toBeCloseTo(0.85 * 0.6 + 0.1 + 0.05)
    expect(all.parts.map(part => part.value)).toEqual([0.6, 1, 1])
    const matchOnly = fitOf({}, match(60), {})
    expect(matchOnly.raw).toBeCloseTo(0.6)
    expect(matchOnly.parts.map(part => part.value)).toEqual([0.6, null, null])
  })

  it('does not score a job whose ad gave no requirements, whatever its place and field say', () => {
    const person: Pick<Person, 'place' | 'levels' | 'domains'> = { place: home, levels: ['mid'], domains: ['it'] }
    const bare = fitOf({ domains: ['it'] }, match(0, { read: 0 }), person)
    expect(bare).toMatchObject({ fit: null, rough: false })
    expect(bare.parts.map(part => part.value)).toEqual([null, null, 1])
    expect(fitOf({ city: 'Bucharest', work_mode: 'hybrid', level: 'mid', domains: ['it'] }, match(0, { read: 0 }), person).fit).toBeNull()
    expect(fitOf({}, match(0, { read: 0, unread: 2 }), {}).fit).toBe(1)
  })

  it('maps onto 1 to 5 with one decimal, and stays at the cap for a missing requirement or a place ruled out', () => {
    expect(fitOf({}, match(100), {}).fit).toBe(5)
    expect(fitOf({}, match(55), {}).fit).toBe(4)
    expect(fitOf({}, match(0), {}).fit).toBe(1)
    expect(fitOf({}, match(100, { hard: ['German'] }), {})).toMatchObject({ fit: FIT_CAP, capped: true })
    expect(fitOf({ city: 'Iași', work_mode: 'onsite' }, match(100, { place: 'Based in Iași' }), { place: home })).toMatchObject({ fit: FIT_CAP, capped: true })
    expect(fitOf({}, match(10, { hard: ['German'] }), {}).fit).toBeLessThan(FIT_CAP)
    expect(fitOf({}, match(70, { rough: true }), {}).rough).toBe(true)
  })
})

describe('the skip suggestion', () => {
  it('shows under the bar unless the job is kept', () => {
    expect(DEFAULT_THRESHOLD).toBe(4)
    expect(suggestSkip(3.9, 4, false)).toBe(true)
    expect(suggestSkip(4, 4, false)).toBe(false)
    expect(suggestSkip(2, 4, true)).toBe(false)
    expect(suggestSkip(null, 4, false)).toBe(false)
  })
})

describe('a job not scored', () => {
  it('passes only the any-fit filter, or when kept', () => {
    expect(passesFit(null, 'any', 4, false)).toBe(true)
    expect(([3, 4, 'bar'] as const).map(floor => passesFit(null, floor, 4, false))).toEqual([false, false, false])
    expect(passesFit(null, 4, 4, true)).toBe(true)
    expect(reaches(null, 1)).toBe(false)
    expect(reaches(4, 4)).toBe(true)
  })

  it('sorts after every scored job, then by the match', () => {
    const jobs = [{ id: 'a', fit: null, score: 90 }, { id: 'b', fit: 1, score: 5 }, { id: 'c', fit: null, score: 0 }, { id: 'd', fit: 4.2, score: 70 }]
    expect([...jobs].sort(byFit).map(job => job.id)).toEqual(['d', 'b', 'a', 'c'])
  })

  it('records nothing seen with a save or skip', () => {
    expect(seenOf({ score: 0, fit: null })).toBeUndefined()
    expect(seenOf({ score: 72, fit: 3.5 })).toEqual({ score: 72, fit: 3.5 })
  })
})

describe('fitReasons', () => {
  const person: Person = { years: 2, areas: ['DevOps'], titles: ['DevOps Engineer'], place: home, levels: ['mid'], domains: ['it'] }
  const job = {
    title: 'DevOps Engineer', must_have: ['Kubernetes', 'Terraform', 'AWS'], nice_to_have: [], areas: ['DevOps'], level: 'mid' as const,
    years_required: null, city: 'Bucharest', work_mode: 'hybrid' as const, domains: ['it'],
  }

  it('starts with the must-haves the person has, then what costs most, in at most three', () => {
    const scored = scoreJob(job, ['Kubernetes', 'Terraform'], person)
    expect(fitReasons(job, scored, person)).toEqual(['2 of 3 must-haves'])
    const far = { ...job, city: 'Cluj-Napoca', level: 'lead' as const }
    const farScored = scoreJob(far, ['Kubernetes'], person)
    expect(fitReasons(far, farScored, person)).toEqual(['1 of 3 must-haves', '5 years short', 'in Cluj-Napoca, a move'])
  })

  it('names a cap, a role elsewhere, an outgrown level, another work mode, fields and a rough read', () => {
    const german = { ...job, qualifications: ['Fluent in German (required)'] }
    expect(fitReasons(german, scoreJob(german, ['Kubernetes'], person), person)[1]).toBe('asks for German')
    const product = { ...job, title: 'Product Manager', areas: ['Product'], must_have: ['Jira'] }
    expect(fitReasons(product, scoreJob(product, [], person), person)).toEqual(['0 of 1 must-haves', 'Product role', 'rough guess'])
    const empty = { ...job, must_have: [] }
    expect(fitReasons(empty, scoreJob(empty, [], person), person)).toEqual(['Not enough in the ad to score'])
    const junior = { ...job, level: 'junior' as const }
    const veteran = { ...person, years: 9, levels: ['lead'] }
    expect(fitReasons(junior, scoreJob(junior, ['Kubernetes'], veteran), veteran)).toEqual(['1 of 3 must-haves', 'Junior role, below your level', 'Junior level, not one you want'])
    const onsite = { ...job, work_mode: 'onsite' as const }
    expect(fitReasons(onsite, scoreJob(onsite, ['Kubernetes', 'Terraform', 'AWS'], person), person)).toEqual(['3 of 3 must-haves', 'on-site, not your pick'])
    const finance = { ...job, domains: ['finance'] }
    expect(fitReasons(finance, scoreJob(finance, ['Kubernetes', 'Terraform', 'AWS'], person), person)).toEqual(['3 of 3 must-haves', 'outside your fields'])
    const ruled = { ...job, city: 'Iași', work_mode: 'onsite' as const }
    const settled = { ...person, place: { ...home, open_to_relocation: false } }
    expect(fitReasons(ruled, scoreJob(ruled, ['Kubernetes'], settled), settled)[1]).toBe('place ruled out by your preferences')
  })

  it('speaks Romanian', () => {
    setLocale('ro')
    const far = { ...job, city: 'Cluj-Napoca' }
    expect(fitReasons(far, scoreJob(far, ['Kubernetes'], person), person)).toEqual(['1 din 3 cerințe obligatorii', 'în Cluj-Napoca, cu mutare'])
    const empty = { ...job, must_have: [] }
    expect(fitReasons(empty, scoreJob(empty, [], person), person)).toEqual(['Anunțul nu spune destul ca să-l notăm'])
  })
})
