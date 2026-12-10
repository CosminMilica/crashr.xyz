import { afterEach, describe, expect, it } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import type { InterviewQuestion } from '@/features/cv/api/cv.schema'
import { button, click, mountPage } from '@/test/crashr'
import { sampleProfile } from '@/test/profile-service'
import ClaimSentences from './ClaimSentences.vue'
import PrepAnswer from './PrepAnswer.vue'

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

const question = (change: Partial<InterviewQuestion> = {}): InterviewQuestion => ({
  id: 'q1', kind: 'technical', source: 'ad', text: 'How have you used SQL?', why: 'The ad asks for SQL.',
  answer: ['I wrote the reports the data team reads every week.', 'They cut the month-end close by a day.'],
  story: 'st1', fit: 'strong', facts: ['J1'], ...change,
})

const missing = { question: 'How have you used SQL?', about: 'experience:r1', hint: 'A query you wrote and what it changed.' }
const text = () => document.body.textContent ?? ''

describe('PrepAnswer', () => {
  it('shows where the question comes from, why, the answer, and the story it uses with its fit', async () => {
    const { wrapper } = await mountPage(PrepAnswer, { props: { question: question(), story: 'The reporting rebuild', storyAt: { name: 'crashr-stories', hash: '#story-st1' } } })
    expect(document.querySelector('[data-test="question-source"]')!.textContent).toBe('From the ad')
    expect(text()).toContain('The ad asks for SQL.')
    expect(document.querySelectorAll('[data-test="claim-sentence"]')).toHaveLength(2)
    const story = document.querySelector('[data-test="question-story"]')!
    expect(story.querySelector('a')!.getAttribute('href')).toBe('/stories#story-st1')
    expect(story.textContent).toContain('Story: The reporting rebuild')
    expect(story.textContent).toContain('Strong fit')
    await click(button('I can\'t defend this: They cut the month-end close by a day.'))
    expect(wrapper.findComponent(PrepAnswer).emitted('refuse')).toEqual([['They cut the month-end close by a day.']])
  })

  it('says what is missing and offers the answer box when no story fits', async () => {
    await mountPage(PrepAnswer, { props: { question: question({ source: 'round', answer: [], story: null, fit: 'none' }), story: '', missing, profile: sampleProfile() } })
    expect(document.querySelector('[data-test="question-source"]')!.textContent).toBe('Usual for this round')
    expect(document.querySelector('[data-test="question-answer"]')).toBeNull()
    expect(text()).toContain('No story of yours fits this yet.')
    expect(document.querySelector('[data-test="missing-fact"]')!.textContent).toContain('A query you wrote and what it changed.')
  })

  it('shows a partial fit, a story without a link, and no source for a version 1 question', async () => {
    await mountPage(PrepAnswer, { props: { question: question({ source: null, fit: 'partial' }), story: 'The reporting rebuild' } })
    expect(document.querySelector('[data-test="question-source"]')).toBeNull()
    expect(document.querySelector('[data-test="question-story"] a')).toBeNull()
    expect(text()).toContain('Partial fit')
  })

  it('speaks Romanian', async () => {
    setLocale('ro')
    await mountPage(PrepAnswer, { props: { question: question({ fit: 'partial' }), story: 'Refacerea rapoartelor' } })
    expect(document.querySelector('[data-test="question-source"]')!.textContent).toBe('Din anunț')
    expect(text()).toContain('Un mod de a răspunde')
    expect(text()).toContain('Poveste: Refacerea rapoartelor')
    expect(text()).toContain('Se potrivește parțial')
    expect(button('Nu pot susține asta: They cut the month-end close by a day.')).toBeTruthy()
    document.body.innerHTML = ''
    await mountPage(PrepAnswer, { props: { question: question({ source: 'round', story: null, fit: 'none' }), story: '' } })
    expect(text()).toContain('Obișnuită pentru etapa asta')
    expect(text()).toContain('Încă nicio poveste de-a ta nu se potrivește.')
  })
})

describe('ClaimSentences', () => {
  it('lets each sentence be refused, and holds the buttons while one is being refused', async () => {
    const { wrapper } = await mountPage(ClaimSentences, { props: { sentences: ['One.', 'Two.'] } })
    await click(button('I can\'t defend this: Two.'))
    expect(wrapper.findComponent(ClaimSentences).emitted('refuse')).toEqual([['Two.']])
    document.body.innerHTML = ''
    setLocale('ro')
    await mountPage(ClaimSentences, { props: { sentences: ['Unu.'], busy: true } })
    expect(button('Nu pot susține asta: Unu.').disabled).toBe(true)
    expect(button('Nu pot susține asta: Unu.').textContent).toContain('Nu pot susține asta')
  })
})
