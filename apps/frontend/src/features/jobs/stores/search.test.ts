import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useJobSearchStore } from './search'

describe('the job search store', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('keeps the companies picked out of the service’s filters, names them in the summary, and resets them', () => {
    const search = useJobSearchStore()
    expect(search.companies).toEqual([])
    search.companies = ['Bitdefender']
    expect(search.filters).not.toHaveProperty('companies')
    expect(search.summary).toBe('All areas · Anywhere · Bitdefender')
    search.companies = ['Bitdefender', 'Amazon']
    expect(search.summary).toBe('All areas · Anywhere · 2 companies')
    search.reset()
    expect(search.companies).toEqual([])
    expect(search.summary).toBe('All areas · Anywhere')
  })
})
