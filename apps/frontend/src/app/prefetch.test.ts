import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { QueryClient } from '@tanstack/vue-query'
import { applicationKeys } from '@/features/applications/composables/useApplications'
import { profileKeys } from '@/features/profile/composables/useProfile'
import { settle, track, useServices } from '@/test/crashr'
import { prefetchSignedIn } from './prefetch'

describe('reading ahead once signed in', () => {
  it('reads the profile and the applications once the session is signed in', async () => {
    useServices()
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    await prefetchSignedIn(Promise.resolve(), { isAuthenticated: ref(true) }, client)
    await settle()
    expect(client.getQueryData(profileKeys.me)).toBeTruthy()
    expect(client.getQueryData(applicationKeys.list)).toEqual([])
  })

  it('asks for nothing when signed out', async () => {
    useServices()
    const asked = track('get', /\/api\//)
    const client = new QueryClient()
    await prefetchSignedIn(Promise.resolve(), { isAuthenticated: ref(false) }, client)
    await settle()
    asked.stop()
    expect(asked.seen).toEqual([])
    expect(client.getQueryCache().getAll()).toHaveLength(0)
  })
})
