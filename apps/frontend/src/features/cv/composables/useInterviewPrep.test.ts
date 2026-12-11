import { describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import type { Round } from '@/features/applications/api/applications.schema'
import { settle, useServices } from '@/test/crashr'
import { seedId } from '@/test/jobs-seed'
import { interviewKeys, useInterviewPrepMutations } from './useInterviewPrep'

const JOB = seedId(3)

describe('useInterviewPrepMutations', () => {
  it('keeps a saved prep under its own round when another round is on screen by the time it is saved', async () => {
    const { cvs } = useServices()
    cvs.writeInterviewPrep(JOB, { language: 'en', round: 'technical' })
    const round = ref<Round>('technical')
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
    let mutations!: ReturnType<typeof useInterviewPrepMutations>
    mount(defineComponent({
      setup() {
        mutations = useInterviewPrepMutations(JOB, 'en', round)
        return () => h('div')
      },
    }), { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
    await settle()
    round.value = 'hr'
    const saved = await mutations.save.mutateAsync({ id: cvs.preps.get(`${JOB}:en:technical`)!.prep.id!, edit: { questions: [], ask: [], pitch: [] } })
    expect(saved.round).toBe('technical')
    expect(queryClient.getQueryData(interviewKeys.prep(JOB, 'en', 'technical'))).toEqual(saved)
    expect(queryClient.getQueryData(interviewKeys.prep(JOB, 'en', 'hr'))).toBeUndefined()
  })
})
