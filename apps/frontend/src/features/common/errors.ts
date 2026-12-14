import { HTTPError, isNetworkError, isTimeoutError } from 'ky'
import { unpackApiErrorMessage } from '@/shared/api/errors'
import { locale, t } from './i18n'

/** Why the service refused a request with `409 CONSTRAINT_VIOLATION`: its error's `context`, which names a `reason`. */
export interface Refusal {
  reason: string
  limit?: number
  [key: string]: unknown
}

/** The refusal of a `409 CONSTRAINT_VIOLATION` with a `context.reason`, or null for any other error. */
export function refusalOf(error: unknown): Refusal | null {
  if (!(error instanceof HTTPError) || error.response.status !== 409) return null
  const body = (error.data as { error?: { code?: string, context?: Record<string, unknown> } } | undefined)?.error
  if (body?.code !== 'CONSTRAINT_VIOLATION' || typeof body.context?.reason !== 'string') return null
  return body.context as Refusal
}

/** The app's words for a limit the service enforces, or null when the error is no such refusal. */
export function limitMessage(error: unknown): string | null {
  const refusal = refusalOf(error)
  const limit = Number(refusal?.limit ?? 0)
  switch (refusal?.reason) {
    case 'cv_queue_full': return t.value.cv.prep.queueFull(limit)
    case 'too_many_entries': return t.value.profile.entry.tooMany(limit)
    case 'too_many_boards': return t.value.jobs.followCompany.tooMany(limit)
    case 'batch_running': return t.value.jobs.addJob.batchRunning
    case 'profile_incomplete':
      return `${t.value.profile.gate.title(Number(refusal.percent ?? 0))}. ${t.value.profile.gate.text(Number(refusal.needed ?? 0))}`
    default: return null
  }
}

/**
 * Why a request was refused, for the person: the app's words for a limit, else the service's own message (the
 * services' envelope `{ error: { message } }`, or a top-level `message`) when the app shows English, which is the
 * services' language, else the app's generic words. ky 2 reads an error's body into `error.data` before it throws, so
 * the response body is no longer there to parse.
 */
export async function serviceErrorMessage(error: unknown): Promise<string> {
  const limit = limitMessage(error)
  if (limit) return limit
  const words = t.value.common.errors
  if (error instanceof HTTPError) {
    const data = error.data as { message?: unknown, error?: { message?: unknown } } | undefined
    const message = data?.error?.message ?? data?.message
    if (locale.value === 'en' && typeof message === 'string' && message.trim()) return message
    const status = error.response.status
    return status === 400 || status === 422 ? words.invalid : words.failed(status)
  }
  if (isNetworkError(error) || isTimeoutError(error)) return words.offline
  return locale.value === 'en' ? unpackApiErrorMessage(error) : words.unexpected
}
