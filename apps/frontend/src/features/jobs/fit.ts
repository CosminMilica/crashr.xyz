import { areaLabel, languageTag, t } from '@/features/common/i18n'
import type { Job } from './api/jobs.schema'
import { levelLabel, levelOf, matchJob, type JobMatch, type Person } from './match'

/**
 * The fit score, 1.0 to 5.0 (docs/plans/2026-12-09-fit-score.md): a weighted sum of three parts, each 0 to 1, put
 * through a fixed curve. The match is matchJob's score: the requirements one by one (must-have 4, nice-to-have 2, a
 * close tool half, an unread line 3 met by half, a prior of 10), lowered for missing years, an outgrown level and a
 * role away from the person's. Place and preferences add what the match does not read. A part the job or the profile
 * says nothing about is left out and the others share its weight, except the match: a job whose ad gave no
 * requirements is not scored, since place and preferences alone say nothing about whether the person can do it.
 * services/cv/internal/cvdoc/fit.go has the same rules; match-cases.json holds the fits both must give.
 */
export const FIT_WEIGHTS = { match: 0.85, place: 0.1, preferences: 0.05 } as const

export type FitPartKey = keyof typeof FIT_WEIGHTS

export interface FitPart {
  key: FitPartKey
  weight: number
  /** 0 to 1; null when the job or the profile says nothing about it. */
  value: number | null
}

export interface Fit {
  /** 1.0 to 5.0; null when the ad gave no requirements to score against. */
  fit: number | null
  raw: number
  parts: FitPart[]
  /** A requirement the profile lacks or a place the preferences rule out caps the fit at FIT_CAP. */
  capped: boolean
  rough: boolean
}

/** What a missing language or certification, or a place ruled out, leaves at most. */
export const FIT_CAP = 2

/** The person's bar when they have not set one. */
export const DEFAULT_THRESHOLD = 4

/**
 * The curve from the weighted sum to the 1–5 scale, as [sum, share of the scale] points joined by straight lines:
 * monotone, so it never reorders jobs. Fitted once to the owner's 50 rated jobs (src/test/match-eval) so that a job
 * rated 4 or 5 lands near 4 or 5.
 */
export const FIT_CURVE: [number, number][] = [[0, 0], [0.2, 0.1], [0.4, 0.3], [0.55, 0.75], [0.7, 0.9], [1, 1]]

/** A job in another city the person would move to. */
const MOVE = 0.75
/** A job in a work mode the person did not pick but that their place does not rule out (on site in their city). */
const OTHER_MODE = 0.5

const RANK = ['junior', 'mid', 'senior', 'lead']
const levelFromYears = (years: number) => (years >= 7 ? 'lead' : years >= 5 ? 'senior' : years >= 2 ? 'mid' : 'junior')
/** The profile's target_seniority on the jobs' four levels. */
const targetLevel = (level: string) => ({ intern: 'junior', principal: 'lead' } as Record<string, string>)[level] ?? level
const plain = (value: string) => {
  const folded = value.normalize('NFD').replace(/\p{Diacritic}/gu, '').trim().toLowerCase()
  return folded === 'bucuresti' ? 'bucharest' : folded
}

type FitJob = Partial<Pick<Job, 'level' | 'years_required' | 'title' | 'domains' | 'city' | 'work_mode' | 'must_have'>>
type FitMatch = Pick<JobMatch, 'score' | 'read' | 'unread' | 'rough' | 'hard' | 'place'>

export function curve(raw: number): number {
  const x = Math.min(1, Math.max(0, raw))
  for (let i = 1; i < FIT_CURVE.length; i++) {
    const [x1, y1] = FIT_CURVE[i]!
    const [x0, y0] = FIT_CURVE[i - 1]!
    if (x <= x1) return y0 + ((x - x0) / (x1 - x0)) * (y1 - y0)
  }
  return 1
}

const mean = (values: (number | null)[]) => {
  const known = values.filter((value): value is number => value !== null)
  return known.length ? known.reduce((sum, value) => sum + value, 0) / known.length : null
}

const otherCity = (job: FitJob, person: Pick<Person, 'place'>) =>
  Boolean(job.city && person.place?.city.trim() && plain(job.city) !== plain(person.place.city))

/** 1 when the job is where and how the person works, less in another city (MOVE) or work mode (OTHER_MODE), 0 when ruled out. */
export function placePart(job: FitJob, match: Pick<JobMatch, 'place'>, person: Pick<Person, 'place'>): number | null {
  const place = person.place
  if (!place || (!job.city && !job.work_mode)) return null
  if (match.place) return 0
  if (job.work_mode === 'remote') return 1
  const city = otherCity(job, person) ? MOVE : 1
  const mode = !job.work_mode || !place.work_modes.length || place.work_modes.includes(job.work_mode) ? 1 : OTHER_MODE
  return city * mode
}

/** The job's level: its own, its title's, or what the years it asks for usually mean; "" when it says nothing. */
export const fitLevel = (job: FitJob) => levelOf(job) || (job.years_required ? levelFromYears(job.years_required) : '')

/**
 * 1 when the job's level is the one the person wants or next to it and its field is one of theirs; 0 for a level two
 * or more away, or another field. Each side counts only when both the job and the profile name it.
 */
