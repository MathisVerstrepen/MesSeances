import type { AdminTheater } from '../types/api.ts'
import { cinemaWords } from './adminCinemaFilters.ts'
import { cinemaImageFileLimit } from './adminCinemaImages.ts'
import { cinemaImageMaxEdge } from './cinemaImage.ts'
import { theaterDisplayName } from './theaterDisplayName.ts'

// Words that a file name often drops: a match on the others is not certain.
const LINKING_WORDS = new Set([
  'a',
  'au',
  'aux',
  'cinema',
  'cinemas',
  'd',
  'de',
  'des',
  'du',
  'en',
  'l',
  'la',
  'le',
  'les',
])

const LEADING_NUMBER = /^\d{1,3}$/

function fileWords(fileName: string): string[] {
  return cinemaWords(fileName.replace(/\.[a-z0-9]{1,5}$/i, ''))
}

function matchKey(words: readonly string[]): string {
  return words.filter((word) => !LINKING_WORDS.has(word)).join(' ')
}

/**
 * Finds the one cinema a file is named after: its public ID, its name, or its
 * name and city, with or without a leading number such as « 01- ». Names shared
 * by several cinemas, even only without their article, are left to the user.
 */
export function cinemaFileMatcher(
  cinemas: readonly AdminTheater[],
): (fileName: string) => AdminTheater | null {
  const byID = new Map<string, Set<AdminTheater>>()
  const byNameAndCity = new Map<string, Set<AdminTheater>>()
  const byName = new Map<string, Set<AdminTheater>>()
  const add = (
    index: Map<string, Set<AdminTheater>>,
    words: readonly string[],
    cinema: AdminTheater,
  ) => {
    const key = matchKey(words)
    if (!key) return
    const found = index.get(key)
    if (found) found.add(cinema)
    else index.set(key, new Set([cinema]))
  }
  for (const cinema of cinemas) {
    const name = cinemaWords(cinema.name)
    const city = cinemaWords(cinema.city)
    add(byID, cinemaWords(cinema.theater_id), cinema)
    add(byNameAndCity, [...name, ...city], cinema)
    add(byNameAndCity, [...city, ...name], cinema)
    add(byName, name, cinema)
    add(byName, cinemaWords(theaterDisplayName(cinema)), cinema)
  }
  return (fileName) => {
    const words = fileWords(fileName)
    const readings = [matchKey(words)]
    if (LEADING_NUMBER.test(words[0] ?? ''))
      readings.push(matchKey(words.slice(1)))
    for (const index of [byID, byNameAndCity, byName]) {
      const matches = new Set(
        readings.flatMap((reading) => [...(index.get(reading) ?? [])]),
      )
      if (matches.size) return matches.size === 1 ? [...matches][0]! : null
    }
    return null
  }
}

/** Words of a file name to look its cinema up with, without its number. */
export function fileSearch(fileName: string): string {
  const words = fileWords(fileName)
  return (LEADING_NUMBER.test(words[0] ?? '') ? words.slice(1) : words).join(
    ' ',
  )
}

/** Cinemas sharing the most words with a search, the most scheduled first. */
export function suggestCinemas(
  search: string,
  cinemas: readonly AdminTheater[],
  limit = 30,
): AdminTheater[] {
  const words = cinemaWords(search).filter((word) => !LINKING_WORDS.has(word))
  if (!words.length) return []
  return cinemas
    .map((cinema) => {
      const own = cinemaWords(`${cinema.name} ${cinema.city}`)
      return {
        cinema,
        score: words.filter((word) => own.some((item) => item.startsWith(word)))
          .length,
      }
    })
    .filter(({ score }) => score > 0)
    .sort(
      (a, b) =>
        b.score - a.score ||
        b.cinema.upcoming_showtimes - a.cinema.upcoming_showtimes,
    )
    .slice(0, limit)
    .map(({ cinema }) => cinema)
}

/** Larger originals would freeze the page while they are decoded. */
const CINEMA_PHOTO_SOURCE_LIMIT = 60 * 1024 * 1024
const MAX_SOURCE_EDGE = 8192
const MAX_SOURCE_PIXELS = 16_777_216

export function cinemaPhotoFileError(file: {
  size: number
  type: string
}): string {
  if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type))
    return 'Choisissez une image JPEG, PNG ou WebP non animée.'
  if (!file.size) return 'Ce fichier est vide. Choisissez une autre image.'
  if (file.size > CINEMA_PHOTO_SOURCE_LIMIT)
    return 'Choisissez une image de 60 Mio maximum.'
  return ''
}

/**
 * Size to give a photo the API would refuse as it is, for its weight or its
 * dimensions; null when the original can be sent.
 */
export function reducedPhotoSize(
  width: number,
  height: number,
  bytes: number,
): { width: number; height: number } | null {
  if (
    bytes <= cinemaImageFileLimit &&
    Math.max(width, height) <= MAX_SOURCE_EDGE &&
    width * height <= MAX_SOURCE_PIXELS
  )
    return null
  const scale = Math.min(1, cinemaImageMaxEdge / Math.max(width, height))
  return {
    width: Math.max(1, Math.round(width * scale)),
    height: Math.max(1, Math.round(height * scale)),
  }
}

/** The link of a pasted text, or nothing when it holds anything else. */
export function pastedLink(text: string): string {
  const value = text.trim()
  return /^https:\/\/\S+$/i.test(value) ? value : ''
}
