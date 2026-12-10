import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mountPage } from '@/test/crashr'
import SectionLabel from './SectionLabel.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('SectionLabel', () => {
  it('labels a group, with how many it holds, in its tone and size', async () => {
    await mountPage(defineComponent(() => () => h(SectionLabel, { as: 'h3', count: 4, tone: 'warning', size: 'sm' }, () => 'Follow up')))
    const label = document.querySelector('h3')!
    expect(label.textContent).toBe('Follow up4')
    expect(label.className).toContain('text-warning')
    expect(label.className).toContain('text-[11px]')
  })

  it('is a plain heading without a count', async () => {
    await mountPage(defineComponent(() => () => h(SectionLabel, null, () => 'Must-haves')))
    expect(document.querySelector('h2')!.className).not.toContain('flex')
  })
})
