import type {
  AdminLocalMovieGroup,
  AdminLocalMovieSource,
  AdminPendingMatch,
  AdminPendingShowtime,
  AdminTMDBCandidate,
  AdminTMDBMovie,
  AdminTMDBSearchItem,
  Provider,
} from '../types/api.ts'
import { cinemaProviderLabels } from './adminCinemaFilters.ts'
import {
  localMovieGroupTitle,
  localMovieTitleSimilarity,
  normalizeLocalMovieTitle,
} from './adminLocalMovieGroups.ts'
import { adminTMDBSearchQuery } from './adminTmdbMatches.ts'
import { nonFilmTokenOptions } from './nonFilm.ts'

/** Row of any list of the page. */
export interface ReviewListRow {
  key: string
  title: string
  meta: string
  /** Part of the metadata to notice, such as a runtime gap. */
  alert?: string
  badge: string
  poster?: string | null
}

export interface ReviewListSection {
  key: string
  label: string
  rows: ReviewListRow[]
}

export function reviewSourceKey(source: AdminLocalMovieSource): string {
  return `${source.source_provider}:${source.source_movie_id}`
}

export function reviewGroupKey(localMovieId: string): string {
  return `group:${localMovieId}`
}

export function providerLabel(provider: Provider): string {
  return cinemaProviderLabels[provider] ?? provider
}

/** « 1 h 53 », « 29 min », and « — » for an unknown runtime. */
export function reviewRuntime(minutes: number | null | undefined): string {
  if (!minutes || minutes <= 0) return '—'
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  if (!hours) return `${rest} min`
  return rest ? `${hours} h ${String(rest).padStart(2, '0')}` : `${hours} h`
}

export interface RuntimeGap {
  minutes: number
  label: string
  /** close: same film likely. far: another film, or another cut. */
  level: 'close' | 'near' | 'far'
}

/** Gap of a TMDB runtime from the cinema's, null when either is unknown. */
export function runtimeGap(
  source: number | null | undefined,
  candidate: number | null | undefined,
): RuntimeGap | null {
  if (!source || !candidate || source <= 0 || candidate <= 0) return null
  const minutes = candidate - source
  const size = Math.abs(minutes)
  return {
    minutes,
    label: `${minutes > 0 ? '+' : minutes < 0 ? '−' : ''}${size} min`,
    level: size <= 10 ? 'close' : size <= 20 ? 'near' : 'far',
  }
}

const screeningDate = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'Europe/Paris',
  weekday: 'short',
  day: 'numeric',
  month: 'short',
})
const screeningTime = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'Europe/Paris',
  hour: '2-digit',
  minute: '2-digit',
})

/** « lun. 25 janv. 19:30 », in Paris time. */
export function formatScreening(startTime: string): string {
  const date = new Date(startTime)
  if (Number.isNaN(date.getTime())) return ''
  return `${screeningDate.format(date)} ${screeningTime.format(date)}`
}

/** Cinema and city, without repeating a city already in the cinema's name. */
export function screeningPlace(showtime: AdminPendingShowtime): string {
  const name = normalizeLocalMovieTitle(showtime.theater_name)
  const city = normalizeLocalMovieTitle(showtime.city)
  return !city || ` ${name} `.includes(` ${city} `)
    ? showtime.theater_name
    : `${showtime.theater_name}, ${showtime.city}`
}

/** Version code to show; the unknown version is no evidence. */
export function screeningLanguage(language: string | undefined): string {
  return !language || language.toLowerCase() === 'unknown' ? '' : language
}

export function formatCount(value: number): string {
  // A plain no-break space: the narrow one of fr-FR is missing in some fonts.
  return String(value).replace(/\B(?=(\d{3})+(?!\d))/g, '\u00a0')
}

export function countLabel(count: number, singular: string): string {
  return `${formatCount(count)} ${singular}${count > 1 ? 's' : ''}`
}

