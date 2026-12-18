import { areaLabel, formatDate, t } from '@/features/common/i18n'
import type { Profile } from '@/features/profile/api/profile.schema'
import type { Job } from './api/jobs.schema'
import { yearsOfExperience } from '@/features/profile/format'
import areaPatterns from './areas.json' with { type: 'json' }
import skillMap from './skillmap.json' with { type: 'json' }

type Requirements = Pick<Job, 'must_have' | 'nice_to_have'> & Partial<Pick<Job, 'level' | 'years_required' | 'title' | 'areas' | 'qualifications' | 'city' | 'work_mode' | 'role_similarity'>>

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
  /** The job's level when the person has two or more levels more; "" otherwise. */
  over: string
  /** The job's areas when none is near the person's (role) or only a near one is (near). */
  role: RoleGap | null
  near: RoleGap | null
  /** What the job requires that the profile does not show (a language, a certification), and a place it rules out. */
  hard: string[]
  place: string
  /** The requirements read from the ad, and its requirement lines that name none of them (unreadLines). */
  read: number
  unread: number
  /** Too few requirements read, or fewer than the lines left unread: the score is a rough guess. */
  rough: boolean
  score: number
  verdict: string
}

/** What the match knows about the person beyond skills; each optional part is left unchecked when absent. */
export interface Person {
  years: number
  areas: string[]
  /** The keys of the skills used in a role of the last RECENT_YEARS. */
  recent?: string[]
  /** Target roles, past roles and headline parts, which a job's title is compared with. */
  titles?: string[]
  /** The languages the profile lists; English and Romanian are taken as known when it lists none. */
  languages?: string[]
  certifications?: string[]
  place?: Pick<Profile, 'city' | 'work_modes' | 'open_to_relocation'>
  /** The levels and fields of work the person wants (target_seniority, domains); the fit score reads them. */
  levels?: string[]
  domains?: string[]
}

const foldTitle = (value: string) => value.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()
const areaRules = Object.entries(areaPatterns).map(([area, pattern]) => [area, new RegExp(pattern, 'u')] as const)

/** The areas a role title names, read with the jobs service's own patterns (areas.json). */
export function areasOf(title: string): string[] {
  const folded = foldTitle(title)
  return areaRules.filter(([, rule]) => rule.test(folded)).map(([area]) => area)
}

/** A role this many years back or closer shows a skill in use; older roles and the skills list count less (DEPTH). */
const RECENT_YEARS = 3

const monthOf = (value: string, fallback: number) => {
  const parts = /^(\d{4})-(\d{2})$/.exec(value.trim())
  return parts ? Number(parts[1]) * 12 + Number(parts[2]) - 1 : fallback
}

type PersonProfile = Pick<Profile, 'experience' | 'target_roles' | 'headline'>
  & Partial<Pick<Profile, 'languages' | 'certifications' | 'city' | 'work_modes' | 'open_to_relocation' | 'target_seniority' | 'domains'>>

/**
 * What the match reads from a profile: the years, the areas and titles of the target roles, past roles and headline,
 * the skills used in a role of the last RECENT_YEARS, the languages, certifications and where the person works.
 */
