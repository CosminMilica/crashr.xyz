import { describe, expect, it } from 'vitest'
import { bucketSeries, daySeries, niceTicks, tickIndices, weekStart } from './series'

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

describe('weeks and axis values', () => {
  it('sums the postings of each week from its Monday, and keeps the week\'s last open count', () => {
    const weeks = bucketSeries(
      [{ day: '2026-11-28', open: 10, new: 0, closed: 0 }, { day: '2026-11-30', open: 12, new: 0, closed: 0 }, { day: '2026-12-02', open: 15, new: 0, closed: 0 }],
      [{ day: '2026-11-27', new: 2 }, { day: '2026-11-29', new: 3 }, { day: '2026-11-30', new: 1 }, { day: '2026-12-03', new: 4 }],
      'week',
    )
    expect(weeks).toEqual([{ day: '2026-11-23', open: 10, new: 5 }, { day: '2026-11-30', open: 15, new: 5 }])
    expect(weekStart('2026-11-30')).toBe('2026-11-30')
    expect(weekStart('2026-12-06')).toBe('2026-11-30')
  })

  it('rounds the top of an axis up to 1, 2, 2.5 or 5 times a power of ten', () => {
    expect(niceTicks(13)).toEqual([0, 10, 20])
    expect(niceTicks(0)).toEqual([0, 1])
    expect(niceTicks(1)).toEqual([0, 1])
    expect(niceTicks(240)).toEqual([0, 125, 250])
    expect(niceTicks(770)).toEqual([0, 500, 1000])
    expect(niceTicks(3)).toEqual([0, 5])
  })
})
