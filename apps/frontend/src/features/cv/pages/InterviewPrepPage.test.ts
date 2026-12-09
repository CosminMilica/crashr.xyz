import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { button, click, input, mountPage, settle, type, useServices } from '@/test/crashr'
import { seedId } from '@/test/jobs-seed'
import { emptyProfile, sampleProfile } from '@/test/profile-service'
import InterviewPrepPage from './InterviewPrepPage.vue'

const text = () => document.body.textContent ?? ''
const all = (selector: string) => [...document.querySelectorAll<HTMLElement>(selector)]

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

async function open(options: Parameters<typeof useServices>[1] = {}, profile = sampleProfile()) {
  const services = useServices(profile, options)
  const page = await mountPage(InterviewPrepPage, { at: `/jobs/${seedId(1)}/interview`, props: { id: seedId(1) } })
  return { ...services, ...page }
}

async function refetch(queryClient: Awaited<ReturnType<typeof open>>['queryClient']) {
  await queryClient.invalidateQueries({ queryKey: ['cv', 'interview-prep'] })
  await settle()
}

/** Asks for the prep, then reads it again as the page's polling would. */
async function writePrep(queryClient: Awaited<ReturnType<typeof open>>['queryClient'], label = 'Write my interview prep') {
  await click(button(label))
  await refetch(queryClient)
}

describe('InterviewPrepPage', () => {
  it('writes the prep, shows its questions, stories and questions to ask, and what rests on what', async () => {
    const { cvs, queryClient } = await open({ interviewWriting: 1 })
    expect(text()).toContain('Every claim cites the facts it rests on')
    await click(button('Write my interview prep'))
    expect(document.querySelector('[data-test="interview-writing"]')!.textContent).toContain('checking every sentence against your profile')
    await refetch(queryClient)
    expect(document.querySelector('[data-test="interview-writing"]')).toBeTruthy()
    await refetch(queryClient)

    const prep = cvs.preps.get(`${seedId(1)}:en`)!.prep
    expect(all('[data-test="interview-question"]')).toHaveLength(prep.questions.length)
    expect(all('[data-test="interview-question"]')[0]!.textContent).toContain('The role')
    expect(text()).toContain('Answer with: Built and maintained deployment pipelines for internal services.')
    expect(text()).toContain('No story for this yet. See We need from you.')
    const story = document.querySelector('[data-test="interview-story"]')!
    expect(story.textContent).toContain('From DevOps Engineer at Verde Cloud')
    for (const label of ['Situation', 'Task', 'Action', 'Result']) expect(story.textContent).toContain(label)
    expect(story.querySelector('[data-test="story-sources"]')!.textContent).toContain('Built and maintained deployment pipelines for internal services.')
    expect(document.querySelector('[data-test="interview-ask"]')!.textContent).toContain('What would the first three months in this role look like?')
    expect(document.querySelector('[data-test="interview-footer"]')!.textContent).toBe('Written by Claude (Sonnet 5.5) from your profile and the job ad.')
  })

  it('saves an answer to a missing fact as a note of the role it is about', async () => {
    const { profile, queryClient } = await open()
    await writePrep(queryClient)
    const card = all('[data-test="missing-fact"]').find(item => item.textContent?.includes('broke in production'))!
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
    const { cvs, queryClient } = await open()
    await writePrep(queryClient)
    await click(button('Edit'))
    await type(input('Question 1'), 'Why this role, and why now?')
    await click(all('[data-test="interview-ask"] button').find(item => item.textContent === 'Remove')!)
    await click(button('Save'))
    await settle()
    const saved = cvs.preps.get(`${seedId(1)}:en`)!.prep
    expect(saved.questions[0]!.text).toBe('Why this role, and why now?')
    expect(saved.ask).toEqual([])
    expect(saved.edited_at).not.toBeNull()
    expect(text()).toContain('Why this role, and why now?')
    expect(document.querySelector('[data-test="interview-footer"]')!.textContent).toContain('You edited it since.')

    await click(button('Write again'))
    expect(document.querySelector('[role="alert"]')!.textContent).toContain('Writing again replaces your edits.')
    await click(button('Replace my edits'))
    await refetch(queryClient)
    expect(cvs.preps.get(`${seedId(1)}:en`)!.prep.edited_at).toBeNull()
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
    expect(document.querySelector('[data-test="interview-failed"]')!.textContent).toBe('Claude reached its usage limit.')
    expect(button('Try again')).toBeTruthy()
    document.body.innerHTML = ''
    await open({ interviewFailure: 'off' })
    await click(button('Write my interview prep'))
    expect(document.querySelector('[data-test="interview-failed"]')!.textContent).toBe('The service is set to write without Claude, and an interview prep needs Claude.')
  })

  it('sends a profile that says too little to be completed first', async () => {
    await open({}, emptyProfile())
    expect(document.querySelector('[data-test="interview-write"]')).toBeNull()
  })

  it('writes and shows the prep in Romanian when the app speaks Romanian', async () => {
    setLocale('ro')
    const { cvs, queryClient } = await open()
    await writePrep(queryClient, 'Scrie pregătirea pentru interviu')
    expect(cvs.preps.has(`${seedId(1)}:ro`)).toBe(true)
    expect(text()).toContain('Întrebări probabile')
    expect(text()).toContain('Poveștile tale')
    expect(text()).toContain('Situația')
    expect(text()).toContain('Avem nevoie de la tine')
    expect(text()).toContain('Povestește-ne despre o dată când ceva s-a stricat în producție.')
    expect(document.querySelector('[data-test="interview-footer"]')!.textContent).toBe('Scrisă de Claude (Sonnet 5.5) pe baza profilului tău și a anunțului.')
  })
})
