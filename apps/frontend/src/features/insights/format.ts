import { formatDate } from '@/features/common/i18n'

/** A `YYYY-MM-DD` day (or the day of a timestamp) as a local date, so no time zone moves it to the day before. */
export function dayDate(day: string): Date {
  const [year, month, date] = day.slice(0, 10).split('-').map(Number)
  return new Date(year!, month! - 1, date!)
}

/** "28 Nov". */
export const dayLabel = (day: string) => formatDate(dayDate(day), { day: 'numeric', month: 'short' })

/** "28 November 2026". */
export const longDayLabel = (day: string) => formatDate(dayDate(day), { day: 'numeric', month: 'long', year: 'numeric' })

/** A share of 0 to 1 as a whole percent; a share above zero shows at least 1%. */
export const percent = (share: number) => (share > 0 ? Math.max(1, Math.round(share * 100)) : 0)

/** The trend needs a week of daily snapshots before its line says anything. */
export const TREND_MIN_POINTS = 7
