import { computed, toRef } from 'vue'
import { refDebounced } from '@vueuse/core'
import { useApplicationsQuery, useKeptJobs, useSkipsQuery } from '@/features/applications/composables/useApplications'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { matchingSkills } from '@/features/profile/skills'
import type { JobCard } from '../api/jobs.schema'
import { byCompany, companyOptions } from '../companies'
import { byFit, DEFAULT_THRESHOLD, fitReasons, passesFit, scoreJob, type Fit } from '../fit'
import { byPosted, postedTime } from '../posted'
import { personOf, type JobMatch } from '../match'
import { useJobSearchStore } from '../stores/search'
import { useJobsQuery } from './useJobs'

export type ScoredJob = JobCard & JobMatch & Fit & {
  /** The fit's short reasons, in the app's language. */
  reasons: string[]
}
export type Decision = 'save' | 'skip' | 'tailor'

/** A company posts one job once per city: those postings are one job in the deck. */
const sameJob = (job: Pick<JobCard, 'company' | 'title'>) => `${job.company.trim().toLowerCase()}\n${job.title.trim().toLowerCase()}`

/** How long typing in the search box waits before it searches. */
export const SEARCH_DELAY_MS = 250
/** The jobs service's own maximum: the deck ranks every job the filters find, so it asks for all of them up to this. */
export const DECK_LIMIT = 2000

/**
 * The jobs the filters find, best fit (or newest) first and the jobs not scored after the scored ones, one per company
 * and title, without the ones already saved or skipped.
 */
export function useDeck() {
  const search = useJobSearchStore()
  const query = refDebounced(toRef(search, 'query'), SEARCH_DELAY_MS)
  const jobs = useJobsQuery(() => ({ ...search.filters, q: query.value, limit: DECK_LIMIT }))
  const profile = useProfileQuery()
  const applications = useApplicationsQuery()
  const skips = useSkipsQuery()
  const kept = useKeptJobs()
  const person = computed(() => (profile.data.value ? personOf(profile.data.value) : undefined))

  // Scoring reads only the jobs and the skills, so saving or skipping a job does not score them all again.
  const scored = computed(() => {
    const skills = profile.data.value ? matchingSkills(profile.data.value) : []
    return (jobs.data.value?.items ?? []).map(job => ({ ...job, ...scoreJob(job, skills, person.value) }))
      .sort(byFit)
  })
  const found = computed(() => {
    const tracked = new Set((applications.data.value ?? []).map(item => item.job_id))
    const skipped = new Set(skips.data.value ?? [])
    const decided = new Set(scored.value.filter(job => tracked.has(job.id) || skipped.has(job.id)).map(sameJob))
    const shown = new Set<string>()
    return scored.value.filter((job) => {
      const key = sameJob(job)
      if (decided.has(key) || shown.has(key)) return false
      shown.add(key)
      return true
    })
  })
  // The posted and company filters work on the jobs the other filters find, in the browser: the service never sees them.
  const threshold = computed(() => profile.data.value?.fit_threshold ?? DEFAULT_THRESHOLD)
  const dated = computed(() => byPosted(found.value, search.postedFilter, new Date())
    .filter(job => passesFit(job.fit, search.fitFloor, threshold.value, kept.value.has(job.id))))
  const companies = computed(() => companyOptions(dated.value, search.companies))
  const ordered = computed(() => {
    const picked = byCompany(dated.value, search.companies)
    return search.sort === 'newest' ? [...picked].sort((a, b) => (postedTime(b) ?? 0) - (postedTime(a) ?? 0)) : picked
  })
  const deck = computed<ScoredJob[]>(() => ordered.value.map(job => ({ ...job, reasons: fitReasons(job, job, person.value ?? {}) })))
  /** The jobs the service sent and how many the filters find, when it sent only the newest of them. */
  const beyond = computed(() => {
    const answer = jobs.data.value
    return answer && answer.total > answer.items.length ? { sent: answer.items.length, total: answer.total } : null
  })
  const loading = computed(() => jobs.isPending.value || applications.isPending.value || skips.isPending.value)

  return { deck, companies, beyond, loading, error: computed(() => jobs.isError.value) }
}
