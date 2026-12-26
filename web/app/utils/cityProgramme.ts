import type { LocationQuery } from 'vue-router'
import type {
  CityProgrammeMovie,
  CityProgrammeQuery,
  CityProgrammeResponse,
  CityProgrammeSelection,
  CityProgrammeShowtime,
  CityProgrammeSort,
  CityProgrammeTheater,
  Movie,
  QueryLanguage,
  SpecialLabel,
} from '../types/api'
import type { RatingWeightParams } from '../types/ratings'
import { atPlace } from './atPlace.ts'
import { addCalendarDays, formatDateLabel, formatLongDate } from './date.ts'
import { formatLabel } from './formats.ts'
import { WELL_RATED, wellRatedQueryValue } from './movieRatings.ts'
import {
  calendarDate,
  enumQueryValue,
  mergeOwnedQuery,
  positiveSafeInteger,
  singularQueryValue,
} from './routeQuery.ts'
import { isSpecialLabel } from './sessionLabels.ts'
import { languageLabel, queryLanguageValues } from './showtimeFilters.ts'

export const CITY_PAGE_SIZE = 40
/** The « Classiques » tab shows from this many classics in the week. */
export const CITY_CLASSICS_TAB_MINIMUM = 1
/** Tabs, filters and sort show from this many films in the week. */
const CITY_CONTROLS_MINIMUM = 15
const CITY_MAX_MOVIES = 400
/** Links to a film keep the cinemas showing it most, not a whole big city. */
const FILM_LINK_THEATERS = 10

export const cityHourOptions = [
  { value: '', label: 'Toute la journée' },
  { value: 'matin', label: 'Matin, avant 12h' },
  { value: 'apres-midi', label: 'Après-midi, 12h à 18h' },
  { value: 'soir', label: 'Soir, après 18h' },
] as const satisfies readonly { value: string; label: string }[]
export type CityHours = (typeof cityHourOptions)[number]['value']

const cityHourRanges = {
  '': { after: undefined, before: undefined },
  matin: { after: undefined, before: '12:00' },
  'apres-midi': { after: '12:00', before: '18:00' },
  soir: { after: '18:00', before: undefined },
} satisfies Record<CityHours, { after?: string; before?: string }>

export const citySortLabels = {
  showtimes: 'plus de séances',
  next: 'prochaine séance',
  title: 'titre',
  cycles: 'réalisateur',
  rating: 'mieux notés',
} satisfies Record<CityProgrammeSort, string>

/** What the page shows, as read from its address. */
export interface CityView {
  selection: CityProgrammeSelection
  week: boolean
  date: string | undefined
  theaters: string[]
  language: QueryLanguage
  hours: CityHours
  /** Only the films with one of the best averages. */
  wellRated: boolean
  sort: CityProgrammeSort
  page: number
}

const OWNED_QUERY_KEYS = [
  'selection',
  'period',
  'date',
  'theaters',
  'language',
  'hours',
  'rating',
  'sort',
  'page',
] as const

export function defaultCitySort(
  selection: CityProgrammeSelection,
): CityProgrammeSort {
  return selection === 'classics' ? 'cycles' : 'showtimes'
}

/** Without a day in the address, a city opens on the week. */
export function parseCityView(query: LocationQuery): CityView {
  const value = (key: string) => singularQueryValue(query[key])
  const selection =
    enumQueryValue(value('selection'), ['new', 'classics']) ?? 'all'
  const date = calendarDate(value('date'))
  const theaters = (value('theaters') ?? '').split(',').filter(Boolean)
  return {
    selection,
    week: !date,
    date,
    theaters: [...new Set(theaters)].slice(0, 100),
    language: enumQueryValue(value('language'), queryLanguageValues) ?? 'ALL',
    hours:
      enumQueryValue(
        value('hours'),
        cityHourOptions.map((option) => option.value),
      ) ?? '',
    wellRated: value('rating') === wellRatedQueryValue,
    sort:
      enumQueryValue(value('sort'), [
        'showtimes',
        'next',
        'title',
        'cycles',
        'rating',
      ]) ?? defaultCitySort(selection),
    page: Math.min(
      positiveSafeInteger(value('page')) ?? 1,
      CITY_MAX_MOVIES / CITY_PAGE_SIZE,
    ),
  }
}

