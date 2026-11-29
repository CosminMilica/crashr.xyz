import type { JobCard } from '@/features/jobs/api/jobs.schema'
import { matchJob, skillKey, skillName } from '@/features/jobs/match'
import { t } from '@/features/common/i18n'
import { isPractice } from '@/features/insights/practices'

export interface GapJob {
  id: string
  title: string
  company: string
  must: boolean
}

/** A skill the jobs ask for and the profile does not show; `via` names the close equivalents the person has. */
export interface SkillGap {
  skill: string
  via: string[]
  category: string
  jobs: GapJob[]
  must: number
}

/**
 * What the jobs ask for that the skills do not cover, one entry per skill whatever name each ad gives it,
 * the most asked first (a must-have counts twice a nice-to-have). Missing skills and those the person
 * knows a close equivalent of come apart.
 */
export function skillGaps(jobs: JobCard[], skills: string[]): { missing: SkillGap[], close: SkillGap[] } {
  const gaps = new Map<string, SkillGap>()
  for (const job of jobs) {
    const match = matchJob(job, skills)
    const must = new Set(job.must_have.map(skillKey))
    const entries = [...match.missing.map(skill => ({ skill, via: [] as string[], category: '' })), ...match.related]
    for (const entry of entries) {
      const key = skillKey(entry.skill)
      const gap = gaps.get(key) ?? { skill: entry.skill, via: entry.via, category: entry.category, jobs: [], must: 0 }
      gaps.set(key, gap)
      if (gap.jobs.some(item => item.id === job.id)) continue
      gap.jobs.push({ id: job.id, title: job.title, company: job.company, must: must.has(key) })
      if (must.has(key)) gap.must++
    }
  }
  const weight = (gap: SkillGap) => gap.must + gap.jobs.length
  const ranked = [...gaps.values()].sort((a, b) => weight(b) - weight(a) || b.jobs.length - a.jobs.length || a.skill.localeCompare(b.skill))
  return { missing: ranked.filter(gap => !gap.via.length), close: ranked.filter(gap => gap.via.length) }
}

/** "Asked in 3 of 5 saved jobs, a must-have in 2." */
export function askedLine(gap: Pick<SkillGap, 'jobs' | 'must'>, total: number): string {
  const words = t.value.applications.asked
  if (gap.must === gap.jobs.length) return words.always(gap.jobs.length, total)
  return gap.must ? words.some(gap.jobs.length, total, gap.must) : words.plus(gap.jobs.length, total)
}

/** A missing must-have across the market's jobs: how many ask for it, and how many it alone keeps the person from. */
export interface SkillUnlock {
  skill: string
  /** The jobs that ask for it as a must-have. */
  must: number
  /** The jobs where it is the only must-have the person lacks. */
  unlocks: number
  /** A few jobs: the ones it would open first, then others that ask for it. */
  jobs: GapJob[]
}

/** The spelling the ads use most; on a tie, the skill map's own name ("Kubernetes" over "k8s"). */
function usualName(names: Map<string, number>): string {
  const [first] = [...names.entries()].sort(([a, x], [b, y]) => y - x || Number(skillName(b) === b) - Number(skillName(a) === a) || a.localeCompare(b))
  return first![0]
}

/** A company posts one job once per city: those postings count as one job. */
const sameJob = (job: Pick<JobCard, 'company' | 'title'>) => `${job.company.trim().toLowerCase()}\n${job.title.trim().toLowerCase()}`

/**
 * The missing must-have tools that would open the most jobs, matched as the deck matches them: the most asked
 * first, then the ones that are more jobs' only missing must-have; kinds of work (CI/CD, Testing) stay out.
 * `jobs` counts the jobs read, one per company and title.
 */
export function skillUnlocks(jobs: JobCard[], skills: string[], limit = 10): { jobs: number, skills: SkillUnlock[] } {
  const unlocks = new Map<string, SkillUnlock & { opens: GapJob[], names: Map<string, number> }>()
  const seen = new Set<string>()
  for (const job of jobs) {
    const key = sameJob(job)
    if (seen.has(key)) continue
    seen.add(key)
    const must = new Set(job.must_have.map(skillKey))
    const missing = [...new Map(matchJob(job, skills).missing.filter(item => must.has(skillKey(item))).map(item => [skillKey(item), item.trim()])).entries()]
    for (const [skill, name] of missing) {
      if (isPractice(name)) continue
      const entry = unlocks.get(skill) ?? { skill: name, must: 0, unlocks: 0, jobs: [] as GapJob[], opens: [] as GapJob[], names: new Map<string, number>() }
      unlocks.set(skill, entry)
      entry.names.set(name, (entry.names.get(name) ?? 0) + 1)
      const item = { id: job.id, title: job.title, company: job.company, must: true }
      entry.must++
      if (missing.length === 1) {
        entry.unlocks++
        entry.opens.push(item)
      }
      else {
        entry.jobs.push(item)
      }
    }
  }
  for (const entry of unlocks.values()) entry.skill = usualName(entry.names)
  const ranked = [...unlocks.values()]
    .sort((a, b) => b.must - a.must || b.unlocks - a.unlocks || a.skill.localeCompare(b.skill))
    .slice(0, limit)
    .map(({ opens, jobs, names: _names, ...entry }) => ({ ...entry, jobs: [...opens, ...jobs].slice(0, 3) }))
  return { jobs: seen.size, skills: ranked }
}
