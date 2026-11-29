import { areaLabel, formatDate, t } from '@/features/common/i18n'
import type { Profile } from '@/features/profile/api/profile.schema'
import type { Job } from './api/jobs.schema'
import { yearsOfExperience } from '@/features/profile/format'
import areaPatterns from './areas.json' with { type: 'json' }
import skillMap from './skillmap.json' with { type: 'json' }

type Requirements = Pick<Job, 'must_have' | 'nice_to_have'> & Partial<Pick<Job, 'level' | 'years_required' | 'title' | 'areas' | 'qualifications'>>

/** A requirement the person has not used but knows a close equivalent of (Argo CD for someone who uses FluxCD). */
export interface RelatedSkill {
  skill: string
  via: string[]
  /** The kind of tool both are ("GitOps" for Argo CD and FluxCD): the CV names it, never the skill itself. */
  category: string
}

/** The years a job asks for when the person has fewer: its own number, else what its level usually means. */
export interface SeniorityGap {
  asked: number
  have: number
  /** The level the years come from, when the ad gives no number. */
  level: string
}

/** The job's areas when none is, or is close to, an area of the person's roles. */
export interface RoleGap {
  job: string[]
  person: string[]
}

export interface JobMatch {
  matched: string[]
  related: RelatedSkill[]
  missing: string[]
  /** The skills alone, before seniority and role. */
  skills: number
  seniority: SeniorityGap | null
  role: RoleGap | null
  /** The requirements read from the ad, and its requirement lines that name none of them (unreadLines). */
  read: number
  unread: number
  /** Too few requirements read, or fewer than the lines left unread: the score is a rough guess. */
  rough: boolean
  score: number
  verdict: string
}

/** What the match knows about the person beyond skills: their years and the areas of their roles. */
export interface Person {
  years: number
  areas: string[]
}

const foldTitle = (value: string) => value.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()
const areaRules = Object.entries(areaPatterns).map(([area, pattern]) => [area, new RegExp(pattern, 'u')] as const)

/** The areas a role title names, read with the jobs service's own patterns (areas.json). */
export function areasOf(title: string): string[] {
  const folded = foldTitle(title)
  return areaRules.filter(([, rule]) => rule.test(folded)).map(([area]) => area)
}

/** The person's years and the areas their target roles, past roles and headline name. */
export function personOf(profile: Pick<Profile, 'experience' | 'target_roles' | 'headline'>, now = new Date()): Person {
  const titles = [...profile.target_roles, ...profile.experience.map(role => role.role), ...profile.headline.split('|')]
  return { years: yearsOfExperience(profile, now), areas: [...new Set(titles.flatMap(areasOf))] }
}

/** Areas close enough that experience in one counts for the other. */
const NEAR: Record<string, string[]> = {
  'DevOps': ['Sysadmin'], 'Sysadmin': ['DevOps'], 'Backend': ['Full stack'], 'Full stack': ['Backend', 'Frontend'],
  'Frontend': ['Full stack'], 'Data': ['AI'], 'AI': ['Data'],
}

/** The job's areas when none is, or is near, one of the person's; null when one is, or either side names none. */
export function roleGap(job: Partial<Pick<Job, 'areas'>>, areas: string[]): RoleGap | null {
  const asked = job.areas ?? []
  const fits = (area: string) => areas.includes(area) || (NEAR[area] ?? []).some(near => areas.includes(near))
  return asked.length && areas.length && !asked.some(fits) ? { job: asked, person: areas } : null
}

/** Fewer requirements read than this and the score is a rough guess. */
const FEW_REQUIREMENTS = 3

/** The weight of an even 50% every scored job starts with, so a few matched requirements never make a full match. */
const PRIOR = 10

/** A requirement line the skills dictionary did not read weighs between a nice-to-have and a must-have, met by half. */
const UNREAD_WEIGHT = 3

/**
 * Lines the score leaves to other checks: a trait rather than something a profile shows, English (asked of nearly
 * every ad), or years of experience (seniorityGap reads them).
 */
const UNCHECKED = new RegExp([
  /communicat|team ?player|team spirit|problem[- ]solv|attitude|motivat|eager|passion|self[- ]starter|detail[- ]oriented/,
  /proactive|curious|willing|ownership|interpersonal|emotional intelligence|fast[- ]paced|ability to (?:work|learn|adapt|thrive|analy)/,
  /comunicare|spirit de echipa|orientat|dornic|pasiune|seriozitate|\benglish\b|\bengleza\b/,
  /\d+\s*\+?\s*(?:(?:-|to)\s*\d+\s*)?(?:years?|yrs|ani)\b/,
].map(rule => rule.source).join('|'), 'u')

