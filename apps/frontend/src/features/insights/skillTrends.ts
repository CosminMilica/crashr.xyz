import type { SkillInsight } from './api/insights.schema'
import { isPractice } from './practices'

type Skill = Pick<SkillInsight, 'name' | 'new_7d' | 'change_7d' | 'change_30d'>

export interface SkillChange { name: string, change: number }

export type SkillTrends =
  | { kind: 'changes', days: 7 | 30, rising: SkillChange[], falling: SkillChange[] }
  | { kind: 'new', newest: { name: string, new_7d: number }[] }

/**
 * How the tools move: the most rising and falling over the longest window the snapshots cover (30 days once
 * any skill has it, else 7), or before any change exists, the tools the week's new jobs ask for most.
 */
export function skillTrends(skills: Skill[], limit = 5): SkillTrends {
  const tools = skills.filter(skill => !isPractice(skill.name))
  const days = tools.some(skill => skill.change_30d !== null) ? 30 : tools.some(skill => skill.change_7d !== null) ? 7 : null
  if (!days) {
    const newest = tools.filter(skill => skill.new_7d > 0).sort((a, b) => b.new_7d - a.new_7d).slice(0, limit)
    return { kind: 'new', newest: newest.map(({ name, new_7d }) => ({ name, new_7d })) }
  }
  const changes = tools.flatMap((skill) => {
    const change = days === 30 ? skill.change_30d : skill.change_7d
    return change ? [{ name: skill.name, change }] : []
  })
  return {
    kind: 'changes',
    days,
    rising: changes.filter(item => item.change > 0).sort((a, b) => b.change - a.change).slice(0, limit),
    falling: changes.filter(item => item.change < 0).sort((a, b) => a.change - b.change).slice(0, limit),
  }
}

/** "+3", "-2". */
export const signed = (change: number) => (change > 0 ? `+${change}` : String(change))
