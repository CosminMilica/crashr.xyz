import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { button, mountPage } from '@/test/crashr'
import SectionCard from './SectionCard.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('SectionCard', () => {
  it('is a section with its heading, its actions and its content', async () => {
    await mountPage(defineComponent(() => () => h(SectionCard, { title: 'Learn next', icon: 'i-lucide-sparkles', size: 'lg', tone: 'accent' }, {
      default: () => h('p', 'Kubernetes'),
      actions: () => h('button', 'More'),
    })))
    const section = document.querySelector('section')!
    expect(section.querySelector('h2')!.textContent).toBe('Learn next')
    expect(section.querySelector('h2')!.className).toContain('text-xl')
    expect(section.className).toContain('bg-crashr-950')
    expect(button('More')).toBeTruthy()
    expect(section.querySelector('p')!.textContent).toBe('Kubernetes')
  })

  it('leaves the heading out without a title', async () => {
    await mountPage(defineComponent(() => () => h(SectionCard, { headingAs: 'h3' }, () => 'Only content')))
    expect(document.querySelector('h3')).toBeNull()
    expect(document.body.textContent).toBe('Only content')
  })
})