/** The years a level usually asks for when the ad gives no number. */
const LEVEL_YEARS: Record<string, number> = { mid: 2, senior: 5, lead: 7 }

const LEVEL_RANK = ['junior', 'mid', 'senior', 'lead']
const titleLevels: [string, RegExp][] = [['lead', /\b(?:lead|leader|principal|staff|head of|architect)\b/i], ['senior', /\b(?:senior|sr)\b/i]]

/** The job's level, or the one its title names when that is higher ("DevOps Team Leader" read as mid is a lead). */
export function levelOf(job: Partial<Pick<Job, 'level' | 'title'>>): string {
  const named = titleLevels.find(([, pattern]) => pattern.test(job.title ?? ''))?.[0] ?? ''
  return LEVEL_RANK.indexOf(named) > LEVEL_RANK.indexOf(job.level ?? '') ? named : (job.level ?? '')
}

/** How far the person's years fall short of what the job asks; null when they have enough or the job says nothing. */
export function seniorityGap(job: Partial<Pick<Job, 'level' | 'years_required' | 'title'>>, years: number): SeniorityGap | null {
  const level = levelOf(job)
  const asked = job.years_required || LEVEL_YEARS[level] || 0
  return asked > years ? { asked, have: years, level: job.years_required ? '' : level } : null
}

/** Each year short of what the job asks costs a tenth of the match, down to half of it. */
const seniorityFactor = (gap: SeniorityGap | null) => (gap ? Math.max(0.5, 1 - (gap.asked - gap.have) * 0.1) : 1)

/** Every requirement of the job: the must-haves, then the nice-to-haves. */
export function requirementsOf(job: Requirements): string[] {
  return [...job.must_have, ...job.nice_to_have]
}

