import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { button, click, mountPage } from '@/test/crashr'
import SegmentedControl from './SegmentedControl.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

const options = [{ value: 'next', label: 'Up next', count: 2, test: 'view-next' }, { value: 'all', label: 'All', icon: 'i-lucide-list', test: 'view-all' }]
const host = (mode?: 'tabs' | 'toggle') => {
  const picked = ref('next')
  const Host = defineComponent(() => () => h(SegmentedControl, { 'options': options, 'label': 'View', mode, 'block': true, 'modelValue': picked.value, 'onUpdate:modelValue': (value: string) => { picked.value = value } }))
  return { Host, picked }
}

describe('SegmentedControl', () => {
  it('is a set of tabs, one selected, that switches the view', async () => {
    const { Host, picked } = host('tabs')
    await mountPage(Host)
    expect(document.querySelector('[role="tablist"]')!.getAttribute('aria-label')).toBe('View')
    expect(button('Up next2').getAttribute('aria-selected')).toBe('true')
    expect(button('Up next2').dataset.test).toBe('view-next')
    await click(button('All'))
    expect(picked.value).toBe('all')
    expect(button('All').getAttribute('aria-selected')).toBe('true')
    expect(button('All').className).toContain('flex-1')
  })

  it('is a group of buttons, one pressed, as a toggle', async () => {
    const { Host, picked } = host()
    await mountPage(Host)
    expect(document.querySelector('[role="group"]')).toBeTruthy()
    expect(button('Up next2').getAttribute('aria-pressed')).toBe('true')
    expect(button('Up next2').getAttribute('role')).toBeNull()
    await click(button('All'))
    expect(picked.value).toBe('all')
    expect(button('Up next2').getAttribute('aria-pressed')).toBe('false')
  })
})
