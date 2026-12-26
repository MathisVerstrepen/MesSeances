import type { SpecialFilter } from '~/types/api'
import { addCalendarDays, isCalendarDate } from './date.ts'
import { wellRatedQueryValue } from './movieRatings.ts'
import { type SpecialChoice, specialValues } from './specialSessions.ts'

export const MOVIE_DURATION_FILTERS = ['short', 'medium', 'long'] as const
export const MOVIE_DATE_PRESETS = ['today', 'tomorrow', 'weekend'] as const
export const MAX_MOVIE_DIRECTOR_FILTERS = 10

export type MovieDurationFilter = (typeof MOVIE_DURATION_FILTERS)[number]
export type MovieDatePreset = (typeof MOVIE_DATE_PRESETS)[number]
export type MovieDateMode = 'none' | MovieDatePreset | 'custom' | 'range'

export interface MovieCatalogFilters {
  genres: string[]
  /** TMDB person IDs, present only when at least one director is selected. */
  directors?: string[]
  allTheaters?: true
  duration?: MovieDurationFilter
  /** Films with at least one session of this type. */
  special?: SpecialFilter
  /** Films with one of the best averages. */
  wellRated?: true
  date?: MovieDatePreset | string
  dateTo?: string
}

export interface MovieCatalogFilterDraft {
  genres: string[]
  directors: string[]
  allTheaters: boolean
  duration: MovieDurationFilter | ''
  special: SpecialChoice
  wellRated: boolean
  dateMode: MovieDateMode
  customDate: string
  rangeStart: string
  rangeEnd: string
}

interface SerializedMovieCatalogFilters {
  genres: string | undefined
  directors: string | undefined
  all_theaters: '1' | undefined
  duration: MovieDurationFilter | undefined
  date: string | undefined
  date_to: string | undefined
  special: SpecialFilter | undefined
  rating: string | undefined
}

type QueryValue = string | null | undefined | (string | null)[]

const genreCollator = new Intl.Collator('fr-FR', { sensitivity: 'base' })

function scalarQueryValue(value: QueryValue): string | undefined {
  if (value === null || value === undefined || Array.isArray(value))
    return undefined
  return value
}

function durationFilter(
  value: string | undefined,
): MovieDurationFilter | undefined {
  switch (value) {
    case 'short':
    case 'medium':
    case 'long':
      return value
    default:
      return undefined
  }
}

function specialFilter(value: string | undefined): SpecialFilter | undefined {
  const choice = specialValues.find((candidate) => candidate === value)
  return choice === 'ALL' ? undefined : choice
}

function datePreset(value: string | undefined): MovieDatePreset | undefined {
  switch (value) {
    case 'today':
    case 'tomorrow':
    case 'weekend':
      return value
    default:
      return undefined
  }
}

export function normalizeMovieGenres(genres: readonly string[]): string[] {
  const unique = new Map<string, string>()
  for (const genre of genres) {
    const normalized = genre.trim()
    if (!normalized) continue
    const key = normalized.toLocaleLowerCase('fr-FR')
    if (!unique.has(key)) unique.set(key, normalized)
  }
  return [...unique.values()].sort(
    (left, right) =>
      genreCollator.compare(left, right) || left.localeCompare(right),
  )
}

const DIRECTOR_ID = /^[1-9]\d{0,17}$/

/** Deduplicates valid director IDs in numeric order and keeps at most ten. */
export function normalizeMovieDirectors(ids: readonly string[]): string[] {
  const unique = [...new Set(ids.map((id) => id.trim()))].filter((id) =>
    DIRECTOR_ID.test(id),
  )
  return unique
    .sort(
      (left, right) =>
        left.length - right.length ||
        (left < right ? -1 : left > right ? 1 : 0),
    )
    .slice(0, MAX_MOVIE_DIRECTOR_FILTERS)
}

function directorsFromQuery(value: QueryValue): string[] {
  const raw = scalarQueryValue(value)
  if (!raw) return []
  const ids = raw.split(',')
  if (ids.some((id) => !DIRECTOR_ID.test(id.trim()))) return []
  return normalizeMovieDirectors(ids)
}

function genresFromQuery(value: QueryValue): string[] {
  const raw = scalarQueryValue(value)
  if (!raw) return []
  const genres = raw.split(',')
  if (genres.some((genre) => !genre.trim())) return []
  return normalizeMovieGenres(genres)
}

function isCurrentOrFutureDate(value: string, today: string): boolean {
  return isCalendarDate(value) && value >= today
}