/** A name without case, spaces or punctuation: "Argo CD" and "argocd" fold alike. */
const fold = (name: string) => name.trim().toLowerCase().replace(/[^\p{L}\p{N}+#]+/gu, '')

const sameKey = new Map<string, string>()
const sameName = new Map<string, string>()
for (const group of skillMap.same) {
  for (const name of group) {
    sameKey.set(fold(name), fold(group[0]!))
    sameName.set(fold(name), group[0]!)
  }
}
/** One key per skill, whatever name it goes by. */
export const skillKey = (name: string) => sameKey.get(fold(name)) ?? fold(name)
/** The skill's usual name ("Kubernetes" for "k8s"), or the name itself. */
export const skillName = (name: string) => sameName.get(fold(name)) ?? name.trim()
const coverBy = new Map(Object.entries(skillMap.covers).map(([umbrella, tools]) => [skillKey(umbrella), tools.map(skillKey)]))
const families = skillMap.close.map(family => ({ category: family.category, keys: family.tools.map(skillKey) }))
const namesByKey = new Map(skillMap.same.map(group => [skillKey(group[0]!), group]))

/**
 * The ad's requirement lines that name none of the requirements read from it, under any of their names: what it
 * asks for that the score cannot check (BGP, a certification, a degree). Lines of under three words, headings
 * (ending in a colon) and the lines other checks own (UNCHECKED) are left out.
 */
export function unreadLines(job: Requirements): string[] {
  const names = requirementsOf(job).flatMap(item => namesByKey.get(skillKey(item)) ?? [item]).filter(name => name.trim())
  const named = names.length ? new RegExp(`(^|[^\\p{L}\\p{N}_+#])(?:${names.map(escape).join('|')})($|[^\\p{L}\\p{N}_+#])`, 'iu') : null
  return (job.qualifications ?? []).filter(line => line.trim().split(/\s+/).length >= 3 && !line.trim().endsWith(':')
    && !UNCHECKED.test(foldTitle(line).replace(/[–—]/g, '-')) && !named?.test(line))
}

/**
 * How the job's requirements line up with a set of skills (skillmap.json, the cv service's copy): a requirement
 * is matched when the person has it under any of its names or has a tool that proves it (GitHub Actions proves
 * CI/CD), related when they have a close equivalent, missing otherwise. A must-have counts twice a
 * nice-to-have; a related one counts half. Given the person, the score is honest about what it could not read:
 * each unread requirement line (unreadLines) counts as met by half, every job starts from an even 50% worth PRIOR,
 * and a job that asks for more years (seniorityGap) or another area (roleGap) scores lower. Without the person the
 * score is the skills alone, as Prepare your CV and the cv service count them.
 */
export function matchJob(job: Requirements, skills: string[], person?: Person): JobMatch {
  const have = new Map<string, string>()
  for (const skill of skills) {
    const key = skillKey(skill)
    if (key && !have.has(key)) have.set(key, skill)
  }
  const nice = new Set(job.nice_to_have.map(item => item.toLowerCase()))
  const weight = (item: string) => (nice.has(item.toLowerCase()) ? 2 : 4)
  const matched: string[] = []
  const related: RelatedSkill[] = []
  const missing: string[] = []
  let total = 0
  let got = 0
  for (const item of requirementsOf(job)) {
    const key = skillKey(item)
    total += weight(item)
    const covered = have.has(key) || (coverBy.get(key) ?? []).some(tool => have.has(tool))
    const close = families.filter(family => family.keys.includes(key))
      .map(family => ({ category: family.category, via: family.keys.filter(member => member !== key && have.has(member)).map(member => have.get(member)!) }))
      .filter(family => family.via.length)
    const via = [...new Set(close.flatMap(family => family.via))]
    if (covered) {
      matched.push(item)
      got += weight(item)
    }
    else if (via.length) {
      related.push({ skill: item, via, category: close[0]!.category })
      got += weight(item) / 2
    }
    else {
      missing.push(item)
    }
  }
  const read = requirementsOf(job).length
  const unread = person ? unreadLines(job).length : 0
  const rough = Boolean(person) && read + unread > 0 && (read < FEW_REQUIREMENTS || read < unread)
  const skillScore = !total && !unread
    ? 0
    : person
      ? Math.round(((got + (unread * UNREAD_WEIGHT + PRIOR) / 2) / (total + unread * UNREAD_WEIGHT + PRIOR)) * 100)
      : Math.round((got / total) * 100)
  const seniority = person ? seniorityGap(job, person.years) : null
  const role = person ? roleGap(job, person.areas) : null
  const score = Math.round(skillScore * seniorityFactor(seniority) * (role ? 0.5 : 1))
  return { matched, related, missing, skills: skillScore, seniority, role, read, unread, rough, score, verdict: verdictFor(score) }
}

const escape = (value: string) => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/** The keywords a text names as whole words, ignoring case; "C++" and ".NET" count, and "C" is not in "C++". */
export function keywordsIn(text: string, keywords: string[]): string[] {
  return keywords.filter(keyword => new RegExp(`(^|[^\\p{L}\\p{N}_+#])${escape(keyword)}($|[^\\p{L}\\p{N}_+#])`, 'iu').test(text))
}

export function verdictFor(score: number): string {
  const words = t.value.jobs.match
  if (score >= 80) return words.strong
  if (score >= 60) return words.good
  if (score >= 40) return words.partial
  return words.light
}

const plain = (value: string) => value.normalize('NFD').replace(/\p{Diacritic}/gu, '').trim().toLowerCase()
const modeLabel = (mode: string) => (t.value.jobs.workModes as Record<string, string>)[mode] ?? ''

/**
 * Why the job may not work for the person, from their preferences: a work mode they do not want, or a
 * city they do not live in while they are not open to relocation. Empty when nothing stands out.
 */
export function knockoutFor(job: Pick<Job, 'city' | 'work_mode'>, profile: Pick<Profile, 'city' | 'work_modes' | 'open_to_relocation'>): string {
  const far = Boolean(job.city && profile.city.trim() && plain(job.city) !== plain(profile.city) && !profile.open_to_relocation)
  const mode = job.work_mode
  if (mode && profile.work_modes.length && !profile.work_modes.includes(mode) && !(mode === 'onsite' && !far)) {
    const wanted = profile.work_modes.map(item => modeLabel(item).toLowerCase()).join(t.value.jobs.match.or)
    return t.value.jobs.match.modeElsewhere(modeLabel(mode), job.city, wanted, far)
  }
  if (far && mode !== 'remote') {
    return t.value.jobs.match.basedIn(job.city, mode === 'hybrid', profile.city)
  }
  return ''
}

const hostOf = (url: string) => url.replace(/^https?:\/\//i, '').split('/')[0] ?? ''

const PLATFORMS: Record<string, string> = {
  'greenhouse': 'Greenhouse', 'lever': 'Lever', 'lever-eu': 'Lever', 'ashby': 'Ashby', 'workday': 'Workday', 'smartrecruiters': 'SmartRecruiters', 'bamboohr': 'BambooHR', 'recruitee': 'Recruitee', 'workable': 'Workable',
}

/** "Greenhouse" for greenhouse; the platform as it is for one without a name. */
export function platformLabel(platform: string): string {
  return PLATFORMS[platform] ?? platform
}

/** "today", "yesterday", "3 days ago", or the date after a month. */
export function postedAgo(at: string, now = new Date()): string {
  const words = t.value.jobs.match
  const date = new Date(at)
  const days = Math.floor((now.getTime() - date.getTime()) / 86_400_000)
  if (days <= 0) return words.today
  if (days === 1) return words.yesterday
  if (days < 31) return words.daysAgo(days)
  return formatDate(date, { day: 'numeric', month: 'short' })
}

export function sourceLine(job: Pick<Job, 'sample' | 'source' | 'url' | 'added_by_me'> & Partial<Pick<Job, 'origin' | 'posted_at'>>, now = new Date()): string {
  const words = t.value.jobs.match
  if (job.source === 'import') {
    const via = words.via(PLATFORMS[job.origin ?? ''] ?? hostOf(job.url))
    return job.posted_at ? words.posted(via, postedAgo(job.posted_at, now)) : via
  }
  if (job.added_by_me || job.source === 'link' || job.source === 'text') return job.source === 'link' ? words.addedFromLink : words.addedFromText
  if (job.sample) return words.sample
  return job.url ? words.via(hostOf(job.url)) : words.catalog
}

/** "Iași, hybrid", from the city and the work mode. */
export function placeOf(job: Pick<Job, 'city' | 'work_mode'>): string {
  return [job.city, modeLabel(job.work_mode).toLowerCase()].filter(Boolean).join(', ') || t.value.jobs.match.noLocation
}

/** "Lead role: usually 7+ years. You have about 2." or the ad's own number; empty without a gap. */
export function seniorityLine(gap: SeniorityGap | null): string {
  if (!gap) return ''
  return gap.level ? t.value.jobs.match.levelYears(levelLabel(gap.level), gap.asked, gap.have) : t.value.jobs.match.years(gap.asked, gap.have)
}

/** Why the score is lower than the skills alone, or less sure: seniority, role and an ad read only in part. */
export function matchNotes(match: Pick<JobMatch, 'seniority' | 'role' | 'read' | 'unread' | 'rough'>): string[] {
  const words = t.value.jobs.match
  const role = match.role ? words.roleElsewhere(match.role.job.map(areaLabel).join(', '), match.role.person.map(areaLabel).join(', ')) : ''
  return [seniorityLine(match.seniority), role, match.rough ? words.rough(match.read, match.read + match.unread) : ''].filter(Boolean)
}

/** "Based on 4 of 9 requirements in the ad."; empty when the ad gave none. */
export function matchBasis(match: Pick<JobMatch, 'read' | 'unread'>): string {
  return match.read + match.unread ? t.value.jobs.match.basedOn(match.read, match.read + match.unread) : ''
}

export function levelLabel(level: string): string {
  return (t.value.jobs.jobLevels as Record<string, string>)[level] ?? ''
}

export function tagline(job: Pick<Job, 'areas' | 'level'>): string {
  return [job.areas.map(areaLabel).join(', '), levelLabel(job.level)].filter(Boolean).join(' · ')
}

/** The job's requirements as the lines a recruiter would write. */
export function lookFor(job: Requirements): string[] {
  const words = t.value.jobs.match
  return [...job.must_have.map(words.experienceWith), ...job.nice_to_have.map(words.isAPlus)]
}

/** Where and how the person wants to work, as Find jobs reminds them; empty without a place or a work mode. */
export function marketNote(profile: Pick<Profile, 'city' | 'country' | 'work_modes' | 'open_to_relocation'>): string {
  const place = [profile.city, profile.country].map(part => part.trim()).filter(Boolean).join(', ')
  const words = t.value.jobs.match
  const modes = profile.work_modes.map(mode => modeLabel(mode).toLowerCase()).filter(Boolean).join(words.or)
  if (!place && !modes) return ''
  return words.fromProfile([place, modes, profile.open_to_relocation ? words.relocating : words.notRelocating].filter(Boolean).join(' · '))
}

export { hostOf }
