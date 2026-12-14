import { http, HttpResponse } from 'msw'

const STATUSES = ['saved', 'cv_ready', 'applied', 'contacted', 'interview', 'offer', 'closed'] as const
type Status = (typeof STATUSES)[number]
const OUTCOMES = ['accepted', 'declined', 'rejected', 'withdrew', 'no_reply']
const CHANNELS = ['email', 'phone', 'linkedin', 'other']
const ROUNDS = ['hr', 'technical', 'manager', 'final', 'other']
const FORMATS = ['video', 'phone', 'onsite']
/** The most interviews one application keeps. */
export const MAX_INTERVIEWS = 20
/** The most follow-ups one application keeps. */
export const MAX_FOLLOW_UPS = 10
/** The statuses an application can be followed up at. */
const SENT: Status[] = ['applied', 'contacted', 'interview', 'offer']
const DAY = 24 * 60 * 60 * 1000

export interface InterviewRow {
  id: string
  job_id: string
  round: string
  format: string
  starts_at: string
  minutes: number
  place: string | null
  with_whom: string | null
  notes: string | null
  created_at: string
  updated_at: string
}

export interface FollowUpRow {
  id: string
  job_id: string
  sent_at: string
  channel: string
  note: string | null
  created_at: string
}

export interface ApplicationRow {
  job_id: string
  status: Status
  saved_at: string | null
  cv_ready_at: string | null
  applied_at: string | null
  contacted_at: string | null
  interview_at: string | null
  offer_at: string | null
  closed_at: string | null
  created_at: string
  updated_at: string
  outcome: string | null
  contact_channel: string | null
  contact_note: string | null
  note: string | null
  remind_on: string | null
  score: number | null
  score_version: number | null
  fit: number | null
}

export interface FitOverrideRow { job_id: string, fit: number, score_version: number, kept_at: string }

/** The score a save or a skip carries, as the web app sends it. */
export interface Shown { score?: number, score_version?: number, fit?: number }
/** What a status change may carry besides the status and the score. */
export interface StatusBody extends Shown { status?: string, outcome?: string, channel?: string, contact_note?: string, at?: string }
interface Answer { status: number, body?: unknown }

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const invalid = (field: string, message: string): Answer => ({
  status: 422,
  body: { error: { code: 'VALIDATION_ERROR', message, type: 'ValidationError', context: { field } } },
})
const notFound = (what: string): Answer => ({ status: 404, body: { error: { code: 'NOT_FOUND', message: `${what} not found` } } })
const conflict = (context: Record<string, unknown>): Answer => ({ status: 409, body: { error: { code: 'CONSTRAINT_VIOLATION', message: String(context.reason), context } } })
const rank = (status: Status) => STATUSES.indexOf(status)
const validFit = (fit: unknown) => typeof fit === 'number' && fit >= 1 && fit <= 5 && Math.abs(fit * 10 - Math.round(fit * 10)) < 1e-9
const text = (value: unknown) => (typeof value === 'string' && value.trim() ? value.trim() : null)

/**
 * The applications service in memory, by docs/api/applications.md. Each change moves the clock one
 * second on from `start`, so the list order and the timestamps are predictable.
 */
