import { describe, expect, it } from 'vitest'
import { adLanguage, HEADINGS, SECTIONS, sectionOrder } from './language'

describe('the CV language', () => {
  it('reads an ad as Romanian when its words are, and as English otherwise', () => {
    expect(adLanguage('Contabil primar. Cerințe: experiență de minimum 2 ani în contabilitate și cunoștințe SAGA. Oferim pachet salarial.')).toBe('ro')
    expect(adLanguage('Accounts Payable Associate. You will process invoices and reconcile vendor statements with the team.')).toBe('en')
    expect(adLanguage('')).toBe('en')
  })

  it('leaves an ad that reads as neither language to the language it is given', () => {
    expect(adLanguage('DevOps Engineer', 'ro')).toBe('ro')
    expect(adLanguage('Kubernetes, Terraform', 'en')).toBe('en')
    expect(adLanguage('Accounts Payable Associate. You will process invoices with the team.', 'ro')).toBe('en')
  })

  it('names the sections the way each language does', () => {
    expect(HEADINGS.ro.experience).toBe('Experiență profesională')
    expect(HEADINGS.en.experience).toBe('Experience')
  })
})

describe('sectionOrder', () => {
  it('keeps the person\'s order of known sections once each, then the rest in their usual place', () => {
    expect(sectionOrder(['experience', 'summary', 'experience', 'photos'])).toEqual(
      ['experience', 'summary', 'skills', 'projects', 'education', 'certifications', 'languages', 'additional'])
    expect(sectionOrder([])).toEqual([...SECTIONS])
  })
})
