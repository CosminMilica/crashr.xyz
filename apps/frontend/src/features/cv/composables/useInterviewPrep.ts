import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { cvApi } from '../api/cvApi'
import type { InterviewPrep, InterviewPrepEdit } from '../api/cv.schema'

type Language = 'en' | 'ro'

export const interviewKeys = {
  prep: (jobId: string, language: Language) => ['cv', 'interview-prep', jobId, language] as const,
}

/** How often a prep being written is asked for again. */
export const INTERVIEW_POLL_MS = 2000

/** The job's interview prep in a language, followed while it is being written. */
export function useInterviewPrepQuery(jobId: MaybeRefOrGetter<string>, language: MaybeRefOrGetter<Language>) {
  return useQuery({
    queryKey: computed(() => interviewKeys.prep(toValue(jobId), toValue(language))),
    queryFn: () => cvApi.interviewPrep(toValue(jobId), toValue(language)),
    enabled: computed(() => Boolean(toValue(jobId))),
    refetchInterval: current => (current.state.data?.status === 'writing' ? INTERVIEW_POLL_MS : false),
  })
}

/** Writing, and saving the person's edits, both put the service's answer in the cache. */
export function useInterviewPrepMutations(jobId: MaybeRefOrGetter<string>, language: MaybeRefOrGetter<Language>) {
  const client = useQueryClient()
  const keep = (prep: InterviewPrep) => client.setQueryData(interviewKeys.prep(toValue(jobId), toValue(language)), prep)
  const write = useMutation({
    mutationFn: () => cvApi.writeInterviewPrep(toValue(jobId), toValue(language)),
    onSuccess: keep,
  })
  const save = useMutation({
    mutationFn: ({ id, edit }: { id: string, edit: InterviewPrepEdit }) => cvApi.editInterviewPrep(id, edit),
    onSuccess: keep,
  })
  return { write, save }
}
