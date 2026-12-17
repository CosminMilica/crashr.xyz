import { computed } from 'vue'
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/vue-query'
import { createKeyedSerial } from '@/features/common/serial'
import { applicationsApi, type Seen, type StatusDetails } from '../api/applicationsApi'
import { atLeast, type Application, type ApplicationStatus, type FitOverride, type FollowUp, type FollowUpInput, type Interview, type InterviewInput } from '../api/applications.schema'

export const applicationKeys = {
  list: ['applications', 'list'] as const,
  skips: ['applications', 'skips'] as const,
  fitOverrides: ['applications', 'fit-overrides'] as const,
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

export function useFitOverridesQuery() {
  return useQuery({ queryKey: applicationKeys.fitOverrides, queryFn: applicationsApi.fitOverrides })
}

/** The ids of the jobs the person kept although their fit was under the bar. */
export function useKeptJobs() {
  const query = useFitOverridesQuery()
  return computed(() => new Set((query.data.value ?? []).map(item => item.job_id)))
}

/** A new application, before the service answers. */
function blank(jobId: string, status: ApplicationStatus, now: string): Application {
  return {
    job_id: jobId, status, saved_at: null, cv_ready_at: null, applied_at: null, contacted_at: null, interview_at: null, offer_at: null,
    closed_at: null, created_at: now, updated_at: now, outcome: null, contact_channel: null, contact_note: null, note: null, interviews: [],
    follow_ups: [], remind_on: null, score: null, score_version: null, fit: null,
  }
}

/** An application after a status change, by the service's rules, for the cache until the service answers. */
function changed(current: Application | undefined, jobId: string, status: ApplicationStatus, details: StatusDetails = {}): Application {
  const now = new Date().toISOString()
  const next: Application = current ? { ...current } : blank(jobId, status, now)
  next.status = status === 'cv_ready' && current && atLeast(current.status, 'applied') ? current.status : status
  const key = `${status}_at` as const
  if (!current) next[key] = details.at ?? now
  else if (current.status !== status) next[key] = details.at ?? (status === 'closed' ? null : current[key]) ?? now
  next.outcome = next.status === 'closed' ? details.outcome ?? current?.outcome ?? null : null
  if (next.status === 'closed') next.remind_on = null
  if (status === 'contacted') {
    next.contact_channel = details.channel ?? null
    next.contact_note = details.contact_note?.trim() || null
  }
  next.updated_at = now
  return next
}

/** The application with an interview added or changed: a first interview moves it on to `interview`. */
function withInterview(current: Application, interview: Interview): Application {
  const interviews = [...current.interviews.filter(item => item.id !== interview.id), interview]
    .sort((a, b) => a.starts_at.localeCompare(b.starts_at) || a.id.localeCompare(b.id))
  const moves = !atLeast(current.status, 'interview')
  return { ...current, interviews, ...(moves ? { status: 'interview' as const, interview_at: current.interview_at ?? new Date().toISOString() } : {}) }
}

/** The application with a follow-up recorded: it is kept in order and the reminder day goes. */
function withFollowUp(current: Application, followUp: FollowUp): Application {
  const follow_ups = [...current.follow_ups, followUp].sort((a, b) => a.sent_at.localeCompare(b.sent_at) || a.id.localeCompare(b.id))
  return { ...current, follow_ups, remind_on: null }
}

// The changes to one job's application, and to its skip, reach the service in the order they were made: an undo
// never overtakes the save it takes back.
const perJob = createKeyedSerial()
const inOrder = <V, R>(lane: string, jobOf: (variables: V) => string, work: (variables: V) => Promise<R>) =>
  (variables: V): Promise<R> => perJob(`${lane}-${jobOf(variables)}`, () => work(variables))

/** A status change; a save carries the match score and the fit the person saw. */
export interface StatusChange { jobId: string, status: ApplicationStatus, seen?: Seen, details?: StatusDetails }

const byJob = (item: { job_id: string }) => item.job_id

/** The list with one job's item as it was before a change: back in its place, or gone when it was not there. */
function restoreItem<T>(current: T[], previous: T[], idOf: (item: T) => string, id: string): T[] {
  const rest = current.filter(item => idOf(item) !== id)
  const at = previous.findIndex(item => idOf(item) === id)
  return at < 0 ? rest : [...rest.slice(0, at), previous[at]!, ...rest.slice(at)]
}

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
  // A failed change puts back only what it changed: another change on its way keeps its own.
  function rollback<T, V>(key: readonly unknown[], restore: (current: T, previous: T, variables: V) => T) {
    return (_error: unknown, variables: V, context: { previous?: T } | undefined) => {
      const previous = context?.previous
      if (previous !== undefined) client.setQueryData<T>(key, current => (current === undefined ? previous : restore(current, previous, variables)))
    }
  }
  // Asking for the list while other changes are on their way would bring back cards they already moved on.
  const settle = (key: readonly unknown[]) => () =>
    count(key, -1) === 0 ? client.invalidateQueries({ queryKey: key }) : undefined

  // A save carries the match score and the fit the person saw, kept with the application for the score's calibration.
  const setStatus = useMutation<Application, Error, StatusChange, { previous?: Application[] }>({
    mutationFn: inOrder('application', ({ jobId }: StatusChange) => jobId,
      ({ jobId, status, seen, details }: StatusChange) => applicationsApi.setStatus(jobId, status, seen, details)),
    onMutate: ({ jobId, status, details }) => optimistic<Application[]>(applicationKeys.list, list => [
      changed(list.find(item => item.job_id === jobId), jobId, status, details),
      ...list.filter(item => item.job_id !== jobId),
    ])(),
    onError: rollback<Application[], StatusChange>(applicationKeys.list, (current, previous, { jobId }) => restoreItem(current, previous, byJob, jobId)),
    onSettled: settle(applicationKeys.list),
  })
  const remove = useMutation<void, Error, string, { previous?: Application[] }>({
    mutationFn: inOrder('application', (jobId: string) => jobId, (jobId: string) => applicationsApi.remove(jobId)),
    onMutate: jobId => optimistic<Application[]>(applicationKeys.list, list => list.filter(item => item.job_id !== jobId))(),
    onError: rollback<Application[], string>(applicationKeys.list, (current, previous, jobId) => restoreItem(current, previous, byJob, jobId)),
    onSettled: settle(applicationKeys.list),
  })
  const skip = useMutation<void, Error, { jobId: string, seen?: Seen }, { previous?: string[] }>({
    mutationFn: inOrder('skip', ({ jobId }: { jobId: string }) => jobId, ({ jobId, seen }: { jobId: string, seen?: Seen }) => applicationsApi.skip(jobId, seen)),
    onMutate: ({ jobId }) => optimistic<string[]>(applicationKeys.skips, ids => [...ids.filter(id => id !== jobId), jobId])(),
    onError: rollback<string[], { jobId: string }>(applicationKeys.skips, (current, previous, { jobId }) => restoreItem(current, previous, String, jobId)),
    onSettled: settle(applicationKeys.skips),
  })
  const unskip = useMutation<void, Error, string, { previous?: string[] }>({
    mutationFn: inOrder('skip', (jobId: string) => jobId, (jobId: string) => applicationsApi.unskip(jobId)),
    onMutate: jobId => optimistic<string[]>(applicationKeys.skips, ids => ids.filter(id => id !== jobId))(),
    onError: rollback<string[], string>(applicationKeys.skips, (current, previous, jobId) => restoreItem(current, previous, String, jobId)),
    onSettled: settle(applicationKeys.skips),
  })
  const keep = useMutation<FitOverride, Error, { jobId: string, fit: number }, { previous?: FitOverride[] }>({
    mutationFn: inOrder('keep', ({ jobId }: { jobId: string }) => jobId, ({ jobId, fit }: { jobId: string, fit: number }) => applicationsApi.keep(jobId, fit)),
    onMutate: ({ jobId, fit }) => optimistic<FitOverride[]>(applicationKeys.fitOverrides, list => [
      { job_id: jobId, fit, score_version: 0, kept_at: new Date().toISOString() },
      ...list.filter(item => item.job_id !== jobId),
    ])(),
    onError: rollback<FitOverride[], { jobId: string }>(applicationKeys.fitOverrides, (current, previous, { jobId }) => restoreItem(current, previous, byJob, jobId)),
    onSettled: settle(applicationKeys.fitOverrides),
  })
  const unkeep = useMutation<void, Error, string, { previous?: FitOverride[] }>({
    mutationFn: inOrder('keep', (jobId: string) => jobId, (jobId: string) => applicationsApi.unkeep(jobId)),
    onMutate: jobId => optimistic<FitOverride[]>(applicationKeys.fitOverrides, list => list.filter(item => item.job_id !== jobId))(),
    onError: rollback<FitOverride[], string>(applicationKeys.fitOverrides, (current, previous, jobId) => restoreItem(current, previous, byJob, jobId)),
    onSettled: settle(applicationKeys.fitOverrides),
  })
  const clearSkips = useMutation({
    mutationFn: () => applicationsApi.clearSkips(),
    onMutate: () => optimistic<string[]>(applicationKeys.skips, () => [])(),
    onError: rollback<string[], void>(applicationKeys.skips, (current, previous) => [...new Set([...previous, ...current])]),
    onSettled: settle(applicationKeys.skips),
  })

  /** Puts the service's answer for one application in the cache, in place. */
  const replace = (jobId: string, change: (current: Application) => Application) =>
    client.setQueryData<Application[]>(applicationKeys.list, list => list?.map(item => (item.job_id === jobId ? change(item) : item)))
  const listChange = <V, R>(lane: string, jobOf: (variables: V) => string, work: (variables: V) => Promise<R>, apply: (result: R, variables: V) => void) =>
    useMutation<R, Error, V>({
      mutationFn: inOrder(lane, jobOf, work),
      onMutate: () => { count(applicationKeys.list, 1) },
      onSuccess: apply,
      onSettled: settle(applicationKeys.list),
    })

  const saveNote = listChange('application', ({ jobId }: { jobId: string, note: string }) => jobId,
    ({ jobId, note }) => applicationsApi.saveNote(jobId, note),
    (answer, { jobId }) => replace(jobId, () => answer))
  const addInterview = listChange('application', ({ jobId }: { jobId: string, input: InterviewInput }) => jobId,
    ({ jobId, input }) => applicationsApi.addInterview(jobId, input),
    (interview, { jobId }) => replace(jobId, current => withInterview(current, interview)))
  const updateInterview = listChange('application', ({ jobId }: { jobId: string, id: string, input: InterviewInput }) => jobId,
    ({ jobId, id, input }) => applicationsApi.updateInterview(jobId, id, input),
    (interview, { jobId }) => replace(jobId, current => withInterview(current, interview)))
  const removeInterview = listChange('application', ({ jobId }: { jobId: string, id: string }) => jobId,
    ({ jobId, id }) => applicationsApi.removeInterview(jobId, id),
    (_answer, { jobId, id }) => replace(jobId, current => ({ ...current, interviews: current.interviews.filter(item => item.id !== id) })))

  const addFollowUp = listChange('application', ({ jobId }: { jobId: string, input: FollowUpInput }) => jobId,
    ({ jobId, input }) => applicationsApi.addFollowUp(jobId, input),
    (followUp, { jobId }) => replace(jobId, current => withFollowUp(current, followUp)))
  const removeFollowUp = listChange('application', ({ jobId }: { jobId: string, id: string }) => jobId,
    ({ jobId, id }) => applicationsApi.removeFollowUp(jobId, id),
    (_answer, { jobId, id }) => replace(jobId, current => ({ ...current, follow_ups: current.follow_ups.filter(item => item.id !== id) })))
  const remind = listChange('application', ({ jobId }: { jobId: string, on: string | null }) => jobId,
    ({ jobId, on }) => applicationsApi.remind(jobId, on),
    (answer, { jobId }) => replace(jobId, () => answer))

  return {
    setStatus, saveNote, addInterview, updateInterview, removeInterview, addFollowUp, removeFollowUp, remind, remove, skip, unskip, clearSkips, keep, unkeep,
  }
}
