import { afterEach, describe, expect, it } from 'vitest'
import { mountPage } from '@/test/crashr'
import AppBadge from './AppBadge.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('AppBadge', () => {
  it('shows its label in its tone', async () => {
    await mountPage(AppBadge, { props: { label: 'Ad closed', tone: 'danger', icon: 'i-lucide-archive' } })
    const badge = document.querySelector('span')!
    expect(document.body.textContent?.trim()).toBe('Ad closed')
    expect(badge.className).toContain('text-error')
  })
})
