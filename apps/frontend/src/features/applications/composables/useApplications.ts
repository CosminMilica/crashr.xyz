import { computed } from 'vue'
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/vue-query'
import { createKeyedSerial } from '@/features/common/serial'
import { applicationsApi } from '../api/applicationsApi'
import type { Application, ApplicationStatus } from '../api/applications.schema'

export const applicationKeys = {
  list: ['applications', 'list'] as const,
  skips: ['applications', 'skips'] as const,
}

export function useApplicationsQuery() {
  return useQuery({ queryKey: applicationKeys.list, queryFn: applicationsApi.list })
}

/** The status of each tracked job, by job id. */
export function useApplicationStatuses() {
  const query = useApplicationsQuery()
  const statuses = computed(() => new Map((query.data.value ?? []).map(item => [item.job_id, item.status])))
  return { query, statuses }
}

export function useSkipsQuery() {
  return useQuery({ queryKey: applicationKeys.skips, queryFn: applicationsApi.skips })
}

/** An application after a status change, by the service's rules, for the cache until the service answers. */
function changed(current: Application | undefined, jobId: string, status: ApplicationStatus): Application {
  const now = new Date().toISOString()
  const next: Application = current
    ? { ...current }
    : { job_id: jobId, status, saved_at: null, cv_ready_at: null, applied_at: null, created_at: now, updated_at: now, score: null, score_version: null }
  next.status = status === 'cv_ready' && current?.status === 'applied' ? 'applied' : status
  next[`${status}_at`] = now
  next.updated_at = now
  return next
}

// The changes to one job's application, and to its skip, reach the service in the order they were made: an undo
// never overtakes the save it takes back.
const perJob = createKeyedSerial()
const inOrder = <V, R>(lane: string, jobOf: (variables: V) => string, work: (variables: V) => Promise<R>) =>
  (variables: V): Promise<R> => perJob(`${lane}-${jobOf(variables)}`, () => work(variables))
/** How many changes to each list are on their way, per query client. */
const inFlight = new WeakMap<QueryClient, Map<string, number>>()

/**
 * The applications' and skips' mutations. They change the cache first, so the deck moves on at
 * once, and put it back when the service refuses. A list is asked for again once its last change settles.
 */
export function useApplicationMutations() {
  const client = useQueryClient()

  const counts = inFlight.get(client) ?? new Map<string, number>()
  inFlight.set(client, counts)
  const count = (key: readonly unknown[], step: number) => {
    const next = (counts.get(key.join('/')) ?? 0) + step
    counts.set(key.join('/'), next)
    return next
  }

  function optimistic<T>(key: readonly unknown[], change: (current: T) => T) {
    return async () => {
      count(key, 1)
      await client.cancelQueries({ queryKey: key })
      const previous = client.getQueryData<T>(key)
      if (previous !== undefined) client.setQueryData<T>(key, change(previous))
      return { previous }
    }
  }
  function rollback<T>(key: readonly unknown[]) {
    return (_error: unknown, _variables: unknown, context: { previous?: T } | undefined) => {
      if (context?.previous !== undefined) client.setQueryData(key, context.previous)
    }
  }
  // Asking for the list while other changes are on their way would bring back cards they already moved on.
  const settle = (key: readonly unknown[]) => () =>
    count(key, -1) === 0 ? client.invalidateQueries({ queryKey: key }) : undefined

  // A save carries the match score the person saw (score), kept with the application for the score's calibration.
  const setStatus = useMutation<Application, Error, { jobId: string, status: ApplicationStatus, score?: number }, { previous?: Application[] }>({
    mutationFn: inOrder('application', ({ jobId }: { jobId: string }) => jobId,
      ({ jobId, status, score }: { jobId: string, status: ApplicationStatus, score?: number }) => applicationsApi.setStatus(jobId, status, score)),
    onMutate: ({ jobId, status }) => optimistic<Application[]>(applicationKeys.list, list => [
      changed(list.find(item => item.job_id === jobId), jobId, status),
      ...list.filter(item => item.job_id !== jobId),
    ])(),
    onError: rollback<Application[]>(applicationKeys.list),
    onSettled: settle(applicationKeys.list),
  })
  const remove = useMutation<void, Error, string, { previous?: Application[] }>({
    mutationFn: inOrder('application', (jobId: string) => jobId, (jobId: string) => applicationsApi.remove(jobId)),
    onMutate: jobId => optimistic<Application[]>(applicationKeys.list, list => list.filter(item => item.job_id !== jobId))(),
    onError: rollback<Application[]>(applicationKeys.list),
    onSettled: settle(applicationKeys.list),
  })
  const skip = useMutation<void, Error, { jobId: string, score?: number }, { previous?: string[] }>({
    mutationFn: inOrder('skip', ({ jobId }: { jobId: string }) => jobId, ({ jobId, score }: { jobId: string, score?: number }) => applicationsApi.skip(jobId, score)),
    onMutate: ({ jobId }) => optimistic<string[]>(applicationKeys.skips, ids => [...ids.filter(id => id !== jobId), jobId])(),
    onError: rollback<string[]>(applicationKeys.skips),
    onSettled: settle(applicationKeys.skips),
  })
  const unskip = useMutation<void, Error, string, { previous?: string[] }>({
    mutationFn: inOrder('skip', (jobId: string) => jobId, (jobId: string) => applicationsApi.unskip(jobId)),
    onMutate: jobId => optimistic<string[]>(applicationKeys.skips, ids => ids.filter(id => id !== jobId))(),
    onError: rollback<string[]>(applicationKeys.skips),
    onSettled: settle(applicationKeys.skips),
  })
  const clearSkips = useMutation({
    mutationFn: () => applicationsApi.clearSkips(),
    onMutate: () => optimistic<string[]>(applicationKeys.skips, () => [])(),
    onError: rollback<string[]>(applicationKeys.skips),
    onSettled: settle(applicationKeys.skips),
  })

  return { setStatus, remove, skip, unskip, clearSkips }
}
