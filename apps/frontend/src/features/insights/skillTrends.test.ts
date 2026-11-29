import { describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { levelSegments, modeSegments } from './breakdown'
import { signed, skillTrends } from './skillTrends'

const skill = (name: string, new_7d: number, change_7d: number | null = null, change_30d: number | null = null) => ({ name, new_7d, change_7d, change_30d })

describe('skillTrends', () => {
  it('lists the tools the week’s new jobs ask for most until a change exists', () => {
    const skills = [skill('Go', 2), skill('CI/CD', 9), skill('Python', 5), skill('Rust', 0), ...['A', 'B', 'C', 'D'].map(name => skill(name, 1))]
    expect(skillTrends(skills)).toEqual({ kind: 'new', newest: [{ name: 'Python', new_7d: 5 }, { name: 'Go', new_7d: 2 }, { name: 'A', new_7d: 1 }, { name: 'B', new_7d: 1 }, { name: 'C', new_7d: 1 }] })
    expect(skillTrends([])).toEqual({ kind: 'new', newest: [] })
  })

  it('ranks rising and falling tools over 7 days, or 30 once any tool has it', () => {
    const week = [skill('Go', 0, 3), skill('Python', 0, -4), skill('Java', 0, 0), skill('Testing', 0, 9), skill('Rust', 0, 1), skill('PHP', 0, -1)]
    expect(skillTrends(week)).toEqual({ kind: 'changes', days: 7, rising: [{ name: 'Go', change: 3 }, { name: 'Rust', change: 1 }], falling: [{ name: 'Python', change: -4 }, { name: 'PHP', change: -1 }] })
    expect(skillTrends([...week, skill('Kafka', 0, 2, -6)], 1)).toEqual({ kind: 'changes', days: 30, rising: [], falling: [{ name: 'Kafka', change: -6 }] })
    expect([signed(3), signed(-2)]).toEqual(['+3', '-2'])
  })
})

describe('the level and work mode parts', () => {
  it('keeps each scale’s order and colour, not stated and unknown values last', () => {
    const levels = levelSegments([{ name: 'senior', open: 4 }, { name: '', open: 2 }, { name: 'junior', open: 1 }, { name: 'principal', open: 1 }])
    expect(levels.map(part => [part.label, part.open, part.fill])).toEqual([
      ['Junior', 1, 'fill-crashr-200'], ['Senior', 4, 'fill-crashr-500'], ['Not stated', 2, 'fill-ink-600'], ['principal', 1, 'fill-ink-600'],
    ])
    setLocale('ro')
    expect(modeSegments([{ name: 'onsite', open: 3 }, { name: 'remote', open: 1 }]).map(part => [part.label, part.swatch])).toEqual([['Remote', 'bg-crashr-200'], ['La birou', 'bg-crashr-500']])
    expect(modeSegments([{ name: '', open: 1 }])[0]!.label).toBe('Nespecificat')
  })
})
