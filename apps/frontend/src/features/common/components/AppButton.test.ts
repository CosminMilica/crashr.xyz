import { afterEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { button, click, mountPage } from '@/test/crashr'
import AppButton from './AppButton.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('AppButton', () => {
  it('is a button of its kind and size that clicks', async () => {
    const onClick = vi.fn()
    await mountPage(AppButton, { props: { label: 'Prepare CV', kind: 'primary', size: 'lg', onClick } })
    const prepare = button('Prepare CV')
    expect(prepare.getAttribute('type')).toBe('button')
    expect(prepare.className).toContain('bg-crashr-600')
    expect(prepare.className).toContain('min-h-11')
    await click(prepare)
    expect(onClick).toHaveBeenCalledOnce()
  })

  it('links to a route, fills the width, or shows only its icon with its name for screen readers', async () => {
    await mountPage(AppButton, { props: { label: 'Saved', to: { name: 'crashr-saved' }, block: true } })
    expect(button('Saved').getAttribute('href')).toBe('/saved')
    expect(button('Saved').className).toContain('justify-center')
    document.body.innerHTML = ''
    await mountPage(AppButton, { props: { 'icon': 'i-lucide-trash-2', 'aria-label': 'Remove', 'kind': 'ghost' } })
    expect(button('Remove').textContent?.trim()).toBe('')
    expect(button('Remove').className).toContain('justify-center')
  })

  it('reads as a link in the link kind, and cannot be clicked while it loads', async () => {
    await mountPage(AppButton, { props: { label: 'All skill gaps', kind: 'link' } })
    expect(button('All skill gaps').className).toContain('underline')
    document.body.innerHTML = ''
    const onClick = vi.fn()
    await mountPage(AppButton, { props: { label: 'Saving', kind: 'primary', loading: true, onClick } })
    await click(button('Saving'))
    expect(onClick).not.toHaveBeenCalled()
  })

  it('passes its content on', async () => {
    await mountPage(defineComponent(() => () => h(AppButton, null, { default: () => 'Active 3' })))
    expect(button('Active 3')).toBeTruthy()
  })
})
