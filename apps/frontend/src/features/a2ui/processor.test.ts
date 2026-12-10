import { describe, expect, it } from 'vitest'
import { createProcessor, pointer, readAt, writeAt } from './processor'
import { PRACTICE_CATALOG } from './protocol'

const SURFACE = 'practice-1'
const create = { version: '1.0', createSurface: { surfaceId: SURFACE, catalogId: PRACTICE_CATALOG } }
const labels = () => ({ submit: 'Send my answer', answer: 'Your answer' })

describe('JSON pointers', () => {
  it('reads and writes nested keys, escapes included, and deletes on null', () => {
    expect(pointer('/')).toEqual([])
    expect(pointer('/a~1b/c~0d')).toEqual(['a/b', 'c~d'])
    const model: Record<string, unknown> = { list: ['x', 'y'] }
    expect(writeAt(model, '/a/b', 1)).toBe(true)
    expect(readAt(model, '/a/b')).toBe(1)
    expect(readAt(model, '/list/1')).toBe('y')
    expect(readAt(model, '/a/b/c')).toBeUndefined()
    writeAt(model, '/a/b', null)
    expect(model.a).toEqual({})
    expect(writeAt(model, '/', {})).toBe(false)
  })
})

describe('createProcessor', () => {
  it('builds the surface from its messages, in order, once each', () => {
    const surface = createProcessor(labels)
    surface.applyAll([
      { seq: 2, message: { version: '1.0', updateComponents: { surfaceId: SURFACE, components: [{ id: 'root', component: 'Text', text: { '@path': '/greeting' } }] } } },
      { seq: 1, message: create },
      { seq: 3, message: { version: '1.0', updateDataModel: { surfaceId: SURFACE, path: '/greeting', value: 'Hello' } } },
    ])
    expect(surface.state.surfaceId).toBe(SURFACE)
    expect(surface.state.lastSeq).toBe(3)
    expect(surface.text({ '@path': '/greeting' })).toBe('Hello')
    surface.applyAll([{ seq: 3, message: { version: '1.0', updateDataModel: { surfaceId: SURFACE, path: '/greeting', value: 'Again' } } }])
    expect(surface.text({ '@path': '/greeting' })).toBe('Hello')
    expect(surface.state.errors).toEqual([])
  })

  it('drops what the catalog does not hold, another version and another surface, and says so', () => {
    const surface = createProcessor(labels)
    expect(surface.apply({ version: '1.0', updateDataModel: { surfaceId: SURFACE, path: '/a', value: 1 } })).toBe(false)
    expect(surface.apply(create)).toBe(true)
    expect(surface.apply({ version: '0.9', deleteSurface: { surfaceId: SURFACE } })).toBe(false)
    expect(surface.apply({ version: '1.0', updateComponents: { surfaceId: SURFACE, components: [{ id: 'root', component: 'Video', url: 'x' }] } })).toBe(false)
    expect(surface.apply('nonsense')).toBe(false)
    expect(surface.apply({ version: '1.0', updateDataModel: { surfaceId: SURFACE, value: 'not an object' } })).toBe(false)
    expect(surface.state.errors).toHaveLength(5)
    expect(surface.state.errors[0]).toBe(`surface ${SURFACE}`)
    expect(surface.state.errors[1]).toBe('version 0.9')
    expect(surface.state.components).toEqual({})
  })

  it('reads /labels from the app and never lets the server write them', () => {
    const surface = createProcessor(labels)
    surface.apply({ ...create, createSurface: { ...create.createSurface, dataModel: { labels: { submit: 'Server words' }, answer: 'draft' } } })
    expect(surface.text({ '@path': '/labels/submit' })).toBe('Send my answer')
    expect(surface.read('/answer')).toBe('draft')
    expect(surface.apply({ version: '1.0', updateDataModel: { surfaceId: SURFACE, path: '/labels/submit', value: 'Mine' } })).toBe(false)
    surface.apply({ version: '1.0', updateDataModel: { surfaceId: SURFACE, value: { labels: { submit: 'Mine' }, answer: '' } } })
    expect(surface.text({ '@path': '/labels/submit' })).toBe('Send my answer')
    expect(surface.state.data).toEqual({ answer: '' })
    surface.write('/labels/answer', 'typed')
    surface.write('/answer', 'typed')
    expect(surface.text({ '@path': '/labels/answer' })).toBe('Your answer')
    expect(surface.read('/answer')).toBe('typed')
    expect(surface.text(undefined)).toBe('')
    expect(surface.text({ '@path': '/missing' })).toBe('')
  })

  it('sends an action with its context read from the data model now', () => {
    const surface = createProcessor(labels)
    const event = { event: { name: 'submit_answer', context: { answer: { '@path': '/answer' }, kind: 'text', count: 2, missing: { '@path': '/nothing' } } } }
    expect(surface.action('submit', event)).toBeNull()
    surface.apply(create)
    surface.write('/answer', 'I rebuilt the pipeline.')
    expect(surface.action('submit', event, new Date('2026-12-10T10:00:00Z'))).toEqual({
      version: '1.0',
      action: { name: 'submit_answer', surfaceId: SURFACE, sourceComponentId: 'submit', timestamp: '2026-12-10T10:00:00.000Z', context: { answer: 'I rebuilt the pipeline.', kind: 'text', count: 2, missing: null } },
    })
    expect(surface.action('next', { event: { name: 'next' } })!.action.context).toEqual({})
  })

  it('forgets everything when the surface is deleted, and starts again on a new one', () => {
    const surface = createProcessor(labels)
    surface.apply(create)
    surface.apply({ version: '1.0', updateComponents: { surfaceId: SURFACE, components: [{ id: 'root', component: 'Divider' }] } })
    surface.apply({ version: '1.0', deleteSurface: { surfaceId: SURFACE } })
    expect(surface.state.surfaceId).toBeNull()
    expect(surface.state.components).toEqual({})
    surface.apply({ ...create, createSurface: { ...create.createSurface, surfaceId: 'practice-2', components: [{ id: 'root', component: 'Divider' }] } })
    expect(Object.keys(surface.state.components)).toEqual(['root'])
  })
})
