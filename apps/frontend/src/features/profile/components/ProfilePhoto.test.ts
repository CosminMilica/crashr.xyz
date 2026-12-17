import { afterEach, describe, expect, it, vi } from 'vitest'
import { squarePhoto } from '../photo'
import { button, click, mountPage, settle, useServices } from '@/test/crashr'
import ProfileSummaryPage from '../pages/ProfileSummaryPage.vue'

vi.mock('../photo', () => ({ squarePhoto: vi.fn(async () => new Blob(['square'], { type: 'image/jpeg' })) }))

const text = () => document.body.textContent ?? ''

async function choose(name: string) {
  const picker = document.querySelector<HTMLInputElement>('[data-test="photo-field"] input[type="file"]')!
  Object.defineProperty(picker, 'files', { value: [new File(['raw'], name, { type: 'image/png' })], configurable: true })
  picker.dispatchEvent(new Event('change'))
  await settle()
  await settle()
}

async function openMenu() {
  const trigger = document.querySelector<HTMLElement>('[data-test="photo-button"]')!
  trigger.focus()
  trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
  await settle()
}

afterEach(() => {
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('ProfilePhoto', () => {
  it('adds a photo from the avatar, shows it, changes and removes it from its menu', async () => {
    URL.createObjectURL = vi.fn(() => 'blob:photo')
    URL.revokeObjectURL = vi.fn()
    const { profile } = useServices()
    await mountPage(ProfileSummaryPage)
    const picker = document.querySelector<HTMLInputElement>('[data-test="photo-field"] input[type="file"]')!
    const opened = vi.spyOn(picker, 'click').mockImplementation(() => {})
    await click(button('Upload a photo'))
    expect(opened).toHaveBeenCalledTimes(1)
    await choose('me.png')
    expect(profile.has_photo).toBe(true)
    expect(document.querySelector<HTMLImageElement>('[data-test="photo"]')!.src).toBe('blob:photo')

    await openMenu()
    const item = (label: string) => [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find(element => element.textContent?.trim() === label)!
    await click(item('Change photo'))
    expect(opened).toHaveBeenCalledTimes(2)
    await openMenu()
    await click(item('Remove photo'))
    await settle()
    expect(profile.has_photo).toBe(false)
    expect(document.querySelector('[data-test="photo"]')).toBeNull()
    expect(document.querySelector('[data-test="avatar"]')!.textContent?.trim()).toBe('AP')
  })

  it('says when an image cannot be used', async () => {
    vi.mocked(squarePhoto).mockRejectedValueOnce(new Error('bad'))
    const { profile } = useServices()
    await mountPage(ProfileSummaryPage)
    await choose('broken.png')
    expect(profile.has_photo).toBe(false)
    await vi.waitFor(() => expect(text()).toContain('We could not use this image. Try a JPEG or PNG.'))
  })
})