export function parseMovieCatalogFilters(
  query: Readonly<Record<string, QueryValue>>,
  today: string,
): MovieCatalogFilters {
  const filters: MovieCatalogFilters = { genres: genresFromQuery(query.genres) }
  const directors = directorsFromQuery(query.directors)
  if (directors.length) filters.directors = directors
  if (scalarQueryValue(query.all_theaters) === '1') filters.allTheaters = true
  const duration = durationFilter(scalarQueryValue(query.duration))
  if (duration) filters.duration = duration
  const special = specialFilter(scalarQueryValue(query.special))
  if (special) filters.special = special
  if (scalarQueryValue(query.rating) === wellRatedQueryValue)
    filters.wellRated = true

  const date = scalarQueryValue(query.date)
  const preset = datePreset(date)
  if (preset) {
    filters.date = preset
    return filters
  }
  if (!date || !isCurrentOrFutureDate(date, today)) return filters

  filters.date = date
  const dateTo = scalarQueryValue(query.date_to)
  if (dateTo && isCurrentOrFutureDate(dateTo, today) && dateTo > date)
    filters.dateTo = dateTo
  return filters
}

export function serializeMovieCatalogFilters(
  filters: MovieCatalogFilters,
): SerializedMovieCatalogFilters {
  const genres = normalizeMovieGenres(filters.genres)
  const directors = normalizeMovieDirectors(filters.directors ?? [])
  return {
    genres: genres.length ? genres.join(',') : undefined,
    directors: directors.length ? directors.join(',') : undefined,
    all_theaters: filters.allTheaters === true ? '1' : undefined,
    duration: filters.duration,
    date: filters.date,
    date_to: filters.dateTo,
    special: filters.special,
    rating: filters.wellRated ? wellRatedQueryValue : undefined,
  }
}

export function movieCatalogFilterDraft(
  filters: MovieCatalogFilters,
  today: string,
): MovieCatalogFilterDraft {
  const base: MovieCatalogFilterDraft = {
    genres: normalizeMovieGenres(filters.genres),
    directors: normalizeMovieDirectors(filters.directors ?? []),
    allTheaters: filters.allTheaters === true,
    duration: filters.duration ?? '',
    special: filters.special ?? 'ALL',
    wellRated: filters.wellRated === true,
    dateMode: 'none',
    customDate: today,
    rangeStart: today,
    rangeEnd: addCalendarDays(today, 1),
  }
  const preset = datePreset(filters.date)
  if (preset) {
    base.dateMode = preset
  } else if (filters.date && isCalendarDate(filters.date)) {
    base.dateMode = filters.dateTo ? 'range' : 'custom'
    base.customDate = filters.date
    base.rangeStart = filters.date
    base.rangeEnd = filters.dateTo ?? filters.date
  }
  return base
}

export function movieCatalogDraftError(
  draft: MovieCatalogFilterDraft,
  today: string,
): string {
  if (draft.dateMode === 'custom') {
    if (!isCalendarDate(draft.customDate))
      return 'Saisissez une date valide au format dd-MM-yy.'
    if (draft.customDate < today)
      return 'Choisissez aujourd’hui ou une date ultérieure.'
  }
  if (draft.dateMode === 'range') {
    if (!isCalendarDate(draft.rangeStart) || !isCalendarDate(draft.rangeEnd))
      return 'Saisissez deux dates valides au format dd-MM-yy.'
    if (draft.rangeStart < today || draft.rangeEnd < today)
      return 'Choisissez aujourd’hui ou des dates ultérieures.'
    if (draft.rangeEnd < draft.rangeStart)
      return 'La date de fin doit être égale ou postérieure à la date de début.'
  }
  return ''
}

export function movieCatalogFiltersFromDraft(
  draft: MovieCatalogFilterDraft,
  today: string,
): MovieCatalogFilters | null {
  if (movieCatalogDraftError(draft, today)) return null
  const filters: MovieCatalogFilters = {
    genres: normalizeMovieGenres(draft.genres),
    duration: draft.duration || undefined,
  }
  const directors = normalizeMovieDirectors(draft.directors)
  if (directors.length) filters.directors = directors
  if (draft.allTheaters) filters.allTheaters = true
  if (draft.special !== 'ALL') filters.special = draft.special
  if (draft.wellRated) filters.wellRated = true
  const preset = datePreset(draft.dateMode)
  if (preset) {
    filters.date = preset
  } else if (draft.dateMode === 'custom') {
    filters.date = draft.customDate
  } else if (draft.dateMode === 'range') {
    filters.date = draft.rangeStart
    if (draft.rangeEnd > draft.rangeStart) filters.dateTo = draft.rangeEnd
  }
  return filters
}

export function hasMovieCatalogFilters(filters: MovieCatalogFilters): boolean {
  return Boolean(
    filters.genres.length ||
      filters.directors?.length ||
      filters.allTheaters ||
      filters.duration ||
      filters.special ||
      filters.wellRated ||
      filters.date,
  )
}

export function movieCatalogFiltersKey(filters: MovieCatalogFilters): string {
  const values = serializeMovieCatalogFilters(filters)
  return [
    values.genres,
    values.directors,
    values.all_theaters,
    values.duration,
    values.date,
    values.date_to,
    values.special,
    values.rating,
  ]
    .map((value) => value ?? '')
    .join('|')
}
