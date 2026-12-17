import { computed, watch } from 'vue'
import { keepPreviousData, useQuery, useQueryClient, type QueryClient } from '@tanstack/vue-query'
import { cvApi } from '@/features/cv/api/cvApi'
import { cvKeys } from '@/features/cv/composables/useCv'
import type { JobCard, JobFilters, JobList } from '@/features/jobs/api/jobs.schema'
import { chunked, jobsApi, MAX_IDS } from '@/features/jobs/api/jobsApi'
import { jobKeys, useSimilarityFill, useTargetRoles } from '@/features/jobs/composables/useJobs'
import { scoreJob } from '@/features/jobs/fit'
import { personOf } from '@/features/jobs/match'
import { useProfileQuery } from '@/features/profile/composables/useProfile'
import { matchingSkills } from '@/features/profile/skills'
import { statusSince } from '../api/applications.schema'
import { useApplicationMutations, useApplicationsQuery } from './useApplications'

/** A tracked job: the job, its application and how it matches the profile. */
export type TrackedJob = ReturnType<typeof useTrackedJobs>['tracked']['value'][number]

/** How old a list's jobs may be to stand in for asking for them again. */
const SEED_MAX_AGE_MS = 5 * 60_000

const sameRoles = (a: string[] = [], b: string[] = []) => a.length === b.length && a.every((role, index) => role === b[index])

/** The jobs the cached lists read with these roles hold, by id, from lists read lately and not invalidated since. */
function cachedJobs(client: QueryClient, roles: string[]): Map<string, JobCard> {
  const jobs = new Map<string, JobCard>()
  for (const query of client.getQueryCache().findAll({ queryKey: ['jobs', 'list'] })) {
    const list = query.state.data as JobList | undefined
    const filters = query.queryKey[2] as JobFilters | undefined
    if (!list || query.state.isInvalidated || Date.now() - query.state.dataUpdatedAt > SEED_MAX_AGE_MS || !sameRoles(filters?.roles, roles)) continue
    for (const job of list.items) if (!jobs.has(job.id)) jobs.set(job.id, job)
  }
  return jobs
}

/** The jobs the person tracks, each with its status and how it matches the profile's skills. */
export function useTrackedJobs() {
  const client = useQueryClient()
  const applications = useApplicationsQuery()
  const ids = computed(() => (applications.data.value ?? []).map(application => application.job_id).sort())
  const { roles, ready } = useTargetRoles()
  const asked = computed(() => ({ ids: ids.value, roles: roles.value }))
  // Tracking one more job, or one fewer, asks only for the jobs no cached list holds; reading the same jobs again asks for all.
  const jobs = useQuery({
    queryKey: computed(() => jobKeys.list(asked.value)),
    queryFn: async ({ queryKey, signal }): Promise<JobList> => {
      const { ids: wanted = [], roles: asking = [] } = queryKey[2]
      const known = client.getQueryData(queryKey) ? new Map<string, JobCard>() : cachedJobs(client, asking)
      const missing = wanted.filter(id => !known.has(id))
      const answers = await Promise.all(chunked(missing, MAX_IDS).map(batch => jobsApi.list({ ids: batch, roles: asking }, { signal })))
      const read = new Map(answers.flatMap(answer => answer.items).map(job => [job.id, job]))
      const items = wanted.flatMap((id) => {
        const job = read.get(id) ?? known.get(id)
        return job ? [job] : []
      })
      return { items, total: items.length }
    },
    enabled: computed(() => ids.value.length > 0 && ready.value),
    placeholderData: keepPreviousData,
  })
  useSimilarityFill(asked, jobs, () => ids.value.length > 0)
  const profile = useProfileQuery()
  const skills = computed(() => (profile.data.value ? matchingSkills(profile.data.value) : []))
  const person = computed(() => (profile.data.value ? personOf(profile.data.value) : undefined))

  const tracked = computed(() => {
    const byId = new Map((jobs.data.value ?? { items: [] }).items.map(job => [job.id, job]))
    return (applications.data.value ?? []).flatMap((application) => {
      const job = byId.get(application.job_id)
      return job ? [{ job, application, status: application.status, since: statusSince(application), ...scoreJob(job, skills.value, person.value) }] : []
    })
  })
  const loading = computed(() => applications.isPending.value || (ids.value.length > 0 && jobs.isPending.value) || profile.isPending.value)

  // A CV finishes in the background: a saved job whose CV is ready moves on to CV ready, even when the person left
  // Prepare your CV before it was written.
  const cvs = useQuery({ queryKey: cvKeys.summaries, queryFn: cvApi.summaries, meta: { suppressToast: true } })
  const { setStatus } = useApplicationMutations()
  const moved = new Set<string>()
  watch([() => applications.data.value, () => cvs.data.value], ([tracked, written]) => {
    const ready = new Set((written ?? []).filter(cv => cv.status === 'ready').map(cv => cv.job_id))
    for (const application of tracked ?? []) {
      if (application.status === 'saved' && ready.has(application.job_id) && !moved.has(application.job_id)) {
        moved.add(application.job_id)
        setStatus.mutate({ jobId: application.job_id, status: 'cv_ready' })
      }
    }
  }, { immediate: true })
  const error = computed(() => applications.isError.value || jobs.isError.value)
  return { tracked, skills, loading, error }
}
