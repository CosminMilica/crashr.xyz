import { describe, expect, it } from 'vitest'
import { byCompany, companyKey, companyOptions } from './companies'

const jobs = ['Bitdefender', ' bitdefender ', 'Amazon', 'UiPath', 'Ui  Path', 'Bit Defender', ''].map(company => ({ company }))

describe('the company filter', () => {
  it('folds case and spaces', () => {
    expect(companyKey('  Ui   Path ')).toBe('ui path')
  })

  it('offers each company with its jobs, the most first, then by name, and keeps a pick none of them has', () => {
    expect(companyOptions(jobs)).toEqual([
      { value: 'Bitdefender', label: 'Bitdefender · 2', count: 2 },
      { value: 'Amazon', label: 'Amazon · 1', count: 1 },
      { value: 'Bit Defender', label: 'Bit Defender · 1', count: 1 },
      { value: 'Ui Path', label: 'Ui Path · 1', count: 1 },
      { value: 'UiPath', label: 'UiPath · 1', count: 1 },
    ])
    expect(companyOptions(jobs.slice(2, 3), ['amazon', 'Oracle'])).toEqual([
      { value: 'Amazon', label: 'Amazon · 1', count: 1 },
      { value: 'Oracle', label: 'Oracle · 0', count: 0 },
    ])
  })

  it('keeps the jobs of the companies picked, whatever their spelling, and every job without a pick', () => {
    expect(byCompany(jobs, ['BITDEFENDER', 'ui path']).map(job => job.company)).toEqual(['Bitdefender', ' bitdefender ', 'Ui  Path'])
    expect(byCompany(jobs, [])).toBe(jobs)
  })
})
