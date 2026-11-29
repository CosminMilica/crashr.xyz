import { t } from '@/features/common/i18n'
import type { TitleInsight } from './api/insights.schema'

/** A part of a stacked bar: its label and count, and the fill and swatch classes that colour it. */
export interface Segment { key: string, label: string, open: number, fill: string, swatch: string }

// One hue, light to dark, in each scale's order; "not stated" is grey.
const STEPS = [['fill-crashr-200', 'bg-crashr-200'], ['fill-crashr-400', 'bg-crashr-400'], ['fill-crashr-500', 'bg-crashr-500'], ['fill-crashr-600', 'bg-crashr-600']] as const
const UNSTATED = ['fill-ink-600', 'bg-ink-600'] as const

const LEVELS = ['junior', 'mid', 'senior', 'lead'] as const
const MODES = ['remote', 'hybrid', 'onsite'] as const

/** The counts as a stacked bar's parts in the scale's order, colour by value; '' and unknown values last, as not stated. */
function segments(counts: TitleInsight[], order: readonly string[], label: (name: string) => string | undefined): Segment[] {
  const known = order.flatMap((name, index) => counts.filter(item => item.name === name).map(item => ({ item, step: STEPS[index]! })))
  const rest = counts.filter(item => !order.includes(item.name)).map(item => ({ item, step: UNSTATED }))
  return [...known, ...rest].map(({ item, step }) => ({
    key: item.name || '-',
    label: (item.name && label(item.name)) || (item.name || t.value.insights.notStated),
    open: item.open,
    fill: step[0],
    swatch: step[1],
  }))
}

export const levelSegments = (levels: TitleInsight[]) => segments(levels, LEVELS, name => (t.value.jobs.jobLevels as Record<string, string>)[name])
export const modeSegments = (modes: TitleInsight[]) => segments(modes, MODES, name => (t.value.jobs.workModes as Record<string, string>)[name])
