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

  it('sends Romanian companies only to the service, names it in the summary, and resets it', () => {
    const search = useJobSearchStore()
    expect(search.filters.romanian).toBe(false)
    search.romanian = true
    expect(search.filters.romanian).toBe(true)
    expect(search.summary).toBe('All areas · Anywhere · Romanian companies')
    search.reset()
    expect(search.romanian).toBe(false)
  })

  it('names the posted window in the summary, applies it in the browser, and resets it', () => {
    const search = useJobSearchStore()
    expect(search.postedFilter).toEqual({ window: 'any', from: '', to: '' })
    expect(search.postedOptions.map(option => option.label)).toEqual(['Any time', 'Past day', 'Past week', 'Past 2 weeks', 'Past month', 'Custom range'])
    search.posted = 'week'
    expect(search.filters).not.toHaveProperty('posted')
    expect(search.summary).toBe('All areas · Anywhere · Past week')
    expect(search.postedOptions.find(option => option.pressed)?.value).toBe('week')
    search.posted = 'custom'
    expect(search.summary).toBe('All areas · Anywhere · Custom dates')
    search.postedFrom = '2026-11-01'
    expect(search.summary).toBe('All areas · Anywhere · Posted from 1 Nov')
    search.postedTo = '2026-11-20'
    expect(search.summary).toBe('All areas · Anywhere · Posted 1 Nov – 20 Nov')
    search.postedFrom = ''
    expect(search.summary).toBe('All areas · Anywhere · Posted until 20 Nov')
    search.reset()
    expect(search.postedFilter).toEqual({ window: 'any', from: '', to: '' })
  })
})