export function createApplicationsBackend(start = '2026-11-25T09:00:00Z') {
  const applications = new Map<string, ApplicationRow>()
  const interviews = new Map<string, InterviewRow[]>()
  const followUps = new Map<string, FollowUpRow[]>()
  const skips: string[] = []
  const skipScores = new Map<string, Shown>()
  const fitOverrides = new Map<string, FitOverrideRow>()
  let tick = 0
  let ids = 0
  const now = () => new Date(Date.parse(start) + 1000 * (tick += 1)).toISOString()

  const withInterviews = (row: ApplicationRow) => ({
    ...row,
    interviews: [...(interviews.get(row.job_id) ?? [])].sort((a, b) => a.starts_at.localeCompare(b.starts_at) || a.id.localeCompare(b.id)),
    follow_ups: [...(followUps.get(row.job_id) ?? [])].sort((a, b) => a.sent_at.localeCompare(b.sent_at) || a.id.localeCompare(b.id)),
  })

  function put(jobId: string, status: string, body: StatusBody = {}): Answer {
    if (!UUID.test(jobId)) return invalid('job_id', 'job_id must be a UUID')
    if (!STATUSES.includes(status as Status)) return invalid('status', `status must be one of ${STATUSES.join(', ')}`)
    if (status === 'closed' ? !OUTCOMES.includes(body.outcome ?? '') : body.outcome !== undefined) return invalid('outcome', 'outcome goes with closed')
    if (body.channel !== undefined && (status !== 'contacted' || !CHANNELS.includes(body.channel))) return invalid('channel', 'channel goes with contacted')
    if (body.contact_note !== undefined && status !== 'contacted') return invalid('contact_note', 'contact_note goes with contacted')
    const at = now()
    const current = applications.get(jobId)
    const row: ApplicationRow = current
      ? { ...current }
      : {
          job_id: jobId, status: status as Status, saved_at: null, cv_ready_at: null, applied_at: null, contacted_at: null, interview_at: null,
          offer_at: null, closed_at: null, created_at: at, updated_at: at, outcome: null, contact_channel: null, contact_note: null, note: null,
          remind_on: null, score: null, score_version: null, fit: null,
        }
    if (body.fit !== undefined && body.score === undefined) return invalid('fit', "'fit' is only sent with 'score' and 'score_version'")
    if (body.fit !== undefined && !validFit(body.fit)) return invalid('fit', "'fit' must be a number from 1.0 to 5.0 with at most one decimal")
    if (status === 'saved' && body.score !== undefined) Object.assign(row, { score: body.score, score_version: body.score_version ?? null, fit: body.fit ?? null })
    row.status = status === 'cv_ready' && current && rank(current.status) >= rank('applied') ? current.status : status as Status
    const key = `${status as Status}_at` as const
    if (!current) row[key] = body.at ?? at
    else if (current.status !== status) row[key] = body.at ?? (status === 'closed' ? null : current[key]) ?? at
    row.outcome = row.status === 'closed' ? body.outcome ?? current?.outcome ?? null : null
    if (row.status === 'closed') row.remind_on = null
    if (status === 'contacted') Object.assign(row, { contact_channel: body.channel ?? null, contact_note: text(body.contact_note) })
    row.updated_at = at
    applications.set(jobId, row)
    return { status: 200, body: withInterviews(row) }
  }

  function interviewOf(jobId: string, input: Record<string, unknown>, id: string, created: string): InterviewRow | Answer {
    if (!ROUNDS.includes(String(input.round))) return invalid('round', 'round is not known')
    if (!FORMATS.includes(String(input.format))) return invalid('format', 'format is not known')
    if (typeof input.starts_at !== 'string' || Number.isNaN(Date.parse(input.starts_at))) return invalid('starts_at', 'starts_at must be a time')
    const minutes = Number(input.minutes)
    if (!Number.isInteger(minutes) || minutes < 5 || minutes > 600) return invalid('minutes', 'minutes must be 5 to 600')
    const at = now()
    return {
      id, job_id: jobId, round: String(input.round), format: String(input.format), starts_at: new Date(input.starts_at).toISOString(), minutes,
      place: text(input.place), with_whom: text(input.with_whom), notes: text(input.notes), created_at: created || at, updated_at: at,
    }
  }

  const backend = {
    applications,
    interviews,
    followUps,
    skipScores,
    skips,
    fitOverrides,
    /** Puts a job in a status, as the person would have before the test starts. */
    track(jobId: string, ...statuses: Status[]) {
      for (const status of statuses) put(jobId, status, status === 'closed' ? { outcome: 'rejected' } : {})
    },
    list(): Answer {
      return { status: 200, body: { items: [...applications.values()].sort((a, b) => b.updated_at.localeCompare(a.updated_at)).map(withInterviews) } }
    },
    put,
    saveNote(jobId: string, note: unknown): Answer {
      const row = applications.get(jobId)
      if (!row) return notFound('Application')
      if (typeof note === 'string' && note.trim().length > 4000) return invalid('note', 'note is too long')
      Object.assign(row, { note: text(note), updated_at: now() })
      return { status: 200, body: withInterviews(row) }
    },
    addInterview(jobId: string, input: Record<string, unknown>): Answer {
      const row = applications.get(jobId)
      if (!row) return notFound('Application')
      const list = interviews.get(jobId) ?? []
      if (list.length >= MAX_INTERVIEWS) {
        return { status: 409, body: { error: { code: 'CONSTRAINT_VIOLATION', message: 'too many interviews', context: { reason: 'too_many_entries', limit: MAX_INTERVIEWS } } } }
      }
      const interview = interviewOf(jobId, input, `00000000-0000-4000-8000-${String(ids += 1).padStart(12, '0')}`, '')
      if ('status' in interview) return interview
      interviews.set(jobId, [...list, interview])
      if (rank(row.status) < rank('interview')) Object.assign(row, { status: 'interview', interview_at: row.interview_at ?? interview.updated_at })
      row.updated_at = interview.updated_at
      return { status: 201, body: interview }
    },
    updateInterview(jobId: string, id: string, input: Record<string, unknown>): Answer {
      const list = interviews.get(jobId) ?? []
      const current = list.find(item => item.id === id)
      if (!current) return notFound('Interview')
      const interview = interviewOf(jobId, input, id, current.created_at)
      if ('status' in interview) return interview
      interviews.set(jobId, list.map(item => (item.id === id ? interview : item)))
      return { status: 200, body: interview }
    },
    removeInterview(jobId: string, id: string): Answer {
      const list = interviews.get(jobId) ?? []
      if (!list.some(item => item.id === id)) return notFound('Interview')
      interviews.set(jobId, list.filter(item => item.id !== id))
      return { status: 204 }
    },
    addFollowUp(jobId: string, input: Record<string, unknown>): Answer {
      const row = applications.get(jobId)
      if (!row) return notFound('Application')
      if (!SENT.includes(row.status)) return conflict({ reason: 'not_sent' })
      const list = followUps.get(jobId) ?? []
      if (list.length >= MAX_FOLLOW_UPS) return conflict({ reason: 'too_many_entries', limit: MAX_FOLLOW_UPS })
      if (!CHANNELS.includes(String(input.channel))) return invalid('channel', 'channel is not known')
      if (typeof input.note === 'string' && input.note.trim().length > 1000) return invalid('note', 'note is too long')
      const at = now()
      const sent = input.sent_at === undefined ? new Date(Math.max(Date.parse(at), Date.now())).toISOString() : String(input.sent_at)
      if (Number.isNaN(Date.parse(sent)) || Date.parse(sent) < Date.parse('2000-01-01T00:00:00Z') || Date.parse(sent) > Math.max(Date.parse(at), Date.now()) + DAY) {
        return invalid('sent_at', 'sent_at must be a time from 2000 to a day from now')
      }
      const followUp: FollowUpRow = {
        id: `00000000-0000-4000-9000-${String(ids += 1).padStart(12, '0')}`, job_id: jobId, sent_at: new Date(sent).toISOString(),
        channel: String(input.channel), note: text(input.note), created_at: at,
      }
      followUps.set(jobId, [...list, followUp])
      Object.assign(row, { updated_at: at, remind_on: null })
      return { status: 201, body: followUp }
    },
    removeFollowUp(jobId: string, id: string): Answer {
      const list = followUps.get(jobId) ?? []
      if (!list.some(item => item.id === id)) return notFound('Follow-up')
      followUps.set(jobId, list.filter(item => item.id !== id))
      return { status: 204 }
    },
    remind(jobId: string, on: unknown): Answer {
      const row = applications.get(jobId)
      if (!row) return notFound('Application')
      if (on !== null) {
        if (typeof on !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(on) || Number.isNaN(Date.parse(on))) return invalid('remind_on', 'remind_on must be a date')
        if (!SENT.includes(row.status)) return conflict({ reason: 'not_sent' })
      }
      Object.assign(row, { remind_on: on, updated_at: now() })
      return { status: 200, body: withInterviews(row) }
    },
    remove(jobId: string): Answer {
      if (!UUID.test(jobId)) return invalid('job_id', 'job_id must be a UUID')
      interviews.delete(jobId)
      followUps.delete(jobId)
      return applications.delete(jobId) ? { status: 204 } : notFound('Application')
    },
    listSkips: (): Answer => ({ status: 200, body: { job_ids: [...skips] } }),
    skip(jobId: string, shown: Shown = {}): Answer {
      if (!UUID.test(jobId)) return invalid('job_id', 'job_id must be a UUID')
      if (shown.score !== undefined) skipScores.set(jobId, shown)
      if (!skips.includes(jobId)) skips.unshift(jobId)
      return { status: 204 }
    },
    unskip(jobId: string): Answer {
      if (!UUID.test(jobId)) return invalid('job_id', 'job_id must be a UUID')
      if (skips.includes(jobId)) skips.splice(skips.indexOf(jobId), 1)
      return { status: 204 }
    },
    clearSkips(): Answer {
      skips.splice(0)
      return { status: 204 }
    },
    listFitOverrides: (): Answer => ({ status: 200, body: { items: [...fitOverrides.values()].sort((a, b) => b.kept_at.localeCompare(a.kept_at)) } }),
    keep(jobId: string, body: Record<string, unknown>): Answer {
      if (!UUID.test(jobId)) return invalid('job_id', 'job_id must be a UUID')
      if (!validFit(body.fit)) return invalid('fit', "'fit' must be a number from 1.0 to 5.0 with at most one decimal")
      if (!Number.isInteger(body.score_version) || (body.score_version as number) < 1) return invalid('score_version', "'score_version' must be a positive number")
      const row = { job_id: jobId, fit: body.fit as number, score_version: body.score_version as number, kept_at: now() }
      fitOverrides.set(jobId, row)
      return { status: 200, body: row }
    },
    unkeep(jobId: string): Answer {
      if (!UUID.test(jobId)) return invalid('job_id', 'job_id must be a UUID')
      fitOverrides.delete(jobId)
      return { status: 204 }
    },
    /** Answers one request by its method and its path after `/api/applications/v1/`. */
    answer(method: string, path: string, body: unknown): Answer {
      const json = (body ?? {}) as Record<string, unknown>
      const [kind, jobId = '', part, id = ''] = path.split('/').filter(Boolean)
      const verb = method.toUpperCase()
      if (kind === 'fit-overrides') {
        if (verb === 'GET') return backend.listFitOverrides()
        return verb === 'PUT' ? backend.keep(jobId, json) : backend.unkeep(jobId)
      }
      if (kind === 'skips') {
        if (verb === 'GET') return backend.listSkips()
        if (verb === 'PUT') return backend.skip(jobId, json as Shown)
        return jobId ? backend.unskip(jobId) : backend.clearSkips()
      }
      if (part === 'note') return backend.saveNote(jobId, json.note)
      if (part === 'follow-ups') return verb === 'POST' ? backend.addFollowUp(jobId, json) : backend.removeFollowUp(jobId, id)
      if (part === 'remind') return backend.remind(jobId, json.remind_on ?? null)
      if (part === 'interviews') {
        if (verb === 'POST') return backend.addInterview(jobId, json)
        if (verb === 'PUT') return backend.updateInterview(jobId, id, json)
        return backend.removeInterview(jobId, id)
      }
      if (verb === 'GET') return backend.list()
      if (verb === 'PUT') return put(jobId, String(json.status ?? ''), json as StatusBody)
      return backend.remove(jobId)
    },
  }
  return backend
}

export type ApplicationsBackend = ReturnType<typeof createApplicationsBackend>

const reply = ({ status, body }: Answer) => (body === undefined ? new HttpResponse(null, { status }) : HttpResponse.json(body as object, { status }))

/** The applications backend behind MSW, for unit and integration tests. */
export function applicationsServiceHandlers(backend: ApplicationsBackend = createApplicationsBackend()) {
  const BASE = '*/api/applications/v1'
  const answer = async ({ request }: { request: Request }) => {
    const body = request.method === 'GET' || request.method === 'DELETE' ? null : await request.json().catch(() => null)
    return reply(backend.answer(request.method, new URL(request.url).pathname.replace(/^.*\/api\/applications\/v1\//, ''), body))
  }
  return {
    backend,
    handlers: [http.all(`${BASE}/*`, answer)],
  }
}
