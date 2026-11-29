import { DOMAIN_AREAS } from '@/features/jobs/api/jobs.schema'
import type { Domain } from '@/features/profile/api/profile.schema'
import type { Insights, SkillInsight } from './api/insights.schema'
import { hasSkill } from './practices'

type Area = Insights['areas'][number]

const DOMAINS = Object.keys(DOMAIN_AREAS) as Domain[]

/** The field of work an area belongs to; '' for one the app does not know. */
export const domainOf = (area: string): Domain | '' => DOMAINS.find(domain => (DOMAIN_AREAS[domain] as readonly string[]).includes(area)) ?? ''

/** The areas of the fields the person picked, every field's when they picked none. */
export function fieldAreas(domains: readonly string[]): string[] {
  const picked = DOMAINS.filter(domain => domains.includes(domain))
  return (picked.length ? picked : DOMAINS).flatMap(domain => DOMAIN_AREAS[domain])
}

/** The areas named, each with its counts (none for one without open jobs), the most open first. */
export function withCounts(names: readonly string[], areas: Area[]): Area[] {
  const byName = new Map(areas.map(area => [area.name, area]))
  return names.map(name => byName.get(name) ?? { name, open: 0, new_7d: 0 }).sort((a, b) => b.open - a.open)
}

/**
 * The position the page opens on: the one in the address, else Find jobs' area when it filters by exactly one,
 * else the area of the person's fields with the most open jobs.
 */
export function defaultArea({ query, searchAreas, fields, areas }: { query: string, searchAreas: string[], fields: string[], areas: Area[] }): string {
  if (query) return query
  if (searchAreas.length === 1) return searchAreas[0]!
  return withCounts(fields, areas)[0]?.name ?? ''
}

/** The most asked tools the skills do not cover. */
export function learnNext(tools: SkillInsight[], skills: string[], limit = 3): SkillInsight[] {
  return [...tools].sort((a, b) => b.open - a.open).filter(tool => !hasSkill(tool.name, skills)).slice(0, limit)
}
