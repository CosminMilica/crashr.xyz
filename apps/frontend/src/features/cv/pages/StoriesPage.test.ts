import { afterEach, describe, expect, it } from 'vitest'
import { http, HttpResponse } from 'msw'
import { server } from '@/shared/mocks/node'
import { setLocale } from '@/features/common/i18n'
import { button, click, input, mountPage, settle, type, useServices } from '@/test/crashr'
import { emptyProfile, sampleProfile } from '@/test/profile-service'
import StoriesPage from './StoriesPage.vue'

const text = () => document.body.textContent ?? ''
const stories = () => [...document.querySelectorAll<HTMLElement>('[data-test="story"]')]
const FIRST = 'Built and maintained deployment pipelines for internal services.'

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

async function open(options: Parameters<typeof useServices>[1] = {}, profile = sampleProfile()) {
  const services = useServices(profile, options)
  const page = await mountPage(StoriesPage, { at: '/stories' })
  return { ...services, ...page }
}

async function writeBank(queryClient: Awaited<ReturnType<typeof open>>['queryClient'], label = 'Write my stories') {
  await click(button(label))
  await queryClient.invalidateQueries({ queryKey: ['cv', 'stories'] })
  await settle()
}

describe('StoriesPage', () => {
  it('writes the story bank and shows each story in STAR form with what was learned', async () => {
    const { cvs, queryClient } = await open({ storyWriting: 1 })
    expect(text()).toContain('STAR stories written once from your profile')
    await click(button('Write my stories'))
    expect(document.querySelector('[data-test="stories-writing"]')!.textContent).toContain('Claude is writing your stories')
    await queryClient.invalidateQueries({ queryKey: ['cv', 'stories'] })
    await settle()
    expect(document.querySelector('[data-test="stories-writing"]')).toBeTruthy()
    await queryClient.invalidateQueries({ queryKey: ['cv', 'stories'] })
    await settle()
    expect(stories()).toHaveLength(cvs.banks.get('en')!.bank.stories.length)
    const story = stories()[0]!
    expect(story.id).toBe('story-st1')
    expect(story.querySelector('h2')!.textContent).toBe(FIRST)
    expect(story.textContent).toContain('From DevOps Engineer at Verde Cloud')
    for (const label of ['Situation', 'Task', 'Action', 'Result', 'What I learned']) expect(story.textContent).toContain(label)
    expect(story.querySelector('[data-test="story-rewrite"]')).toBeNull()
  })

  it('saves the person\'s own words, and keeps them when the bank is written again', async () => {
    const { cvs, queryClient } = await open()
    await writeBank(queryClient)
    await click(button(`Edit ${FIRST}`))
    await type(input('Title'), 'The pipeline rebuild')
    await type(input('What I learned'), 'Small steps ship faster.')
    await click(button('Save'))
    await settle()
    const saved = cvs.banks.get('en')!.bank.stories.find(story => story.id === 'st1')!
    expect(saved).toMatchObject({ title: 'The pipeline rebuild', reflection: 'Small steps ship faster.', status: 'ok' })
    expect(saved.edited_at).not.toBeNull()
    expect(stories()[0]!.textContent).toContain('Edited by you')
    expect(stories()[0]!.textContent).toContain('Small steps ship faster.')

    await writeBank(queryClient, 'Write again')
    expect(cvs.banks.get('en')!.bank.stories.find(story => story.id === 'st1')!.title).toBe('The pipeline rebuild')
    expect(text()).toContain('The pipeline rebuild')
  })

  it('removes a story once the person confirms', async () => {
    const { cvs, queryClient } = await open()
    await writeBank(queryClient)
    const before = stories().length
    await click(button(`Remove ${FIRST}`))
    expect(document.querySelector('[role="alert"]')!.textContent).toContain(`Remove "${FIRST}" from your bank?`)
    await click(button('Cancel'))
    expect(stories()).toHaveLength(before)
    await click(button(`Remove ${FIRST}`))
    await click(button('Remove'))
    await settle()
    expect(stories()).toHaveLength(before - 1)
    expect(cvs.banks.get('en')!.bank.stories.some(story => story.id === 'st1')).toBe(false)
  })

  it('marks a story whose facts changed as needing a rewrite', async () => {
    const { cvs, queryClient } = await open()
    await writeBank(queryClient)
    cvs.banks.get('en')!.bank.stories[0]!.status = 'rewrite'
    await queryClient.invalidateQueries({ queryKey: ['cv', 'stories'] })
    await settle()
    expect(stories()[0]!.querySelector('[data-test="story-rewrite"]')!.textContent).toBe('Needs a rewrite')
    expect(stories()[0]!.textContent).toContain('The facts it rests on changed')
    expect(stories()[1]!.querySelector('[data-test="story-rewrite"]')).toBeNull()
  })

  it('says when a story could not be saved or removed', async () => {
    const { queryClient } = await open()
    await writeBank(queryClient)
    server.use(
      http.put('*/api/cv/v1/stories/:id', () => HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })),
      http.delete('*/api/cv/v1/stories/:id', () => HttpResponse.json({ error: { code: 'INTERNAL' } }, { status: 500 })),
    )
    await click(button(`Edit ${FIRST}`))
    await click(button('Save'))
    await settle()
    expect(document.querySelector('[role="alert"]')!.textContent).toBe('Could not save the story. Try again.')
    await click(button('Cancel'))
    await click(button(`Remove ${FIRST}`))
    await click(button('Remove'))
    await settle()
    expect(text()).toContain('Could not remove the story. Try again.')
  })

  it('says why there is no bank without Claude, and offers to try again', async () => {
    await open({ storyFailure: 'usage_limit' })
    await click(button('Write my stories'))
    expect(document.querySelector('[data-test="stories-failed"]')!.textContent).toBe('Claude reached its usage limit.')
    expect(button('Try again')).toBeTruthy()
    document.body.innerHTML = ''
    await open({ storyFailure: 'off' })
    await click(button('Write my stories'))
    expect(document.querySelector('[data-test="stories-failed"]')!.textContent).toBe('The service is set to write without Claude, and the story bank needs Claude.')
  })

  it('sends a profile that says too little to be completed first', async () => {
    await open({}, emptyProfile())
    expect(document.querySelector('[data-test="stories-write"]')).toBeNull()
  })

  it('writes and shows the bank in Romanian when the app speaks Romanian', async () => {
    setLocale('ro')
    const { cvs, queryClient } = await open()
    expect(text()).toContain('Banca ta de povești')
    await writeBank(queryClient, 'Scrie-mi poveștile')
    expect(cvs.banks.has('ro')).toBe(true)
    expect(cvs.banks.has('en')).toBe(false)
    const story = stories()[0]!
    for (const label of ['Situația', 'Sarcina', 'Acțiunea', 'Rezultatul', 'Ce am învățat']) expect(story.textContent).toContain(label)
    expect(story.textContent).toContain('Data viitoare aș nota pașii mai devreme')
    expect(button(`Editează ${FIRST}`)).toBeTruthy()
    await click(button(`Șterge ${FIRST}`))
    expect(document.querySelector('[role="alert"]')!.textContent).toContain(`Ștergi „${FIRST}” din bancă?`)
  })
})
