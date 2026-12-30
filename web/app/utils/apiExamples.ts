import type {
  CatalogMovie,
  CityProgrammeResponse,
  Movie,
  MovieShowtimesResponse,
  Showtime,
  SlotResult,
  Theater,
} from '../types/api'
import { sessionBoxText } from './cityProgramme.ts'
import { formatParisTime } from './date.ts'

export type ApiExampleId = 'city' | 'nearby' | 'film' | 'slot'
export type ApiSnippetLanguage = 'curl' | 'JavaScript' | 'Python'

export const apiSnippetLanguages = [
  'curl',
  'JavaScript',
  'Python',
] as const satisfies readonly ApiSnippetLanguage[]

export interface ApiExampleOption {
  label: string
  /** Request path, query included. */
  path: string
}

export interface ApiExample {
  id: ApiExampleId
  label: string
  field: string
  options: ApiExampleOption[]
}

export interface ApiExampleSession {
  time: string
  version: string
}

/** One line of what a site could show from the answer. */
export interface ApiExampleRow {
  key: string
  title: string
  detail: string
  sessions: ApiExampleSession[]
  aside: string
  asideDetail: string
}

export interface ApiExampleAnswer {
  /** Shortened answer, as indented JSON; cuts read « … ». */
  json: string
  rows: ApiExampleRow[]
  /** How a displayed value was read, when no field gives it as is. */
  notes: string[]
}

/** The answers the examples read, by example. */
export interface ApiExampleResponses {
  city: CityProgrammeResponse
  nearby: ApiNearbyTheater[]
  film: MovieShowtimesResponse
  slot: SlotResult[]
}

export type ApiNearbyTheater = Theater & { distance_km?: number }

const LILLE = '50.637,3.064'
const SESSION_LIMIT = 8
const FILM_LIMIT = 3
const ROW_LIMIT = 6

/** Catalog read naming the films the TMDB example offers. */
export function apiExampleFilmsQuery(date: string) {
  return {
    near: LILLE,
    date,
    sort: 'showtimes_desc',
    page_size: 10,
    facets: 'none',
  } as const
}

export function apiExampleFilms(movies: readonly CatalogMovie[]) {
  return movies
    .flatMap((movie) =>
      movie.tmdb_id === null
        ? []
        : [{ tmdbId: movie.tmdb_id, title: movie.title }],
    )
    .slice(0, FILM_LIMIT)
}

/**
 * The cities are small enough for the programme to detail every film: dense
 * ones only count the sessions of their busiest films.
 */
export function apiExamples(
  date: string,
  films: readonly { tmdbId: number; title: string }[],
): ApiExample[] {
  const examples: ApiExample[] = [
    {
      id: 'city',
      label: 'Le programme d’une ville',
      field: 'Ville',
      options: [
        ['Lille', 'lille'],
        ['Rennes', 'rennes'],
        ['Grenoble', 'grenoble'],
      ].map(([label = '', slug]) => ({
        label,
        path: `/api/v1/cities/${slug}/programme?date=${date}`,
      })),
    },
    {
      id: 'nearby',
      label: 'Les cinémas autour d’un point',
      field: 'Autour de',
      options: [
        { label: 'Lille, Grand-Place', query: `near=${LILLE}&radius_km=5` },
        {
          label: 'Lyon, place Bellecour',
          query: 'near=45.758,4.832&radius_km=3',
        },
        {
          label: 'Nantes, place Royale',
          query: 'near=47.214,-1.558&radius_km=5',
        },
      ].map(({ label, query }) => ({
        label,
        path: `/api/v1/theaters?${query}`,
      })),
    },
    {
      id: 'film',
      label: 'Un film par son identifiant TMDB',
      field: 'Film',
      options: films.map(({ tmdbId, title }) => ({
        label: title,
        path: `/api/v1/movies/tmdb-film-${tmdbId}/showtimes?city=lille&date=${date}`,
      })),
    },
    {
      id: 'slot',
      label: 'Les séances dans un créneau',
      field: 'Horaires',
      options: [
        ['18:00', '21:00'],
        ['14:00', '17:00'],
        ['20:00', '23:30'],
      ].map(([after, before]) => ({
        label: `De ${after} à ${before}`,
        path: `/api/v1/search/slot?city=lille&date=${date}&start_after=${after}&finish_before=${before}`,
      })),
    },
  ]
  return examples.filter((example) => example.options.length > 0)
}

const USER_AGENT = 'MonSite/1.0 (+https://monsite.fr)'

