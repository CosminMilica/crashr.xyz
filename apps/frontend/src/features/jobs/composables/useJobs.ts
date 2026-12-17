import { computed, toValue, type MaybeRefOrGetter, type Ref } from 'vue'
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { chunked, jobsApi, MAX_IDS } from '../api/jobsApi'
import type { BoardOf, Job, JobFilters, JobList } from '../api/jobs.schema'
import { cvApi } from '@/features/cv/api/cvApi'
import { useProfileQuery } from '@/features/profile/composables/useProfile'

export const jobKeys = {
  all: ['jobs'] as const,
  list: (filters: JobFilters) => ['jobs', 'list', filters] as const,
  detail: (id: string) => ['jobs', 'detail', id] as const,
  similarity: (filters: JobFilters) => ['jobs', 'similarity', filters] as const,
  boardOf: (url: string) => ['jobs', 'board-of', url] as const,
}

/**
 * The roles the person wants, which an ad is compared with to see how close it reads to them, and whether the profile
 * has been read: a list or a job is asked for after it, so it is asked for once, with the roles.
 */
export function useTargetRoles() {
  const profile = useProfileQuery()
  const roles = computed(() => (profile.data.value?.target_roles ?? []).map(role => role.trim()).filter(Boolean))
  return { roles, ready: computed(() => !profile.isPending.value) }
}

/** How often a list or a job is read again while ads still have no similarity: the service makes it in the background. */
export const SIMILARITY_POLL_MS = 15_000
/** Reads that add no similarity this many times in a row are the last: the model is off, or the ad cannot be read. */
export const SIMILARITY_STALLS = 4

const progress = new WeakMap<object, { missing: number, stalls: number, at: number }>()

/** How many jobs of a list, or of one job, have no similarity yet. */
export function missingSimilarity(data: { items: { role_similarity: number | null }[] } | { role_similarity: number | null } | undefined): number {
  if (!data) return 0
  return 'items' in data ? data.items.filter(job => job.role_similarity === null).length : Number(data.role_similarity === null)
}

/**
 * The interval to read again at, for a query that asks with roles: none once every job has its similarity, or after
 * SIMILARITY_STALLS reads in a row that added none. A read is counted once, when the query's data was updated.
 */
export function pollWhileMissing(query: { state: { dataUpdatedAt: number } }, data: Parameters<typeof missingSimilarity>[0], hasRoles: boolean): number | false {
  const missing = hasRoles ? missingSimilarity(data) : 0
  if (!missing) {
    progress.delete(query)
    return false
  }
  const at = query.state.dataUpdatedAt
  const last = progress.get(query)
  const current = !last ? { missing, stalls: 0, at }
    : last.at === at ? last
      : { missing, stalls: missing >= last.missing ? last.stalls + 1 : 0, at }
  progress.set(query, current)
  return current.stalls >= SIMILARITY_STALLS ? false : SIMILARITY_POLL_MS
}

/** The board a job link belongs to; null for a link on no board crashr reads, and a failure stays quiet. */
export function useBoardOfQuery(url: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: computed(() => jobKeys.boardOf(toValue(url))),
    queryFn: () => jobsApi.boardOf(toValue(url)),
    enabled: computed(() => Boolean(toValue(url))),
    retry: false,
    meta: { suppressToast: true },
  })
}

/** Follows a job link's board: crashr then imports its jobs in Romania. */
export function useFollowBoard() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: jobsApi.follow,
    onError: () => {},
    onSuccess: (board, { url }) => client.setQueryData<BoardOf | null>(jobKeys.boardOf(url), current => current && { ...current, company: board.company, imported: true }),
  })
}

/** The similarities the service has made since for the list's jobs that had none, asked for by id. */
async function fillSimilarity(list: JobList, roles: string[], signal?: AbortSignal): Promise<Map<string, number>> {
  const missing = list.items.filter(job => job.role_similarity === null).map(job => job.id)
  const answers = await Promise.all(chunked(missing, MAX_IDS).map(ids => jobsApi.list({ ids, roles }, { signal })))
  return new Map(answers.flatMap(answer => answer.items).flatMap(job => (job.role_similarity === null ? [] : [[job.id, job.role_similarity] as const])))
}