export function percent(score: number): string {
  return `${Math.round(score * 100)} %`
}

/** Films whose title, cinema chain or source ID contains the text. */
export function filterReviewItems<
  T extends AdminLocalMovieSource & { source_title: string },
>(items: readonly T[], text: string): T[] {
  const needle = normalizeLocalMovieTitle(text)
  const raw = text.trim().toLowerCase()
  if (!raw) return [...items]
  return items.filter(
    (item) =>
      (needle &&
        (normalizeLocalMovieTitle(item.source_title).includes(needle) ||
          normalizeLocalMovieTitle(
            providerLabel(item.source_provider),
          ).includes(needle))) ||
      item.source_movie_id.toLowerCase().includes(raw),
  )
}

/**
 * Entry to open once some left the list or are being sent: the next one still
 * to decide, else the previous one, else null.
 */
export function nextReviewKey(
  keys: readonly string[],
  current: string,
  unavailable: ReadonlySet<string>,
): string | null {
  const index = keys.indexOf(current)
  const available = (key: string) => !unavailable.has(key)
  return (
    keys.slice(index + 1).find(available) ??
    keys.slice(0, Math.max(index, 0)).reverse().find(available) ??
    null
  )
}

/** Entry `step` away from the current one, staying inside the list. */
export function adjacentReviewKey(
  keys: readonly string[],
  current: string | null,
  step: number,
): string | null {
  if (!keys.length) return null
  const index = current === null ? -1 : keys.indexOf(current)
  if (index < 0) return keys[0]!
  return keys[Math.min(keys.length - 1, Math.max(0, index + step))]!
}

/**
 * Entry to show after a list changed: the same one when it is still listed,
 * else the one now at its place.
 */
export function restoredReviewKey(
  previousKeys: readonly string[],
  keys: readonly string[],
  current: string | null,
): string | null {
  if (current !== null && keys.includes(current)) return current
  if (!keys.length) return null
  const index = current === null ? -1 : previousKeys.indexOf(current)
  if (index < 0) return keys[0]!
  const remaining = new Set(keys)
  return (
    previousKeys.slice(index + 1).find((key) => remaining.has(key)) ??
    keys[Math.min(index, keys.length - 1)]!
  )
}

// ---------------------------------------------------------------- comparison

export interface TMDBDetailsState {
  state: 'loading' | 'ready' | 'error'
  movie: AdminTMDBMovie | null
}

export interface ComparisonColumn {
  id: number
  origin: 'matcher' | 'search' | 'current'
  score: number | null
  title: string
  /** Empty when unknown, « Identique » is left to the display. */
  originalTitle: string
  runtime: number | null
  year: string
  language: string
  genres: string[]
  directors: string[]
  overview: string
  poster: string | null
  detailUrl: string
  details: TMDBDetailsState['state']
}

function comparisonColumn(
  origin: ComparisonColumn['origin'],
  item: AdminTMDBCandidate | AdminTMDBSearchItem,
  details: TMDBDetailsState | undefined,
): ComparisonColumn {
  const movie = details?.movie
  const releaseDate =
    movie?.release_date ??
    ('release_date' in item ? item.release_date : undefined)
  const runtime =
    movie?.runtime_minutes ||
    ('runtime_minutes' in item ? item.runtime_minutes : undefined)
  return {
    id: item.id,
    origin,
    score:
      origin === 'matcher' && 'score' in item ? (item.score ?? null) : null,
    title: item.title,
    originalTitle: item.original_title ?? movie?.original_title ?? '',
    runtime: runtime || null,
    year: releaseDate?.slice(0, 4) ?? '',
    language: movie?.original_language?.toUpperCase() ?? '',
    genres: movie?.genres ?? [],
    directors: movie?.directors ?? [],
    overview: movie?.overview ?? '',
    poster: item.poster_url ?? movie?.poster_url ?? null,
    detailUrl: item.detail_url,
    details: details?.state ?? 'loading',
  }
}

