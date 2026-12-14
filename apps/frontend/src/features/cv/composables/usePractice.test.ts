import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import type { Round } from '@/features/applications/api/applications.schema'
import { server } from '@/shared/mocks/node'
import { settle, useServices } from '@/test/crashr'
import { seedId } from '@/test/jobs-seed'
import { PRACTICE_POLL_MS, usePractice } from './usePractice'

const JOB = seedId(3)
const reads: string[] = []
const listen = ({ request }: { request: Request }) => {
  const url = new URL(request.url)
  if (url.pathname.endsWith('/messages')) reads.push(url.searchParams.get('after') ?? '')
}

afterEach(() => {
  reads.splice(0)
  server.events.removeListener('request:start', listen)
})

async function setup(options: Parameters<typeof useServices>[1] = {}) {
  const services = useServices(undefined, options)
  services.cvs.writeInterviewPrep(JOB, { language: 'en', round: 'technical' })
  server.events.on('request:start', listen)
  const round = ref<Round>('technical')
  let practice!: ReturnType<typeof usePractice>
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  mount(defineComponent({
    setup() {
      practice = usePractice(JOB, 'en', round)
      return () => h('div')
    },
  }), { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
  await settle()
  return { practice, round, queryClient, cvs: services.cvs }
}

describe('usePractice', () => {
  it('has no surface before a session, then reads only the messages it has not applied', async () => {
    const { practice, queryClient } = await setup({ practiceThinking: 1 })
    expect(practice.status.value).toBe('none')
    expect(practice.processor.value).toBeNull()
    await practice.start.mutateAsync()
    await settle()
    const surface = practice.processor.value!
    expect(practice.status.value).toBe('asking')
    expect(surface.state.surfaceId).toBe(`practice-${practice.sessionId.value}`)
    const first = surface.state.lastSeq
    surface.write('/answer', 'I rebuilt the pipeline.')
    const submit = surface.state.components.submit!
    await practice.act.mutateAsync(surface.action('submit', submit.component === 'Button' ? submit.action : { event: { name: '' } })!)
    await settle()
    expect(practice.status.value).toBe('thinking')
    expect(surface.state.components.status).toMatchObject({ component: 'PracticeStatus', state: 'thinking' })
    await queryClient.invalidateQueries({ queryKey: ['cv', 'practice-messages'] })
    await settle()
    expect(practice.status.value).toBe('feedback')
    expect(surface.state.components.feedback).toMatchObject({ component: 'AnswerFeedback' })
    expect(reads[0]).toBe('0')
    expect(reads.slice(1).every(after => Number(after) >= first)).toBe(true)
    expect(PRACTICE_POLL_MS).toBe(1500)
  })

  it('draws the session again when the page is opened again while its messages are cached', async () => {
    const { practice, queryClient } = await setup()
    await practice.start.mutateAsync()
    await settle()
    queryClient.setDefaultOptions({ queries: { retry: false, staleTime: 30_000 } })
    let again!: ReturnType<typeof usePractice>
    mount(defineComponent({
      setup() {
        again = usePractice(JOB, 'en', 'technical')
        return () => h('div')
      },
    }), { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
    await settle()
    expect(again.processor.value!.state.surfaceId).toBe(`practice-${practice.sessionId.value}`)
    expect(again.processor.value!.state.components.question).toMatchObject({ component: 'PracticeQuestion' })
  })

  it('follows the round it is given', async () => {
    const { practice, round, cvs } = await setup()
    await practice.start.mutateAsync()
    round.value = 'hr'
    await settle()
    expect(practice.status.value).toBe('none')
    expect(practice.processor.value).toBeNull()
    expect(cvs.practices).toHaveLength(1)
  })
})
