import { afterEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { mountPage } from '@/test/crashr'
import LearnPage from './LearnPage.vue'

const text = () => document.body.textContent ?? ''
const back = () => [...document.querySelectorAll('a')].find(item => item.textContent?.trim() === 'Market trends' || item.textContent?.trim() === 'Tendințe pe piață')!

afterEach(() => {
  document.body.innerHTML = ''
})

describe('LearnPage', () => {
  it('says the view is coming, with the way back to the position', async () => {
    await mountPage(LearnPage, { at: '/learn?area=DevOps' })
    expect(text()).toContain('What you need to learn and where')
    expect(text()).toContain('DevOps · The skills to pick up')
    expect(document.querySelector('[data-test="coming-soon"]')?.textContent).toContain('Coming soon')
    expect(back().getAttribute('href')).toBe('/trends?area=DevOps')
  })

  it('speaks Romanian, and goes back to Market trends without a position', async () => {
    setLocale('ro')
    await mountPage(LearnPage, { at: '/learn' })
    expect(text()).toContain('Ce trebuie să înveți și unde')
    expect(text()).toContain('În curând')
    expect(back().getAttribute('href')).toBe('/trends')
  })
})
