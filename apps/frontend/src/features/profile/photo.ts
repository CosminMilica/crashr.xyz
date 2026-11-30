/** The side, in pixels, of the square photo the profile keeps. */
export const PHOTO_SIZE = 400

/** The middle square of an image, at PHOTO_SIZE by PHOTO_SIZE, as a JPEG: what the profile service keeps. */
export async function squarePhoto(file: Blob): Promise<Blob> {
  const image = await createImageBitmap(file)
  const side = Math.min(image.width, image.height)
  const canvas = document.createElement('canvas')
  canvas.width = PHOTO_SIZE
  canvas.height = PHOTO_SIZE
  canvas.getContext('2d')!.drawImage(image, (image.width - side) / 2, (image.height - side) / 2, side, side, 0, 0, PHOTO_SIZE, PHOTO_SIZE)
  image.close()
  return new Promise((resolve, reject) => canvas.toBlob(blob => (blob ? resolve(blob) : reject(new Error('the photo could not be read'))), 'image/jpeg', 0.85))
}
