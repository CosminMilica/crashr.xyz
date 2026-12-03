import { describe, expect, it } from 'vitest'
import { contactOf, linesOf } from './contact'

describe('CV contact fields', () => {
  it('reads the lines a CV prints into fields, and writes them back in its order', () => {
    const fields = contactOf(['Iași, Romania', 'andrei@example.com', '+40 700 000 000'], ['linkedin.com/in/andrei', 'andrei.dev', 'github.com/andrei'])
    expect(fields).toEqual({ email: 'andrei@example.com', phone: '+40 700 000 000', place: 'Iași, Romania', github: 'github.com/andrei', linkedin: 'linkedin.com/in/andrei', website: 'andrei.dev' })
    expect(linesOf(fields)).toEqual({
      contact: ['andrei@example.com', '+40 700 000 000', 'Iași, Romania'],
      links: ['github.com/andrei', 'linkedin.com/in/andrei', 'andrei.dev'],
    })
  })

  it('leaves a field empty when the CV has no such line, and drops empty fields', () => {
    const fields = contactOf(['Cluj-Napoca'], [])
    expect(fields).toEqual({ email: '', phone: '', place: 'Cluj-Napoca', github: '', linkedin: '', website: '' })
    expect(linesOf({ ...fields, email: '  me@example.com ' })).toEqual({ contact: ['me@example.com', 'Cluj-Napoca'], links: [] })
  })
})