/** Ready-to-paste request for an example path, on this site's own address. */
export function apiSnippet(
  site: string,
  path: string,
  language: ApiSnippetLanguage,
): string {
  const url = `${site}${path}`
  if (language === 'curl')
    return `curl -A '${USER_AGENT}' --compressed \\\n  '${url}'`
  if (language === 'JavaScript')
    return `const response = await fetch(
  '${url}',
  { headers: { 'User-Agent': '${USER_AGENT}' } },
)
const data = await response.json()`
  const [address, query = ''] = url.split('?')
  const parameters = [...new URLSearchParams(query)]
    .map(([name, value]) => `        '${name}': '${value}',\n`)
    .join('')
  return `import requests

data = requests.get(
    '${address}',
    params={
${parameters}    },
    headers={'User-Agent': '${USER_AGENT}'},
).json()`
}

const CUT = '…'

type JsonValue =
  | string
  | number
  | boolean
  | null
  | undefined
  | JsonValue[]
  | { [key: string]: JsonValue }

/** Indented JSON where a « … » entry marks what was left out. */
function shortenedJson(value: JsonValue): string {
  return JSON.stringify(value, null, 2)
    .replaceAll(`"${CUT}": "${CUT}"`, CUT)
    .replaceAll(`"${CUT}"`, CUT)
}

const cut = { [CUT]: CUT }

/** The first item, then a cut when there are others. */
function firstOf<T>(
  items: readonly T[],
  shorten: (item: T) => JsonValue,
): JsonValue[] {
  return items.length === 0
    ? []
    : [shorten(items[0]!), ...(items.length > 1 ? [CUT] : [])]
}

type ExampleShowtime = Pick<
  Showtime,
  | 'start_time'
  | 'end_time'
  | 'estimated_end_time'
  | 'language'
  | 'format'
  | 'room'
  | 'booking_url'
>

function shortShowtime(showtime: ExampleShowtime): JsonValue {
  return {
    start_time: showtime.start_time,
    end_time: showtime.end_time,
    estimated_end_time: showtime.estimated_end_time,
    language: showtime.language,
    format: showtime.format,
    room: showtime.room,
    booking_url: showtime.booking_url,
    ...cut,
  }
}

function exampleSessions(
  showtimes: readonly Parameters<typeof sessionBoxText>[0][],
  movie: Pick<Movie, 'original_language'>,
): ApiExampleSession[] {
  return showtimes.slice(0, SESSION_LIMIT).map((showtime) => {
    const { version, badge } = sessionBoxText(showtime, movie)
    return {
      time: formatParisTime(showtime.start_time),
      version: [version, badge].filter(Boolean).join(' '),
    }
  })
}

function sessionNotes(rows: readonly ApiExampleRow[]): string[] {
  const french = rows.some(({ sessions }) =>
    sessions.some(({ version }) => version.startsWith('VOF')),
  )
  return [
    ...(french
      ? [
          '« VOF » : la séance porte `language` à `VF`, et le film `original_language` à `fr`.',
        ]
      : []),
    'Fin de séance : si `end_time` est égal à `start_time`, le cinéma ne la donne pas. Lisez `estimated_end_time`.',
  ]
}

const emptyRow = { sessions: [], aside: '', asideDetail: '' }

function cityAnswer(response: CityProgrammeResponse): ApiExampleAnswer {
  const names = new Map(
    response.theaters.map((theater) => [theater.id, theater.name]),
  )
  const detailed = response.items.flatMap((film) => {
    const theater = film.theaters.find((item) => item.showtimes.length > 0)
    return theater ? [{ film, theater }] : []
  })
  const rows = detailed.slice(0, FILM_LIMIT).map(({ film, theater }) => ({
    ...emptyRow,
    key: film.movie.slug,
    title: film.movie.title,
    detail: names.get(theater.id) ?? '',
    sessions: exampleSessions(theater.showtimes, film.movie),
  }))
  return {
    json: shortenedJson({
      from: response.from,
      showtime_count: response.showtime_count,
      items: firstOf(detailed, ({ film, theater }) => ({
        movie: {
          title: film.movie.title,
          slug: film.movie.slug,
          original_language: film.movie.original_language,
          runtime_minutes: film.movie.runtime_minutes,
          ...cut,
        },
        theaters: [
          {
            id: theater.id,
            showtimes: firstOf(theater.showtimes, shortShowtime),
            ...cut,
          },
        ],
        ...cut,
      })),
      ...cut,
    }),
    rows,
    notes: sessionNotes(rows),
  }
}

