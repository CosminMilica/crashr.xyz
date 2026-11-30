import { afterEach, describe, expect, it, vi } from 'vitest'
import { PHOTO_SIZE, squarePhoto } from './photo'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('squarePhoto', () => {
  it('draws the middle square of the image at PHOTO_SIZE, as a JPEG', async () => {
    const close = vi.fn()
    vi.stubGlobal('createImageBitmap', vi.fn(async () => ({ width: 800, height: 600, close })))
    const drawImage = vi.fn()
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage } as unknown as CanvasRenderingContext2D)
    vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation(function (this: HTMLCanvasElement, done: BlobCallback, type?: string) {
      done(new Blob([`${this.width}x${this.height}`], { type }))
    })
    const photo = await squarePhoto(new Blob(['raw']))
    expect(photo.type).toBe('image/jpeg')
    expect(await photo.text()).toBe(`${PHOTO_SIZE}x${PHOTO_SIZE}`)
    expect(drawImage).toHaveBeenCalledWith(expect.anything(), 100, 0, 600, 600, 0, 0, PHOTO_SIZE, PHOTO_SIZE)
    expect(close).toHaveBeenCalled()
  })

  it('fails when the image cannot be turned into a JPEG', async () => {
    vi.stubGlobal('createImageBitmap', vi.fn(async () => ({ width: 10, height: 10, close: () => {} })))
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage: vi.fn() } as unknown as CanvasRenderingContext2D)
    vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation((done: BlobCallback) => done(null))
    await expect(squarePhoto(new Blob(['raw']))).rejects.toThrow('the photo could not be read')
  })
})
