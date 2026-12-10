import { A2UI_VERSION, PRACTICE_CATALOG, type SurfaceComponent, type SurfaceMessage } from '@/features/a2ui/protocol'
import type { Profile } from '@/features/profile/api/profile.schema'
import { bulletLine } from '@/features/profile/skills'

export type Verdict = 'strong' | 'solid' | 'gap'
export interface PracticeQuestion { text: string, why: string, source: 'ad' | 'round' | undefined }
export interface PracticeFeedback { verdict: Verdict, landed: string[], sharpen: string[], stronger: string[] }

const WORDS = {
  en: {
    landed: 'You answered the question directly and said what you did.',
    sharpen: 'Lead with the result, then say how you got there.',
    point: (role: string, company: string) => `As ${role} at ${company}, I own this work.`,
  },
  ro: {
    landed: 'Ai răspuns direct la întrebare și ai spus ce ai făcut.',
    sharpen: 'Începe cu rezultatul, apoi spune cum ai ajuns acolo.',
    point: (role: string, company: string) => `Ca ${role} la ${company}, mă ocup de asta.`,
  },
}

/**
 * The feedback the in-memory cv service writes in place of Claude: the verdict from the answer's length, and the
 * stronger answer from the profile's first role, so none is left without a profile fact.
 */
export function practiceFeedback(answer: string, profile: Profile, language: 'en' | 'ro'): PracticeFeedback {
  const words = WORDS[language]
  const length = answer.trim().length
  const verdict: Verdict = length >= 160 ? 'strong' : length >= 40 ? 'solid' : 'gap'
  const role = profile.experience[0]
  const bullet = role?.bullets[0]
  return {
    verdict,
    landed: verdict === 'gap' ? [] : [words.landed],
    sharpen: verdict === 'strong' ? [] : [words.sharpen],
    stronger: role && bullet ? [words.point(role.role, role.company), bulletLine(bullet)] : [],
  }
}

const message = (body: object) => ({ version: A2UI_VERSION, ...body }) as SurfaceMessage
const label = (key: string) => ({ '@path': `/labels/${key}` })
const button = (id: string, name: string, variant: 'primary' | 'borderless', context?: Record<string, { '@path': string }>): SurfaceComponent[] => [
  { id, component: 'Button', child: `${id}-label`, variant, action: { event: context ? { name, context } : { name } } },
  { id: `${id}-label`, component: 'Text', text: label(name === 'submit_answer' ? 'submit' : name) },
]
const screen = (surfaceId: string, children: string[], components: SurfaceComponent[]) =>
  message({ updateComponents: { surfaceId, components: [{ id: 'root', component: 'Column', children }, ...components] } })
const question = (item: PracticeQuestion, number: number, total: number): SurfaceComponent =>
  ({ id: 'question', component: 'PracticeQuestion', number, total, text: item.text, why: item.why, ...(item.source ? { source: item.source } : {}) })
const said = (answer: string): SurfaceComponent => ({ id: 'said', component: 'Text', text: answer })
const actions = (names: SurfaceComponent[][]): SurfaceComponent[] =>
  [{ id: 'actions', component: 'Row', children: names.map(group => group[0]!.id) }, ...names.flat()]

export const practiceSurface = (sessionId: string) => `practice-${sessionId}`
export const createSurface = (surfaceId: string) => message({ createSurface: { surfaceId, catalogId: PRACTICE_CATALOG } })

export const askScreen = (surfaceId: string, item: PracticeQuestion, number: number, total: number) => [
  screen(surfaceId, ['question', 'answer', 'actions'], [
    question(item, number, total),
    { id: 'answer', component: 'TextField', label: label('answer'), value: { '@path': '/answer' }, placeholder: label('answerPlaceholder'), variant: 'longText' },
    ...actions([button('submit', 'submit_answer', 'primary', { answer: { '@path': '/answer' } }), button('skip', 'skip', 'borderless'), button('finish', 'finish', 'borderless')]),
  ]),
  message({ updateDataModel: { surfaceId, path: '/answer', value: '' } }),
]

export const thinkingScreen = (surfaceId: string, item: PracticeQuestion, number: number, total: number, answer: string) => [
  screen(surfaceId, ['question', 'said', 'status'], [question(item, number, total), said(answer), { id: 'status', component: 'PracticeStatus', state: 'thinking' }]),
]

export const feedbackScreen = (surfaceId: string, item: PracticeQuestion, number: number, total: number, answer: string, feedback: PracticeFeedback) => [
  screen(surfaceId, ['question', 'said', 'feedback', 'actions'], [
    question(item, number, total), said(answer), { id: 'feedback', component: 'AnswerFeedback', ...feedback },
    ...actions([button('next', 'next', 'primary'), button('finish', 'finish', 'borderless')]),
  ]),
]

export const failedScreen = (surfaceId: string, item: PracticeQuestion, number: number, total: number, answer: string, reason: string) => [
  screen(surfaceId, ['question', 'said', 'status', 'actions'], [
    question(item, number, total), said(answer), { id: 'status', component: 'PracticeStatus', state: 'failed', reason },
    ...actions([button('retry', 'retry', 'primary'), button('skip', 'skip', 'borderless'), button('finish', 'finish', 'borderless')]),
  ]),
]

export const summaryScreen = (surfaceId: string, items: { number: number, text: string, verdict: Verdict | 'skipped' }[]) => [
  screen(surfaceId, ['summary'], [{ id: 'summary', component: 'PracticeSummary', items }]),
]
