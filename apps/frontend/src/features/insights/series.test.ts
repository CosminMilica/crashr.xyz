import { describe, expect, it } from 'vitest'
import { daySeries, tickIndices } from './series'

describe('the job trends series', () => {
  it('puts open jobs and new postings on one day axis, oldest first', () => {
    const trend = [{ day: '2026-11-29', open: 90, new: 3, closed: 1 }, { day: '2026-11-28', open: 88, new: 2, closed: 0 }]
    const postings = [{ day: '2026-11-27', new: 1 }, { day: '2026-11-28', new: 0 }, { day: '2026-11-29', new: 4 }]
    expect(daySeries(trend, postings)).toEqual([
      { day: '2026-11-27', open: null, new: 1 },
      { day: '2026-11-28', open: 88, new: 0 },
      { day: '2026-11-29', open: 90, new: 4 },
    ])
    expect(daySeries(trend, [])).toEqual([{ day: '2026-11-28', open: 88, new: null }, { day: '2026-11-29', open: 90, new: null }])
  })

  it('spreads a few ticks over the days, the first and the last included', () => {
    expect(tickIndices(90, 5)).toEqual([0, 22, 45, 67, 89])
    expect(tickIndices(2, 5)).toEqual([0, 1])
    expect(tickIndices(1, 3)).toEqual([0])
    expect(tickIndices(0, 3)).toEqual([])
  })
})
