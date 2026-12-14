import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import type { InterviewPrep } from '@/features/cv/api/cv.schema'
import { button, click, input, mountPage, settle, type, useServices } from '@/test/crashr'
import { seedId } from '@/test/jobs-seed'
import { emptyProfile, sampleProfile } from '@/test/profile-service'
import InterviewPrepPage from './InterviewPrepPage.vue'

const text = () => document.body.textContent ?? ''
const all = (selector: string) => [...document.querySelectorAll<HTMLElement>(selector)]
const one = (selector: string) => document.querySelector<HTMLElement>(selector)
const selected = () => one('[role="tab"][aria-selected="true"]')?.textContent
const days = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString()

const POINT = 'As DevOps Engineer at Verde Cloud, this is work I do every week.'
const BULLET = 'Built and maintained deployment pipelines for internal services.'

beforeEach(() => {
  URL.createObjectURL = vi.fn(() => 'blob:interview')
  URL.revokeObjectURL = vi.fn()
  HTMLAnchorElement.prototype.click = vi.fn()
})

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
  localStorage.clear()
  vi.clearAllMocks()
})

type Services = ReturnType<typeof useServices>

async function open(options: Parameters<typeof useServices>[1] = {}, profile = sampleProfile(), { at = '', before = (_: Services) => {} } = {}) {
  const services = useServices(profile, options)
  before(services)
  const page = await mountPage(InterviewPrepPage, { at: `/jobs/${seedId(1)}/interview${at}`, props: { id: seedId(1) } })
  return { ...services, ...page }
}

async function refetch(queryClient: Awaited<ReturnType<typeof open>>['queryClient']) {
  await queryClient.invalidateQueries({ queryKey: ['cv'] })
  await settle()
}

/** Asks for the prep, then reads it again as the page's polling would. */
async function writePrep(queryClient: Awaited<ReturnType<typeof open>>['queryClient'], label = 'Write my interview prep') {
  await click(button(label))
  await refetch(queryClient)
}

const key = (round: string, language = 'en') => `${seedId(1)}:${language}:${round}`

