import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import type { Round } from '@/features/applications/api/applications.schema'
import { cvApi } from '../api/cvApi'
import type { InterviewPrep, InterviewPrepEdit, Story, StoryBank, StoryEdit } from '../api/cv.schema'

type Language = 'en' | 'ro'

export const interviewKeys = {
  all: ['cv', 'interview-prep'] as const,
  prep: (jobId: string, language: Language, round: Round) => ['cv', 'interview-prep', jobId, language, round] as const,
  stories: (language: Language) => ['cv', 'stories', language] as const,
}

/** How often a prep or a story bank being written is asked for again. */
export const INTERVIEW_POLL_MS = 2000

/** The job's prep for a round in a language, followed while it is being written; off while the round is not known. */
export function useInterviewPrepQuery(jobId: MaybeRefOrGetter<string>, language: MaybeRefOrGetter<Language>, round: MaybeRefOrGetter<Round | null>) {
  return useQuery({
    queryKey: computed(() => interviewKeys.prep(toValue(jobId), toValue(language), toValue(round) ?? 'other')),
    queryFn: () => cvApi.interviewPrep(toValue(jobId), toValue(language), toValue(round) ?? 'other'),
    enabled: computed(() => Boolean(toValue(jobId) && toValue(round))),
    refetchInterval: current => (current.state.data?.status === 'writing' ? INTERVIEW_POLL_MS : false),
  })
}

/**
 * Writing and saving put the service's answer in the cache under its own job, language and round, so a tab switched
 * while the request runs keeps its own prep; refusing a sentence reads again the prep it was asked on.
 */
export function useInterviewPrepMutations(jobId: MaybeRefOrGetter<string>, language: MaybeRefOrGetter<Language>, round: MaybeRefOrGetter<Round | null>) {
  const client = useQueryClient()
  const key = () => interviewKeys.prep(toValue(jobId), toValue(language), toValue(round) ?? 'other')
  const keep = (prep: InterviewPrep) => client.setQueryData(interviewKeys.prep(prep.job_id, prep.language, prep.round), prep)
  const write = useMutation({
    mutationFn: () => cvApi.writeInterviewPrep(toValue(jobId), toValue(language), toValue(round) ?? 'other'),
    onSuccess: (prep) => {
      keep(prep)
      void client.invalidateQueries({ queryKey: interviewKeys.stories(prep.language) })
    },
  })
  const save = useMutation({
    mutationFn: ({ id, edit }: { id: string, edit: InterviewPrepEdit }) => cvApi.editInterviewPrep(id, edit),
    onSuccess: keep,
  })
  const refuse = useMutation({
    mutationFn: ({ text, prepId }: { text: string, prepId: string }) => cvApi.refuseClaim(text, prepId),
    onMutate: () => ({ asked: key() }),
    onSuccess: (_, __, context) => client.invalidateQueries({ queryKey: context.asked }),
  })
  return { write, save, refuse }
}

/** The person's story bank in a language, followed while it is being written. */
export function useStoryBankQuery(language: MaybeRefOrGetter<Language>) {
  return useQuery({
    queryKey: computed(() => interviewKeys.stories(toValue(language))),
    queryFn: () => cvApi.stories(toValue(language)),
    refetchInterval: current => (current.state.data?.status === 'writing' ? INTERVIEW_POLL_MS : false),
  })
}

/** Writing the bank again, editing a story and removing one; each keeps the cached bank in step. */
export function useStoryBankMutations(language: MaybeRefOrGetter<Language>) {
  const client = useQueryClient()
  const key = () => interviewKeys.stories(toValue(language))
  const change = (update: (stories: Story[]) => Story[]) =>
    client.setQueryData<StoryBank>(key(), bank => (bank ? { ...bank, stories: update(bank.stories) } : bank))
  const write = useMutation({
    mutationFn: () => cvApi.writeStories(toValue(language)),
    onSuccess: bank => client.setQueryData(key(), bank),
  })
  const edit = useMutation({
    mutationFn: ({ id, story }: { id: string, story: StoryEdit }) => cvApi.editStory(id, story),
    onSuccess: saved => change(stories => stories.map(story => (story.id === saved.id ? saved : story))),
  })
  const remove = useMutation({
    mutationFn: (id: string) => cvApi.deleteStory(id),
    onSuccess: (_, id) => change(stories => stories.filter(story => story.id !== id)),
  })
  return { write, edit, remove }
}
