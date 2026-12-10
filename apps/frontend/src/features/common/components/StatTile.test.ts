import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mountPage } from '@/test/crashr'
import StatTile from './StatTile.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('StatTile', () => {
  it('is a term of a list: what it counts, the number, and a hint', async () => {
    await mountPage(defineComponent(() => () => h('dl', [
      h(StatTile, { value: 12, label: 'Open jobs', hint: 'this week' }),
      h(StatTile, { value: 2, label: 'above your bar', layout: 'row', tone: 'accent' }),
    ])))
    expect([...document.querySelectorAll('dt')].map(term => term.textContent)).toEqual(['Open jobs', 'above your bar'])
    expect([...document.querySelectorAll('dd')].map(value => value.textContent)).toEqual(['12this week', '2'])
    expect(document.querySelectorAll('dl > div')[1].className).toContain('flex-row-reverse')
    expect(document.querySelectorAll('dl > div')[1].className).toContain('bg-crashr-950')
  })
})