/** The address of a view. Defaults are left out. */
export function cityViewQuery(
  query: LocationQuery,
  view: CityView,
): LocationQuery {
  return mergeOwnedQuery(query, OWNED_QUERY_KEYS, {
    selection: view.selection === 'all' ? undefined : view.selection,
    // Former addresses of the week, which is now the default.
    period: undefined,
    date: view.week ? undefined : view.date,
    theaters: view.theaters.length ? view.theaters.join(',') : undefined,
    language: view.language === 'ALL' ? undefined : view.language,
    hours: view.hours || undefined,
    rating: view.wellRated ? wellRatedQueryValue : undefined,
    sort: view.sort === defaultCitySort(view.selection) ? undefined : view.sort,
    page: view.page > 1 ? String(view.page) : undefined,
  })
}

/** The session filters of a view, for the API. */
function cityFilterParams(view: CityView, excludedTypes: string) {
  const hours = cityHourRanges[view.hours]
  return {
    theaters: view.theaters.length ? view.theaters.join(',') : undefined,
    language: view.language === 'ALL' ? undefined : view.language,
    start_after: hours.after,
    start_before: hours.before,
    exclude_types: excludedTypes || undefined,
  } satisfies CityProgrammeQuery
}

/** Whether the API needs the ratings to list the films of a view. */
export function isRatedCityView(
  view: Pick<CityView, 'sort' | 'wellRated'>,
): boolean {
  return view.sort === 'rating' || view.wellRated
}

/**
 * Without `weights`, a view by rating is read as if it were not: see
 * `useRatedView`.
 */
export function cityProgrammeParams(
  view: CityView,
  excludedTypes: string,
  everyMovie = false,
  weights: RatingWeightParams | null = null,
): CityProgrammeQuery {
  const rated = weights !== null && isRatedCityView(view)
  return {
    ...cityFilterParams(view, excludedTypes),
    ...(rated ? weights : null),
    minimum_rating: rated && view.wellRated ? WELL_RATED : undefined,
    selection: view.selection === 'all' ? undefined : view.selection,
    date: view.date,
    days: view.week ? 7 : undefined,
    sort:
      view.sort === 'rating' && !rated
        ? defaultCitySort(view.selection)
        : view.sort,
    limit: everyMovie ? CITY_MAX_MOVIES : view.page * CITY_PAGE_SIZE,
  }
}

/** Every session of one film on one day, under the same filters. */
export function cityMovieParams(
  view: CityView,
  excludedTypes: string,
  movie: string,
  date: string,
): CityProgrammeQuery {
  return { ...cityFilterParams(view, excludedTypes), movie, date }
}

/**
 * Rows for a dense city, a week, or films grouped by director. Elsewhere a day
 * shows every session, cinema by cinema.
 */
export function usesCompactLayout(
  programme: Pick<CityProgrammeResponse, 'compact'>,
  view: Pick<CityView, 'week' | 'selection' | 'sort'>,
): boolean {
  return (
    programme.compact ||
    view.week ||
    view.selection === 'classics' ||
    view.sort === 'cycles'
  )
}

/**
 * Tabs, filters and sort, instead of plain cinema buttons. The films of the
 * week decide, so that a quiet day keeps them; so does a view using them.
 */
export function showsCityControls(
  programme: Pick<CityProgrammeResponse, 'compact' | 'upcoming_movie_count'>,
  view: Pick<
    CityView,
    'selection' | 'language' | 'hours' | 'sort' | 'wellRated'
  >,
): boolean {
  return (
    programme.compact ||
    programme.upcoming_movie_count >= CITY_CONTROLS_MINIMUM ||
    view.selection !== 'all' ||
    view.language !== 'ALL' ||
    view.hours !== '' ||
    isRatedCityView(view)
  )
}

