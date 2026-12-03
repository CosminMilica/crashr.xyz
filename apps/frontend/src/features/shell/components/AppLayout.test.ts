import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'
import { createMemoryHistory, RouterView } from 'vue-router'
import { createApplicationRouter } from '@/shared/application/router'
import { testAuth } from '@/shared/application/testing'
import UApp from '@nuxt/ui/components/App.vue'
import { setLocale } from '@/features/common/i18n'
import { button, settle, useServices } from '@/test/crashr'
import AppLayout from './AppLayout.vue'
import { seedId } from '@/test/jobs-seed'

const Page = defineComponent({ props: { id: { type: String, default: '' } }, setup: props => () => h('p', { 'data-test': 'page' }, props.id) })
const narrowScreen = window.matchMedia

async function render(at: string, session = testAuth()) {
  const router = createApplicationRouter({
    auth: session.auth,
    actions: { 'sign-out': () => session.auth.signOut() },
    history: createMemoryHistory(),
    layouts: { app: AppLayout },
    routes: {
      app: [
        { path: 'profile', name: 'crashr-profile', component: Page, meta: { menu: 'profile' } },
        { path: 'jobs', name: 'crashr-jobs', component: Page, meta: { menu: 'jobs' } },
        { path: 'jobs/add', name: 'crashr-job-add', component: Page, meta: { menu: 'jobs' } },
        { path: 'jobs/:id/cv', name: 'crashr-cv', component: Page, props: true, meta: { menu: 'applications' } },
        { path: 'saved', name: 'crashr-saved', component: Page, meta: { menu: 'saved' } },
        { path: 'applications', name: 'crashr-applications', component: Page, meta: { menu: 'applications' } },
        { path: 'trends', name: 'crashr-trends', component: Page, meta: { menu: 'trends' } },
        { path: 'learn', name: 'crashr-learn', component: Page, meta: { menu: 'learn' } },
        { path: 'skills', name: 'crashr-skills', component: Page, meta: { menu: 'skills' } },
        { path: 'preferences', name: 'crashr-preferences', component: Page },
      ],
    },
  })
  await router.push(at)
  await router.isReady()
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const Root = defineComponent({ setup: () => () => h(UApp, null, () => h(RouterView)) })
  mount(Root, { global: { plugins: [router, createPinia(), [VueQueryPlugin, { queryClient }]] }, attachTo: document.body })
  await flushPromises()
  await settle()
  return router
}

/** A screen from 900px wide: the header holds the menu. */
function wideScreen() {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: query === '(min-width: 900px)', media: query, onchange: null,
    addListener: vi.fn(), removeListener: vi.fn(), addEventListener: vi.fn(), removeEventListener: vi.fn(), dispatchEvent: vi.fn(),
  }))
}

const links = (shell: string) => [...document.querySelectorAll<HTMLAnchorElement>(`[data-shell="${shell}"] a`)]
const tabs = () => links('tabs')

afterEach(() => {
  window.matchMedia = narrowScreen
  document.body.innerHTML = ''
})

describe('AppLayout', () => {
  it('shows the primary menu as bottom tabs on a phone, with Add a job and the avatar in the header', async () => {
    useServices()
    await render('/profile')
    expect(document.querySelector('[data-test="page"]')).toBeTruthy()
    expect(tabs().map(tab => tab.textContent?.trim())).toEqual(['Find jobs', 'Saved', 'Applications', 'Market trends', 'Roadmaps'])
    expect(tabs().some(tab => tab.getAttribute('aria-current'))).toBe(false)
    expect(tabs()[0]!.getAttribute('href')).toBe('/jobs')
    expect(document.querySelector('[data-shell="top-nav"]')).toBeNull()
    expect(document.querySelector('[data-shell="header"] a')?.getAttribute('aria-label')).toBe('crashr, go to your profile')
    expect(button('Add a job').getAttribute('href')).toBe('/jobs/add')
    expect(document.querySelector('[data-test="account-avatar"]')!.textContent?.trim()).toBe('AP')
  })

  it('counts saved jobs and applications apart, and marks Applications on a CV', async () => {
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    applications.track(seedId(2), 'cv_ready')
    applications.track(seedId(3), 'applied')
    await render(`/jobs/${seedId(2)}/cv`)
    const [, saved, sent] = tabs()
    expect(sent!.getAttribute('aria-current')).toBe('page')
    expect(saved!.textContent).toContain('1 saved')
    expect(sent!.textContent).toContain('2 applications')
  })

  it('shows no count while nothing is tracked, and adds a job to Saved from Saved', async () => {
    useServices()
    await render('/saved')
    expect(tabs().map(tab => tab.textContent?.trim())).toEqual(['Find jobs', 'Saved', 'Applications', 'Market trends', 'Roadmaps'])
    expect(button('Add a job').getAttribute('href')).toBe('/jobs/add?from=saved')
  })

  it('ends every page with a footer of the app\'s pages, in the app\'s language', async () => {
    useServices()
    const router = await render('/jobs')
    const footer = document.querySelector<HTMLElement>('[data-test="app-footer"]')!
    expect([...footer.querySelectorAll('h2')].map(title => title.textContent)).toEqual(['Jobs', 'Grow', 'You'])
    expect([...footer.querySelectorAll('a')].map(link => link.getAttribute('href'))).toEqual(
      ['/profile', '/jobs', '/saved', '/applications', '/skills', '/trends', '/learn', '/profile', '/preferences'],
    )
    expect(footer.textContent).toContain(`© ${new Date().getFullYear()} crashr.xyz`)
    expect(footer.className).toContain('pb-28')
    await router.push('/applications')
    await settle()
    setLocale('ro')
    await settle()
    expect([...footer.querySelectorAll('h2')].map(title => title.textContent)).toEqual(['Joburi', 'Dezvoltare', 'Tu'])
    expect(footer.textContent).toContain('Profilul și aplicările tale sunt vizibile doar pentru tine.')
    setLocale('en')
  })

  it('puts the menu in the header on a wide screen', async () => {
    wideScreen()
    const { applications } = useServices()
    applications.track(seedId(1), 'saved')
    await render('/saved')
    const top = links('top-nav')
    expect(top.map(tab => tab.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['Find jobs', 'Saved 1 saved', 'Applications', 'Market trends', 'Roadmaps'])
    expect(top[1]!.getAttribute('aria-current')).toBe('page')
    expect(button('Add a job').textContent?.trim()).toBe('Add a job')
  })

  it('opens the account menu from the avatar: who you are, how complete the profile is, its links and sign out', async () => {
    useServices()
    const session = testAuth()
    const router = await render('/jobs', session)
    const avatar = button('Your profile and menu')
    avatar.focus()
    avatar.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    await settle()
    const menu = document.querySelector('[role="menu"]')!
    expect(menu.textContent).toContain('Andrei Popescu')
    expect(menu.textContent).toContain('Profile complete')
    expect(document.querySelector('[data-test="account-readiness"]')!.textContent).toBe('100%')
    const items = [...menu.querySelectorAll('a')]
    expect(items.map(item => [item.textContent?.trim(), item.getAttribute('href')])).toEqual([['Your profile', '/profile'], ['Skill gaps', '/skills'], ['Preferences', '/preferences']])
    const signOut = [...menu.querySelectorAll<HTMLElement>('[role="menuitem"]')].find(item => item.textContent?.trim() === 'Sign out')!
    signOut.click()
    await settle()
    expect(session.calls).toContain('signOut')
    items[1]!.click()
    await settle()
    expect(router.currentRoute.value.name).toBe('crashr-skills')
  })
})
