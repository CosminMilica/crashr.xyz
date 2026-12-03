import type { Interview } from './api/applications.schema'

/** An interview with the words its calendar event shows. */
export interface CalendarEvent {
  interview: Pick<Interview, 'id' | 'starts_at' | 'minutes' | 'place' | 'notes'>
  title: string
  description?: string
}

const stamp = (date: Date) => date.toISOString().replace(/[-:]/g, '').replace(/\.\d{3}/, '')

/** Text as an iCalendar value: backslashes, commas, semicolons and new lines escaped. */
const escape = (value: string) => value.replace(/\\/g, '\\\\').replace(/[,;]/g, match => `\\${match}`).replace(/\r?\n/g, '\\n')

/** Lines folded at 75 octets, as RFC 5545 asks. */
function fold(line: string) {
  const bytes = new TextEncoder().encode(line)
  if (bytes.length <= 75) return line
  const parts: string[] = []
  let current = ''
  for (const char of line) {
    if (new TextEncoder().encode(current + char).length > (parts.length ? 74 : 75)) {
      parts.push(current)
      current = ''
    }
    current += char
  }
  parts.push(current)
  return parts.join('\r\n ')
}

/** An iCalendar file with one event per interview, in UTC. */
export function icsOf(events: CalendarEvent[], now = new Date()) {
  const lines = ['BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//crashr//applications//EN', 'CALSCALE:GREGORIAN']
  for (const { interview, title, description } of events) {
    const start = new Date(interview.starts_at)
    const end = new Date(start.getTime() + interview.minutes * 60_000)
    lines.push(
      'BEGIN:VEVENT',
      `UID:${interview.id}@crashr.xyz`,
      `DTSTAMP:${stamp(now)}`,
      `DTSTART:${stamp(start)}`,
      `DTEND:${stamp(end)}`,
      `SUMMARY:${escape(title)}`,
    )
    if (interview.place) lines.push(`LOCATION:${escape(interview.place)}`)
    const text = [description, interview.notes].filter(Boolean).join('\n\n')
    if (text) lines.push(`DESCRIPTION:${escape(text)}`)
    lines.push('END:VEVENT')
  }
  lines.push('END:VCALENDAR')
  return `${lines.map(fold).join('\r\n')}\r\n`
}

/** Hands the browser the events as a .ics file to save or open in a calendar. */
export function downloadIcs(events: CalendarEvent[], name: string) {
  const url = URL.createObjectURL(new Blob([icsOf(events)], { type: 'text/calendar;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 0)
}
