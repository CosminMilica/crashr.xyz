import { afterEach, describe, expect, it } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { button, click, input, mountPage, settle, type, useServices } from '@/test/crashr'
import { seedId } from '@/test/jobs-seed'
import PracticePage from './PracticePage.vue'

const JOB = seedId(3)
const part = (name: string) => document.querySelector<HTMLElement>(`[data-test="${name}"]`)
const text = () => document.body.textContent ?? ''

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

async function open({ prep = true, round = 'technical', ...options }: Parameters<typeof useServices>[1] & { prep?: boolean, round?: string } = {}) {
  const services = useServices(undefined, options)
  if (prep) services.cvs.writeInterviewPrep(JOB, { language: 'en', round })
  const page = await mountPage(PracticePage, { at: `/jobs/${JOB}/practice?round=${round}`, props: { id: JOB } })
  return { ...services, ...page }
}

async function answer(words: string) {
  await type(input('Your answer'), words)
  await click(button('Send my answer'))
  await settle()
}

describe('PracticePage', () => {
  it('starts from the round\'s prep and goes question by question to the summary', async () => {
    const { cvs } = await open()
    expect(part('practice-empty')!.textContent).toContain('A mock interview, one question at a time')
    expect(text()).toContain('Technical')
    await click(part('practice-start')!)
    await settle()
    const total = cvs.practices[0]!.session.total
    expect(part('practice-question')!.textContent).toContain(`Question 1 of ${total}`)

    await answer('I rebuilt the deployment pipeline and cut release time, then documented it for the team so they could repeat it without me. It took two quarters and saved hours every week.')
    expect(part('practice-verdict')!.textContent).toContain('Strong')
    expect(part('practice-stronger')!.textContent).toContain('As DevOps Engineer at Verde Cloud, I own this work.')
    expect(cvs.practices[0]!.answers[0]).toMatchObject({ verdict: 'strong' })

    await click(button('Next question'))
    await settle()
    expect(part('practice-question')!.textContent).toContain(`Question 2 of ${total}`)
    expect((input('Your answer') as HTMLTextAreaElement).value).toBe('')
    await click(button('Skip'))
    await settle()
    expect(part('practice-question')!.textContent).toContain(`Question 3 of ${total}`)
    await click(button('Finish'))
    await settle()

    const items = [...document.querySelectorAll('[data-test="practice-summary-item"]')]
    expect(items).toHaveLength(total)
    expect(items[0]!.textContent).toContain('Strong')
    expect(items[1]!.textContent).toContain('Skipped')
    await click(part('practice-restart')!)
    await settle()
    expect(cvs.practices).toHaveLength(2)
    expect(part('practice-question')!.textContent).toContain(`Question 1 of ${total}`)
    expect(part('practice-summary')).toBeNull()
  })

  it('shows Claude reading the answer until the feedback comes back', async () => {
    const { queryClient } = await open({ practiceThinking: 2 })
    await click(part('practice-start')!)
    await settle()
    await answer('I used it.')
    expect(part('practice-thinking')).toBeTruthy()
    await queryClient.invalidateQueries({ queryKey: ['cv', 'practice-messages'] })
    await settle()
    expect(part('practice-thinking')).toBeTruthy()
    await queryClient.invalidateQueries({ queryKey: ['cv', 'practice-messages'] })
    await settle()
    expect(part('practice-thinking')).toBeNull()
    expect(part('practice-verdict')!.textContent).toContain('Needs work')
  })

  it('says why there is no feedback and lets the person try again or skip', async () => {
    const { cvs } = await open({ practiceFailure: 'usage_limit' })
    await click(part('practice-start')!)
    await settle()
    await answer('I used it a lot, every day, for two years.')
    expect(part('practice-failed')!.textContent).toContain('Claude reached its usage limit.')
    await click(button('Try again'))
    await settle()
    expect(cvs.practices[0]!.session.status).toBe('failed')
    await click(button('Skip'))
    await settle()
    expect(part('practice-question')!.textContent).toContain('Question 2 of')
  })

  it('asks for the round\'s prep first when there is none', async () => {
    await open({ prep: false, round: 'hr' })
    expect(text()).toContain('HR')
    await click(part('practice-start')!)
    await settle()
    expect(part('practice-needs-prep')!.textContent).toContain('Write the interview prep for this round first')
    expect(part('practice-open-prep')!.getAttribute('href')).toBe(`/jobs/${JOB}/interview?round=hr`)
  })

  it('says when the practice could not be started', async () => {
    await open()
    server.use(http.post('*/api/cv/v1/jobs/:jobId/practice', () => HttpResponse.json({}, { status: 500 })))
    await click(part('practice-start')!)
    await settle()
    expect(text()).toContain('Could not start the practice. Try again.')
  })

  it('says when an action could not be sent', async () => {
    await open()
    await click(part('practice-start')!)
    await settle()
    server.use(http.post('*/api/cv/v1/practice/:id/actions', () => HttpResponse.json({}, { status: 500 })))
    await click(button('Skip'))
    await settle()
    expect(part('practice-act-failed')!.textContent).toContain('Could not send that. Try again.')
  })

  it('says when the practice could not be loaded', async () => {
    await open()
    server.use(http.get('*/api/cv/v1/jobs/:jobId/practice', () => HttpResponse.json({}, { status: 500 })))
    document.body.innerHTML = ''
    await mountPage(PracticePage, { at: `/jobs/${JOB}/practice`, props: { id: JOB } })
    expect(text()).toContain('Could not load the practice.')
  })

  it('speaks Romanian: the app\'s words follow the app, the questions the session', async () => {
    setLocale('ro')
    const services = useServices()
    services.cvs.writeInterviewPrep(JOB, { language: 'ro', round: 'technical' })
    await mountPage(PracticePage, { at: `/jobs/${JOB}/practice`, props: { id: JOB } })
    await click(button('Începe exercițiul'))
    await settle()
    expect(part('practice-question')!.textContent).toContain('Întrebarea 1 din')
    expect(button('Trimite răspunsul').disabled).toBe(true)
    expect(input('Răspunsul tău')).toBeTruthy()
    expect(services.cvs.practices[0]!.session.language).toBe('ro')
  })
})