export function preferencesPart(job: FitJob, person: Pick<Person, 'levels' | 'domains'>): number | null {
  const level = fitLevel(job)
  const distance = person.levels?.length && level
    ? Math.min(...person.levels.map(item => Math.abs(RANK.indexOf(targetLevel(item)) - RANK.indexOf(level))))
    : null
  const levels = distance === null ? null : distance >= 2 ? 0 : 1
  const domains = person.domains?.length && job.domains?.length ? (job.domains.some(domain => person.domains!.includes(domain)) ? 1 : 0) : null
  return mean([levels, domains])
}

/** The job's fit for the person, from its match (matchJob with the person) and the job itself. */
export function fitOf(job: FitJob, match: FitMatch, person: Pick<Person, 'place' | 'levels' | 'domains'>): Fit {
  const values: Record<FitPartKey, number | null> = {
    match: match.read + match.unread ? match.score / 100 : null,
    place: placePart(job, match, person),
    preferences: preferencesPart(job, person),
  }
  const parts = (Object.keys(FIT_WEIGHTS) as FitPartKey[]).map(key => ({ key, weight: FIT_WEIGHTS[key], value: values[key] }))
  const known = parts.filter(part => part.value !== null)
  const total = known.reduce((sum, part) => sum + part.weight, 0)
  const raw = total ? known.reduce((sum, part) => sum + part.weight * part.value!, 0) / total : 0
  const capped = match.hard.length > 0 || Boolean(match.place)
  if (values.match === null) return { fit: null, raw, parts, capped, rough: false }
  const fit = Math.round((1 + 4 * curve(raw)) * 10) / 10
  return { fit: capped ? Math.min(fit, FIT_CAP) : fit, raw, parts, capped, rough: match.rough }
}

/** Best fit first, the jobs not scored after every scored one. */
export const byFit = (a: Pick<Fit, 'fit'> & { score: number }, b: Pick<Fit, 'fit'> & { score: number }) =>
  (b.fit ?? 0) - (a.fit ?? 0) || b.score - a.score

/** Whether a fit reaches the bar; a job not scored never does. */
export const reaches = (fit: number | null, bar: number) => fit !== null && fit >= bar

/** What a save or skip records the person saw: nothing for a job not scored. */
export const seenOf = ({ score, fit }: { score: number, fit: number | null }) => (fit === null ? undefined : { score, fit })

/** Whether the job falls under the person's bar and they have not kept it anyway. */
/** "4.2" in English, "4,2" in Romanian. */
export const formatFit = (fit: number) => fit.toLocaleString(languageTag(), { minimumFractionDigits: 1, maximumFractionDigits: 1 })

/** The fit filter: any fit, at least 3 or 4, or at least the person's own bar. */
export type FitFloor = 'any' | 3 | 4 | 'bar'
export const FIT_FLOORS: FitFloor[] = ['any', 3, 4, 'bar']

/** Whether a job passes the fit filter; a job the person kept anyway always does. */
export const passesFit = (fit: number | null, floor: FitFloor, threshold: number, kept: boolean) =>
  kept || floor === 'any' || reaches(fit, floor === 'bar' ? threshold : floor)

/** Under the person's bar and not kept; a job not scored gets no suggestion. */
export const suggestSkip = (fit: number | null, threshold: number, kept: boolean) => !kept && fit !== null && fit < threshold

/** A job's match and fit for the person, as Find jobs, the job page and Saved show them. */
export function scoreJob<J extends Parameters<typeof matchJob>[0] & FitJob>(job: J, skills: string[], person?: Person): JobMatch & Fit {
  const match = matchJob(job, skills, person)
  return { ...match, ...fitOf(job, match, person ?? {}) }
}

const modeLabel = (mode: string) => (t.value.jobs.workModes as Record<string, string>)[mode] ?? mode

/**
 * Why the fit is what it is, in a few words each: the must-haves the person has, then what costs the most (a cap, the
 * years, the role, the level, the place, the preferences), then whether the ad could be read only in part. At most
 * three, so it fits a card.
 */
export function fitReasons(job: FitJob, scored: JobMatch & Fit, person: Pick<Person, 'place' | 'levels' | 'domains'>): string[] {
  const words = t.value.jobs.fit
  if (scored.fit === null) return [words.notScored]
  const musts = job.must_have ?? []
  const had = musts.filter(item => scored.matched.includes(item)).length
  const reasons: string[] = musts.length ? [words.musts(had, musts.length)] : []
  const place = scored.parts.find(part => part.key === 'place')?.value
  const costs = [
    ...scored.hard.map(name => words.asks(name)),
    scored.place ? words.placeOut : '',
    scored.seniority ? words.yearsShort(scored.seniority.asked - scored.seniority.have) : '',
    scored.role ? words.roleElsewhere(scored.role.job.map(areaLabel).join(', ')) : '',
    scored.over ? words.outgrown(levelLabel(scored.over)) : '',
    !scored.place && place !== null && place !== undefined && place < 1
      ? (otherCity(job, person) ? words.move(job.city!) : words.otherMode(modeLabel(job.work_mode ?? '')))
      : '',
    preferencesPart(job, { levels: person.levels }) === 0 ? words.levelOff(levelLabel(fitLevel(job))) : '',
    preferencesPart(job, { domains: person.domains }) === 0 ? words.fieldOff : '',
  ].filter(Boolean)
  reasons.push(...costs.slice(0, 2))
  if (scored.rough) reasons.push(words.rough)
  return reasons.slice(0, 3)
}
