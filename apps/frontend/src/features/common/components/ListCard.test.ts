import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mountPage } from '@/test/crashr'
import ListCard from './ListCard.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('ListCard', () => {
  it('is a list of rows divided by lines, padded by its size', async () => {
    await mountPage(defineComponent(() => () => h(ListCard, { as: 'ol', size: 'lg' }, () => ['One', 'Two'].map(row => h('li', row)))))
    const list = document.querySelector('ol')!
    expect([...list.querySelectorAll('li')].map(row => row.textContent)).toEqual(['One', 'Two'])
    expect(list.className).toContain('divide-y')
    expect(list.className).toContain('*:px-5')
  })
})
