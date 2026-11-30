import { afterEach, describe, expect, it, vi } from 'vitest'
import { button, click, mountPage, sectionToggle, settle, useServices } from '@/test/crashr'
import ProfilePage from '../pages/ProfilePage.vue'

vi.mock('../photo', () => ({ squarePhoto: vi.fn(async () => new Blob(['square'], { type: 'image/jpeg' })) }))

afterEach(() => {
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('PhotoField', () => {
  it('uploads a square photo, shows it, and removes it', async () => {
    URL.createObjectURL = vi.fn(() => 'blob:photo')
    URL.revokeObjectURL = vi.fn()
    const { profile } = useServices()
    await mountPage(ProfilePage)
    await click(sectionToggle('About you'))
    expect(button('Upload a photo')).toBeTruthy()
    const picker = document.querySelector<HTMLInputElement>('[data-test="photo-field"] input[type="file"]')!
    Object.defineProperty(picker, 'files', { value: [new File(['raw'], 'me.png', { type: 'image/png' })], configurable: true })
    picker.dispatchEvent(new Event('change'))
    await settle()
    await settle()
    expect(profile.has_photo).toBe(true)
    expect(document.querySelector<HTMLImageElement>('[data-test="photo"]')!.src).toBe('blob:photo')
    expect(button('Change photo')).toBeTruthy()
    await click(button('Remove photo'))
    await settle()
    expect(profile.has_photo).toBe(false)
    expect(document.querySelector('[data-test="photo"]')).toBeNull()
  })
})
