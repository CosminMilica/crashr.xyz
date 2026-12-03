import { getApiClient } from '@/shared/api/client'
import { SCORE_VERSION } from '@/features/jobs/match'
import {
  applicationListSchema,
  applicationSchema,
  interviewSchema,
  skipListSchema,
  type ApplicationStatus,
  type Channel,
  type InterviewInput,
  type Outcome,
} from './applications.schema'

const BASE = '/api/applications/v1'

/** The match score the person saw when they decided, with the version of the formula that gave it. */
const shown = (score: number | undefined) => (score === undefined ? {} : { score, score_version: SCORE_VERSION })

/** What a status change may carry besides the status: the outcome of a close, how they got in touch, and when. */
export interface StatusDetails {
  outcome?: Outcome
  channel?: Channel
  contact_note?: string
  at?: string
}

const application = (jobId: string) => `${BASE}/applications/${encodeURIComponent(jobId)}`

export const applicationsApi = {
  async list() {
    return applicationListSchema.parse(await getApiClient().get(`${BASE}/applications`).json()).items
  },
  async setStatus(jobId: string, status: ApplicationStatus, score?: number, details: StatusDetails = {}) {
    return applicationSchema.parse(
      await getApiClient().put(application(jobId), { json: { status, ...shown(score), ...details } }).json(),
    )
  },
  async saveNote(jobId: string, note: string) {
    return applicationSchema.parse(await getApiClient().put(`${application(jobId)}/note`, { json: { note } }).json())
  },
  async addInterview(jobId: string, input: InterviewInput) {
    return interviewSchema.parse(await getApiClient().post(`${application(jobId)}/interviews`, { json: input }).json())
  },
  async updateInterview(jobId: string, id: string, input: InterviewInput) {
    return interviewSchema.parse(
      await getApiClient().put(`${application(jobId)}/interviews/${encodeURIComponent(id)}`, { json: input }).json(),
    )
  },
  async removeInterview(jobId: string, id: string) {
    await getApiClient().delete(`${application(jobId)}/interviews/${encodeURIComponent(id)}`)
  },
  async remove(jobId: string) {
    await getApiClient().delete(application(jobId))
  },
  async skips() {
    return skipListSchema.parse(await getApiClient().get(`${BASE}/skips`).json()).job_ids
  },
  async skip(jobId: string, score?: number) {
    await getApiClient().put(`${BASE}/skips/${encodeURIComponent(jobId)}`, score === undefined ? {} : { json: shown(score) })
  },
  async unskip(jobId: string) {
    await getApiClient().delete(`${BASE}/skips/${encodeURIComponent(jobId)}`)
  },
  async clearSkips() {
    await getApiClient().delete(`${BASE}/skips`)
  },
}
