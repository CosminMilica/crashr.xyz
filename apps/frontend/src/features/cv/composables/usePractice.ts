import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import type { Round } from '@/features/applications/api/applications.schema'
import { practiceLabels } from '@/features/a2ui/catalog/practice'
import { createProcessor, type Processor } from '@/features/a2ui/processor'
import type { ActionMessage } from '@/features/a2ui/protocol'
import { cvApi } from '../api/cvApi'

type Language = 'en' | 'ro'

export const practiceKeys = {
  session: (jobId: string, language: Language, round: Round) => ['cv', 'practice', jobId, language, round] as const,
  messages: (id: string) => ['cv', 'practice-messages', id] as const,
}

/** How often the messages of a session whose answer Claude is reading are asked for again. */
export const PRACTICE_POLL_MS = 1500

/**
 * The latest practice session of a job's round and its A2UI surface: each read of the messages asks only for the ones
 * after the last applied, and is repeated while the session is thinking.
 */
export function usePractice(jobId: MaybeRefOrGetter<string>, language: MaybeRefOrGetter<Language>, round: MaybeRefOrGetter<Round>) {
  const client = useQueryClient()
  const sessionKey = () => practiceKeys.session(toValue(jobId), toValue(language), toValue(round))
  const session = useQuery({
    queryKey: computed(sessionKey),
    queryFn: () => cvApi.practice(toValue(jobId), toValue(language), toValue(round)),
    enabled: computed(() => Boolean(toValue(jobId))),
  })
  const sessionId = computed(() => session.data.value?.id ?? null)

  const processors = new Map<string, Processor>()
  const processorFor = (id: string) => {
    if (!processors.has(id)) processors.set(id, createProcessor(practiceLabels))
    return processors.get(id)!
  }
  const processor = computed(() => (sessionId.value ? processorFor(sessionId.value) : null))

  const messages = useQuery({
    queryKey: computed(() => practiceKeys.messages(sessionId.value ?? '')),
    queryFn: async ({ queryKey }) => {
      const target = processorFor(queryKey[2])
      const answer = await cvApi.practiceMessages(queryKey[2], target.state.lastSeq)
      target.applyAll(answer.messages)
      return answer
    },
    enabled: computed(() => Boolean(sessionId.value)),
    // The processors live with this page: a page opened again starts empty and reads every message once more.
    refetchOnMount: 'always',
    refetchInterval: current => (current.state.data?.status === 'thinking' ? PRACTICE_POLL_MS : false),
  })
  const status = computed(() => messages.data.value?.status ?? session.data.value?.status ?? 'none')

  const start = useMutation({
    mutationFn: () => cvApi.startPractice(toValue(jobId), toValue(language), toValue(round)),
    onSuccess: created => client.setQueryData(sessionKey(), created),
  })
  const act = useMutation({
    mutationFn: (message: ActionMessage) => cvApi.practiceAction(sessionId.value!, message),
    onSettled: () => client.invalidateQueries({ queryKey: practiceKeys.messages(sessionId.value ?? '') }),
  })
  return { session, sessionId, messages, processor, status, start, act }
}
