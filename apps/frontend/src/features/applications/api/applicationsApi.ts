import { getApiClient } from '@/shared/api/client'
import { SCORE_VERSION } from '@/features/jobs/match'
import {
  applicationListSchema,
  applicationSchema,
  fitOverrideListSchema,
  fitOverrideSchema,
  followUpSchema,
  interviewSchema,
  skipListSchema,
  type ApplicationStatus,
  type Channel,
  type FollowUpInput,
  type InterviewInput,
  type Outcome,
} from './applications.schema'

const BASE = '/api/applications/v1'

/** The match score and the fit the person saw when they decided. */
export interface Seen { score: number, fit?: number }

/** What the person saw, with the version of the formula that gave it. */
const shown = (seen: Seen | undefined) => (seen === undefined ? {} : { ...seen, score_version: SCORE_VERSION })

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
  async setStatus(jobId: string, status: ApplicationStatus, seen?: Seen, details: StatusDetails = {}) {
    return applicationSchema.parse(
      await getApiClient().put(application(jobId), { json: { status, ...shown(seen), ...details } }).json(),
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
  async addFollowUp(jobId: string, input: FollowUpInput) {
    return followUpSchema.parse(await getApiClient().post(`${application(jobId)}/follow-ups`, { json: input }).json())
  },
  async removeFollowUp(jobId: string, id: string) {
    await getApiClient().delete(`${application(jobId)}/follow-ups/${encodeURIComponent(id)}`)
  },
  /** Sets the day to be reminded to follow up ("YYYY-MM-DD"); null goes back to the cadence. */
  async remind(jobId: string, remindOn: string | null) {
    return applicationSchema.parse(await getApiClient().put(`${application(jobId)}/remind`, { json: { remind_on: remindOn } }).json())
  },
  async remove(jobId: string) {
    await getApiClient().delete(application(jobId))
  },
  async skips() {
    return skipListSchema.parse(await getApiClient().get(`${BASE}/skips`).json()).job_ids
  },
  async skip(jobId: string, seen?: Seen) {
    await getApiClient().put(`${BASE}/skips/${encodeURIComponent(jobId)}`, seen === undefined ? {} : { json: shown(seen) })
  },
  async unskip(jobId: string) {
    await getApiClient().delete(`${BASE}/skips/${encodeURIComponent(jobId)}`)
  },
  async clearSkips() {
    await getApiClient().delete(`${BASE}/skips`)
  },
  async fitOverrides() {
    return fitOverrideListSchema.parse(await getApiClient().get(`${BASE}/fit-overrides`).json()).items
  },
  async keep(jobId: string, fit: number) {
    return fitOverrideSchema.parse(
      await getApiClient().put(`${BASE}/fit-overrides/${encodeURIComponent(jobId)}`, { json: { fit, score_version: SCORE_VERSION } }).json(),
    )
  },
  async unkeep(jobId: string) {
    await getApiClient().delete(`${BASE}/fit-overrides/${encodeURIComponent(jobId)}`)
  },
}