export function personOf(profile: PersonProfile, now = new Date()): Person {
  const titles = [...profile.target_roles, ...profile.experience.map(role => role.role), ...profile.headline.split('|')]
    .map(title => title.trim()).filter(Boolean)
  const thisMonth = now.getFullYear() * 12 + now.getMonth()
  const recent = profile.experience
    .filter(role => monthOf(role.end, thisMonth) >= thisMonth - RECENT_YEARS * 12)
    .flatMap(role => [...role.tools, ...role.bullets.flatMap(bullet => bullet.skills), ...(role.notes ?? []).flatMap(note => note.skills)])
  const person: Person = {
    years: yearsOfExperience(profile, now),
    areas: [...new Set(titles.flatMap(areasOf))],
    recent: [...new Set(recent.map(skillKey))],
    titles,
  }
  if (profile.languages) person.languages = profile.languages.map(language => language.name)
  if (profile.certifications) person.certifications = profile.certifications.map(certification => certification.name)
  if (profile.work_modes) person.place = { city: profile.city ?? '', work_modes: profile.work_modes, open_to_relocation: profile.open_to_relocation ?? false }
  if (profile.target_seniority?.length) person.levels = profile.target_seniority
  if (profile.domains?.length) person.domains = profile.domains
  return person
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

/** Words that say a title's level or kind of contract, or any engineer's job, not what the work is. */
const TITLE_NOISE = new Set(('senior sr junior jr lead leader principal staff head chief intern internship trainee mid medior '
  + 'i ii iii iv v engineer engineering developer development specialist expert consultant professional associate officer '
  + 'team remote hybrid and or of the for with in at to a an de si pentru la cu m f x d w').split(' '))

const titleWords = (title: string) => new Set(foldTitle(title).split(/[^\p{L}\p{N}+#]+/u).filter(word => word.length > 1 && !TITLE_NOISE.has(word)))

/**
 * How well the job fits the person's roles, 0 to 1: 1 when it is in one of their areas, 0.5 in a near one, raised by
 * the share of the job title's words that one of their titles has ("Platform Engineer III" fits "Platform Engineer").
 * Null when the job or the person names no area, so nothing is said that cannot be explained.
 */
export function titleFit(job: Partial<Pick<Job, 'areas' | 'title'>>, person: Pick<Person, 'areas' | 'titles'>): number | null {
  const asked = job.areas ?? []
  if (!asked.length || !person.areas.length) return null
  const area = asked.some(item => person.areas.includes(item)) ? 1 : asked.some(item => (NEAR[item] ?? []).some(near => person.areas.includes(near))) ? 0.5 : 0
  const words = titleWords(job.title ?? '')
  const shared = words.size ? Math.max(0, ...(person.titles ?? []).map(title => [...titleWords(title)].filter(word => words.has(word)).length / words.size)) : 0
  return Math.max(area, shared)
}

/** The lowest title fit still costs 40%: a role elsewhere is not ruled out, only less likely to work out. */
const fitFactor = (fit: number | null) => (fit === null ? 1 : 0.6 + 0.4 * fit)

/**
 * How close an ad reads to the person's target roles (the cosine of the embeddings of the ad and of each role, the
 * highest), below LOW_MEANING a role elsewhere and above HIGH_MEANING one of theirs. The score is scaled from
 * MEANING_LOW to MEANING_HIGH between them: a role by another name still counts, and one in another field costs 40%.
 * null, when the similarity is not known, leaves the score as it is.
 */
const LOW_MEANING = 0.5
const HIGH_MEANING = 0.7
const MEANING_LOW = 0.6
const MEANING_HIGH = 1.1
export const meaningFactor = (similarity: number | null | undefined) => {
  if (similarity === null || similarity === undefined || Number.isNaN(similarity)) return 1
  const place = Math.min(1, Math.max(0, (similarity - LOW_MEANING) / (HIGH_MEANING - LOW_MEANING)))
  return MEANING_LOW + (MEANING_HIGH - MEANING_LOW) * place
}

const levelFromYears = (years: number) => (years >= 7 ? 'lead' : years >= 5 ? 'senior' : years >= 2 ? 'mid' : 'junior')

/** The job's level when the person has two or more levels more; "" when they don't or the job says nothing. */
export function overLevel(job: Partial<Pick<Job, 'level' | 'years_required' | 'title'>>, years: number): string {
  const level = levelOf(job) || (job.years_required ? levelFromYears(job.years_required) : '')
  return level && LEVEL_RANK.indexOf(levelFromYears(years)) - LEVEL_RANK.indexOf(level) >= 2 ? level : ''
}

/** A job the person has outgrown costs a tenth: they may well take it, but the ad was written for someone else. */
const OVER_FACTOR = 0.9

/** A job that asks for something the profile lacks, or a place it rules out, scores at most this. */
const HARD_CAP = 40

const LANGUAGES: Record<string, string[]> = {
  english: ['english', 'engleza'], romanian: ['romanian', 'romana'], german: ['german', 'germana'], french: ['french', 'franceza'],
  italian: ['italian', 'italiana'], spanish: ['spanish', 'spaniola'], dutch: ['dutch', 'olandeza'], hungarian: ['hungarian', 'maghiara'],
  polish: ['polish', 'poloneza'], portuguese: ['portuguese', 'portugheza'], czech: ['czech', 'ceha'], russian: ['russian', 'rusa'],
  turkish: ['turkish', 'turca'], swedish: ['swedish', 'suedeza'], japanese: ['japanese', 'japoneza'], chinese: ['chinese', 'mandarin', 'chineza'],
}
const languageOf = new Map(Object.entries(LANGUAGES).flatMap(([language, names]) => names.map(name => [name, language])))
const languageWords = new RegExp(`\\b(${[...languageOf.keys()].join('|')})\\b`, 'gu')

/** A language by its lowercase English name ("romanian" for "Română"), or the name folded when it is not known. */
export const languageKey = (name: string) => languageOf.get(foldTitle(name).trim()) ?? foldTitle(name).trim()

/**
 * The languages an ad asks for, by key, in the order it names them: a requirement that is a language (in English or
 * Romanian), or a language named in a sentence about language skills of its requirement lines, responsibilities or description.
 */
export function languagesAsked(job: Requirements & Partial<Pick<Job, 'responsibilities' | 'about'>>): string[] {
  const found = new Set<string>()
  for (const item of requirementsOf(job)) {
    const language = languageOf.get(foldTitle(item).trim())
    if (language) found.add(language)
  }
  const lines = [...(job.qualifications ?? []), ...(job.responsibilities ?? []), job.about ?? '']
  for (const sentence of lines.flatMap(line => line.split(/;|\.\s/u))) {
    const folded = foldTitle(sentence)
    if (!LANGUAGE_SKILL.test(folded)) continue
    for (const [, word] of folded.matchAll(languageWords)) found.add(languageOf.get(word!)!)
  }
  return [...found]
}

const CERTIFICATIONS = /\b(ccna|ccnp|ccie|cka|ckad|cks|cissp|cism|cisa|oscp|ceh|itil|pmp|prince2|acca|cfa|cima|cpa|frm|rhcsa|rhce|lpic|aws certified|az-\d{3}|terraform associate)\b/gu

/** The languages a person is taken to speak: the ones the profile lists, else English and Romanian. */
function languagesKnown(person: Pick<Person, 'languages'>): Set<string> {
  const listed = person.languages?.length ? person.languages : ['English', 'Romanian']
  return new Set(listed.map(name => languageOf.get(foldTitle(name).trim()) ?? foldTitle(name).trim()))
}

/** A sentence about speaking a language, not a word that happens to name one ("UI polish"). */
const LANGUAGE_SKILL = /languag|fluent|speak|spoken|written|proficien|native|\b[abc][12]\b|level|communicat|required|mandatory|limba|vorbit|scris|nivel|obligatori/u

/** A sentence that asks for the certificate, not the framework it is named after ("knowledge of ITIL"). */
const CERTIFIED = /certif|credential|foundation/u

/** A sentence that lets the candidate off: a plus, ideally, or an equivalent will do. */
const SOFT = /plus|ideal|optional|advantage|nice to have|bonus|prefer|desirabl|or equivalent|or similar|such as|e\.g\.|\bor\b|\bsau\b|avantaj|de preferat|constituie/u

/**
 * What the job requires that the profile does not show, read from the ad's requirement sentences: a language other
 * than the ones it lists (English and Romanian when it lists none) in a sentence about language skills, or a
 * certification in a sentence that asks for one, unless it lists several to pick from. A sentence that calls it a
 * plus, ideal or optional, or accepts an equivalent, is not a requirement. Only an ad without requirement lines is read from its must-have languages.
 */
export function hardMissing(job: Requirements, person: Pick<Person, 'languages' | 'certifications'>): string[] {
  const known = languagesKnown(person)
  const held = (person.certifications ?? []).map(foldTitle).join(' | ')
  const missing = new Map<string, string>()
  const lines = job.qualifications ?? []
  for (const item of lines.length ? [] : job.must_have) {
    const language = languageOf.get(foldTitle(item).trim())
    if (language && !known.has(language)) missing.set(language, item.trim())
  }
  for (const sentence of lines.flatMap(line => line.split(/;|\.\s/u))) {
    const folded = foldTitle(sentence)
    if (SOFT.test(folded)) continue
    for (const [, word] of LANGUAGE_SKILL.test(folded) && folded.trim().includes(' ') ? folded.matchAll(languageWords) : []) {
      const language = languageOf.get(word!)!
      if (!known.has(language)) missing.set(language, language.charAt(0).toUpperCase() + language.slice(1))
    }
    if (person.certifications && CERTIFIED.test(folded) && (folded.match(/,/gu) ?? []).length < 2) {
      for (const [, name] of folded.matchAll(CERTIFICATIONS)) {
        if (!held.includes(name!)) missing.set(name!, name!.toUpperCase())
      }
    }
  }
  return [...missing.values()]
}

/**
 * The version of the score below and of the fit (fit.ts), stored with each save and skip so scores of different formulas
 * never mix. Bump it with any change to what matchJob or fitOf scores for a person; the shared cases (match-cases.json)
 * are written with it.
 */
export const SCORE_VERSION = 5

/** Fewer requirements read than this and the score is a rough guess. */
const FEW_REQUIREMENTS = 3

/** The weight of an even 50% every scored job starts with, so a few matched requirements never make a full match. */
const PRIOR = 10

/** What a matched skill counts when no role of the last RECENT_YEARS shows it: listed, or used long ago. */
const DEPTH = 0.7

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
 * each unread requirement line (unreadLines) counts as met by half and every job starts from an even 50% worth
 * PRIOR. A matched skill not used in a recent role counts DEPTH of itself, a language counts when the person speaks
 * it. The score is then lowered for missing years (seniorityGap), outgrown levels (overLevel) and roles away from
 * the person's (titleFit), and capped at HARD_CAP for what the job requires and the profile lacks (hardMissing) or a
 * place the person's preferences rule out (knockoutFor). Without the person the score is the skills alone, as
 * Prepare your CV and the cv service count them.
 */
export function matchJob(job: Requirements, skills: string[], person?: Person): JobMatch {
  const have = new Map<string, string>()
  for (const skill of skills) {
    const key = skillKey(skill)
    if (key && !have.has(key)) have.set(key, skill)
  }
  const recent = person?.recent ? new Set(person.recent) : null
  const speaks = person ? languagesKnown(person) : null
  const depth = (key: string) => (!recent || recent.has(key) || (coverBy.get(key) ?? []).some(tool => recent.has(tool)) ? 1 : DEPTH)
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
    const language = speaks ? languageOf.get(foldTitle(item).trim()) : undefined
    const covered = language ? speaks!.has(language) : have.has(key) || (coverBy.get(key) ?? []).some(tool => have.has(tool))
    const close = families.filter(family => family.keys.includes(key))
      .map(family => ({ category: family.category, via: family.keys.filter(member => member !== key && have.has(member)).map(member => have.get(member)!) }))
      .filter(family => family.via.length)
    const via = [...new Set(close.flatMap(family => family.via))]
    if (covered) {
      matched.push(item)
      got += weight(item) * (language ? 1 : depth(key))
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
  const over = person ? overLevel(job, person.years) : ''
  const fit = person ? titleFit(job, person) : null
  const gap = person ? roleGap(job, person.areas) : null
  const role = gap && (fit ?? 0) < 0.5 ? gap : null
  const near = !role && fit !== null && fit < 1 ? { job: job.areas ?? [], person: person!.areas } : null
  const hard = person ? hardMissing(job, person) : []
  const place = person?.place ? knockoutFor({ city: job.city ?? '', work_mode: job.work_mode ?? '' }, person.place) : ''
  const lowered = Math.round(skillScore * seniorityFactor(seniority) * (over ? OVER_FACTOR : 1) * fitFactor(fit) * (person ? meaningFactor(job.role_similarity) : 1))
  const score = hard.length || place ? Math.min(lowered, HARD_CAP) : lowered
  return { matched, related, missing, skills: skillScore, seniority, over, role, near, hard, place, read, unread, rough, score, verdict: verdictFor(score) }
}

const escape = (value: string) => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/** The keywords a text names as whole words, ignoring case; "C++" and ".NET" count, and "C" is not in "C++". */
export function keywordsIn(text: string, keywords: string[]): string[] {
  return keywords.filter(keyword => new RegExp(`(^|[^\\p{L}\\p{N}_+#])${escape(keyword)}($|[^\\p{L}\\p{N}_+#])`, 'iu').test(text))
}

const NEGATION = /(^|[^\p{L}])(no|not|never|none|without|nor|nu|fără|niciodată|niciun|nicio)([^\p{L}]|$)|n't\b/iu

/**
 * The keywords an answer claims: named in it, never inside a longer keyword it names ("SQL" in "SQL Server"), and
 * never in a sentence that negates ("No hands-on SQL Server work" claims nothing).
 */
export function claimedIn(text: string, keywords: string[]): string[] {
  const named = keywordsIn(text, keywords)
  const sentences = text.split(/[.;!?\n]+|\b(?:but|however)\b|(?<![\p{L}])(?:dar|însă)(?![\p{L}])/iu)
  return named.filter(keyword =>
    !named.some(longer => longer.length > keyword.length && keywordsIn(longer, [keyword]).length > 0)
    && !sentences.some(sentence => NEGATION.test(sentence) && keywordsIn(sentence, [keyword]).length > 0))
}

/** Whether an answer says no ("No, never used it", "Nu am lucrat cu…") rather than describing the work. */
export function saysNo(text: string): boolean {
  const first = text.trim().split(/[.;!?\n,]+/)[0] ?? ''
  return NEGATION.test(first)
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

export function sourceLine(job: Pick<Job, 'sample' | 'source' | 'url' | 'added_by_me'> & Partial<Pick<Job, 'origin' | 'posted_at' | 'closes_at'>>, now = new Date()): string {
  const words = t.value.jobs.match
  if (job.source === 'import') {
    const via = words.via(PLATFORMS[job.origin ?? ''] ?? hostOf(job.url))
    const line = job.posted_at ? words.posted(via, postedAgo(job.posted_at, now)) : via
    const closes = job.closes_at ? new Date(job.closes_at) : null
    return closes && closes > now ? `${line} · ${words.applyBy(formatDate(closes, { day: 'numeric', month: 'short' }))}` : line
  }
  if (job.added_by_me || job.source === 'link' || job.source === 'text') return job.source === 'link' ? words.addedFromLink : words.addedFromText
  if (job.sample) return words.sample
  return job.url ? words.via(hostOf(job.url)) : words.catalog
}

/** Where the ad was read from, without its dates: the facts show those. */
export function viaLine(job: Parameters<typeof sourceLine>[0]): string {
  return sourceLine({ ...job, posted_at: null, closes_at: null })
}

export interface JobFact {
  icon: string
  label: string
}

/** The job's facts as short labels: place, areas, level, years, when it was posted and until when it takes applications. */
export function jobFacts(job: Pick<Job, 'city' | 'work_mode' | 'areas' | 'level' | 'years_required' | 'posted_at' | 'closes_at'>, now = new Date()): JobFact[] {
  const words = t.value.jobs.jobPage
  const closes = job.closes_at ? new Date(job.closes_at) : null
  const facts: Array<JobFact | null> = [
    { icon: 'i-lucide-map-pin', label: placeOf(job) },
    job.areas.length ? { icon: 'i-lucide-layers', label: job.areas.map(areaLabel).join(', ') } : null,
    levelLabel(job.level) ? { icon: 'i-lucide-signal', label: levelLabel(job.level) } : null,
    job.years_required ? { icon: 'i-lucide-briefcase', label: words.years(job.years_required) } : null,
    job.posted_at ? { icon: 'i-lucide-calendar', label: words.postedOn(postedAgo(job.posted_at, now)) } : null,
    closes && closes > now ? { icon: 'i-lucide-hourglass', label: words.applyBy(formatDate(closes, { day: 'numeric', month: 'short' })) } : null,
  ]
  return facts.filter(fact => fact !== null)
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

type Notes = Pick<JobMatch, 'seniority' | 'role' | 'read' | 'unread' | 'rough'> & Partial<Pick<JobMatch, 'over' | 'near' | 'hard' | 'place'>>

/** Why the score is lower than the skills alone, or less sure, in the order the score applies them. */
export function matchNotes(match: Notes): string[] {
  const words = t.value.jobs.match
  const areas = (list: string[]) => list.map(areaLabel).join(', ')
  const role = match.role ? words.roleElsewhere(areas(match.role.job), areas(match.role.person)) : ''
  const near = match.near?.job.length ? words.roleNear(areas(match.near.job), areas(match.near.person)) : ''
  return [
    seniorityLine(match.seniority), match.over ? words.overLevel(levelLabel(match.over)) : '', role, near,
    ...(match.hard ?? []).map(name => words.notListed(name, HARD_CAP)), match.place ?? '', match.rough ? words.rough(match.read, match.read + match.unread) : '',
  ].filter(Boolean)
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