/** Columns to compare: the current match, the matcher's, then those searched. */
export function comparisonColumns(
  match: Pick<AdminPendingMatch, 'candidates' | 'current_match'>,
  searched: readonly AdminTMDBSearchItem[],
  details: ReadonlyMap<number, TMDBDetailsState>,
): ComparisonColumn[] {
  const columns = new Map<number, ComparisonColumn>()
  const add = (
    origin: ComparisonColumn['origin'],
    item: AdminTMDBCandidate | AdminTMDBSearchItem,
  ) => {
    if (!columns.has(item.id))
      columns.set(item.id, comparisonColumn(origin, item, details.get(item.id)))
  }
  if (match.current_match) add('current', match.current_match)
  else for (const candidate of match.candidates) add('matcher', candidate)
  for (const item of searched) add('search', item)
  return [...columns.values()]
}

export function sameTitle(left: string, right: string): boolean {
  return normalizeLocalMovieTitle(left) === normalizeLocalMovieTitle(right)
}

export interface CatalogTitle {
  id: number
  title: string
  poster: string | null
  detailUrl: string
  showtimeCount: number
  nextShowtime: AdminPendingShowtime | null
}

/** Films of the catalog already matched on TMDB under the same title. */
export function sameTitleInCatalog(
  title: string,
  matches: readonly AdminPendingMatch[],
): CatalogTitle[] {
  const films = new Map<number, CatalogTitle>()
  for (const match of matches) {
    const current = match.current_match
    if (
      !current ||
      ![match.source_title, current.title].some((other) =>
        sameTitle(title, other),
      )
    )
      continue
    const film = films.get(current.id) ?? {
      id: current.id,
      title: current.title,
      poster: current.poster_url ?? null,
      detailUrl: current.detail_url,
      showtimeCount: 0,
      nextShowtime: null,
    }
    film.showtimeCount += match.showtime_count ?? 0
    const next = match.next_showtime
    if (
      next &&
      (!film.nextShowtime ||
        Date.parse(next.start_time) < Date.parse(film.nextShowtime.start_time))
    )
      film.nextShowtime = next
    films.set(current.id, film)
  }
  return [...films.values()]
}

// ------------------------------------------------------------------- search

const SEARCH_STOP_WORDS = new Set(
  'les des une aux son ses sur par pour dans avec sans mon mes ton tes nos vos leur leurs est and the with from qui que'.split(
    ' ',
  ),
)

/**
 * Words of a title worth searching alone: TMDB finds nothing for the exact
 * title of a film the matcher left without candidate.
 */
export function searchWords(title: string): string[] {
  const words = new Map<string, string>()
  for (const word of adminTMDBSearchQuery(title).match(/[\p{L}\p{N}]+/gu) ??
    []) {
    const normalized = normalizeLocalMovieTitle(word)
    if (normalized.length < 3 || SEARCH_STOP_WORDS.has(normalized)) continue
    if (!words.has(normalized)) words.set(normalized, word)
  }
  return [...words.values()].slice(0, 8)
}

export function longestSearchWord(words: readonly string[]): string {
  return words.reduce(
    (longest, word) => (word.length > longest.length ? word : longest),
    '',
  )
}

/** First search of a film: its title when TMDB knows it, else its longest word. */
export function initialSearchQuery(
  match: Pick<
    AdminPendingMatch,
    'source_title' | 'candidates' | 'current_match'
  >,
): string {
  // Another film to replace the match is more likely under its TMDB title.
  if (match.current_match) return match.current_match.title
  const title = adminTMDBSearchQuery(match.source_title)
  if (match.candidates.length) return title
  return longestSearchWord(searchWords(match.source_title)) || title
}

