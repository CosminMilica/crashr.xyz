import { afterEach, describe, expect, it } from 'vitest'
import { mountPage } from '@/test/crashr'
import ScoreTile from './ScoreTile.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('ScoreTile', () => {
  it('shows the score, and marks a rough guess with a tilde', async () => {
    await mountPage(ScoreTile, { at: '/jobs', props: { score: 72, label: true } })
    expect(document.body.textContent).toBe('72%match')
    expect(document.querySelector('[aria-label]')!.getAttribute('aria-label')).toBe('72% match')
    document.body.innerHTML = ''
    await mountPage(ScoreTile, { at: '/jobs', props: { score: 64, rough: true } })
    expect(document.body.textContent).toBe('~64%')
    expect(document.querySelector('[aria-label]')!.getAttribute('aria-label')).toBe('about 64% match')
  })
})
