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
import { locale } from '@/features/common/i18n'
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

/** Lower case without Romanian diacritics, as the jobs service folds the search and the jobs (extract.Fold). */
const fold = (value: string) => value.replace(/[ĂÂÎȘŞȚŢăâîșşțţ]/g, mark => FOLDED[mark]!).toLowerCase()
const FOLDED: Record<string, string> = { Ă: 'A', Â: 'A', Î: 'I', Ș: 'S', Ş: 'S', Ț: 'T', Ţ: 'T', ă: 'a', â: 'a', î: 'i', ș: 's', ş: 's', ț: 't', ţ: 't' }

/** Whether a job matches the search text as the jobs service's `q` does: in its title, company or skills. */
export function matchesSearch(job: Pick<JobCard, 'title' | 'company' | 'must_have' | 'nice_to_have'>, query: string): boolean {
  const text = fold(query).trim()
  return !text || [job.title, job.company, [...job.must_have, ...job.nice_to_have].join(' ')].some(field => fold(field).includes(text))
}

/** The job with its fit's reasons worked out only when a card reads them. */
function withReasons(job: Omit<ScoredJob, 'reasons'>, person: Parameters<typeof fitReasons>[2]): ScoredJob {
  let reasons: string[] | undefined
  return Object.defineProperty({ ...job }, 'reasons', { get: () => (reasons ??= fitReasons(job, job, person)), enumerable: true }) as ScoredJob
}

/**
 * The jobs the filters find, best fit (or newest) first and the jobs not scored after the scored ones, one per company
 * and title, without the ones already saved or skipped.
 */
export function useDeck() {
  const search = useJobSearchStore()
  const query = refDebounced(toRef(search, 'query'), SEARCH_DELAY_MS)
  // The search text works on the jobs the filters find, in the browser: typing asks the service nothing.
  const jobs = useJobsQuery(() => ({ ...search.filters, q: '' }))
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
  const searched = computed(() => (query.value.trim() ? scored.value.filter(job => matchesSearch(job, query.value)) : scored.value))
  const found = computed(() => {
    const tracked = new Set((applications.data.value ?? []).map(item => item.job_id))
    const skipped = new Set(skips.data.value ?? [])
    const decided = new Set(searched.value.filter(job => tracked.has(job.id) || skipped.has(job.id)).map(sameJob))
    const shown = new Set<string>()
    return searched.value.filter((job) => {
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
  const deck = computed<ScoredJob[]>(() => {
    const who = person.value ?? {}
    // The reasons are in the app's language: a new language makes the cards anew.
    void locale.value
    return ordered.value.map(job => withReasons(job, who))
  })
  /** The jobs the service sent and how many the filters find, when it sent only the newest of them. */
  const beyond = computed(() => {
    const answer = jobs.data.value
    return answer && answer.total > answer.items.length ? { sent: answer.items.length, total: answer.total } : null
  })
  const loading = computed(() => jobs.isPending.value || applications.isPending.value || skips.isPending.value)

  return { deck, companies, beyond, loading, error: computed(() => jobs.isError.value) }
}
