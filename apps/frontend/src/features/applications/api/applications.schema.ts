import { z } from 'zod'
import { formatDate, t } from '@/features/common/i18n'

export const APPLICATION_STATUSES = ['saved', 'cv_ready', 'applied', 'contacted', 'interview', 'offer', 'closed'] as const
export type ApplicationStatus = (typeof APPLICATION_STATUSES)[number]

export const OUTCOMES = ['accepted', 'declined', 'rejected', 'withdrew', 'no_reply'] as const
export type Outcome = (typeof OUTCOMES)[number]

export const CHANNELS = ['email', 'phone', 'linkedin', 'other'] as const
export type Channel = (typeof CHANNELS)[number]

export const ROUNDS = ['hr', 'technical', 'manager', 'final', 'other'] as const
export type Round = (typeof ROUNDS)[number]

export const FORMATS = ['video', 'phone', 'onsite'] as const
export type Format = (typeof FORMATS)[number]

/** A status's name in the app's language. */
export const statusLabel = (status: ApplicationStatus) => t.value.applications.status[status]

/** The statuses' names by key, read in the app's language each time. */
export const STATUS_LABELS = Object.defineProperties({}, Object.fromEntries(APPLICATION_STATUSES.map(status => [
  status, { enumerable: true, get: () => statusLabel(status) },
]))) as Readonly<Record<ApplicationStatus, string>>

/** Whether `status` comes at or after `than` in the flow. */
export const atLeast = (status: ApplicationStatus | undefined, than: ApplicationStatus) =>
  status !== undefined && APPLICATION_STATUSES.indexOf(status) >= APPLICATION_STATUSES.indexOf(than)

const when = z.string().nullish().transform(value => value || null)
const text = z.string().nullish().transform(value => value || null)

export const interviewSchema = z.object({
  id: z.string(),
  job_id: z.string(),
  round: z.enum(ROUNDS),
  format: z.enum(FORMATS),
  starts_at: z.string(),
  minutes: z.number(),
  place: text,
  with_whom: text,
  notes: text,
  created_at: when,
  updated_at: when,
})

export type Interview = z.infer<typeof interviewSchema>

/** What the person fills in for an interview. */
export type InterviewInput = Pick<Interview, 'round' | 'format' | 'starts_at' | 'minutes' | 'place' | 'with_whom' | 'notes'>

export const followUpSchema = z.object({
  id: z.string(),
  job_id: z.string(),
  sent_at: z.string(),
  channel: z.enum(CHANNELS),
  note: text,
  created_at: when,
})

export type FollowUp = z.infer<typeof followUpSchema>

/** What the person fills in for a follow-up they sent; without `sent_at` it is now. */
export interface FollowUpInput { channel: Channel, sent_at?: string, note?: string }

export const applicationSchema = z.object({
  job_id: z.string(),
  status: z.enum(APPLICATION_STATUSES),
  saved_at: when,
  cv_ready_at: when,
  applied_at: when,
  contacted_at: when,
  interview_at: when,
  offer_at: when,
  closed_at: when,
  created_at: when,
  updated_at: when,
  outcome: z.enum(OUTCOMES).nullish().transform(value => value ?? null),
  contact_channel: z.enum(CHANNELS).nullish().transform(value => value ?? null),
  contact_note: text,
  note: text,
  interviews: z.array(interviewSchema).nullish().transform(value => value ?? []),
  follow_ups: z.array(followUpSchema).nullish().transform(value => value ?? []),
  remind_on: when,
  score: z.number().nullish().transform(value => value ?? null),
  score_version: z.number().nullish().transform(value => value ?? null),
  fit: z.number().nullish().transform(value => value ?? null),
})

export type Application = z.infer<typeof applicationSchema>

export const applicationListSchema = z.object({ items: z.array(applicationSchema) })

/** The status timestamps, any of which may be left out. */
export type StatusTimes = Partial<Pick<Application, `${ApplicationStatus}_at`>>

/** When the application entered `status`, or null. */
export function enteredAt(application: StatusTimes, status: ApplicationStatus): Date | null {
  const at = application[`${status}_at`]
  const date = at ? new Date(at) : null
  return date && !Number.isNaN(date.getTime()) ? date : null
}

export const shortDate = (date: Date) => formatDate(date, { day: 'numeric', month: 'short' })

/** When the application entered its current status: "Saved 25 Nov". Empty without that time. */
export function statusSince(application: Pick<Application, 'status'> & StatusTimes): string {
  const date = enteredAt(application, application.status)
  return date ? t.value.applications.since[application.status](shortDate(date)) : ''
}

export const skipListSchema = z.object({ job_ids: z.array(z.string()) })

/** A job the person kept although its fit was under their bar, with the fit it had then. */
export const fitOverrideSchema = z.object({ job_id: z.string(), fit: z.number(), score_version: z.number(), kept_at: z.string() })
export type FitOverride = z.infer<typeof fitOverrideSchema>
export const fitOverrideListSchema = z.object({ items: z.array(fitOverrideSchema) })