/** « 19e », « 1er », for the cities the post office splits; '' elsewhere. */
export function arrondissement(postalCode: string): string {
  const match = /^(?:75[01]|690|130)(\d{2})$/.exec(postalCode)
  const number = Number(match?.[1])
  const last = postalCode.startsWith('75')
    ? 20
    : postalCode.startsWith('69')
      ? 9
      : 16
  if (!number || number > last) return ''
  return number === 1 ? '1er' : `${number}e`
}

/** « du 23 au 29 décembre », « du 29 décembre au 4 janvier ». */
export function periodLabel(from: string, through: string): string {
  // « mercredi 23 décembre » without its weekday.
  const dayMonth = (date: string) =>
    formatLongDate(date).split(' ').slice(1).join(' ')
  const first = dayMonth(from)
  return from.slice(0, 7) === through.slice(0, 7)
    ? `du ${first.split(' ')[0]} au ${dayMonth(through)}`
    : `du ${first} au ${dayMonth(through)}`
}

function counted(count: number, singular: string): string {
  return `${count} ${singular}${count > 1 ? 's' : ''}`
}

const selectionNouns = {
  all: 'film',
  new: 'nouveauté',
  classics: 'classique',
} satisfies Record<CityProgrammeSelection, string>

/** The one sentence under the title. */
export function citySummary(
  programme: Pick<
    CityProgrammeResponse,
    'from' | 'through' | 'total' | 'showtime_count' | 'theater_count'
  >,
  view: Pick<CityView, 'week' | 'selection'>,
  compact: boolean,
): string {
  const content = compact
    ? counted(programme.total, selectionNouns[view.selection])
    : counted(programme.showtime_count, 'séance')
  const place = programme.theater_count
    ? ` dans ${counted(programme.theater_count, 'cinéma')}`
    : ''
  if (view.week)
    return `${content}${place}, ${periodLabel(programme.from, programme.through)}.`
  const day = formatLongDate(programme.from)
  return `${day.charAt(0).toUpperCase()}${day.slice(1)} : ${content}${place}.`
}

/** « 1h29 »; '' when unknown. */
export function compactRuntime(minutes: number): string {
  if (!Number.isInteger(minutes) || minutes <= 0) return ''
  const rest = String(minutes % 60).padStart(2, '0')
  return minutes < 60 ? `${minutes} min` : `${Math.floor(minutes / 60)}h${rest}`
}

/** « Yasujirō Ozu, 1932, 1h29 ». A cycle already names its director. */
export function movieFacts(film: CityProgrammeMovie, inCycle = false) {
  return [
    ...(inCycle
      ? []
      : film.directors.slice(0, 2).map((director) => director.name)),
    film.release_date?.slice(0, 4) ?? '',
    compactRuntime(film.movie.runtime_minutes),
  ].filter(Boolean)
}

/** Weekday and day of a session: « Mer. 23 ». */
export function shortDay(date: string): string {
  const label = formatDateLabel(date, '')
  return label.charAt(0).toUpperCase() + label.slice(1)
}

export interface CitySession {
  showtime: CityProgrammeShowtime
  theaterId: string
  movieUrl: string | null
}

/** The sessions of a film in every cinema, in start order. */
export function citySessions(film: CityProgrammeMovie): CitySession[] {
  return film.theaters
    .flatMap((theater) =>
      theater.showtimes.map((showtime) => ({
        showtime,
        theaterId: theater.id,
        movieUrl: theater.movie_url,
      })),
    )
    .sort((left, right) =>
      left.showtime.start_time.localeCompare(right.showtime.start_time),
    )
}

/** The dates of a period, first and last included. */
export function periodDates(from: string, through: string): string[] {
  const dates: string[] = []
  for (
    let date = from;
    date && date <= through && dates.length < 31;
    date = addCalendarDays(date, 1)
  )
    dates.push(date)
  return dates
}

const shortLabels = {
  film_team: 'Équipe',
  debate: 'Débat',
  cine_club: 'Ciné-club',
  relaxed: 'Relax',
  cine_concert: 'Concert',
} satisfies Record<SpecialLabel, string>

