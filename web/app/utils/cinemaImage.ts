import type { PublicTheaterImage } from '../types/api.ts'

export const cinemaImageMaxEdge = 2720
export const cinemaImageMaxBytes = 2 * 1024 * 1024

// Reduced copies served by the API. Keep in sync with variantWidths in
// api/internal/cinemaimage/variant.go.
const cinemaImageWidths = [800, 1600]

const publicImagePath =
  /^\/api\/v1\/theaters\/(?:ugc|kinepolis|pathe|cgr|megarama|cineville|mk2|cinewest|grandecran|noecinemas|veo|majestic|cineode|cinemovida|ocine|ticketingcine|scare|webedia|cotecine|cinedigital|notrebilletterie|cinemasites|arinasoft)\/[A-Za-z0-9_-]{1,128}\/image\/([1-9][0-9]*)$/

export function publicCinemaImageUrl(
  image: PublicTheaterImage | null,
  publicApiBase: string,
): string {
  if (
    !image ||
    !Number.isInteger(image.width) ||
    !Number.isInteger(image.height) ||
    image.width < 1 ||
    image.width > cinemaImageMaxEdge ||
    image.height < 1 ||
    image.height > cinemaImageMaxEdge
  )
    return ''

  const match = publicImagePath.exec(image.url)
  if (
    !match ||
    match[0] !== image.url ||
    !Number.isSafeInteger(Number(match[1]))
  )
    return ''

  return `${publicApiBase.replace(/\/$/, '')}${image.url}`
}

export function publicCinemaImageSrcset(
  image: PublicTheaterImage | null,
  publicApiBase: string,
): string | undefined {
  const url = publicCinemaImageUrl(image, publicApiBase)
  if (!url || !image) return undefined
  const reduced = cinemaImageWidths.filter((width) => width < image.width)
  if (!reduced.length) return undefined
  return [
    ...reduced.map((width) => `${url}/${width} ${width}w`),
    `${url} ${image.width}w`,
  ].join(', ')
}

// Pages keep their default framing without a point chosen for the photo.
export function cinemaImagePosition(
  image: PublicTheaterImage | null | undefined,
): string | undefined {
  const { x, y } = image?.focus ?? {}
  return [x, y].every(
    (value) => Number.isInteger(value) && value! >= 0 && value! <= 100,
  )
    ? `object-position: ${x}% ${y}%`
    : undefined
}

// Link previews do not need the largest photo, and some reject heavy images.
export function publicCinemaPreviewImageUrl(
  image: PublicTheaterImage | null,
  publicApiBase: string,
): string {
  const url = publicCinemaImageUrl(image, publicApiBase)
  return url && image && image.width > 1600 ? `${url}/1600` : url
}

// With object-cover, a photo is drawn as wide as its box, or wider when the box
// is taller than the photo at that width.
function coverWidth(
  image: PublicTheaterImage,
  boxWidth: string,
  boxHeight: number,
): string {
  return `max(${boxWidth}, ${Math.ceil((boxHeight * image.width) / image.height)}px)`
}

export function cinemaHeroImageSizes(image: PublicTheaterImage): string {
  return [
    `(min-width: 1440px) ${coverWidth(image, '1356px', 380)}`,
    `(min-width: 1024px) ${coverWidth(image, '100vw - 84px', 380)}`,
    coverWidth(image, '100vw - 36px', 260),
  ].join(', ')
}

export function cinemaCardImageSizes(image: PublicTheaterImage): string {
  return [
    `(min-width: 1024px) ${coverWidth(image, 'min(33vw, 443px)', 128)}`,
    `(min-width: 640px) ${coverWidth(image, '50vw', 128)}`,
    coverWidth(image, '85vw', 112),
  ].join(', ')
}