const distance = new Intl.NumberFormat('fr-FR', {
  minimumFractionDigits: 1,
  maximumFractionDigits: 1,
})

function nearbyAnswer(theaters: ApiNearbyTheater[]): ApiExampleAnswer {
  return {
    json: shortenedJson(
      firstOf(theaters, (theater) => ({
        name: theater.name,
        slug: theater.slug,
        address: theater.address,
        postal_code: theater.postal_code,
        city: theater.city,
        latitude: theater.latitude,
        longitude: theater.longitude,
        distance_km: theater.distance_km,
        available_dates: firstOf(theater.available_dates, (date) => date),
        ...cut,
      })),
    ),
    rows: theaters.slice(0, ROW_LIMIT).map((theater) => ({
      ...emptyRow,
      key: theater.id,
      title: theater.name,
      detail: theater.city,
      aside:
        theater.distance_km === undefined
          ? ''
          : `${distance.format(theater.distance_km)} km`,
    })),
    notes: [],
  }
}

function filmAnswer(response: MovieShowtimesResponse): ApiExampleAnswer {
  const { movie, theaters } = response
  const rows = theaters.slice(0, FILM_LIMIT).map((theater) => ({
    ...emptyRow,
    key: theater.id,
    title: theater.name,
    detail: theater.city,
    sessions: exampleSessions(theater.showtimes, movie),
  }))
  return {
    json: shortenedJson({
      movie: {
        title: movie.title,
        slug: movie.slug,
        tmdb_id: movie.tmdb_id,
        original_language: movie.original_language,
        runtime_minutes: movie.runtime_minutes,
        ...cut,
      },
      date: response.date,
      theaters: firstOf(theaters, (theater) => ({
        name: theater.name,
        slug: theater.slug,
        city: theater.city,
        showtimes: firstOf(theater.showtimes, shortShowtime),
        ...cut,
      })),
      ...cut,
    }),
    rows,
    notes: sessionNotes(rows),
  }
}

function slotAnswer(results: SlotResult[]): ApiExampleAnswer {
  return {
    json: shortenedJson(
      firstOf(results, ({ showtime, theater, ...result }) => ({
        showtime: {
          movie: {
            title: showtime.movie.title,
            slug: showtime.movie.slug,
            ...cut,
          },
          start_time: showtime.start_time,
          language: showtime.language,
          format: showtime.format,
          booking_url: showtime.booking_url,
          ...cut,
        },
        theater: { name: theater.name, city: theater.city, ...cut },
        effective_end_time: result.effective_end_time,
        ...cut,
      })),
    ),
    rows: results.slice(0, ROW_LIMIT).map((result) => ({
      ...emptyRow,
      key: result.showtime.id,
      title: result.showtime.movie.title,
      detail: result.theater.name,
      aside: formatParisTime(result.effective_start_time),
      asideDetail: `fin ${formatParisTime(result.effective_end_time)}`,
    })),
    notes: [
      '`effective_end_time` est la fin donnée par le cinéma, ou une estimation s’il ne la donne pas.',
    ],
  }
}

type ApiExampleReaders = {
  [Id in ApiExampleId]: (response: ApiExampleResponses[Id]) => ApiExampleAnswer
}

const answers: ApiExampleReaders = {
  city: cityAnswer,
  nearby: nearbyAnswer,
  film: filmAnswer,
  slot: slotAnswer,
}

/** What the page shows of an example's answer. */
export function apiExampleAnswer<Id extends ApiExampleId>(
  id: Id,
  response: ApiExampleResponses[Id],
): ApiExampleAnswer {
  return answers[id](response)
}

export interface JsonToken {
  text: string
  kind: 'key' | 'string' | 'number' | 'plain'
}

/** Splits indented JSON into the runs the page colours. */
export function jsonTokens(json: string): JsonToken[] {
  const tokens: JsonToken[] = []
  const pattern = /("(?:[^"\\]|\\.)*")(?=(:)?)|-?\d+(?:\.\d+)?/g
  let end = 0
  for (const match of json.matchAll(pattern)) {
    if (match.index > end)
      tokens.push({ text: json.slice(end, match.index), kind: 'plain' })
    tokens.push({
      text: match[0],
      kind: match[1] ? (match[2] ? 'key' : 'string') : 'number',
    })
    end = match.index + match[0].length
  }
  if (end < json.length) tokens.push({ text: json.slice(end), kind: 'plain' })
  return tokens
}