// The other formats fit as they are.
const shortFormats = new Map([
  ['INFINITY_VISION', 'Infinity'],
  ['DOLBY', 'Dolby'],
  ['LASER_ULTRA', 'Laser'],
  ['SCREENX', 'ScreenX'],
])

/**
 * What fits in a box of fixed size: a version, and one badge. What sets the
 * session apart wins the badge; the format then joins the version.
 */
export function sessionBoxText(
  showtime: Omit<CityProgrammeShowtime, 'date'>,
  movie: Pick<Movie, 'original_language'>,
  advanceMovie = false,
): { version: string; badge: string } {
  const version = showtime.language
    ? languageLabel(showtime.language, movie.original_language)
    : ''
  const format =
    !showtime.format || showtime.format === '2D'
      ? ''
      : (shortFormats.get(showtime.format) ?? formatLabel(showtime.format))
  const special = showtime.labels?.find(isSpecialLabel)
  const apart = special
    ? shortLabels[special]
    : showtime.advance_screening && !advanceMovie
      ? 'AVP'
      : ''
  return apart
    ? { version: [version, format].filter(Boolean).join(' '), badge: apart }
    : { version, badge: format }
}

/** The only version of a film's sessions, « VOST » for VOSTFR; '' if mixed. */
export function soleVersion(
  sessions: readonly CitySession[],
  movie: Pick<Movie, 'original_language'>,
): string {
  const versions = new Set(
    sessions.map(({ showtime }) =>
      showtime.language
        ? languageLabel(showtime.language, movie.original_language)
        : '',
    ),
  )
  const [version = ''] = versions
  return versions.size === 1 ? version.replace('VOSTFR', 'VOST') : ''
}

/** Cinemas a link to the film keeps: those showing it most. */
export function filmLinkTheaters(film: CityProgrammeMovie): string[] {
  return film.theaters.slice(0, FILM_LINK_THEATERS).map((theater) => theater.id)
}

export interface CityMovieGroup {
  key: string
  title: string
  detail: string
  cycle: boolean
  /** The single cinema of a cycle, not repeated on each film. */
  theaterId: string | null
  movies: CityProgrammeMovie[]
}

/** Director cycles first, then the other films, as the API ordered them. */
export function cityMovieGroups(
  programme: Pick<CityProgrammeResponse, 'cycles' | 'items' | 'theaters'>,
  movies: readonly CityProgrammeMovie[],
  total: number,
  selection: CityProgrammeSelection,
): CityMovieGroup[] {
  const theaters = new Map(
    programme.theaters.map((theater) => [theater.id, theater]),
  )
  const groups: CityMovieGroup[] = []
  for (const cycle of programme.cycles) {
    const films = movies.filter(
      (film) => film.cycle_director_id === cycle.director.id,
    )
    if (films.length === 0) continue
    const [first] = cycle.theater_ids
    const only =
      cycle.theater_ids.length === 1 && first ? theaters.get(first) : undefined
    groups.push({
      key: `cycle-${cycle.director.id}`,
      title: cycle.director.name,
      detail: `${counted(cycle.movie_count, 'film')}, ${only ? `tous ${atPlace(theaterWithDistrict(only))}` : counted(cycle.theater_ids.length, 'cinéma')}`,
      cycle: true,
      theaterId: only?.id ?? null,
      movies: films,
    })
  }
  const others = movies.filter((film) => film.cycle_director_id === null)
  if (others.length === 0) return groups
  const cycleMovies = programme.cycles.reduce(
    (sum, cycle) => sum + cycle.movie_count,
    0,
  )
  groups.push({
    key: 'others',
    // Without a cycle above it, the list needs no heading.
    title: groups.length
      ? selection === 'classics'
        ? 'Autres classiques'
        : 'Autres films'
      : '',
    detail: counted(total - cycleMovies, 'film'),
    cycle: false,
    theaterId: null,
    movies: others,
  })
  return groups
}

export function theaterWithDistrict(
  theater: Pick<CityProgrammeTheater, 'name' | 'postal_code'>,
): string {
  const district = arrondissement(theater.postal_code)
  return district ? `${theater.name} (${district})` : theater.name
}
