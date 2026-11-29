import { afterEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { click, mountPage, settle, useServices } from '@/test/crashr'
import { TRACKS } from '../learn/tracks'
import LearnPage from './LearnPage.vue'

const text = () => document.body.textContent ?? ''
const links = () => [...document.querySelectorAll('a')]
const back = () => links().find(item => item.textContent?.trim() === 'Market trends' || item.textContent?.trim() === 'Tendințe pe piață')!
const node = (name: string) => [...document.querySelectorAll<HTMLButtonElement>('[data-test="roadmap-node"]')].find(item => item.textContent?.trim().replace(/\s*\d+%$/, '') === name)!
const cards = () => document.querySelectorAll('[data-test="roadmap-card"]')
const title = (id: string) => TRACKS.find(track => track.id === id)!.title

afterEach(() => {
  document.body.innerHTML = ''
})

describe('LearnPage', () => {
  it('shows the position\'s roadmap, with what the profile shows and the way back', async () => {
    useServices()
    await mountPage(LearnPage, { at: '/learn?area=DevOps' })
    await settle()
    expect(text()).toContain('What you need to learn and where')
    expect(text()).toContain(`${title('devops').en} roadmap · `)
    const tracks = [...document.querySelectorAll('[data-test="tracks"] a')]
    expect(tracks).toHaveLength(TRACKS.length)
    expect(tracks.find(item => item.getAttribute('aria-current') === 'page')?.textContent?.trim()).toBe(title('devops').en)
    expect(document.querySelector('[data-test="roadmap-summary"]')?.textContent).toContain('technologies on this roadmap are in your profile')
    expect(document.querySelectorAll('[data-test="roadmap"] > li').length).toBe(TRACKS.find(track => track.id === 'devops')!.topics.length)
    expect(node('Docker').className).toContain('border-teal-400')
    expect(back().getAttribute('href')).toBe('/trends?area=DevOps')
    expect(links().find(item => item.getAttribute('href') === 'https://roadmap.sh/devops')).toBeTruthy()
  })

  it('opens one small card of sources next to the picked technology, and closes it', async () => {
    useServices()
    await mountPage(LearnPage, { at: '/learn?area=DevOps' })
    await settle()
    const docker = node('Docker')
    expect(docker.getAttribute('aria-expanded')).toBe('false')
    await click(docker)
    expect(docker.getAttribute('aria-expanded')).toBe('true')
    expect(cards()).toHaveLength(1)
    expect(cards()[0]!.textContent).toContain('In your profile')
    expect([...cards()[0]!.querySelectorAll('a')].every(link => link.getAttribute('href')?.startsWith('https://') && link.getAttribute('target') === '_blank')).toBe(true)
    await click(node('Kubernetes'))
    expect(cards()).toHaveLength(1)
    expect(cards()[0]!.getAttribute('aria-label')).toBe('Where to learn Kubernetes')
    await click(cards()[0]!.querySelector<HTMLButtonElement>('button[aria-label="Close"]')!)
    expect(cards()).toHaveLength(0)
    await click(node('Docker'))
    await click(node('Docker'))
    expect(cards()).toHaveLength(0)
  })

  it('switches to another roadmap, closing the open card', async () => {
    useServices()
    const { router } = await mountPage(LearnPage, { at: '/learn?area=DevOps' })
    await settle()
    await click(node('Docker'))
    const mlops = [...document.querySelectorAll<HTMLAnchorElement>('[data-test="tracks"] a')].find(item => item.textContent?.trim() === title('mlops').en)!
    await click(mlops)
    await settle()
    expect(router.currentRoute.value.query).toEqual({ area: 'DevOps', track: 'mlops' })
    expect(text()).toContain(`${title('mlops').en} roadmap · `)
    expect(cards()).toHaveLength(0)
    expect(links().find(item => item.getAttribute('href') === 'https://roadmap.sh/mlops')).toBeTruthy()
  })

  it('speaks Romanian, and goes back to Market trends without a position', async () => {
    useServices()
    setLocale('ro')
    await mountPage(LearnPage, { at: '/learn' })
    await settle()
    expect(text()).toContain('Ce trebuie să înveți și unde')
    expect(text()).toContain(`Traseu ${TRACKS[0]!.title.ro} · `)
    expect(document.querySelector('[data-test="roadmap-summary"]')?.textContent).toContain('tehnologii de pe acest traseu sunt în profilul tău')
    expect(back().getAttribute('href')).toBe('/trends')
  })
})
