import { afterEach, describe, expect, it, vi } from 'vitest'
import { button, click, mountPage } from '@/test/crashr'
import ToggleChip from './ToggleChip.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('ToggleChip', () => {
  it('is pressed or not, and says when it is clicked', async () => {
    const onToggle = vi.fn()
    await mountPage(ToggleChip, { props: { label: 'Remote', pressed: true, onToggle } })
    expect(button('Remote').getAttribute('aria-pressed')).toBe('true')
    await click(button('Remote'))
    expect(onToggle).toHaveBeenCalledOnce()
  })
})
