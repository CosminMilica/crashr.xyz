import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { mountPage } from '@/test/crashr'
import AppCard from './AppCard.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

const card = (props: Record<string, unknown>) => defineComponent(() => () => h(AppCard, { 'data-test': 'card', ...props }, () => 'Inside'))
const classes = () => document.querySelector('[data-test="card"]')!.className

describe('AppCard', () => {
  it('is a bordered box with one radius, its padding and its tone', async () => {
    await mountPage(card({ as: 'section' }))
    expect(document.querySelector('section[data-test="card"]')!.textContent).toBe('Inside')
    expect(classes()).toContain('rounded-[14px] border-default bg-elevated border p-4')
    document.body.innerHTML = ''
    await mountPage(card({ padding: 'none', border: 'dashed', tone: 'accent' }))
    expect(classes()).toContain('border-dashed')
    expect(classes()).toContain('bg-crashr-950')
    expect(classes()).not.toContain('p-4')
  })

  it('is a link with a `to`', async () => {
    await mountPage(card({ to: { name: 'crashr-saved' }, border: 'none' }))
    expect(document.querySelector('a[data-test="card"]')!.getAttribute('href')).toBe('/saved')
    expect(classes()).toContain('border-0')
  })
})
