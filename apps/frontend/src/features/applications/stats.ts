import type { Job } from '@/features/jobs/api/jobs.schema'
import { OUTCOMES, type Application, type Outcome } from './api/applications.schema'

export const PERIODS = ['30', '90', 'all'] as const
export type Period = (typeof PERIODS)[number]

/** A group's rate is shown from this many applications in it. */
export const MIN_GROUP = 5

/** Days after which an application sent with no answer counts in the groups; a newer one may still be answered. */
export const SETTLE_DAYS = 14

/** A median is shown from this many applications. */
export const MIN_TIMES = 3

export const FUNNEL = ['saved', 'cv_ready', 'applied', 'answered', 'interview', 'offer', 'accepted'] as const
export type FunnelStage = (typeof FUNNEL)[number]

export const DIMENSIONS = ['fit', 'level', 'work_mode', 'tailored', 'followed_up'] as const
export type Dimension = (typeof DIMENSIONS)[number]

const DAY = 24 * 60 * 60 * 1000
const ANSWERS: Outcome[] = ['rejected', 'declined', 'accepted']

const time = (value: string | null | undefined) => {
  const at = value ? Date.parse(value) : Number.NaN
  return Number.isNaN(at) ? null : at
}
const earliest = (...values: (number | null)[]) => {
  const kept = values.filter((value): value is number => value !== null)
  return kept.length ? Math.min(...kept) : null
}

/** Whether the application entered `stage` itself, without counting the stages after it. */
function entered(application: Application, stage: FunnelStage): boolean {
  switch (stage) {
    case 'saved': return true
    case 'cv_ready': return application.cv_ready_at !== null
    case 'applied': return application.applied_at !== null
    case 'answered': return application.contacted_at !== null || (application.outcome !== null && ANSWERS.includes(application.outcome))
    case 'interview': return application.interview_at !== null || application.interviews.length > 0
    case 'offer': return application.offer_at !== null || application.outcome === 'accepted' || application.outcome === 'declined'
    case 'accepted': return application.outcome === 'accepted'
  }
}

/** Whether the application reached `stage`: it entered that stage or one after it. */
export function reached(application: Application, stage: FunnelStage): boolean {
  return FUNNEL.slice(FUNNEL.indexOf(stage)).some(later => entered(application, later))
}

/** When the application got its first answer: contacted, interviews, an offer, or a closing that was an answer. */
function answeredAt(application: Application) {
  const closing = application.outcome !== null && ANSWERS.includes(application.outcome) ? time(application.closed_at) : null
  return earliest(time(application.contacted_at), time(application.interview_at), time(application.offer_at), closing)
}

/** When the application was sent, or for one moved on without that date, when it was first answered. */
function sentAt(application: Application) {
  return time(application.applied_at) ?? (reached(application, 'applied') ? answeredAt(application) : null)
}

function inPeriod(application: Application, period: Period, now: Date) {
  if (period === 'all') return true
  const at = sentAt(application) ?? time(application.created_at) ?? time(application.saved_at)
  return at !== null && at >= now.getTime() - Number(period) * DAY
}

/** A median number of days, null under `MIN_TIMES` applications. */
export interface Median { days: number | null, n: number }

function median(spans: number[]): Median {
  if (spans.length < MIN_TIMES) return { days: null, n: spans.length }
  const sorted = [...spans].sort((a, b) => a - b)
  const middle = sorted.length / 2
  const value = sorted.length % 2 ? sorted[Math.floor(middle)]! : (sorted[middle - 1]! + sorted[middle]!) / 2
  return { days: Math.round(value / DAY), n: spans.length }
}

function spans(applications: Application[], until: (application: Application) => number | null) {
  return applications.flatMap((application) => {
    const from = time(application.applied_at)
    const to = until(application)
    return from !== null && to !== null && to >= from ? [to - from] : []
  })
}

/** Whether the person followed up before the first answer, or at all when there was none. */
function followedUp(application: Application) {
  const answered = answeredAt(application)
  return application.follow_ups.some(followUp => answered === null || (time(followUp.sent_at) ?? Infinity) < answered)
}

const fitBand = (fit: number | null) => (fit === null ? null : fit < 3 ? 'low' : fit < 4 ? 'mid' : 'high')
const tailored = (application: Application) => {
  const cv = time(application.cv_ready_at)
  const applied = time(application.applied_at)
  return cv !== null && (applied === null || cv <= applied)
}

