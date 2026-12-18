import { expect, vi } from 'vitest'
import { defineComponent, h, type Component } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory, createRouter, type RouteRecordRaw } from 'vue-router'
import { http } from 'msw'
import UApp from '@nuxt/ui/components/App.vue'
import { server } from '@/shared/mocks/node'
import { applicationsServiceHandlers } from './applications-service'
import { cvServiceHandlers } from './cv-service'
import { jobsServiceHandlers } from './jobs-service'
import type { Profile } from '@/features/profile/api/profile.schema'
import { profileServiceHandlers, sampleProfile } from './profile-service'

const Blank = defineComponent({ name: 'BlankRoute', setup: () => () => h('div', { 'data-test': 'route' }) })

export const ROUTE_PATHS: Record<string, string> = {
  'crashr-profile': '/profile',
  'crashr-profile-details': '/profile/details',
  'crashr-jobs': '/jobs',
  'crashr-job-add': '/jobs/add',
  'crashr-job': '/jobs/:id',
  'crashr-prep': '/jobs/:id/prepare',
  'crashr-interview': '/jobs/:id/interview',
  'crashr-practice': '/jobs/:id/practice',
  'crashr-stories': '/stories',
  'crashr-cv': '/jobs/:id/cv',
  'crashr-cv-edit': '/jobs/:id/cv/edit',
  'crashr-saved': '/saved',
  'crashr-applications': '/applications',
  'crashr-stats': '/applications/stats',
  'crashr-skills': '/skills',
  'crashr-trends': '/trends',
  'crashr-learn': '/learn',
  'crashr-preferences': '/preferences',
  'crashr-components': '/components',
  'crashr-onboarding': '/welcome',
}

export function testRouter(pages: Partial<Record<string, Component>> = {}) {
  const routes: RouteRecordRaw[] = Object.entries(ROUTE_PATHS).map(([name, path]) => ({ name, path, component: pages[name] ?? Blank, props: true }))
  routes.push({ path: '/:any(.*)*', component: Blank })
  return createRouter({ history: createMemoryHistory(), routes })
}

/** Every service the app talks to, in memory; the cv service reads the profile and the jobs from the other two. */
export function useServices(profile: Profile = sampleProfile(), cvOptions: Parameters<typeof cvServiceHandlers>[1] = {}) {
  const profileService = profileServiceHandlers(profile)
  const jobsService = jobsServiceHandlers()
  const applicationsService = applicationsServiceHandlers()
  const cvService = cvServiceHandlers({
    profile: () => profileService.profile,
    job: id => jobsService.backend.jobs.find(item => item.id === id),
  }, cvOptions)
  server.use(...profileService.handlers, ...jobsService.handlers, ...applicationsService.handlers, ...cvService.handlers)
  return { profile: profileService.profile, applications: applicationsService.backend, jobs: jobsService.backend, cvs: cvService.backend }
}

interface MountOptions {
  at?: string
  props?: Record<string, unknown>
  pages?: Partial<Record<string, Component>>
}

const queryClients: QueryClient[] = []

/**
 * Stops the pages a test mounted, so nothing they started reaches the next test's services: their queries stop polling
 * and the writes already sent land first.
 */
export async function stopPages() {
  const stopping = queryClients.splice(0)
  for (const queryClient of stopping) {
    queryClient.getQueryCache().getAll().forEach(query => [...query.observers].forEach(observer => observer.destroy()))
  }
  await vi.waitFor(() => expect(stopping.every(queryClient => queryClient.isMutating() === 0)).toBe(true), { timeout: 5000 })
  stopping.forEach(queryClient => queryClient.clear())
}

/** A page as the app renders it: inside UApp, with a router, Pinia and a query client of its own. */
export async function mountPage(component: Component, { at = '/', props = {}, pages }: MountOptions = {}) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 0 }, mutations: { retry: false } } })
  const pinia = createPinia()
  setActivePinia(pinia)
  const router = testRouter(pages)
  await router.push(at)
  await router.isReady()
  const Root = defineComponent({ setup: () => () => h(UApp, null, () => h(component, props)) })
  const wrapper = mount(Root, { global: { plugins: [router, pinia, [VueQueryPlugin, { queryClient }]] }, attachTo: document.body })
  queryClients.push(queryClient)
  await settle()
  return { wrapper, router, queryClient }
}

/**
 * Holds the requests to `method path` until `release()`, then lets the in-memory services answer them in the order
 * they came; `seen` lists the requests held so far.
 */
const holds = new Set<() => void>()

/** Lets every held request go, so a test that failed while holding one does not hold up the next. */
export function releaseHolds() {
  holds.forEach(release => release())
  holds.clear()
}

export function hold(method: 'get' | 'post' | 'put' | 'patch' | 'delete', path: string) {
  let release!: () => void
  const gate = new Promise<void>((resolve) => { release = resolve })
  holds.add(release)
  const seen: string[] = []
  server.use(http[method](path, async ({ request }) => {
    seen.push(new URL(request.url).pathname)
    await gate
  }))
  return { release, seen }
}

/** Every request to `method path` from now on, by path, until `stop()`. */
export function track(method: string, path: RegExp) {
  const seen: string[] = []
  const listen = ({ request }: { request: Request }) => {
    const at = new URL(request.url).pathname
    if (request.method === method.toUpperCase() && path.test(at)) seen.push(at)
  }
  server.events.on('request:start', listen)
  return { seen, stop: () => server.events.removeListener('request:start', listen) }
}

/** Lets requests, their answers and the renders after them finish. */
export async function settle(rounds = 4) {
  for (let i = 0; i < rounds; i += 1) {
    await flushPromises()
    await new Promise(resolve => setTimeout(resolve, 0))
  }
}

/** The button whose accessible text or label is `name`. */
export function button(name: string | RegExp): HTMLButtonElement {
  const candidates = [...document.querySelectorAll<HTMLButtonElement>('button, a')]
  const match = candidates.find((element) => {
    const label = element.getAttribute('aria-label') ?? element.textContent?.trim() ?? ''
    return typeof name === 'string' ? label === name : name.test(label)
  })
  if (!match) throw new Error(`No button named ${String(name)}`)
  return match
}

export function input(label: string): HTMLInputElement | HTMLTextAreaElement {
  const byAria = document.querySelector<HTMLInputElement>(`[aria-label="${label}"]`)
  if (byAria) return byAria
  const labelElement = [...document.querySelectorAll('label')].find(element => element.textContent?.trim() === label)
  const control = labelElement?.htmlFor ? document.getElementById(labelElement.htmlFor) : null
  if (!control) throw new Error(`No field labelled ${label}`)
  return control as HTMLInputElement
}

export async function type(field: HTMLInputElement | HTMLTextAreaElement, value: string) {
  field.value = value
  field.dispatchEvent(new Event('input', { bubbles: true }))
  field.dispatchEvent(new Event('change', { bubbles: true }))
  await settle()
}

export async function click(element: HTMLElement) {
  element.click()
  await settle()
}

/** Picks `option` in the Nuxt UI select labelled `label`, with the keyboard as jsdom has no pointer capture. */
export async function choose(label: string, option: string) {
  const trigger = input(label) as unknown as HTMLElement
  trigger.focus()
  trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await settle()
  const item = [...document.querySelectorAll<HTMLElement>('[role="option"]')].find(element => element.textContent?.trim() === option)
  if (!item) throw new Error(`No option ${option} in ${label}`)
  item.focus()
  item.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await settle()
}

export const sectionToggle = (title: string) =>
  [...document.querySelectorAll('h2')].find(element => element.textContent === title)!.closest('button')!
