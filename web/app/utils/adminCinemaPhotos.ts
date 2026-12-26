import type { AdminCinemaPhoto } from '../composables/useAdminCinemaChanges.ts'
import { cinemaPhotoFileError, reducedPhotoSize } from './adminCinemaFiles.ts'
import { cinemaImageFileLimit } from './adminCinemaImages.ts'

const THUMBNAIL_WIDTH = 320

async function encode(
  bitmap: ImageBitmap,
  size: { width: number; height: number },
  quality: number,
): Promise<Blob> {
  const canvas = document.createElement('canvas')
  Object.assign(canvas, size)
  const context = canvas.getContext('2d')
  if (!context) throw new Error('No canvas')
  // JPEG has no transparency: without this, it would turn black.
  context.fillStyle = '#ffffff'
  context.fillRect(0, 0, size.width, size.height)
  context.imageSmoothingQuality = 'high'
  context.drawImage(bitmap, 0, 0, size.width, size.height)
  const blob = await new Promise<Blob | null>((resolve) => {
    canvas.toBlob(resolve, 'image/jpeg', quality)
  })
  if (!blob) throw new Error('Not encoded')
  return blob
}

/**
 * Reads a photo and reduces it when the API would refuse it. Throws an error
 * whose message explains what to do.
 */
export async function readCinemaPhoto(file: File): Promise<AdminCinemaPhoto> {
  const refusal = cinemaPhotoFileError(file)
  if (refusal) throw new Error(refusal)
  let bitmap: ImageBitmap | undefined
  try {
    bitmap = await createImageBitmap(file)
    let { width, height } = bitmap
    let sent = file
    const reduced = reducedPhotoSize(width, height, file.size)
    if (reduced) {
      let blob = await encode(bitmap, reduced, 0.9)
      if (blob.size > cinemaImageFileLimit)
        blob = await encode(bitmap, reduced, 0.75)
      sent = new File([blob], file.name.replace(/\.[a-z0-9]+$/i, '.jpg'), {
        type: 'image/jpeg',
      })
      width = reduced.width
      height = reduced.height
    }
    const scale = Math.min(1, THUMBNAIL_WIDTH / width)
    const thumbnail = await encode(
      bitmap,
      {
        width: Math.max(1, Math.round(width * scale)),
        height: Math.max(1, Math.round(height * scale)),
      },
      0.8,
    )
    return {
      file: sent,
      name: file.name,
      width,
      height,
      url: URL.createObjectURL(sent),
      thumbnail: URL.createObjectURL(thumbnail),
    }
  } catch {
    throw new Error('Image illisible. Choisissez une autre image.')
  } finally {
    bitmap?.close()
  }
}

export function releaseCinemaPhoto(photo: AdminCinemaPhoto) {
  URL.revokeObjectURL(photo.url)
  URL.revokeObjectURL(photo.thumbnail)
}
