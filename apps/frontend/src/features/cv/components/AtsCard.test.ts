import { afterEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { mountPage } from '@/test/crashr'
import { atsCheckSchema } from '../api/cv.schema'
import AtsCard from './AtsCard.vue'

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

const checks = [
  { id: 'keywords', ok: false, label: 'Your requirements in the CV: 1 of 2', hint: 'Add them through Prepare your CV.', n: 1, of: 2, items: ['Terraform'] },
  { id: 'keywords_top', ok: true, label: 'Your must-haves in the top third: 2 of 2', hint: 'Put them in your headline.', n: 2, of: 2 },
  { id: 'keywords_missing', ok: true, label: 'Requirements your profile does not show: 2', hint: 'If you have them, tell us.', n: 2, items: ['Snowflake', 'RBAC'] },
  { id: 'layout', ok: true, label: 'Single column, plain text, no tables or images', hint: '' },
].map(check => atsCheckSchema.parse(check))

const ats = { passed: 3, total: 4, checks }
const row = (id: string) => document.querySelector<HTMLElement>(`[data-check="${id}"]`)!
const text = (id: string) => [...row(id).querySelectorAll('*')].filter(node => !node.children.length)
  .map(node => node.textContent!.trim()).filter(Boolean).join(' ')

describe('AtsCard', () => {
  it('names the requirements a check is about and keeps the informational check out of the score', async () => {
    await mountPage(AtsCard, { props: { ats } })
    expect(document.body.textContent).toContain('2 of 3')
    expect(text('keywords')).toContain('Left out: Terraform')
    expect(text('keywords')).toContain('To fix:')
    expect(text('keywords')).toContain('Add them through Prepare your CV.')
    expect(row('keywords_top').textContent).not.toContain('Not in the top third:')
    expect(row('keywords_top').textContent).not.toContain('Put them in your headline.')
    expect(text('keywords_missing')).toContain('For your information:')
    expect(text('keywords_missing')).toContain('Not in your profile: Snowflake RBAC')
    expect(text('keywords_missing')).toContain('If you have them, tell us.')
    expect(row('keywords_missing').textContent).not.toContain('To fix:')
  })

  it('words the checks and their names in Romanian', async () => {
    setLocale('ro')
    await mountPage(AtsCard, { props: { ats } })
    expect(document.body.textContent).toContain('2 din 3')
    expect(text('keywords')).toContain('Cerințele tale în CV: 1 din 2')
    expect(text('keywords')).toContain('Lipsesc din CV: Terraform')
    expect(text('keywords')).toContain('Le poți adăuga din Pregătește CV-ul.')
    expect(text('keywords_top')).toContain('Cerințele obligatorii în prima treime a CV-ului: 2 din 2')
    expect(text('keywords_missing')).toContain('De știut:')
    expect(text('keywords_missing')).toContain('Cerințe pe care profilul tău nu le arată: 2')
    expect(text('keywords_missing')).toContain('Nu sunt în profil: Snowflake RBAC')
    expect(text('keywords_missing')).toContain('Dacă le ai, spune-ne despre ele')
  })
})
