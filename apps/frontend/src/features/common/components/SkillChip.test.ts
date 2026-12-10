import { afterEach, describe, expect, it } from 'vitest'
import { mountPage } from '@/test/crashr'
import SkillChip from './SkillChip.vue'

afterEach(() => {
  document.body.innerHTML = ''
})

const chip = () => document.querySelector('span')!

describe('SkillChip', () => {
  it('shows a missing skill in red, named as missing for screen readers, with how many jobs ask for it', async () => {
    await mountPage(SkillChip, { props: { skill: 'Terraform', kind: 'missing', prefix: 'Missing: ', count: 'in 3', icon: true, size: 'sm' } })
    expect(chip().textContent).toBe('Missing: Terraformin 3')
    expect(chip().querySelector('.sr-only')!.textContent).toBe('Missing: ')
    expect(chip().className).toContain('text-error')
    expect(chip().className).toContain('text-xs')
  })

  it('shows a close skill dashed, with why it is close on hover and for screen readers', async () => {
    await mountPage(SkillChip, { props: { skill: 'Argo CD', kind: 'close', hint: 'GitOps: you use Flux', as: 'li' } })
    const close = document.querySelector('li')!
    expect(close.textContent).toBe('Argo CD (GitOps: you use Flux)')
    expect(close.getAttribute('title')).toBe('GitOps: you use Flux')
    expect(close.className).toContain('border-dashed')
  })
})
