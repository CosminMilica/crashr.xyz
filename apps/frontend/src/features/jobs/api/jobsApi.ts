import { HTTPError } from 'ky'
import { getApiClient } from '@/shared/api/client'
import { batchSchema, boardOfSchema, boardSchema, jobDraftSchema, skillMentionsSchema, jobListSchema, jobSchema, UNREADABLE_REASONS, type JobFilters, type JobInput, type JobList, type ReadRequest, type UnreadableReason } from './jobs.schema'

const BASE = '/api/jobs/v1/jobs'
const BOARDS = '/api/jobs/v1/boards'

export function jobSearchParams(filters: JobFilters): URLSearchParams {
  const params = new URLSearchParams()
  if (filters.q?.trim()) params.set('q', filters.q.trim())
  if (filters.city?.trim()) params.set('city', filters.city.trim())
  if (filters.country?.trim()) params.set('country', filters.country.trim())
  if (filters.includeRemote !== undefined) params.set('include_remote', String(filters.includeRemote))
  for (const area of filters.areas ?? []) params.append('area', area)
  for (const domain of filters.domains ?? []) params.append('domain', domain)
  if (filters.level && filters.level !== 'Any') params.set('level', filters.level.toLowerCase())
  if (filters.romanian) params.set('romanian', 'true')
  if (filters.ids?.length) params.set('ids', filters.ids.join(','))
  if (filters.limit) params.set('limit', String(filters.limit))
  if (filters.offset) params.set('offset', String(filters.offset))
  for (const role of filters.roles ?? []) params.append('role', role)
  return params
}

/** Why the service could not read a link (`422 PAGE_UNREADABLE`), or null for any other error. */
export function unreadableReason(error: unknown): UnreadableReason | 'unknown' | null {
  if (!(error instanceof HTTPError) || error.response.status !== 422) return null
  const body = (error.data as { error?: { code?: string, context?: { reason?: string } } } | undefined)?.error
  if (body?.code !== 'PAGE_UNREADABLE') return null
  const reason = body.context?.reason as UnreadableReason | undefined
  return reason && UNREADABLE_REASONS.includes(reason) ? reason : 'unknown'
}

/** The most jobs the service sends in one answer. */
export const PAGE_LIMIT = 2000
/** The most job ids the service takes in one request (services/jobs MaxIDs). */
export const MAX_IDS = 200

/** The values in runs of at most `size`. */
export function chunked<T>(values: T[], size: number): T[][] {
  const runs: T[][] = []
  for (let at = 0; at < values.length; at += size) runs.push(values.slice(at, at + size))
  return runs
}

export const jobsApi = {
  async list(filters: JobFilters = {}, { signal }: { signal?: AbortSignal } = {}): Promise<JobList> {
    return jobListSchema.parse(await getApiClient().get(BASE, { searchParams: jobSearchParams(filters), signal }).json())
  },
  /**
   * Every job the filters find, a page at a time: the first page says how many there are, the others are asked for
   * together. A job a new posting pushed onto the next page comes once.
   */
  async listAll(filters: JobFilters = {}, { signal }: { signal?: AbortSignal } = {}): Promise<JobList> {
    const first = await jobsApi.list({ ...filters, limit: PAGE_LIMIT, offset: 0 }, { signal })
    const step = first.items.length
    const offsets: number[] = []
    for (let at = step; step > 0 && at < first.total; at += step) offsets.push(at)
    const rest = await Promise.all(offsets.map(offset => jobsApi.list({ ...filters, limit: PAGE_LIMIT, offset }, { signal })))
    const seen = new Set<string>()
    const items = [first, ...rest].flatMap(page => page.items).filter(job => !seen.has(job.id) && Boolean(seen.add(job.id)))
    return { items, total: first.total }
  },
  async get(id: string, roles: string[] = []) {
    const searchParams = new URLSearchParams()
    for (const role of roles) searchParams.append('role', role)
    return jobSchema.parse(await getApiClient().get(`${BASE}/${encodeURIComponent(id)}`, { searchParams }).json())
  },
  /** Reads a link or pasted text with the service's rules; saves nothing. */
  async read(body: ReadRequest) {
    return jobDraftSchema.parse(await getApiClient().post(`${BASE}/read`, { json: body, timeout: 20_000 }).json())
  },
  /** The skills the person's own texts name, read with the same dictionary as the ads; saves nothing. */
  async findSkills(texts: string[]) {
    return skillMentionsSchema.parse(await getApiClient().post(`${BASE}/skills`, { json: { texts } }).json())
  },
  async create(body: JobInput) {
    return jobSchema.parse(await getApiClient().post(BASE, { json: body }).json())
  },
  /** The person's latest batch of links; null when they have none. */
  async batch() {
    try {
      return batchSchema.parse(await getApiClient().get(`${BASE}/batch`).json())
    }
    catch (error) {
      if (error instanceof HTTPError && error.response.status === 404) return null
      throw error
    }
  },
  /** Starts reading the links in the background; the batch replaces the last one. */
  async startBatch(urls: string[]) {
    return batchSchema.parse(await getApiClient().post(`${BASE}/batch`, { json: { urls } }).json())
  },
  async clearBatch() {
    await getApiClient().delete(`${BASE}/batch`)
  },
  async remove(id: string) {
    await getApiClient().delete(`${BASE}/${encodeURIComponent(id)}`)
  },
  /** The board a job link belongs to; null when crashr cannot read that board. */
  async boardOf(url: string) {
    try {
      return boardOfSchema.parse(await getApiClient().get(`${BOARDS}/of`, { searchParams: { url } }).json())
    }
    catch (error) {
      if (error instanceof HTTPError && error.response.status === 404) return null
      throw error
    }
  },
  async follow(body: { url: string, company: string }) {
    return boardSchema.parse(await getApiClient().post(BOARDS, { json: body }).json())
  },
}
