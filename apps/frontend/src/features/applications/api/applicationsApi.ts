import { getApiClient } from '@/shared/api/client'
import { SCORE_VERSION } from '@/features/jobs/match'
import { applicationListSchema, applicationSchema, skipListSchema, type ApplicationStatus } from './applications.schema'

const BASE = '/api/applications/v1'

/** The match score the person saw when they decided, with the version of the formula that gave it. */
const shown = (score: number | undefined) => (score === undefined ? {} : { score, score_version: SCORE_VERSION })

export const applicationsApi = {
  async list() {
    return applicationListSchema.parse(await getApiClient().get(`${BASE}/applications`).json()).items
  },
  async setStatus(jobId: string, status: ApplicationStatus, score?: number) {
    return applicationSchema.parse(
      await getApiClient().put(`${BASE}/applications/${encodeURIComponent(jobId)}`, { json: { status, ...shown(score) } }).json(),
    )
  },
  async remove(jobId: string) {
    await getApiClient().delete(`${BASE}/applications/${encodeURIComponent(jobId)}`)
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
