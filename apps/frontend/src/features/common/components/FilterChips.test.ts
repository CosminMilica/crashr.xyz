import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { button, click, mountPage } from '@/test/crashr'
import FilterChips from './FilterChips.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('FilterChips', () => {
  it('filters by the chip pressed, each with how many it keeps', async () => {
    const stage = ref('active')
    await mountPage(defineComponent(() => () => h(FilterChips, {
      'options': [{ value: 'active', label: 'Active', count: 3, test: 'filter-active' }, { value: 'closed', label: 'Closed', count: 1 }],
      'label': 'Stage',
      'modelValue': stage.value,
      'onUpdate:modelValue': (value: string) => { stage.value = value },
    })))
    expect(document.querySelector('[role="group"]')!.getAttribute('aria-label')).toBe('Stage')
    expect(button('Active 3').getAttribute('aria-pressed')).toBe('true')
    expect(button('Active 3').dataset.test).toBe('filter-active')
    await click(button('Closed 1'))
    expect(stage.value).toBe('closed')
    expect(button('Closed 1').getAttribute('aria-pressed')).toBe('true')
    expect(button('Active 3').getAttribute('aria-pressed')).toBe('false')
  })
})
