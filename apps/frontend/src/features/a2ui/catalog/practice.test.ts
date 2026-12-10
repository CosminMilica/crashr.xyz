import { afterEach, describe, expect, it, vi } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { button, mountPage, settle } from '@/test/crashr'
import { askScreen, createSurface, failedScreen, feedbackScreen, summaryScreen, thinkingScreen } from '@/test/cv-engine/practice'
import A2uiSurface from '../A2uiSurface.vue'
import { createProcessor } from '../processor'
import { practiceCatalog, practiceLabels } from './practice'

const SURFACE = 'practice-7'
const QUESTION = { text: 'How have you used Terraform in your work?', why: 'The ad asks for Terraform.', source: 'ad' as const }
const FEEDBACK = { verdict: 'solid' as const, landed: ['You named the tool.'], sharpen: ['Lead with the result.'], stronger: ['As DevOps Engineer at Verde Cloud, I own this work.', 'Cut deploy time by 40%.'] }
const part = (name: string) => document.querySelector<HTMLElement>(`[data-test="${name}"]`)

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

async function show(messages: unknown[]) {
  const processor = createProcessor(practiceLabels)
  processor.applyAll([createSurface(SURFACE), ...messages].map((message, index) => ({ seq: index + 1, message })))
  expect(processor.state.errors).toEqual([])
  const onAction = vi.fn()
  await mountPage(A2uiSurface, { props: { processor, catalog: practiceCatalog, onAction } })
  return { processor, onAction }
}

describe('the practice catalog', () => {
  it('asks a question: where it comes from, why they ask, and the answer box', async () => {
    await show(askScreen(SURFACE, QUESTION, 2, 6))
    const question = part('practice-question')!
    expect(question.textContent).toContain('Question 2 of 6')
    expect(question.textContent).toContain('From the ad')
    expect(question.querySelector('h2')!.textContent).toBe(QUESTION.text)
    expect(question.textContent).toContain('Why they may ask: The ad asks for Terraform.')
    for (const name of ['Send my answer', 'Skip', 'Finish']) expect(button(name)).toBeTruthy()
  })

  it('leaves out the source and the reason when the question has none', async () => {
    await show(askScreen(SURFACE, { text: 'Tell us about yourself.', why: '', source: undefined }, 1, 1))
    expect(part('practice-question')!.textContent).not.toContain('Why they may ask')
    expect(part('practice-question')!.textContent).not.toContain('From the ad')
  })

  it('shows Claude reading the answer, then the feedback with a stronger answer from the facts', async () => {
    const { processor } = await show(thinkingScreen(SURFACE, QUESTION, 1, 6, 'I used it a lot.'))
    expect(part('practice-thinking')!.getAttribute('role')).toBe('status')
    expect(part('practice-thinking')!.textContent).toContain('Claude is reading your answer')
    feedbackScreen(SURFACE, QUESTION, 1, 6, 'I used it a lot.', FEEDBACK).forEach((message, index) => processor.applyAll([{ seq: 10 + index, message }]))
    await settle()
    expect(part('practice-thinking')).toBeNull()
    const feedback = part('practice-feedback')!
    expect(feedback.querySelector('[data-test="practice-verdict"]')!.textContent).toContain('Solid')
    expect(part('practice-landed')!.textContent).toContain('What landed')
    expect(part('practice-landed')!.textContent).toContain('You named the tool.')
    expect(part('practice-sharpen')!.textContent).toContain('Lead with the result.')
    expect(part('practice-stronger')!.textContent).toContain('As DevOps Engineer at Verde Cloud, I own this work. Cut deploy time by 40%.')
    expect(button('Next question')).toBeTruthy()
  })

  it('leaves out the parts of the feedback that are empty', async () => {
    await show(feedbackScreen(SURFACE, QUESTION, 1, 6, 'I used it.', { verdict: 'gap', landed: [], sharpen: [], stronger: [] }))
    expect(part('practice-verdict')!.textContent).toContain('Needs work')
    expect(part('practice-landed')).toBeNull()
    expect(part('practice-sharpen')).toBeNull()
    expect(part('practice-stronger')).toBeNull()
  })

  it('says why there is no feedback, with Try again', async () => {
    await show(failedScreen(SURFACE, QUESTION, 1, 6, 'I used it.', 'usage_limit'))
    expect(part('practice-failed')!.textContent).toContain('No feedback this time')
    expect(part('practice-failed')!.textContent).toContain('Claude reached its usage limit.')
    expect(button('Try again')).toBeTruthy()
  })

  it('names the reasons it knows, and any other as a failed answer', async () => {
    for (const [reason, words] of [['off', 'practice needs Claude'], ['something', 'Claude could not answer this time.']] as const) {
      await show(failedScreen(SURFACE, QUESTION, 1, 6, 'I used it.', reason))
      expect(part('practice-failed')!.textContent).toContain(words)
      document.body.innerHTML = ''
    }
  })

  it('sums up the session with each question\'s verdict, in Romanian too', async () => {
    setLocale('ro')
    await show(summaryScreen(SURFACE, [{ number: 1, text: 'Why us?', verdict: 'strong' }, { number: 2, text: 'Why now?', verdict: 'skipped' }]))
    expect(part('practice-summary')!.textContent).toContain('Cum a mers')
    const items = [...document.querySelectorAll('[data-test="practice-summary-item"]')].map(item => [...item.children].map(child => child.textContent!.trim()))
    expect(items).toEqual([['1. Why us?', 'Puternic'], ['2. Why now?', 'Sărită']])
  })
})
