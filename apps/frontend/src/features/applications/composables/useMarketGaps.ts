import { computed, watch } from 'vue'
import { matchesSearch } from '@/features/jobs/composables/useDeck'
import { useJobsQuery } from '@/features/jobs/composables/useJobs'
import { useJobSearchStore } from '@/features/jobs/stores/search'
import type { Domain } from '@/features/profile/api/profile.schema'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { matchingSkills } from '@/features/profile/skills'
import { skillUnlocks } from '../gaps'

/** The missing skills that would open the most of the jobs Find jobs' filters find, with the filters set as Find jobs sets them. */
export function useMarketGaps() {
  const search = useJobSearchStore()
  const profile = useProfileQuery()
  watch(() => profile.data.value, (person) => {
    if (!person) return
    search.country = person.country.trim()
    search.domains = person.domains as Domain[]
    search.prefill(person)
  }, { immediate: true })
  // The filters wait for the profile, as Find jobs' do.
  // The same jobs as Find jobs, the search text applied in the browser as there.
  const jobs = useJobsQuery(() => ({ ...search.filters, q: '' }), { enabled: () => Boolean(profile.data.value) })
  const market = computed(() => skillUnlocks((jobs.data.value?.items ?? []).filter(job => matchesSearch(job, search.query)),
    profile.data.value ? matchingSkills(profile.data.value) : []))
  return {
    unlocks: computed(() => market.value.skills),
    total: computed(() => market.value.jobs),
    summary: computed(() => search.summary),
    loading: computed(() => profile.isPending.value || (Boolean(profile.data.value) && jobs.isPending.value)),
    error: computed(() => jobs.isError.value || profile.isError.value),
  }
}
