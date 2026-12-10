import { describe, expect, it } from 'vitest'
import { actionMessageSchema, componentSchema, messageSchema, PRACTICE_CATALOG } from './protocol'

describe('the A2UI v1.0 messages of the practice catalog', () => {
  it('takes the four messages a surface is built from', () => {
    for (const message of [
      { version: '1.0', createSurface: { surfaceId: 'practice-1', catalogId: PRACTICE_CATALOG } },
      { version: '1.0', updateComponents: { surfaceId: 'practice-1', components: [{ id: 'root', component: 'Column', children: ['a'] }] } },
      { version: '1.0', updateDataModel: { surfaceId: 'practice-1', path: '/answer', value: '' } },
      { version: '1.0', updateDataModel: { surfaceId: 'practice-1', value: null } },
      { version: '1.0', deleteSurface: { surfaceId: 'practice-1' } },
    ]) {
      expect(messageSchema.safeParse(message).success, JSON.stringify(message)).toBe(true)
    }
  })

  it('refuses another version, another catalog, an empty tree and a data update without a value', () => {
    for (const message of [
      { version: '0.9', createSurface: { surfaceId: 'practice-1', catalogId: PRACTICE_CATALOG } },
      { version: '1.0', createSurface: { surfaceId: 'practice-1', catalogId: 'https://a2ui.org/specification/v1_0/catalogs/basic/catalog.json' } },
      { version: '1.0', updateComponents: { surfaceId: 'practice-1', components: [] } },
      { version: '1.0', updateDataModel: { surfaceId: 'practice-1', path: '/answer' } },
      { version: '1.0', updateDataModel: { surfaceId: 'practice-1', path: 'answer', value: '' } },
      { version: '1.0' },
    ]) {
      expect(messageSchema.safeParse(message).success, JSON.stringify(message)).toBe(false)
    }
  })

  it('takes each component of the catalog and refuses those outside it', () => {
    const valid = [
      { id: 'r', component: 'Row', children: ['a', 'b'], justify: 'spaceBetween', align: 'center' },
      { id: 'c', component: 'Card', child: 'a' },
      { id: 't', component: 'Text', text: { '@path': '/labels/submit' }, variant: 'caption' },
      { id: 'd', component: 'Divider' },
      { id: 'b', component: 'Button', child: 't', variant: 'primary', action: { event: { name: 'submit_answer', context: { answer: { '@path': '/answer' } } } } },
      { id: 'f', component: 'TextField', label: 'Answer', value: { '@path': '/answer' }, variant: 'longText' },
      { id: 'q', component: 'PracticeQuestion', number: 1, total: 6, text: 'Why us?', why: 'They ask everyone.', source: 'round' },
      { id: 'fb', component: 'AnswerFeedback', verdict: 'solid', landed: ['Clear.'], sharpen: [], stronger: ['I did it.'] },
      { id: 's', component: 'PracticeStatus', state: 'failed', reason: 'usage_limit' },
      { id: 'sum', component: 'PracticeSummary', items: [{ number: 1, text: 'Why us?', verdict: 'skipped' }] },
    ]
    valid.forEach(component => expect(componentSchema.safeParse(component).success, component.component).toBe(true))
    for (const component of [
      { id: 'i', component: 'Image', url: 'https://example.com/a.png' },
      { id: 'b', component: 'Button', child: 't', action: { functionCall: { call: 'openUrl' } } },
      { id: 'f', component: 'TextField', label: 'Answer', value: 'typed' },
      { id: 'fb', component: 'AnswerFeedback', verdict: 'great', landed: [], sharpen: [], stronger: [] },
      { component: 'Text', text: 'no id' },
    ]) {
      expect(componentSchema.safeParse(component).success, JSON.stringify(component)).toBe(false)
    }
  })

  it('describes the action a tap sends back', () => {
    const action = { version: '1.0', action: { name: 'next', surfaceId: 'practice-1', sourceComponentId: 'next', timestamp: '2026-12-10T10:00:00.000Z', context: {} } }
    expect(actionMessageSchema.safeParse(action).success).toBe(true)
    expect(actionMessageSchema.safeParse({ ...action, action: { ...action.action, timestamp: 'now' } }).success).toBe(false)
  })
})
