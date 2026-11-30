// Search snippets for cinema pages. Search Console queries name the cinema
// and its town with "programme" ("cinéma le renoir aix programme"), so titles
// lead with those words and descriptions with the films on show.

import { theaterDisplayName } from './theaterDisplayName.ts'

const SEO_TITLE_MAX_LENGTH = 60
const SEO_DESCRIPTION_MAX_LENGTH = 160

function fold(value: string): string {
  return value
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLocaleLowerCase('fr')
    .replace(/[^\p{L}\p{N}]+/gu, ' ')
    .trim()
}

function containsWords(text: string, words: string): boolean {
  const needle = fold(words)
  return needle !== '' && ` ${fold(text)} `.includes(` ${needle} `)
}

function namesCinema(name: string): boolean {
  return /(?:^| )cine/.test(fold(name))
}

// Some providers name cinemas "Town - Name" ("Châteaurenard - Le Rex");
// the cinema page already shows the town beside the name.
export function cinemaDisplayName(name: string, city: string): string {
  const display = theaterDisplayName({ name, city }).trim()
  const match = /^(.+?)\s+[-–—]\s+(.+)$/u.exec(display)
  return match && fold(match[1]!) === fold(city) ? match[2]!.trim() : display
}

function cinemaHeading(name: string, city: string): string {
  const display = cinemaDisplayName(name, city)
  const town = city.trim()
  if (fold(display) === 'cinema') return town ? `Cinéma ${town}` : display
  const heading = namesCinema(display) ? display : `Cinéma ${display}`
  return town && !containsWords(display, town) ? `${heading}, ${town}` : heading
}

// "Le Palace" → "du cinéma Le Palace"; "Cinéma Le Palace" → "du cinéma Le Palace".
function ofCinema(display: string): string {
  const folded = fold(display)
  if (folded === 'cinema') return 'du cinéma'
  if (folded.startsWith('cinema '))
    return `du cinéma ${display.replace(/^\S+\s+/u, '')}`
  return `du cinéma ${display}`
}

export function cinemaSeoTitle(name: string, city: string): string {
  const heading = cinemaHeading(name, city)
  const full = `${heading} : programme et séances`
  return full.length <= SEO_TITLE_MAX_LENGTH ? full : `${heading} : programme`
}

function filmsSummary(titles: readonly string[], shown: number): string {
  const head = titles.slice(0, shown)
  const rest = titles.length - head.length
  if (rest > 0)
    return `${head.join(', ')} et ${rest} ${rest === 1 ? 'autre film' : 'autres films'}`
  if (head.length <= 1) return head.join('')
  return `${head.slice(0, -1).join(', ')} et ${head.at(-1)}`
}

function joinFrench(items: readonly string[]): string {
  if (items.length <= 1) return items.join('')
  return `${items.slice(0, -1).join(', ')} et ${items.at(-1)}`
}

export interface CinemaSeoDescriptionInput {
  name: string
  city: string
  /** Films of the displayed day, most programmed first. */
  movieTitles: readonly string[]
  /** Showtime languages of the displayed day. */
  languages: readonly string[]
  /** Premium format labels the cinema offers ("IMAX", "4DX"). */
  premiumFormats: readonly string[]
}

// No showtime counts: search engines keep snippets for days, so only
// statements that stay true across days are used.
export function cinemaSeoDescription(input: CinemaSeoDescriptionInput): string {
  const display = cinemaDisplayName(input.name, input.city)
  const town = input.city.trim()
  const where = town && !containsWords(display, town) ? ` à ${town}` : ''
  const options = [
    ...(input.languages.includes('VOSTFR') ? ['VF et VOSTFR'] : []),
    ...(input.premiumFormats.length ? [joinFrench(input.premiumFormats)] : []),
  ]
  const lead = `Programme ${ofCinema(display)}${where}${
    options.length ? `, séances ${options.join(', ')}` : ''
  }`
  const titles = [
    ...new Set(input.movieTitles.map((title) => title.trim())),
  ].filter(Boolean)
  if (titles.length === 0) return `${lead}.`
  let description = ''
  for (const shown of [3, 2, 1]) {
    description = `${lead}. À l’affiche : ${filmsSummary(titles, shown)}.`
    if (description.length <= SEO_DESCRIPTION_MAX_LENGTH) break
  }
  return description
}