/** The groups of each dimension, in their order; null leaves an application out of the dimension. */
const KEYS: Record<Dimension, readonly string[]> = {
  fit: ['high', 'mid', 'low'],
  level: ['junior', 'mid', 'senior', 'lead'],
  work_mode: ['remote', 'hybrid', 'onsite'],
  tailored: ['yes', 'no'],
  followed_up: ['yes', 'no'],
}
type JobFields = Pick<Job, 'level' | 'work_mode'>
function keyOf(dimension: Dimension, application: Application, job: JobFields | undefined): string | null {
  switch (dimension) {
    case 'fit': return fitBand(application.fit)
    case 'level': return job?.level || null
    case 'work_mode': return job?.work_mode || null
    case 'tailored': return tailored(application) ? 'yes' : 'no'
    case 'followed_up': return followedUp(application) ? 'yes' : 'no'
  }
}

/**
 * One group of the applications sent that were answered, closed, or sent `SETTLE_DAYS` ago or more: how many, how
 * many were answered and how many got an interview.
 */
export interface Group { key: string, applied: number, answered: number, interviewed: number }

export interface Stats {
  /** Applications in the period, at any stage. */
  total: number
  funnel: { stage: FunnelStage, count: number }[]
  /** The jobs skipped, counted for all time only: a skip has no date. */
  skipped: number | null
  toAnswer: Median
  toInterview: Median
  endings: {
    total: number
    outcomes: Record<Outcome, number>
    rejectedBeforeInterview: number
    rejectedAfterInterview: number
    noReplyFollowedUp: number
    noReplyNotFollowedUp: number
  }
  groups: { dimension: Dimension, groups: Group[] }[]
  /** Applications in the groups whose job is gone, left out of the groups by level and work mode. */
  jobsGone: number
}

/** The person's applications counted for the stats page; every number is a count of their own applications. */
export function applicationStats(applications: Application[], jobs: Map<string, JobFields>, period: Period, now = new Date(), skipped = 0): Stats {
  const kept = applications.filter(application => inPeriod(application, period, now))
  const sent = kept.filter(application => reached(application, 'applied'))
  const settled = sent.filter(application =>
    application.status === 'closed' || reached(application, 'answered') || (sentAt(application) ?? Infinity) <= now.getTime() - SETTLE_DAYS * DAY)
  const closed = kept.filter(application => application.status === 'closed' && application.outcome !== null)
  const count = (list: Application[], test: (application: Application) => boolean) => list.filter(test).length
  const firstInterview = (application: Application) =>
    earliest(...application.interviews.map(interview => time(interview.starts_at)), application.interviews.length ? null : time(application.interview_at))

  return {
    total: kept.length,
    funnel: FUNNEL.map(stage => ({ stage, count: count(kept, application => reached(application, stage)) })),
    skipped: period === 'all' ? skipped : null,
    toAnswer: median(spans(kept, answeredAt)),
    toInterview: median(spans(kept, firstInterview)),
    endings: {
      total: closed.length,
      outcomes: Object.fromEntries(OUTCOMES.map(outcome => [outcome, count(closed, application => application.outcome === outcome)])) as Record<Outcome, number>,
      rejectedBeforeInterview: count(closed, application => application.outcome === 'rejected' && !reached(application, 'interview')),
      rejectedAfterInterview: count(closed, application => application.outcome === 'rejected' && reached(application, 'interview')),
      noReplyFollowedUp: count(closed, application => application.outcome === 'no_reply' && application.follow_ups.length > 0),
      noReplyNotFollowedUp: count(closed, application => application.outcome === 'no_reply' && !application.follow_ups.length),
    },
    groups: DIMENSIONS.map(dimension => ({
      dimension,
      groups: KEYS[dimension].flatMap((key) => {
        const members = settled.filter(application => keyOf(dimension, application, jobs.get(application.job_id)) === key)
        return members.length
          ? [{ key, applied: members.length, answered: count(members, item => reached(item, 'answered')), interviewed: count(members, item => reached(item, 'interview')) }]
          : []
      }),
    })),
    jobsGone: count(settled, application => !jobs.has(application.job_id)),
  }
}

/** Whether a group has enough applications for its rate to be shown. */
export const enough = (group: Pick<Group, 'applied'>) => group.applied >= MIN_GROUP