function withSimilarity(list: JobList, found: Map<string, number>): JobList {
  return found.size ? { ...list, items: list.items.map(job => (found.has(job.id) ? { ...job, role_similarity: found.get(job.id)! } : job)) } : list
}

/**
 * While jobs of the list cached at `jobKeys.list(asked)` have no similarity, asks for only those again, by id, and
 * puts their similarity into the cached list: the list itself is not read again.
 */
export function useSimilarityFill(asked: Ref<JobFilters>, list: { data: Ref<JobList | undefined>, isPlaceholderData: Ref<boolean> }, enabled: MaybeRefOrGetter<boolean> = true) {
  const client = useQueryClient()
  const roles = computed(() => asked.value.roles ?? [])
  const cached = () => client.getQueryData<JobList>(jobKeys.list(asked.value))
  useQuery({
    queryKey: computed(() => jobKeys.similarity(asked.value)),
    queryFn: async ({ queryKey, signal }) => {
      const listKey = jobKeys.list(queryKey[2])
      const current = client.getQueryData<JobList>(listKey)
      if (!current) return 0
      const found = await fillSimilarity(current, queryKey[2].roles ?? [], signal)
      return missingSimilarity(client.setQueryData<JobList>(listKey, latest => latest && withSimilarity(latest, found)))
    },
    enabled: computed(() => toValue(enabled) && roles.value.length > 0 && !list.isPlaceholderData.value && missingSimilarity(list.data.value) > 0),
    // The list was just read: the first fill waits a poll.
    initialData: 0,
    staleTime: Infinity,
    refetchInterval: query => pollWhileMissing(query, cached(), roles.value.length > 0),
    meta: { suppressToast: true },
  })
}

/** Every job the filters find, a page at a time, their similarities filled in as the service makes them. */
export function useJobsQuery(filters: MaybeRefOrGetter<JobFilters> = {}, { enabled = true }: { enabled?: MaybeRefOrGetter<boolean> } = {}) {
  const { roles, ready } = useTargetRoles()
  const asked = computed(() => ({ ...toValue(filters), roles: roles.value }))
  const jobs = useQuery({
    queryKey: computed(() => jobKeys.list(asked.value)),
    queryFn: ({ signal }) => jobsApi.listAll(asked.value, { signal }),
    enabled: computed(() => toValue(enabled) && ready.value),
    placeholderData: keepPreviousData,
  })
  useSimilarityFill(asked, jobs, enabled)
  return jobs
}

export function useJobQuery(id: MaybeRefOrGetter<string>) {
  const { roles, ready } = useTargetRoles()
  return useQuery({
    queryKey: computed(() => jobKeys.detail(toValue(id))),
    queryFn: () => jobsApi.get(toValue(id), roles.value),
    enabled: computed(() => Boolean(toValue(id)) && ready.value),
    refetchInterval: query => pollWhileMissing(query, query.state.data, roles.value.length > 0),
  })
}

/**
 * Asks Claude to read an imported job's ad when the person saves it, so its requirements are the analysis's
 * by the time they look at it again; the rules read it on import.
 */
export function analyzeImported(job: Pick<Job, 'id' | 'source' | 'requirements_from'>) {
  if (job.source === 'import' && job.requirements_from === 'rules') cvApi.analyze(job.id).catch(() => {})
}

/** Reading an ad, and saving the job the person checked; a saved job joins the lists. */
export function useAddJob() {
  const client = useQueryClient()
  return {
    read: useMutation({ mutationFn: jobsApi.read, onError: () => {} }),
    create: useMutation({
      mutationFn: jobsApi.create,
      onError: () => {},
      onSuccess: (job: Job) => {
        cvApi.analyze(job.id).catch(() => {})
        client.setQueryData(jobKeys.detail(job.id), job)
        return client.invalidateQueries({ queryKey: ['jobs', 'list'] })
      },
    }),
  }
}
