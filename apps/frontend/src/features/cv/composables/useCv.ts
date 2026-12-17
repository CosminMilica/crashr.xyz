import { computed, onScopeDispose, ref, toValue, watch, type MaybeRefOrGetter } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { useLocalStorage } from '@vueuse/core'
import { cvApi } from '../api/cvApi'
import { CV_TEMPLATES, isReady, type Cv, type CvTemplate, type TailoredEdit } from '../api/cv.schema'

export const cvKeys = {
  questions: (jobId: string) => ['cv', 'questions', jobId] as const,
  summaries: ['cv', 'summaries'] as const,
  forJob: (jobId: string) => ['cv', 'job', jobId] as const,
  one: (id: string) => ['cv', 'one', id] as const,
  profileEntries: (id: string) => ['cv', 'profile-entries', id] as const,
  probe: (jobId: string) => ['cv', 'probe', jobId] as const,
  letter: (cvId: string) => ['cv', 'letter', cvId] as const,
  profileProbe: ['cv', 'probe', 'profile'] as const,
}

/** How often a letter being written is asked for again. */
export const LETTER_POLL_MS = 2000

/** The CV's cover letter and messages, followed while they are being written. */
export function useLetterQuery(cvId: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: computed(() => cvKeys.letter(toValue(cvId))),
    queryFn: () => cvApi.letter(toValue(cvId)),
    enabled: computed(() => Boolean(toValue(cvId))),
    refetchInterval: current => (current.state.data?.status === 'writing' ? LETTER_POLL_MS : false),
  })
}

/** The template the person last chose, kept in the browser; one the app no longer has is classic. */
export function useCvTemplate() {
  const stored = useLocalStorage<string>('hoply.cv.template', 'classic')
  return computed<CvTemplate>({
    get: () => (Object.hasOwn(CV_TEMPLATES, stored.value) ? stored.value as CvTemplate : 'classic'),
    set: (value) => { stored.value = value },
  })
}

/** Keeps the person's own wording of a job's CV, and puts the saved CV in the job's list so the page shows it. */
export function useEditTailored(jobId: MaybeRefOrGetter<string>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({ cvId, edit }: { cvId: string, edit: TailoredEdit }) => cvApi.editTailored(cvId, edit),
    onSuccess: (saved: Cv) => {
      client.setQueryData(cvKeys.forJob(toValue(jobId)), (items: Cv[] | undefined) => items?.map(item => (item.id === saved.id ? saved : item)))
      client.setQueryData(cvKeys.one(saved.id), saved)
    },
  })
}

/** The current profile's roles, projects and education, for the editor to add to the CV. */
export function useProfileEntries(cvId: MaybeRefOrGetter<string | undefined>) {
  return useQuery({
    queryKey: computed(() => cvKeys.profileEntries(toValue(cvId) ?? '')),
    queryFn: () => cvApi.profileEntries(toValue(cvId)!),
    enabled: computed(() => Boolean(toValue(cvId))),
    meta: { suppressToast: true },
  })
}

/** Asks for the CV's cover letter and messages, addressed to the recruiter when named. */
export function useWriteLetter(cvId: MaybeRefOrGetter<string>) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (recruiter: string) => cvApi.writeLetter(toValue(cvId), recruiter),
    onSuccess: letter => client.setQueryData(cvKeys.letter(toValue(cvId)), letter),
  })
}

/** How often questions still being asked for are asked for again. */
export const PROBE_POLL_MS = 2000

/** Claude's questions for the job, followed while they are being asked for. */
export function useCvProbeQuery(jobId: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: computed(() => cvKeys.probe(toValue(jobId))),
    queryFn: () => cvApi.probe(toValue(jobId)),
    enabled: computed(() => Boolean(toValue(jobId))),
    staleTime: Infinity,
    refetchOnMount: 'always',
    refetchInterval: current => (current.state.data?.status === 'pending' ? PROBE_POLL_MS : false),
  })
}

/**
 * The questions that make every CV stronger, followed while they are being asked for; a failure stays quiet. Not
 * asked for while `enabled` is false: a profile that says too little gets none.
 */
