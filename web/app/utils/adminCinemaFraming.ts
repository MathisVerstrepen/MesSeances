import type { ImageFocus } from '../types/api.ts'

/** Framing of public pages for a photo without a chosen point. */
export const DEFAULT_CINEMA_FOCUS: Readonly<ImageFocus> = { x: 50, y: 40 }

/** Photo area of the cinema page header, in CSS pixels. */
export const CINEMA_HEADER = {
  wide: { width: 1356, height: 380 },
  narrow: { width: 339, height: 240 },
} as const

export interface FrameBox {
  left: number
  top: number
  width: number
  height: number
}

/** Part of a photo that `object-fit: cover` keeps in a box, in percent of the photo. */
export function visibleFrame(
  photoRatio: number,
  boxRatio: number,
  focus: Readonly<ImageFocus>,
): FrameBox {
  const width = 100 * Math.min(1, boxRatio / photoRatio)
  const height = 100 * Math.min(1, photoRatio / boxRatio)
  return {
    left: (focus.x / 100) * (100 - width),
    top: (focus.y / 100) * (100 - height),
    width,
    height,
  }
}

function percent(value: number): number {
  return Math.round(Math.min(100, Math.max(0, value)))
}

/**
 * Point under the pointer. The handle stays whole inside the photo, so its
 * centre travels between two margins of `inset` pixels.
 */
export function focusAt(
  x: number,
  y: number,
  photo: { left: number; top: number; width: number; height: number },
  inset: number,
): ImageFocus {
  const along = (value: number, start: number, length: number) =>
    percent((100 * (value - start - inset)) / Math.max(1, length - 2 * inset))
  return {
    x: along(x, photo.left, photo.width),
    y: along(y, photo.top, photo.height),
  }
}

/** Point moved by an arrow key, ten times further with Shift; null for another key. */
export function moveFocus(
  focus: Readonly<ImageFocus>,
  key: string,
  far: boolean,
): ImageFocus | null {
  const step = far ? 10 : 1
  switch (key) {
    case 'ArrowLeft':
      return { x: percent(focus.x - step), y: focus.y }
    case 'ArrowRight':
      return { x: percent(focus.x + step), y: focus.y }
    case 'ArrowUp':
      return { x: focus.x, y: percent(focus.y - step) }
    case 'ArrowDown':
      return { x: focus.x, y: percent(focus.y + step) }
    default:
      return null
  }
}

export function sameFocus(
  a: Readonly<ImageFocus> | null | undefined,
  b: Readonly<ImageFocus> | null | undefined,
): boolean {
  return a?.x === b?.x && a?.y === b?.y
}
