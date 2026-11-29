import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { insightsApi } from '../api/insightsApi'

export const insightsKeys = {
  all: ['insights'] as const,
  of: (areas: string[]) => ['insights', [...areas].sort()] as const,
}

/** The market insights for some areas, all of them when none is given; the last answer stays while the next loads. */
export function useInsightsQuery(areas: MaybeRefOrGetter<string[]>, { enabled = true }: { enabled?: MaybeRefOrGetter<boolean> } = {}) {
  return useQuery({
    queryKey: computed(() => insightsKeys.of(toValue(areas))),
    queryFn: ({ signal }) => insightsApi.get({ areas: toValue(areas) }, { signal }),
    enabled: computed(() => toValue(enabled)),
    placeholderData: keepPreviousData,
  })
}
