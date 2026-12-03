import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { insightsApi } from '../api/insightsApi'

export const insightsKeys = {
  all: ['insights'] as const,
  of: (areas: string[], days?: number) => ['insights', [...areas].sort(), days ?? null] as const,
}

/** The market insights for some areas, all of them when none is given; the last answer stays while the next loads. */
export function useInsightsQuery(areas: MaybeRefOrGetter<string[]>, { enabled = true, days }: { enabled?: MaybeRefOrGetter<boolean>, days?: MaybeRefOrGetter<number | undefined> } = {}) {
  return useQuery({
    queryKey: computed(() => insightsKeys.of(toValue(areas), toValue(days))),
    queryFn: ({ signal }) => insightsApi.get({ areas: toValue(areas), days: toValue(days) }, { signal }),
    enabled: computed(() => toValue(enabled)),
    placeholderData: keepPreviousData,
  })
}
