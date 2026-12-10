import { afterEach, describe, expect, it } from 'vitest'
import { mountPage } from '@/test/crashr'
import KeywordChips from './KeywordChips.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

describe('KeywordChips', () => {
  it('lists the skills the person has, the close ones, then the missing ones', async () => {
    await mountPage(KeywordChips, { props: { matched: ['Docker'], related: [{ skill: 'Argo CD', category: 'GitOps', via: ['Flux'] }], missing: ['Go'], size: 'lg' } })
    expect([...document.querySelectorAll('li')].map(chip => chip.textContent)).toEqual(['Docker', 'Argo CD (GitOps: you use Flux)', 'Missing: Go'])
    expect(document.querySelector('li')!.className).toContain('text-sm')
  })
})
