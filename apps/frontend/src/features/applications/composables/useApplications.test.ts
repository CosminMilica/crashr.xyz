import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { delay, http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { hold, settle, track, useServices } from '@/test/crashr'
import type { Application } from '../api/applications.schema'
import { applicationKeys, useApplicationMutations, useApplicationsQuery, useSkipsQuery } from './useApplications'
import { seedId } from '@/test/jobs-seed'

function setup() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })
  let api!: ReturnType<typeof useApplicationMutations>
  mount(defineComponent({
    setup() {
      useApplicationsQuery()
      useSkipsQuery()
      api = useApplicationMutations()
      return () => h('div')
    },
  }), { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
  return { queryClient, api: () => api }
}

describe('useApplicationMutations', () => {
  it('puts the cache back when the service refuses', async () => {
    useServices()
    const { queryClient, api } = setup()
    await settle()
    server.use(
      http.put('*/api/applications/v1/applications/:id', async () => {
        await delay(30)
        return HttpResponse.json({ message: 'no' }, { status: 500 })
      }),
      http.put('*/api/applications/v1/skips/:id', async () => {
        await delay(30)
        return HttpResponse.json({ message: 'no' }, { status: 500 })
      }),
      http.delete('*/api/applications/v1/skips', () => HttpResponse.json({ message: 'no' }, { status: 500 })),
    )
    api().setStatus.mutate({ jobId: seedId(1), status: 'saved' })
    api().skip.mutate({ jobId: seedId(1) })
    await settle(1)
    expect(queryClient.getQueryData(applicationKeys.list)).toHaveLength(1)
    expect(queryClient.getQueryData(applicationKeys.skips)).toEqual([seedId(1)])
    await new Promise(resolve => setTimeout(resolve, 60))
    await settle()
    expect(queryClient.getQueryData(applicationKeys.list)).toEqual([])
    expect(queryClient.getQueryData(applicationKeys.skips)).toEqual([])
    api().clearSkips.mutate()
    await settle()
    expect(queryClient.getQueryData(applicationKeys.skips)).toEqual([])
  })

  it('puts back only the refused job, keeping another change still on its way', async () => {
    useServices()
    const { queryClient, api } = setup()
    await settle()
    let answer!: () => void
    const gate = new Promise<void>((resolve) => { answer = resolve })
    const refused = async () => {
      await gate
      return HttpResponse.json({ message: 'no' }, { status: 500 })
    }
    server.use(
      http.put(`*/api/applications/v1/applications/${seedId(1)}`, refused),
      http.put(`*/api/applications/v1/skips/${seedId(3)}`, refused),
    )
    const pending = [hold('put', `*/api/applications/v1/applications/${seedId(2)}`), hold('put', `*/api/applications/v1/skips/${seedId(4)}`)]
    api().setStatus.mutate({ jobId: seedId(1), status: 'saved' })
    api().setStatus.mutate({ jobId: seedId(2), status: 'saved' })
    api().skip.mutate({ jobId: seedId(3) })
    api().skip.mutate({ jobId: seedId(4) })
    await settle(1)
    expect(queryClient.getQueryData<Application[]>(applicationKeys.list)!.map(item => item.job_id)).toEqual([seedId(2), seedId(1)])
    expect(queryClient.getQueryData(applicationKeys.skips)).toEqual([seedId(3), seedId(4)])
    answer()
    await settle()
    expect(queryClient.getQueryData<Application[]>(applicationKeys.list)!.map(item => item.job_id)).toEqual([seedId(2)])
    expect(queryClient.getQueryData(applicationKeys.skips)).toEqual([seedId(4)])
    pending.forEach(request => request.release())
    await settle()
  })

  it('shows the new status at once, by the service’s rules', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'applied')
    const { queryClient, api } = setup()
    await settle()
    server.use(http.put('*/api/applications/v1/applications/:id', async () => {
      await delay(30)
      return HttpResponse.json({ message: 'no' }, { status: 500 })
    }))
    api().setStatus.mutate({ jobId: seedId(1), status: 'cv_ready' })
    api().setStatus.mutate({ jobId: seedId(2), status: 'saved' })
    await settle(1)
    const [newest, applied] = queryClient.getQueryData<Application[]>(applicationKeys.list)!
    expect(newest).toMatchObject({ job_id: seedId(2), status: 'saved', cv_ready_at: null, applied_at: null })
    expect(newest!.saved_at).toEqual(expect.any(String))
    expect(applied).toMatchObject({ job_id: seedId(1), status: 'applied', applied_at: '2026-11-25T09:00:01.000Z' })
    expect(applied!.cv_ready_at).toEqual(expect.any(String))
  })

  it('changes nothing before the lists are loaded', async () => {
    useServices()
    const queryClient = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
    let api!: ReturnType<typeof useApplicationMutations>
    mount(defineComponent({ setup: () => { api = useApplicationMutations(); return () => h('div') } }), { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
    api.remove.mutate('9')
    await settle()
    expect(queryClient.getQueryData(applicationKeys.list)).toBeUndefined()
  })

  it('sends an undo after the save it takes back, also while the save is still on its way', async () => {
    const { applications } = useServices()
    const { queryClient, api } = setup()
    await settle()
    const saving = hold('put', '*/api/applications/v1/applications/:id')
    const skipping = hold('put', '*/api/applications/v1/skips/:id')
    api().setStatus.mutate({ jobId: seedId(1), status: 'saved' })
    api().remove.mutate(seedId(1))
    api().skip.mutate({ jobId: seedId(2) })
    api().unskip.mutate(seedId(2))
    await settle()
    saving.release()
    skipping.release()
    await settle()
    expect(applications.applications.has(seedId(1))).toBe(false)
    expect(applications.skips).toEqual([])
    expect(queryClient.getQueryData(applicationKeys.list)).toEqual([])
    expect(queryClient.getQueryData(applicationKeys.skips)).toEqual([])
  })

  it('asks for a list again once, after its last change', async () => {
    const { applications } = useServices()
    const { queryClient, api } = setup()
    await settle()
    const reads = track('get', /\/api\/applications\/v1\/applications$/)
    const saving = hold('put', '*/api/applications/v1/applications/:id')
    api().setStatus.mutate({ jobId: seedId(1), status: 'saved' })
    api().setStatus.mutate({ jobId: seedId(2), status: 'saved' })
    api().setStatus.mutate({ jobId: seedId(3), status: 'saved' })
    await settle()
    expect(queryClient.getQueryData<Application[]>(applicationKeys.list)).toHaveLength(3)
    saving.release()
    await settle()
    expect(reads.seen).toHaveLength(1)
    expect([...applications.applications.keys()].sort()).toEqual([seedId(1), seedId(2), seedId(3)])
    expect(queryClient.getQueryData<Application[]>(applicationKeys.list)).toHaveLength(3)
  })

  it('keeps a later status when a new CV is ready, and shows a contact or a close at once', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'applied', 'contacted')
    applications.track(seedId(2), 'applied')
    applications.track(seedId(3), 'applied', 'closed')
    const { queryClient, api } = setup()
    await settle()
    for (const id of [1, 2, 3]) hold('put', `*/api/applications/v1/applications/${seedId(id)}`)
    api().setStatus.mutate({ jobId: seedId(1), status: 'cv_ready' })
    api().setStatus.mutate({ jobId: seedId(2), status: 'contacted', details: { channel: 'linkedin', contact_note: ' Recruiter ', at: '2026-11-20T12:00:00.000Z' } })
    api().setStatus.mutate({ jobId: seedId(3), status: 'interview' })
    await settle(1)
    const byId = new Map(queryClient.getQueryData<Application[]>(applicationKeys.list)!.map(item => [item.job_id, item]))
    expect(byId.get(seedId(1))).toMatchObject({ status: 'contacted' })
    expect(byId.get(seedId(2))).toMatchObject({ status: 'contacted', contact_channel: 'linkedin', contact_note: 'Recruiter', contacted_at: '2026-11-20T12:00:00.000Z' })
    expect(byId.get(seedId(3))).toMatchObject({ status: 'interview', outcome: null })
  })

  it('keeps the date a status was first reached when the application goes back to it', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'cv_ready', 'applied', 'contacted', 'closed')
    applications.track(seedId(2), 'cv_ready', 'applied', 'interview')
    const { queryClient, api } = setup()
    await settle()
    const before = new Map(queryClient.getQueryData<Application[]>(applicationKeys.list)!.map(item => [item.job_id, item]))
    for (const id of [1, 2]) hold('put', `*/api/applications/v1/applications/${seedId(id)}`)
    api().setStatus.mutate({ jobId: seedId(1), status: 'contacted' })
    api().setStatus.mutate({ jobId: seedId(2), status: 'applied' })
    api().setStatus.mutate({ jobId: seedId(2), status: 'cv_ready' })
    await settle(1)
    const byId = new Map(queryClient.getQueryData<Application[]>(applicationKeys.list)!.map(item => [item.job_id, item]))
    const reopened = before.get(seedId(1))!
    expect(byId.get(seedId(1))).toMatchObject({ status: 'contacted', outcome: null, applied_at: reopened.applied_at, contacted_at: reopened.contacted_at })
    const moved = before.get(seedId(2))!
    expect(byId.get(seedId(2))).toMatchObject({ status: 'applied', applied_at: moved.applied_at, cv_ready_at: moved.cv_ready_at, interview_at: moved.interview_at })
  })

  it('adds, changes and removes interviews, and moves the application on with the first', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'applied')
    const { queryClient, api } = setup()
    await settle()
    const input = { round: 'hr', format: 'phone', starts_at: '2026-12-05T09:00:00.000Z', minutes: 30, place: null, with_whom: 'Ana', notes: null } as const
    const added = await api().addInterview.mutateAsync({ jobId: seedId(1), input })
    const first = () => queryClient.getQueryData<Application[]>(applicationKeys.list)![0]!
    expect(first()).toMatchObject({ status: 'interview', interviews: [{ id: added.id, with_whom: 'Ana' }] })
    await api().addInterview.mutateAsync({ jobId: seedId(1), input: { ...input, round: 'technical', starts_at: '2026-12-01T09:00:00.000Z' } })
    expect(first().interviews.map(item => item.round)).toEqual(['technical', 'hr'])
    await api().updateInterview.mutateAsync({ jobId: seedId(1), id: added.id, input: { ...input, minutes: 45 } })
    expect(first().interviews.find(item => item.id === added.id)?.minutes).toBe(45)
    await api().removeInterview.mutateAsync({ jobId: seedId(1), id: added.id })
    await settle()
    expect(first().interviews.map(item => item.round)).toEqual(['technical'])
    await api().saveNote.mutateAsync({ jobId: seedId(1), note: 'Ask about on-call' })
    await settle()
    expect(first()).toMatchObject({ note: 'Ask about on-call', status: 'interview' })
    expect(applications.applications.get(seedId(1))?.note).toBe('Ask about on-call')
  })
})
