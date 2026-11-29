import { describe, expect, it } from 'vitest'
import { defaultArea, domainOf, fieldAreas, learnNext, withCounts } from './positions'

const areas = [{ name: 'Backend', open: 5, new_7d: 1 }, { name: 'Payables', open: 9, new_7d: 0 }, { name: 'DevOps', open: 7, new_7d: 2 }]
const tool = (name: string, open: number) => ({ name, open, must: open, nice: 0, share: open / 10, new_7d: 0, change_30d: null })

describe('positions', () => {
  it('keeps to the person’s fields, every field when they picked none', () => {
    expect(fieldAreas(['it'])).toHaveLength(13)
    expect(fieldAreas(['hr', 'nope'])).toEqual(['Recruitment', 'HR generalist', 'Compensation & benefits', 'Training & development', 'HR administration'])
    expect(fieldAreas([])).toHaveLength(35)
    expect(domainOf('Payables')).toBe('accounting')
    expect(domainOf('Quantum')).toBe('')
  })

  it('counts each area, the busiest first', () => {
    expect(withCounts(['Frontend', 'Backend', 'DevOps'], areas).map(area => [area.name, area.open])).toEqual([['DevOps', 7], ['Backend', 5], ['Frontend', 0]])
  })

  it('opens on the address’s position, else Find jobs’ single area, else the busiest of the fields', () => {
    const fields = fieldAreas(['it'])
    expect(defaultArea({ query: 'Tax', searchAreas: ['Data'], fields, areas })).toBe('Tax')
    expect(defaultArea({ query: '', searchAreas: ['Data'], fields, areas })).toBe('Data')
    expect(defaultArea({ query: '', searchAreas: ['Data', 'QA'], fields, areas })).toBe('DevOps')
    expect(defaultArea({ query: '', searchAreas: [], fields: [], areas })).toBe('')
  })

  it('suggests the most asked tools the person lacks', () => {
    const tools = [tool('Go', 3), tool('Python', 8), tool('k8s', 6), tool('Rust', 1), tool('AWS', 5)]
    expect(learnNext(tools, ['Python', 'Kubernetes']).map(item => item.name)).toEqual(['AWS', 'Go', 'Rust'])
    expect(learnNext(tools, [], 1).map(item => item.name)).toEqual(['Python'])
  })
})
