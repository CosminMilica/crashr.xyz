import { afterEach, describe, expect, it, vi } from 'vitest'
import { setLocale } from '@/features/common/i18n'
import { button, click, input, mountPage, settle, type } from '@/test/crashr'
import A2uiSurface from './A2uiSurface.vue'
import { practiceCatalog, practiceLabels } from './catalog/practice'
import { createProcessor } from './processor'
import { PRACTICE_CATALOG, type SurfaceComponent } from './protocol'

const SURFACE = 'practice-1'
const at = (id: string) => document.querySelector<HTMLElement>(`[data-a2ui="${id}"]`)

afterEach(() => {
  setLocale('en')
  document.body.innerHTML = ''
})

async function draw(components: SurfaceComponent[], { busy = false, data = {} as Record<string, unknown> } = {}) {
  const processor = createProcessor(practiceLabels)
  processor.apply({ version: '1.0', createSurface: { surfaceId: SURFACE, catalogId: PRACTICE_CATALOG, components, dataModel: data } })
  const onAction = vi.fn()
  await mountPage(A2uiSurface, { props: { processor, catalog: practiceCatalog, busy, onAction } })
  return { processor, onAction }
}

const label = (key: string) => ({ '@path': `/labels/${key}` })

describe('A2uiSurface', () => {
  it('draws the tree from root with the basic components', async () => {
    await draw([
      { id: 'root', component: 'Column', children: ['card', 'line', 'row'], justify: 'spaceBetween', align: 'center' },
      { id: 'card', component: 'Card', child: 'body' },
      { id: 'body', component: 'Text', text: 'Line one\nLine two' },
      { id: 'line', component: 'Divider' },
      { id: 'row', component: 'Row', children: ['caption', 'gone'], justify: 'end' },
      { id: 'caption', component: 'Text', text: 'small print', variant: 'caption' },
    ])
    expect(at('root')!.className).toContain('justify-between')
    expect(at('root')!.className).toContain('items-center')
    expect(at('card')!.textContent).toContain('Line one\nLine two')
    expect(at('body')!.className).toContain('whitespace-pre-line')
    expect(at('line')).toBeTruthy()
    expect(at('row')!.className).toContain('justify-end')
    expect(at('caption')!.className).toContain('text-muted')
    expect(at('gone')).toBeNull()
    expect(document.querySelector('[data-test="a2ui-error"]')).toBeNull()
  })

  it('draws text as text, never as HTML', async () => {
    await draw([{ id: 'root', component: 'Text', text: '<img src=x onerror=alert(1)>' }])
    expect(at('root')!.querySelector('img')).toBeNull()
    expect(at('root')!.textContent).toContain('<img')
  })

  it('stops at a cycle of ids instead of drawing forever', async () => {
    await draw([
      { id: 'root', component: 'Column', children: ['loop'] },
      { id: 'loop', component: 'Column', children: ['root', 'leaf'] },
      { id: 'leaf', component: 'Text', text: 'leaf' },
    ])
    expect(document.querySelectorAll('[data-a2ui="root"]')).toHaveLength(1)
    expect(at('leaf')!.textContent).toContain('leaf')
  })

  it('binds a field to the data model, waits for it, and sends the tap with what was typed', async () => {
    const { processor, onAction } = await draw([
      { id: 'root', component: 'Column', children: ['answer', 'submit', 'skip'] },
      { id: 'answer', component: 'TextField', label: label('answer'), value: { '@path': '/answer' }, placeholder: label('answerPlaceholder'), variant: 'longText' },
      { id: 'submit', component: 'Button', child: 'submit-label', variant: 'primary', action: { event: { name: 'submit_answer', context: { answer: { '@path': '/answer' } } } } },
      { id: 'submit-label', component: 'Text', text: label('submit') },
      { id: 'skip', component: 'Button', child: 'skip-icon', variant: 'borderless', action: { event: { name: 'skip' } } },
      { id: 'skip-icon', component: 'Divider' },
    ], { data: { answer: '' } })
    const field = input('Your answer') as HTMLTextAreaElement
    expect(field.placeholder).toBe('Answer as you would say it in the interview.')
    expect(field.maxLength).toBe(3000)
    expect(button('Send my answer').disabled).toBe(true)
    await type(field, 'I rebuilt the pipeline.')
    expect(processor.read('/answer')).toBe('I rebuilt the pipeline.')
    await click(button('Send my answer'))
    expect(onAction).toHaveBeenCalledTimes(1)
    expect(onAction.mock.calls[0]![0]).toMatchObject({ version: '1.0', action: { name: 'submit_answer', surfaceId: SURFACE, sourceComponentId: 'submit', context: { answer: 'I rebuilt the pipeline.' } } })
    expect(at('skip')!.textContent!.trim()).toBe('')
  })

  it('takes a short field, and waits while the surface is busy', async () => {
    await draw([
      { id: 'root', component: 'Column', children: ['name', 'go'] },
      { id: 'name', component: 'TextField', label: 'Name', value: { '@path': '/name' }, variant: 'shortText' },
      { id: 'go', component: 'Button', child: 'go-label', action: { event: { name: 'next' } } },
      { id: 'go-label', component: 'Text', text: 'Go' },
    ], { busy: true })
    expect(input('Name').tagName).toBe('INPUT')
    expect((input('Name') as HTMLInputElement).disabled).toBe(true)
    expect(button('Go').disabled).toBe(true)
  })

  it('says when a message was dropped, and follows the app language for its own words', async () => {
    const { processor } = await draw([{ id: 'root', component: 'Text', text: label('next') }])
    expect(at('root')!.textContent).toContain('Next question')
    setLocale('ro')
    await settle()
    expect(at('root')!.textContent).toContain('Următoarea întrebare')
    processor.apply({ version: '1.0', updateComponents: { surfaceId: SURFACE, components: [{ id: 'root', component: 'Modal' }] } })
    await settle()
    expect(document.querySelector('[data-test="a2ui-error"]')!.textContent).toContain('O parte din acest ecran nu a putut fi afișată')
  })

  it('draws nothing before a surface is created', async () => {
    await mountPage(A2uiSurface, { props: { processor: createProcessor(practiceLabels), catalog: practiceCatalog } })
    expect(document.querySelector('[data-test="a2ui-surface"]')!.children).toHaveLength(0)
  })
})