/** Query with a title word added or removed, the words in title order. */
export function toggleSearchWord(
  words: readonly string[],
  query: string,
  word: string,
): string {
  const active = activeSearchWords(words, query)
  if (active.has(word)) active.delete(word)
  else active.add(word)
  return words.filter((other) => active.has(other)).join(' ')
}

export function activeSearchWords(
  words: readonly string[],
  query: string,
): Set<string> {
  const searched = new Set(normalizeLocalMovieTitle(query).split(' '))
  return new Set(
    words.filter((word) => searched.has(normalizeLocalMovieTitle(word))),
  )
}

/** A search that is only a positive number is a TMDB ID too. */
export function searchedTMDBId(query: string): number | null {
  const value = query.trim()
  if (!/^\d{1,16}$/.test(value)) return null
  const id = Number(value)
  return Number.isSafeInteger(id) && id > 0 ? id : null
}

/** Results to compare at once for a film without candidate, dated ones first. */
export function autoComparedResults(
  results: readonly AdminTMDBSearchItem[],
  limit = 5,
): AdminTMDBSearchItem[] {
  return [
    ...results.filter((result) => result.release_date),
    ...results.filter((result) => !result.release_date),
  ].slice(0, limit)
}

// ----------------------------------------------------------- session classes

export interface NonFilmColumn {
  label: string
  options: Array<{ value: string; label: string }>
}

const nonFilmColumns = [
  { label: 'Activité', categories: ['activity'] },
  { label: 'Séance animée', categories: ['talk', 'screening'] },
  { label: 'Spectacle sur place', categories: ['stage'] },
  { label: 'Hors programme', categories: ['hidden'] },
]

/** Every class of session, in the columns of the « Pas un film » menu. */
export const nonFilmMenu: readonly NonFilmColumn[] = nonFilmColumns.map(
  ({ label, categories }) => ({
    label,
    options: nonFilmTokenOptions
      .filter(({ value }) => categories.includes(value.split(':')[0]!))
      .map((option) => ({
        value: option.value,
        label:
          option.value === 'stage:show'
            ? 'Spectacle'
            : option.label.split(' · ').at(-1)!,
      })),
  }),
)

// ----------------------------------------------------------------- keyboard

export type ReviewShortcut =
  | { type: 'previous' | 'next' }
  | { type: 'candidate'; index: number }
  | { type: 'confirm' | 'non-film' | 'reject' | 'group' }
  | { type: 'search' | 'escape' }

export interface ReviewShortcutContext {
  /** Focus is in a text field or a select. */
  typing: boolean
  /** Focus is on a control that handles Enter by itself. */
  onControl: boolean
  /** Focus is on a control that handles the arrows, such as a tab or radio. */
  onArrows: boolean
  /** A dialog or a menu is open and handles its own keys. */
  blocked: boolean
}

/** What a key press asks for, or null when it is not for the page. */
export function reviewShortcut(
  event: Pick<
    KeyboardEvent,
    'key' | 'code' | 'ctrlKey' | 'metaKey' | 'altKey' | 'repeat'
  >,
  context: ReviewShortcutContext,
): ReviewShortcut | null {
  if (event.ctrlKey || event.metaKey || event.altKey || context.blocked)
    return null
  if (event.key === 'Escape') return { type: 'escape' }
  if (context.typing) return null
  if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
    if (context.onArrows) return null
    return { type: event.key === 'ArrowUp' ? 'previous' : 'next' }
  }
  // A key held down must not decide several films in a row.
  if (event.repeat) return null
  // The physical key: the digits of a French keyboard need Shift.
  const digit = /^(?:Digit|Numpad)([1-9])$/.exec(event.code)
  if (digit) return { type: 'candidate', index: Number(digit[1]) - 1 }
  if (event.key === 'Enter')
    return context.onControl ? null : { type: 'confirm' }
  if (event.key === '/') return { type: 'search' }
  const letter = event.key.toLowerCase()
  if (letter === 'p') return { type: 'non-film' }
  if (letter === 'n') return { type: 'reject' }
  if (letter === 'g') return { type: 'group' }
  return null
}

