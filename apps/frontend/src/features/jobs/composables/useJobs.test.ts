import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { server } from '@/shared/mocks/node'
import { hold, settle, useServices } from '@/test/crashr'
import { sampleProfile } from '@/test/profile-service'
import { seedId } from '@/test/jobs-seed'
import { jobsApi, PAGE_LIMIT } from '../api/jobsApi'
import type { JobList } from '../api/jobs.schema'
import { jobKeys, missingSimilarity, pollWhileMissing, SIMILARITY_POLL_MS, SIMILARITY_STALLS, useJobQuery, useJobsQuery } from './useJobs'

afterEach(() => vi.useRealTimers())

/** The GET requests to a path, with their query strings. */
function asked(path: RegExp) {
  const urls: URL[] = []
  const listen = ({ request }: { request: Request }) => {
    const url = new URL(request.url)
    if (request.method === 'GET' && path.test(url.pathname)) urls.push(url)
  }
  server.events.on('request:start', listen)
  return { urls, stop: () => server.events.removeListener('request:start', listen) }
}

function setup(use: () => void) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  mount(defineComponent({
    setup() {
      use()
      return () => h('div')
    },
  }), { global: { plugins: [[VueQueryPlugin, { queryClient }]] } })
  return queryClient
}

describe('the jobs the person wants roles for', () => {
  it('asks for the jobs once the profile is read, with the roles the person wants', async () => {
    useServices()
    const gate = hold('get', '*/api/profile/v1/profiles/me')
    const jobs = asked(/\/api\/jobs\/v1\/jobs$/)
    setup(() => useJobsQuery())
    await settle()
    expect(jobs.urls).toHaveLength(0)
    gate.release()
    await settle()
    jobs.stop()
    expect(jobs.urls).toHaveLength(1)
    expect(jobs.urls[0]!.searchParams.getAll('role')).toEqual(['DevOps Engineer'])
  })

  it('asks for a job with the same roles', async () => {
    useServices()
    const job = asked(new RegExp(`/api/jobs/v1/jobs/${seedId(1)}$`))
    setup(() => useJobQuery(() => seedId(1)))
    await settle()
    job.stop()
    expect(job.urls).toHaveLength(1)
    expect(job.urls[0]!.searchParams.getAll('role')).toEqual(['DevOps Engineer'])
  })

  it('asks for no role when the profile wants none', async () => {
    useServices(sampleProfile({ target_roles: [] }))
    const jobs = asked(/\/api\/jobs\/v1\/jobs$/)
    setup(() => useJobsQuery())
    await settle()
    jobs.stop()
    expect(jobs.urls).toHaveLength(1)
    expect(jobs.urls[0]!.searchParams.getAll('role')).toEqual([])
  })

  it('counts the jobs with no similarity yet', () => {
    expect(missingSimilarity(undefined)).toBe(0)
    expect(missingSimilarity({ items: [{ role_similarity: null }, { role_similarity: 0.6 }, { role_similarity: null }] })).toBe(2)
    expect(missingSimilarity({ items: [] })).toBe(0)
    expect(missingSimilarity({ role_similarity: null })).toBe(1)
    expect(missingSimilarity({ role_similarity: 0.5 })).toBe(0)
  })

  it('reads again while ads have no similarity, and stops when none is added or none is missing', () => {
    const none = { items: [{ role_similarity: null }, { role_similarity: null }, { role_similarity: null }] }
    const some = { items: [{ role_similarity: 0.6 }, { role_similarity: null }, { role_similarity: null }] }
    const all = { items: [{ role_similarity: 0.6 }, { role_similarity: 0.5 }, { role_similarity: 0.7 }] }
    const read = (at: number) => ({ state: { dataUpdatedAt: at } })

    // Without roles nothing is made, so nothing is waited for.
    expect(pollWhileMissing(read(1), none, false)).toBe(false)

    // Each read adds some: keep reading, until every job has its similarity.
    const growing = read(1)
    expect(pollWhileMissing(growing, none, true)).toBe(SIMILARITY_POLL_MS)
    growing.state.dataUpdatedAt = 2
    expect(pollWhileMissing(growing, some, true)).toBe(SIMILARITY_POLL_MS)
    growing.state.dataUpdatedAt = 3
    expect(pollWhileMissing(growing, all, true)).toBe(false)

    // Reads that add none: the last one is the SIMILARITY_STALLS-th in a row.
    const stuck = read(0)
    const reads = Array.from({ length: SIMILARITY_STALLS + 2 }, (_, index) => {
      stuck.state.dataUpdatedAt = index
      return pollWhileMissing(stuck, none, true)
    })
    expect(reads).toEqual([...Array(SIMILARITY_STALLS).fill(SIMILARITY_POLL_MS), false, false])

    // After a stop it starts over once ads gain a similarity again.
    expect(pollWhileMissing(stuck, all, true)).toBe(false)
    expect(pollWhileMissing(stuck, none, true)).toBe(SIMILARITY_POLL_MS)
    expect(pollWhileMissing(read(1), undefined, true)).toBe(false)
  })

  it('counts a read once, however often the interval is asked for between two reads', () => {
    const none = { items: [{ role_similarity: null }] }
    const query = { state: { dataUpdatedAt: 1 } }
    for (let read = 0; read < SIMILARITY_STALLS; read += 1) {
      query.state.dataUpdatedAt = read + 1
      for (let asked = 0; asked < 3; asked += 1) expect(pollWhileMissing(query, none, true)).toBe(SIMILARITY_POLL_MS)
    }
    query.state.dataUpdatedAt = SIMILARITY_STALLS + 1
    expect(pollWhileMissing(query, none, true)).toBe(false)
  })

  it('pages through every job the filters find and keeps each job once', async () => {
    const { jobs } = useServices()
    const seed = jobs.jobs[1]!
    for (let at = 0; at < PAGE_LIMIT + 5; at += 1) jobs.jobs.push({ ...structuredClone(seed), id: `44444444-0000-4000-8000-${String(at).padStart(12, '0')}` })
    const pages = asked(/\/api\/jobs\/v1\/jobs$/)
    const all = await jobsApi.listAll()
    pages.stop()
    expect(pages.urls.map(url => url.searchParams.get('offset'))).toEqual([null, String(PAGE_LIMIT)])
    expect(all.total).toBe(jobs.jobs.length)
    expect(new Set(all.items.map(job => job.id)).size).toBe(jobs.jobs.length)
    expect(all.items).toHaveLength(jobs.jobs.length)
  })

  it('asks again only for the jobs with no similarity, by id, and fills them into the list', async () => {
    const { jobs } = useServices()
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const queryClient = setup(() => useJobsQuery())
    await settle()
    const key = jobKeys.list({ roles: ['DevOps Engineer'] })
    expect(queryClient.getQueryData<JobList>(key)!.items.every(job => job.role_similarity === null)).toBe(true)
    Object.assign(jobs.jobs.find(job => job.id === seedId(1))!, { role_similarity: 0.82 })
    const requests = asked(/\/api\/jobs\/v1\/jobs$/)
    vi.advanceTimersByTime(SIMILARITY_POLL_MS)
    await settle()
    requests.stop()
    expect(requests.urls).toHaveLength(1)
    expect(requests.urls[0]!.searchParams.get('ids')!.split(',').sort()).toEqual(queryClient.getQueryData<JobList>(key)!.items.map(job => job.id).sort())
    expect(requests.urls[0]!.searchParams.getAll('role')).toEqual(['DevOps Engineer'])
    expect(queryClient.getQueryData<JobList>(key)!.items.find(job => job.id === seedId(1))!.role_similarity).toBe(0.82)
  })
})