export function useProfileProbeQuery(enabled: MaybeRefOrGetter<boolean> = true) {
  return useQuery({
    queryKey: cvKeys.profileProbe,
    queryFn: () => cvApi.profileProbe(),
    enabled: computed(() => toValue(enabled)),
    staleTime: Infinity,
    refetchOnMount: 'always',
    retry: false,
    meta: { suppressToast: true },
    refetchInterval: current => (current.state.data?.status === 'pending' ? PROBE_POLL_MS : false),
  })
}

/** How often a CV being written is asked for again at first. */
export const CV_POLL_MS = 1000
/** How long a CV is asked for every second; after that, less and less often. */
export const CV_POLL_FAST_MS = 20_000
/** The longest wait between two asks. */
export const CV_POLL_MAX_MS = 10_000
/** How long a CV is waited for before the page says it could not be written. */
export const CV_POLL_LIMIT_MS = 180_000

/** The wait before asking again, `elapsed` ms after the CV was asked for: every second, then up to every ten. */
export function cvPollDelay(elapsed: number): number {
  if (elapsed < CV_POLL_FAST_MS) return CV_POLL_MS
  return Math.min(CV_POLL_MAX_MS, Math.round(CV_POLL_MS * (1 + (elapsed - CV_POLL_FAST_MS) / 10_000)))
}

/** Asked once per visit to Prepare your CV: the answers in progress keep the questions they had. */
export function useCvQuestionsQuery(jobId: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: computed(() => cvKeys.questions(toValue(jobId))),
    queryFn: () => cvApi.questions(toValue(jobId)),
    enabled: computed(() => Boolean(toValue(jobId))),
    staleTime: Infinity,
    refetchOnMount: 'always',
  })
}

/** The newest CV for a job that is ready to show. */
export function useLatestCvQuery(jobId: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: computed(() => cvKeys.forJob(toValue(jobId))),
    queryFn: () => cvApi.forJob(toValue(jobId)),
    enabled: computed(() => Boolean(toValue(jobId))),
    select: (items: Cv[]) => items.find(isReady) ?? null,
  })
}

const finished = (cv: Cv | undefined) => cv?.status === 'ready' || cv?.status === 'failed'

/**
 * One CV, asked for again until it is ready or failed, less often after the first seconds. Once it is ready, the
 * job's list of CVs holds it, so the CV page shows it at once. After CV_POLL_LIMIT_MS without an end, `timedOut`
 * turns true and it is no longer asked for.
 */
export function useCvProgress(id: MaybeRefOrGetter<string | null>) {
  const client = useQueryClient()
  const timedOut = ref(false)
  let startedAt = Date.now()
  let timer: ReturnType<typeof setTimeout> | undefined
  const query = useQuery({
    queryKey: computed(() => cvKeys.one(toValue(id) ?? '')),
    queryFn: () => cvApi.get(toValue(id)!),
    enabled: computed(() => Boolean(toValue(id)) && !timedOut.value),
    refetchInterval: current => (finished(current.state.data) ? false : cvPollDelay(Date.now() - startedAt)),
  })
  watch(() => toValue(id), (value) => {
    clearTimeout(timer)
    timedOut.value = false
    startedAt = Date.now()
    if (!value) return
    timer = setTimeout(() => {
      if (!finished(query.data.value)) timedOut.value = true
    }, CV_POLL_LIMIT_MS)
  }, { immediate: true })
  onScopeDispose(() => clearTimeout(timer))
  watch(() => query.data.value, (cv) => {
    if (!cv || !finished(cv)) return
    void client.invalidateQueries({ queryKey: cvKeys.summaries })
    if (cv.status === 'ready') client.setQueryData<Cv[]>(cvKeys.forJob(cv.job_id), current => [cv, ...(current ?? []).filter(item => item.id !== cv.id)])
  })
  return Object.assign(query, { timedOut })
}

export function useGenerateCv() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: cvApi.generate,
    // Prepare your CV says why next to the button.
    onError: () => {},
    // The service answers with the CV already being written for the job, when there is one: the page follows it.
    onSuccess: (cv) => {
      client.setQueryData(cvKeys.one(cv.id), cv)
      client.setQueryData<Cv[]>(cvKeys.forJob(cv.job_id), current => [cv, ...(current ?? []).filter(item => item.id !== cv.id)])
      void client.invalidateQueries({ queryKey: cvKeys.summaries })
    },
  })
}