// ----------------------------------------------------------------- grouping

/** Best page for a group: the source with a synopsis and a poster. */
export function defaultPrimaryKey(
  sources: readonly (AdminLocalMovieSource & {
    source_overview?: string
    source_poster_url?: string | null
  })[],
): string {
  const best =
    sources.find((item) => item.source_overview && item.source_poster_url) ??
    sources.find((item) => item.source_poster_url) ??
    sources.find((item) => item.source_overview) ??
    sources[0]
  return best ? reviewSourceKey(best) : ''
}

/** Most frequent known runtime, the shortest on a tie. */
export function referenceRuntime(
  runtimes: readonly (number | null | undefined)[],
): number | null {
  const counts = new Map<number, number>()
  for (const runtime of runtimes) {
    if (runtime && runtime > 0)
      counts.set(runtime, (counts.get(runtime) ?? 0) + 1)
  }
  let best: [number, number] | null = null
  for (const entry of counts) {
    if (
      !best ||
      entry[1] > best[1] ||
      (entry[1] === best[1] && entry[0] < best[0])
    )
      best = entry
  }
  return best?.[0] ?? null
}

export function runtimeSpread(
  runtimes: readonly (number | null | undefined)[],
): number | null {
  const known = runtimes.filter(
    (runtime): runtime is number => !!runtime && runtime > 0,
  )
  return known.length < 2 ? null : Math.max(...known) - Math.min(...known)
}

/** Groups still shown in a cinema first, then by title. */
export function sortGroups(
  groups: readonly AdminLocalMovieGroup[],
): AdminLocalMovieGroup[] {
  return groups
    .map((group) => ({
      group,
      rank: group.members.some((member) => member.available) ? 0 : 1,
      title: normalizeLocalMovieTitle(localMovieGroupTitle(group)),
    }))
    .sort(
      (left, right) =>
        left.rank - right.rank ||
        left.title.localeCompare(right.title, 'fr') ||
        left.group.local_movie_id.localeCompare(right.group.local_movie_id),
    )
    .map(({ group }) => group)
}

/** Groups whose ID, or one of whose films, contains the text. */
export function filterGroups(
  groups: readonly AdminLocalMovieGroup[],
  text: string,
): AdminLocalMovieGroup[] {
  const raw = text.trim().toLowerCase()
  if (!raw) return [...groups]
  const needle = normalizeLocalMovieTitle(text)
  return groups.filter(
    (group) =>
      group.local_movie_id.toLowerCase().includes(raw) ||
      group.members.some(
        (member) =>
          member.source_movie_id.toLowerCase().includes(raw) ||
          (!!needle &&
            normalizeLocalMovieTitle(member.source_title).includes(needle)),
      ),
  )
}

export interface GroupMergeSummary {
  films: number
  /** Runtime shared by every source that has one. */
  runtime: number | null
  spread: number | null
  /** Mean of the best similarity of each group to another one. */
  similarity: number | null
}

export function groupMergeSummary(
  groups: readonly AdminLocalMovieGroup[],
): GroupMergeSummary {
  const members = groups.flatMap((group) => group.members)
  const runtimes = members.map((member) => member.source_runtime_minutes)
  const spread = runtimeSpread(runtimes)
  const best = groups.map((group, index) =>
    Math.max(
      0,
      ...groups
        .filter((_, other) => other !== index)
        .flatMap((other) =>
          other.members.flatMap((left) =>
            group.members.map((right) =>
              localMovieTitleSimilarity(left.source_title, right.source_title),
            ),
          ),
        ),
    ),
  )
  return {
    films: members.length,
    runtime: spread ? null : referenceRuntime(runtimes),
    spread: spread || null,
    similarity:
      groups.length > 1
        ? best.reduce((sum, value) => sum + value, 0) / best.length
        : null,
  }
}
