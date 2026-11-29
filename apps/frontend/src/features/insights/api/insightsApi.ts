import { getApiClient } from '@/shared/api/client'
import { insightsSchema, type InsightsFilters } from './insights.schema'

const BASE = '/api/jobs/v1/insights'
/** How far back the trend reaches. */
export const INSIGHTS_DAYS = 90

export function insightsSearchParams({ areas = [], days = INSIGHTS_DAYS }: InsightsFilters): URLSearchParams {
  const params = new URLSearchParams()
  for (const area of areas) params.append('area', area)
  params.set('days', String(days))
  return params
}

export const insightsApi = {
  async get(filters: InsightsFilters = {}, { signal }: { signal?: AbortSignal } = {}) {
    return insightsSchema.parse(await getApiClient().get(BASE, { searchParams: insightsSearchParams(filters), signal }).json())
  },
}
