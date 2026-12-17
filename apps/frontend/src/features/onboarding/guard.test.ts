import { describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { QueryClient } from '@tanstack/vue-query'
import { createMemoryHistory, createRouter } from 'vue-router'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { locale } from '@/features/common/i18n'
import { hold, settle, useServices } from '@/test/crashr'
import { sampleProfile } from '@/test/profile-service'
import { profileKeys } from '@/features/profile/composables/useProfile'
import { installOnboardingGuard, ONBOARDING } from './guard'

const Page = defineComponent({ setup: () => () => h('p') })

function app(client = new QueryClient({ defaultOptions: { queries: { retry: false } } })) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', meta: { layout: 'app' }, component: Page, children: [{ path: 'jobs', name: 'crashr-jobs', component: Page }] },
      { path: '/welcome', name: ONBOARDING, component: Page },
      { path: '/signin', name: 'sign-in', component: Page },
    ],
  })
  installOnboardingGuard(router, client)
  return router
}

describe('the onboarding guard', () => {
  it('sends a person with no fields to onboarding, keeping where they were going', async () => {
    useServices(sampleProfile({ domains: [] }))
    const router = app()
    await router.push('/jobs?q=sap')
    expect(router.currentRoute.value.name).toBe(ONBOARDING)
    expect(router.currentRoute.value.query.to).toBe('/jobs?q=sap')
  })

  it('lets a person with fields through, in their language, and leaves pages outside the app alone', async () => {
    useServices(sampleProfile({ app_language: 'ro', domains: ['banking'] }))
    const router = app()
    await router.push('/jobs')
    expect(router.currentRoute.value.name).toBe('crashr-jobs')
    expect(locale.value).toBe('ro')
    await router.push('/signin')
    expect(router.currentRoute.value.name).toBe('sign-in')
    await router.push('/welcome')
    expect(router.currentRoute.value.name).toBe(ONBOARDING)
  })

  it('opens the page when the profile cannot be read', async () => {
    server.use(http.get('*/api/profile/v1/profiles/me', () => HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })))
    const router = app()
    await router.push('/jobs')
    expect(router.currentRoute.value.name).toBe('crashr-jobs')
  })

  it('opens the page with the profile it has, and reads an old one again in the background', async () => {
    useServices(sampleProfile({ domains: ['banking'] }))
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    client.setQueryData(profileKeys.me, sampleProfile({ domains: ['it'] }), { updatedAt: Date.now() - 120_000 })
    const gate = hold('get', '*/api/profile/v1/profiles/me')
    const router = app(client)
    await router.push('/jobs')
    expect(router.currentRoute.value.name).toBe('crashr-jobs')
    await settle()
    expect(gate.seen).toHaveLength(1)
    gate.release()
    await settle()
    expect(client.getQueryData<{ domains: string[] }>(profileKeys.me)!.domains).toEqual(['banking'])
  })
})
