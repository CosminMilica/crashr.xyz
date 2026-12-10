import type { Job } from '@/features/jobs/api/jobs.schema'
import { keywordsIn, languageKey, languagesAsked, matchJob, requirementsOf, skillName } from '@/features/jobs/match'
import type { Experience, Profile } from '@/features/profile/api/profile.schema'

/** The months between two roles that count as a gap worth preparing an answer for. */
export const GAP_MONTHS = 3

/** The most topics the technical checklist lists. */
export const TECH_TOPICS = 10

const monthIndex = (value: string) => {
  const parts = /^(\d{4})-(\d{2})/.exec(value)
  return parts ? Number(parts[1]) * 12 + Number(parts[2]) - 1 : null
}

/** "2026-03" as the first day of that month. */
export const monthDate = (value: string) => {
  const index = monthIndex(value)
  return index === null ? null : new Date(Math.floor(index / 12), index % 12, 1)
}

const indexDate = (index: number) => new Date(Math.floor(index / 12), index % 12, 1)

export interface RoleGap {
  from: Date
  to: Date
  months: number
  before: Pick<Experience, 'role' | 'company'>
  after: Pick<Experience, 'role' | 'company'>
}

/** The months without a role, longer than GAP_MONTHS, between the roles of the profile, from their start and end months. */
export function roleGaps(experience: Pick<Experience, 'role' | 'company' | 'start' | 'end'>[]): RoleGap[] {
  const roles = experience.map(role => ({ role, start: monthIndex(role.start), end: role.end ? monthIndex(role.end) : Infinity }))
    .filter((item): item is { role: typeof item.role, start: number, end: number } => item.start !== null && item.end !== null)
    .sort((a, b) => a.start - b.start)
  const gaps: RoleGap[] = []
  let last = roles[0]
  for (const next of roles.slice(1)) {
    const months = next.start - last!.end - 1
    if (months > GAP_MONTHS) gaps.push({ from: indexDate(last!.end + 1), to: indexDate(next.start - 1), months, before: last!.role, after: next.role })
    if (next.end > last!.end) last = next
  }
  return gaps
}

export interface AskedLanguage {
  key: string
  /** The level the profile lists for it; null when the profile does not list it. */
  level: string | null
}

/** The languages the ad asks for, each with the level the profile lists. */
export function languagesFor(job: Job, profile: Pick<Profile, 'languages'>): AskedLanguage[] {
  return languagesAsked(job).map((key) => {
    const listed = profile.languages.find(language => languageKey(language.name) === key)
    return { key, level: listed ? listed.level || '' : null }
  })
}

export interface TechTopic {
  skill: string
  kind: 'missing' | 'close' | 'have'
  /** The first line of the ad that names it: its requirement lines, then responsibilities, then description. */
  line: string
}

/** Up to TECH_TOPICS of the job's requirements, must-haves first, the missing ones before the related and the matched. */
export function techTopics(job: Job, skills: string[]): TechTopic[] {
  const match = matchJob(job, skills)
  const missing = new Set(match.missing)
  const related = new Set(match.related.map(item => item.skill))
  const kindOf = (skill: string): TechTopic['kind'] => (missing.has(skill) ? 'missing' : related.has(skill) ? 'close' : 'have')
  const order = { missing: 0, close: 1, have: 2 }
  const lines = [...job.qualifications, ...job.responsibilities, ...job.about.split(/(?<=[.!?])\s+/u)].filter(line => line.trim())
  return requirementsOf(job)
    .map(skill => ({ skill, kind: kindOf(skill) }))
    .sort((a, b) => order[a.kind] - order[b.kind])
    .slice(0, TECH_TOPICS)
    .map(topic => ({ ...topic, line: lines.find(line => keywordsIn(line, [...new Set([topic.skill, skillName(topic.skill)])]).length > 0) ?? '' }))
}
