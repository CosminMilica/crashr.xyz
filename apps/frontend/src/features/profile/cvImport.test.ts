import { describe, expect, it } from 'vitest'
import { SAMPLE_CV_IMPORT } from '@/test/cv-service'
import { sampleProfile } from '@/test/profile-service'
import { fold, importPlan, pickedAtFirst } from './cvImport'

const draft = SAMPLE_CV_IMPORT.draft!

describe('importPlan', () => {
  it('lists what the CV adds and what differs, and counts what the profile has', () => {
    const plan = importPlan(sampleProfile(), draft)
    const keys = plan.items.map(item => `${item.state} ${item.key}`)
    expect(keys).toEqual([
      'differs field:headline',
      'new skill:kubernetes',
      'new skill:terraform',
      'new experience:1',
      'new project:0',
      'new certification:0',
      'differs language:english',
      'new language:german',
    ])
    expect(plan.known).toEqual({ about: 1, contact: 2, skills: 1, experience: 1, projects: 0, education: 1, certifications: 0, languages: 0 })
    expect(plan.items[0]).toMatchObject({ current: 'DevOps Engineer', detail: 'Senior DevOps Engineer' })
    expect(plan.items.find(item => item.key === 'language:english')?.write).toEqual({ kind: 'language', body: { name: 'English', level: 'C2' }, replaces: 'l2' })
    expect(plan.items.find(item => item.key === 'experience:1')).toMatchObject({ title: 'Junior Sysadmin · Nord Data', detail: '2018-07 – 2020-08 · Iași' })
  })

  it('picks the new things at first, never a value that would replace one', () => {
    const plan = importPlan(sampleProfile(), draft)
    const picked = pickedAtFirst(plan)
    expect(picked.has('skill:kubernetes')).toBe(true)
    expect(picked.has('field:headline')).toBe(false)
    expect(picked.has('language:english')).toBe(false)
  })

  it('fills an empty profile and leaves out what it cannot write', () => {
    const empty = { ...sampleProfile(), headline: '', skills: [], experience: [], education: [], languages: [] }
    const plan = importPlan(empty, {
      ...draft,
      education: [{ ...draft.education[0]!, level: 'diploma' }],
      languages: [{ name: 'English', level: 'fluent' }],
    })
    expect(plan.items.find(item => item.key === 'field:headline')?.state).toBe('new')
    expect(plan.items.find(item => item.section === 'education')?.write).toMatchObject({ body: { level: 'other' } })
    expect(plan.items.some(item => item.section === 'languages')).toBe(false)
    expect(plan.items.find(item => item.key === 'experience:0')?.detail).toBe('Iași')
  })
})

describe('fold', () => {
  it('ignores case, diacritics and punctuation', () => {
    expect(fold('  Iași, ROMÂNIA ')).toBe('iasi romania')
    expect(fold('CI/CD')).toBe('ci cd')
  })
})
