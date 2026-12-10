import { afterEach, describe, expect, it } from 'vitest'
import { mountPage } from '@/test/crashr'
import ProgressBar from './ProgressBar.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('ProgressBar', () => {
  it('fills to its value, never past the ends, in its size and tone', async () => {
    await mountPage(ProgressBar, { props: { value: 140, label: 'Must-haves', size: 'xs', tone: 'muted' } })
    const bar = document.querySelector<HTMLElement>('[role="progressbar"]')!
    expect(bar.getAttribute('aria-label')).toBe('Must-haves')
    expect(bar.className).toContain('h-1')
    expect((bar.firstElementChild as HTMLElement).style.width).toBe('100%')
    expect(bar.firstElementChild!.className).toContain('bg-ink-400')
  })
})
