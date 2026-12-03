import { describe, expect, it } from 'vitest'
import { icsOf } from './calendar'

describe('icsOf', () => {
  it('writes one event per interview, in UTC, with its text escaped and long lines folded', () => {
    const ics = icsOf([
      {
        interview: { id: 'a', starts_at: '2026-12-09T13:00:00.000Z', minutes: 90, place: 'Str. Lăpușneanu 1, Iași', notes: 'Bring the portfolio; ask about on-call' },
        title: 'Technical interview · Hootsuite',
        description: 'Intermediate Software Developer, DevOps\nWith Ana',
      },
      { interview: { id: 'b', starts_at: '2026-12-05T09:00:00.000Z', minutes: 30, place: null, notes: null }, title: 'HR call · Dedeman' },
    ], new Date('2026-12-03T10:00:00Z'))
    const lines = ics.split('\r\n')
    expect(lines[0]).toBe('BEGIN:VCALENDAR')
    expect(ics.endsWith('END:VCALENDAR\r\n')).toBe(true)
    expect(lines).toContain('UID:a@crashr.xyz')
    expect(lines).toContain('DTSTAMP:20261203T100000Z')
    expect(lines).toContain('DTSTART:20261209T130000Z')
    expect(lines).toContain('DTEND:20261209T143000Z')
    expect(lines).toContain('SUMMARY:Technical interview · Hootsuite')
    expect(lines).toContain('LOCATION:Str. Lăpușneanu 1\\, Iași')
    expect(ics.replace(/\r\n /g, '')).toContain('DESCRIPTION:Intermediate Software Developer\\, DevOps\\nWith Ana\\n\\nBring the portfolio\\; ask about on-call')
    expect(lines.every(line => new TextEncoder().encode(line).length <= 75)).toBe(true)
    expect(lines.filter(line => line === 'BEGIN:VEVENT')).toHaveLength(2)
    expect(lines).toContain('DTEND:20261205T093000Z')
  })
})
