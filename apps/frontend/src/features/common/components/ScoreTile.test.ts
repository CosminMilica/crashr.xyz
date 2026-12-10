import { afterEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { mountPage } from '@/test/crashr'
import ScoreTile from './ScoreTile.vue'

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

describe('ScoreTile', () => {
  it('shows the fit out of 5, and marks a rough guess with a tilde', async () => {
    await mountPage(ScoreTile, { at: '/jobs', props: { fit: 4, label: true } })
    expect(document.body.textContent).toBe('4.0fit')
    expect(document.querySelector('[aria-label]')!.getAttribute('aria-label')).toBe('4.0 out of 5 fit')
    document.body.innerHTML = ''
    await mountPage(ScoreTile, { at: '/jobs', props: { fit: 3.4, rough: true } })
    expect(document.body.textContent).toBe('~3.4')
    expect(document.querySelector('[aria-label]')!.getAttribute('aria-label')).toBe('about 3.4 out of 5 fit')
  })

  it('colours the fit against the person’s bar, down to a small tile for a table row', async () => {
    await mountPage(ScoreTile, { at: '/jobs', props: { fit: 4.6, size: 'xs', tone: 'above' } })
    expect(document.querySelector('[data-test="fit"]')!.className).toContain('bg-crashr-600')
    expect(document.querySelector('[data-test="fit"]')!.className).toContain('h-9')
    document.body.innerHTML = ''
    await mountPage(ScoreTile, { at: '/jobs', props: { fit: 2.9, tone: 'below' } })
    expect(document.querySelector('[data-test="fit"]')!.className).toContain('bg-accented')
  })

  it('writes the fit the Romanian way in Romanian', async () => {
    setLocale('ro')
    await mountPage(ScoreTile, { at: '/jobs', props: { fit: 3.4 } })
    expect(document.body.textContent).toBe('3,4')
    expect(document.querySelector('[aria-label]')!.getAttribute('aria-label')).toBe('potrivire de 3,4 din 5')
  })
})
