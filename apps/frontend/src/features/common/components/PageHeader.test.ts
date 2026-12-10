import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { button, mountPage } from '@/test/crashr'
import PageHeader from './PageHeader.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('PageHeader', () => {
  it('shows the title, the line under it, a way back and the page’s actions', async () => {
    await mountPage(defineComponent(() => () => h(PageHeader, { title: 'Saved jobs', subtitle: 'Your shortlist.', back: { name: 'crashr-jobs' }, backLabel: 'Find jobs' }, {
      actions: () => h('button', 'Add a job'),
    })))
    expect(document.querySelector('h1')!.textContent).toBe('Saved jobs')
    expect(document.querySelector('h1')!.className).toContain('text-[28px]')
    expect(document.querySelector('header p')!.textContent).toBe('Your shortlist.')
    expect(button('Find jobs')).toBeTruthy()
    expect(button('Add a job')).toBeTruthy()
  })

  it('takes a smaller or larger title, and no line under it', async () => {
    await mountPage(PageHeader, { props: { title: 'Welcome', size: 'lg' } })
    expect(document.querySelector('h1')!.className).toContain('text-[34px]')
    expect(document.querySelector('header p')).toBeNull()
  })
})
