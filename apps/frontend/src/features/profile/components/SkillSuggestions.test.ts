import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { button, click, mountPage, sectionToggle, settle, useServices } from '@/test/crashr'
import { sampleProfile } from '@/test/profile-service'
import ProfilePage from '../pages/ProfilePage.vue'
import { profileTexts } from '../composables/useSkillSuggestions'

const text = () => document.body.textContent ?? ''
const person = () => sampleProfile({
  about: 'DevOps engineer for a SaaS product built on microservices. I haven\'t used Jenkins in production.',
  skills: ['Python', 'Docker', 'Kubernetes'],
})

beforeEach(() => localStorage.clear())
afterEach(() => {
  document.body.innerHTML = ''
})

describe('skills found in the profile', () => {
  it('suggests what the profile names but the skills do not show, never what a sentence says was not used', async () => {
    useServices(person())
    await mountPage(ProfilePage)
    await click(sectionToggle('Skills'))
    await vi.waitFor(() => expect(text()).toContain('Found in your profile'))
    expect(button('Add Microservices')).toBeTruthy()
    expect(text()).toContain('DevOps engineer for a SaaS product built on microservices')
    expect(text()).not.toContain('Add Jenkins')
    expect(text()).not.toContain('Add Kubernetes')
    expect(text()).not.toContain('Add Docker')
  })

  it('adds a suggestion to the skills, and sets one aside for good', async () => {
    const { profile } = useServices(person())
    await mountPage(ProfilePage)
    await click(sectionToggle('Skills'))
    await vi.waitFor(() => expect(button('Add Microservices')).toBeTruthy())
    await click(button('Add Microservices'))
    await vi.waitFor(() => expect(profile.skills).toContain('Microservices'))
    await settle()
    expect(text()).not.toContain('Add Microservices')

    document.body.innerHTML = ''
    useServices(person())
    await mountPage(ProfilePage)
    await click(sectionToggle('Skills'))
    await vi.waitFor(() => expect(button('Not mine: Microservices')).toBeTruthy())
    await click(button('Not mine: Microservices'))
    expect(text()).not.toContain('Add Microservices')
    expect(JSON.parse(localStorage.getItem('crashr.skillSuggestions.dismissed') ?? '[]')).toEqual(['Microservices'])
  })

  it('reads the summary, the highlights and notes of roles and projects, and the person\'s notes', () => {
    const texts = profileTexts(sampleProfile({ about: '  ', notes: [{ id: 'n1', text: 'Mentor two juniors.', skills: [] }] }))
    expect(texts).not.toContain('')
    expect(texts.at(-1)).toBe('Mentor two juniors.')
    expect(texts.length).toBeGreaterThan(3)
  })
})