describe('InterviewPrepPage', () => {
  it('writes the technical round by default: answers from the profile, the story each uses, and the ad\'s checklist', async () => {
    const { cvs, queryClient } = await open({ interviewWriting: 1 })
    expect(selected()).toBe('Technical')
    expect(one('[data-test="interview-pack"]')!.textContent).toContain('Peers check the ad\'s stack')
    expect(one('[data-test="hr-card"]')).toBeNull()
    const checklist = one('[data-test="tech-checklist"]')!
    expect(all('[data-test="tech-topic"]')[0]!.textContent).toContain('Snowflake')
    expect(checklist.textContent).toContain('Design and administer Snowflake databases')
    expect(text()).toContain('Every claim cites the facts it rests on')

    await click(button('Write my interview prep'))
    expect(one('[data-test="interview-writing"]')!.textContent).toContain('checking every sentence against your profile')
    await refetch(queryClient)
    expect(one('[data-test="interview-writing"]')).toBeTruthy()
    await refetch(queryClient)

    const prep = cvs.preps.get(key('technical'))!.prep
    expect(prep.round).toBe('technical')
    const questions = all('[data-test="interview-question"]')
    expect(questions).toHaveLength(prep.questions.length)
    expect(questions[0]!.textContent).toContain('The role')
    expect(questions[0]!.querySelector('[data-test="question-source"]')!.textContent).toBe('From the ad')
    expect(questions[0]!.querySelector('[data-test="question-answer"]')!.textContent).toContain(POINT)
    expect(questions[0]!.querySelector('[data-test="question-story"]')!.textContent).toContain(`Story: ${BULLET}`)
    expect(questions[0]!.querySelector('[data-test="question-story"]')!.textContent).toContain('Strong fit')
    expect(questions[1]!.textContent).toContain('Partial fit')
    const usual = questions.find(item => item.textContent?.includes('broke in production'))!
    expect(usual.querySelector('[data-test="question-source"]')!.textContent).toBe('Usual for this round')
    expect(usual.textContent).toContain('No story of yours fits this yet.')
    expect(one('[data-test="interview-stories"]')).toBeNull()
    expect(cvs.banks.get('en')!.bank.stories.length).toBeGreaterThan(0)
    expect(one('[data-test="interview-ask"]')!.textContent).toContain('What would the first three months in this role look like?')
    expect(one('[data-test="interview-footer"]')!.textContent).toBe('Written by Claude (Sonnet 5.5) from your profile and the job ad.')
    expect(one('[data-test="interview-pitch"]')).toBeNull()
  })

  it('opens the round of the next interview scheduled for the job', async () => {
    await open({}, sampleProfile(), {
      at: '?round=manager',
      before: ({ applications }) => {
        applications.track(seedId(1), 'saved', 'applied')
        applications.addInterview(seedId(1), { round: 'final', format: 'video', starts_at: days(-3), minutes: 60 })
        applications.addInterview(seedId(1), { round: 'manager', format: 'video', starts_at: days(9), minutes: 60 })
        applications.addInterview(seedId(1), { round: 'hr', format: 'phone', starts_at: days(2), minutes: 30 })
      },
    })
    expect(selected()).toBe('HR')
    expect(one('[data-test="hr-card"]')).toBeTruthy()
    expect(one('[data-test="tech-checklist"]')).toBeNull()
  })

  it('opens the round the link asks for when no interview is scheduled', async () => {
    await open({}, sampleProfile(), { at: '?round=manager' })
    expect(selected()).toBe('Manager')
    expect(one('[data-test="hr-card"]')).toBeNull()
    expect(one('[data-test="tech-checklist"]')).toBeNull()
  })

  it('writes each round on its own, with the pitch and the HR card for the HR round', async () => {
    const { cvs, queryClient } = await open()
    await writePrep(queryClient)
    await click(one('[data-test="round-hr"]')!)
    await settle()
    expect(selected()).toBe('HR')
    expect(one('[data-test="interview-write"]')).toBeTruthy()
    const card = one('[data-test="hr-card"]')!
    expect(card.querySelector('[data-test="hr-notice"]')!.textContent).toContain('Your notice period is 4 weeks.')
    expect(card.querySelector('[data-test="hr-salary"]')!.textContent).toContain('Ask for the role\'s salary band first.')
    await writePrep(queryClient)
    expect(cvs.preps.has(key('technical'))).toBe(true)
    expect(cvs.preps.get(key('hr'))!.prep.pitch).toEqual(['I work as DevOps Engineer at Verde Cloud.', BULLET])
    expect(one('[data-test="interview-pitch"]')!.textContent).toContain('I work as DevOps Engineer at Verde Cloud.')
    expect(one('[data-test="interview-practice"]')!.getAttribute('href')).toBe(`/jobs/${seedId(1)}/practice?round=hr`)
    await click(one('[data-test="round-technical"]')!)
    await settle()
    expect(one('[data-test="interview-pitch"]')).toBeNull()
    expect(all('[data-test="interview-question"]').length).toBeGreaterThan(0)
    await click(one('[data-test="round-final"]')!)
    await settle()
    expect(one('[data-test="hr-card"]')).toBeTruthy()
    expect(one('[data-test="interview-write"]')).toBeTruthy()
  })

  it('takes out a sentence the person cannot defend, and never writes it again', async () => {
    const { cvs, queryClient } = await open({}, sampleProfile(), { at: '?round=hr' })
    await writePrep(queryClient)
    const id = cvs.preps.get(key('hr'))!.prep.id
    const sent: unknown[] = []
    server.events.on('request:start', ({ request }) => {
      if (request.method === 'POST' && request.url.endsWith('/refused-claims')) void request.clone().json().then(body => sent.push(body))
    })
    await click(button(`I can't defend this: ${POINT}`))
    await settle()
    server.events.removeAllListeners('request:start')
    expect(sent).toEqual([{ text: POINT, interview_prep_id: id }])
    expect(cvs.refusedClaims.map(claim => claim.text)).toEqual([POINT])
    expect(text()).not.toContain(POINT)
    expect(all('[data-test="interview-question"]')[0]!.textContent).toContain(BULLET)

    await click(button('I can\'t defend this: I work as DevOps Engineer at Verde Cloud.'))
    await settle()
    expect(one('[data-test="interview-pitch"]')!.textContent).not.toContain('I work as DevOps Engineer')

    await click(button('Write again'))
    await refetch(queryClient)
    expect(cvs.preps.get(key('hr'))!.prep.questions[0]!.answer).toEqual([BULLET])
    expect(text()).not.toContain(POINT)
  })

  it('says when a sentence could not be taken out', async () => {
    const { queryClient } = await open()
    await writePrep(queryClient)
    server.use(http.post('*/api/cv/v1/refused-claims', () => HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })))
    await click(button(`I can't defend this: ${POINT}`))
    await settle()
    expect(one('[role="alert"]')!.textContent).toBe('Could not take that sentence out. Try again.')
    expect(text()).toContain(POINT)
  })

  it('saves an answer to a missing fact as a note of the role it is about', async () => {
    const { profile, queryClient } = await open()
    await writePrep(queryClient)
    const question = all('[data-test="interview-question"]').find(item => item.textContent?.includes('broke in production'))!
    const card = question.querySelector<HTMLElement>('[data-test="missing-fact"]')!
    expect(card.textContent).toContain('A time you fixed an outage')
    expect(card.querySelector('[aria-pressed="true"]')!.textContent).toBe('Verde Cloud')
    await type(card.querySelector('textarea')!, 'Restored the billing database from backup after a failed migration.')
    await click([...card.querySelectorAll('button')].find(item => item.textContent === 'Save to my profile')!)
    await settle()
    expect(profile.experience[0]!.notes.map(note => note.text)).toContain('Restored the billing database from backup after a failed migration.')
    expect(card.querySelector('[data-test="missing-saved"]')!.textContent).toBe('Saved to DevOps Engineer at Verde Cloud. Write again to use it.')
  })

  it('says when an answer could not be saved', async () => {
    const { queryClient } = await open()
    await writePrep(queryClient)
    server.use(http.put('*/api/profile/v1/profiles/me/experience/:id', () => HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })))
    const card = all('[data-test="missing-fact"]').find(item => item.textContent?.includes('broke in production'))!
    await type(card.querySelector('textarea')!, 'An answer')
    await click([...card.querySelectorAll('button')].find(item => item.textContent === 'Save to my profile')!)
    await settle()
    expect(card.querySelector('[role="alert"]')!.textContent).toBe('Could not save your answer. Try again.')
  })

  it('keeps the person\'s edits, and asks before writing over them', async () => {
    const { cvs, queryClient } = await open({}, sampleProfile(), { at: '?round=hr' })
    await writePrep(queryClient)
    await click(button('Edit'))
    await type(input('Question 1'), 'Why this role, and why now?')
    await type(input('Answer to question 1, one sentence a line'), 'I build pipelines.\n\nI keep them fast.')
    await type(input('Your pitch, one sentence a line'), 'I am a DevOps engineer.')
    await click(all('[data-test="interview-ask"] button').find(item => item.textContent === 'Remove')!)
    await click(button('Save'))
    await settle()
    const saved = cvs.preps.get(key('hr'))!.prep
    expect(saved.questions[0]!.text).toBe('Why this role, and why now?')
    expect(saved.questions[0]!.answer).toEqual(['I build pipelines.', 'I keep them fast.'])
    expect(saved.pitch).toEqual(['I am a DevOps engineer.'])
    expect(saved.ask).toEqual([])
    expect(saved.edited_at).not.toBeNull()
    expect(text()).toContain('Why this role, and why now?')
    expect(text()).toContain('I keep them fast.')
    expect(one('[data-test="interview-footer"]')!.textContent).toContain('You edited it since.')

    await click(button('Write again'))
    expect(one('[role="alert"]')!.textContent).toContain('Writing again replaces your edits.')
    await click(button('Replace my edits'))
    await refetch(queryClient)
    expect(cvs.preps.get(key('hr'))!.prep.edited_at).toBeNull()
    expect(text()).not.toContain('Why this role, and why now?')
  })

  it('says when the edits could not be saved', async () => {
    const { queryClient } = await open()
    await writePrep(queryClient)
    server.use(http.put('*/api/cv/v1/interview-prep/:id', () => HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })))
    await click(button('Edit'))
    await click(button('Save'))
    await settle()
    expect(text()).toContain('Could not save your edits. Try again.')
    await click(button('Cancel'))
    expect(button('Edit')).toBeTruthy()
  })

  it('says what the service would refuse in the edits, before sending them', async () => {
    const { cvs, queryClient } = await open()
    await writePrep(queryClient)
    const before = cvs.preps.get(key('technical'))!.prep
    await click(button('Edit'))
    const problem = () => one('[data-test="interview-edit-problem"]')?.textContent ?? null
    await type(input('Answer to question 1, one sentence a line'), 'x'.repeat(501))
    expect(problem()).toBe('The answer to question 1 must fit in 8 lines of at most 500 characters. Break a long line with Enter.')
    expect(button('Save').disabled).toBe(true)
    await type(input('Answer to question 1, one sentence a line'), 'I build pipelines.')
    await type(input('Question 1'), '  ')
    expect(problem()).toBe('Question 1 has no text. Write it or remove the question.')
    await click(button('Save'))
    expect(cvs.preps.get(key('technical'))!.prep).toEqual(before)
    await type(input('Question 1'), 'Why us?')
    expect(problem()).toBeNull()
  })

  it('downloads the prep as PDF and DOCX in the person\'s template, and says when it cannot', async () => {
    localStorage.setItem('hoply.cv.template', 'modern')
    const { cvs, queryClient } = await open()
    await writePrep(queryClient)
    await click(button('Download the interview prep as PDF'))
    await click(button('Download the interview prep as DOCX'))
    await settle()
    expect(cvs.prepFiles.map(file => [file.format, file.template])).toEqual([['pdf', 'modern'], ['docx', 'modern']])
    server.use(http.get('*/api/cv/v1/interview-prep/:id/file', () => HttpResponse.json({ error: { code: 'X' } }, { status: 503 })))
    await click(button('Download the interview prep as PDF'))
    await settle()
    expect(text()).toContain('Could not make the file. Try again.')
  })

  it('says why there is no prep without Claude, and offers to try again', async () => {
    await open({ interviewFailure: 'usage_limit' })
    await click(button('Write my interview prep'))
    expect(one('[data-test="interview-failed"]')!.textContent).toBe('Claude reached its usage limit.')
    expect(button('Try again')).toBeTruthy()
    document.body.innerHTML = ''
    await open({ interviewFailure: 'off' })
    await click(button('Write my interview prep'))
    expect(one('[data-test="interview-failed"]')!.textContent).toBe('The service is set to write without Claude, and an interview prep needs Claude.')
  })

  it('sends a profile that says too little to be completed first', async () => {
    await open({}, emptyProfile())
    expect(one('[data-test="interview-write"]')).toBeNull()
  })

  it('still shows a version 1 prep, with its own stories, as the other round', async () => {
    const v1: InterviewPrep = {
      id: 'p1', job_id: seedId(1), language: 'en', round: 'other', status: 'ready', reason: '', limit_until: null, model: 'claude-sonnet-5-5', refused: 0,
      pitch: [],
      questions: [{ id: 'q1', kind: 'role', source: null, text: 'Why this team?', why: '', answer: [], story: 's1', fit: 'none', facts: [] }],
      stories: [{ id: 's1', title: 'The pipeline rebuild', from: 'DevOps Engineer at Verde Cloud', about: '', situation: 'Slow builds.', task: 'Make them fast.', action: 'Cached layers.', result: 'Builds took 4 minutes.', facts: ['E1.B1'] }],
      ask: [], missing: [], sources: { 'E1.B1': BULLET }, edited_at: null, updated_at: null,
    }
    await open({}, sampleProfile(), { at: '?round=other', before: ({ cvs }) => { cvs.preps.set(key('other'), { prep: v1, pending: 0 }) } })
    expect(selected()).toBe('Other')
    const question = one('[data-test="interview-question"]')!
    expect(question.querySelector('[data-test="question-source"]')).toBeNull()
    expect(question.querySelector('a')!.getAttribute('href')).toContain('#story-s1')
    expect(question.textContent).toContain('Story: The pipeline rebuild')
    const story = one('[data-test="interview-story"]')!
    expect(story.id).toBe('story-s1')
    for (const label of ['Situation', 'Task', 'Action', 'Result']) expect(story.textContent).toContain(label)
    expect(story.querySelector('[data-test="story-sources"]')!.textContent).toContain(BULLET)
  })

  it('links to the story bank, and each story an answer uses to its place there', async () => {
    const { queryClient } = await open()
    await writePrep(queryClient)
    expect(button('Your story bank').getAttribute('href')).toBe('/stories')
    expect(one('[data-test="question-story"] a')!.getAttribute('href')).toBe('/stories#story-st1')
  })

  it('writes and shows the prep in Romanian when the app speaks Romanian', async () => {
    setLocale('ro')
    const { cvs, queryClient } = await open({}, sampleProfile(), { at: '?round=hr' })
    expect(selected()).toBe('HR')
    expect(all('[role="tab"]').map(tab => tab.textContent)).toEqual(['HR', 'Tehnic', 'Manager', 'Final', 'Altul'])
    expect(one('[data-test="hr-card"]')!.textContent).toContain('Preavizul tău e de 4 săptămâni.')
    await writePrep(queryClient, 'Scrie pregătirea pentru interviu')
    expect(cvs.preps.has(key('hr', 'ro'))).toBe(true)
    expect(text()).toContain('Întrebări probabile')
    expect(text()).toContain('Prezentarea ta')
    expect(text()).toContain('Lucrez ca DevOps Engineer la Verde Cloud.')
    expect(one('[data-test="question-source"]')!.textContent).toBe('Din anunț')
    expect(text()).toContain('Obișnuită pentru etapa asta')
    expect(text()).toContain('Se potrivește bine')
    expect(text()).toContain('Povestește-ne despre o dată când ceva s-a stricat în producție.')
    expect(button('Nu pot susține asta: Lucrez ca DevOps Engineer la Verde Cloud.')).toBeTruthy()
    expect(one('[data-test="interview-footer"]')!.textContent).toBe('Scrisă de Claude (Sonnet 5.5) pe baza profilului tău și a anunțului.')
    await click(one('[data-test="round-technical"]')!)
    await settle()
    expect(one('[data-test="tech-checklist"]')!.textContent).toContain('Listă tehnică')
  })
})
