import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { button, mountPage } from '@/test/crashr'
import EmptyState from './EmptyState.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('EmptyState', () => {
  it('says there is nothing yet, and what to do about it', async () => {
    await mountPage(defineComponent(() => () => h(EmptyState, { message: 'Nothing saved yet.', title: 'Saved', icon: 'i-lucide-bookmark', border: 'dashed' }, {
      action: () => h('a', { href: '/jobs/add' }, 'Add a job'),
    })))
    expect(document.querySelector('h2')!.textContent).toBe('Saved')
    expect(document.querySelector('p')!.textContent).toBe('Nothing saved yet.')
    expect(button('Add a job').getAttribute('href')).toBe('/jobs/add')
    expect(document.querySelector('.border-dashed')!.textContent).toContain('Nothing saved yet.')
  })
})
