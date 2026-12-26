import type { LocationQuery } from 'vue-router'
import type { AdminTheater, Provider } from '../types/api.ts'
import {
  enumQueryValue,
  mergeOwnedQuery,
  singularQueryValue,
} from './routeQuery.ts'

/** Below this width, the public header enlarges the photo on common screens. */
export const CINEMA_PHOTO_MIN_WIDTH = 1800

export const cinemaProviderLabels = {
  ugc: 'UGC',
  kinepolis: 'Kinepolis',
  pathe: 'Pathé',
  cgr: 'CGR',
  megarama: 'Megarama',
  cineville: 'Cinéville',
  mk2: 'MK2',
  cinewest: 'Cinewest',
  grandecran: 'Grand Ecran',
  noecinemas: 'Noé Cinémas',
  veo: 'Véo Cinémas',
  majestic: 'Majestic Cinémas',
  cineode: 'Cinéode',
  cinemovida: 'Ciné-Movida',
  ocine: 'Ociné',
  ticketingcine: 'TicketingCiné',
  scare: 'SCARE',
  webedia: 'Webedia',
  cotecine: 'Cotecine',
  cinedigital: 'Ciné Digital',
  notrebilletterie: 'Notre-Billetterie',
  cinemasites: 'Sites de cinémas',
  arinasoft: 'ArinaSoft',
} satisfies Record<Provider, string>

export const ADMIN_CINEMA_VIEWS = ['missing', 'small', 'with', 'all'] as const
export type AdminCinemaView = (typeof ADMIN_CINEMA_VIEWS)[number]

export const adminCinemaViewLabels = {
  missing: 'Sans photo',
  small: 'Trop petites',
  with: 'Avec photo',
  all: 'Toutes',
} satisfies Record<AdminCinemaView, string>

export const adminCinemaSortLabels = {
  showtimes: 'Séances',
  name: 'Cinéma',
  city: 'Ville',
  provider: 'Enseigne',
  width: 'Largeur',
}
export type AdminCinemaSort = keyof typeof adminCinemaSortLabels

export interface AdminCinemaRouteState {
  view: AdminCinemaView
  q: string
  provider: Provider | ''
  sort: AdminCinemaSort
  descending: boolean
  /** Public ID of the open cinema. */
  cinema: string
}

export function normalizeCinemaSearch(value: string): string {
  return Array.from(value.replace(/[\p{Cc}\p{Cs}]/gu, '').trim())
    .slice(0, 1024)
    .join('')
}

export function parseCinemaProvider(value: string | undefined): Provider | '' {
  return (
    Object.keys(cinemaProviderLabels).find(
      (provider): provider is Provider => provider === value,
    ) ?? ''
  )
}

const SORTS = ['showtimes', 'name', 'city', 'provider', 'width'] as const

/** Counts start with the largest, texts and widths with the first. */
export function sortsDescendingFirst(sort: AdminCinemaSort): boolean {
  return sort === 'showtimes'
}

export function parseCinemaRoute(query: LocationQuery): AdminCinemaRouteState {
  const sort =
    enumQueryValue(singularQueryValue(query.sort), SORTS) ?? 'showtimes'
  const direction = enumQueryValue(singularQueryValue(query.direction), [
    'asc',
    'desc',
  ])
  const cinema = singularQueryValue(query.cinema) ?? ''
  return {
    view:
      enumQueryValue(singularQueryValue(query.view), ADMIN_CINEMA_VIEWS) ??
      'missing',
    q: normalizeCinemaSearch(singularQueryValue(query.q) ?? ''),
    provider: parseCinemaProvider(singularQueryValue(query.provider)),
    sort,
    descending: direction ? direction === 'desc' : sortsDescendingFirst(sort),
    cinema: /^[\w-]{1,200}$/.test(cinema) ? cinema : '',
  }
}

// `page` came from the paged list: an old link still opens the right filters.
const OWNED_QUERY_KEYS = [
  'view',
  'q',
  'provider',
  'sort',
  'direction',
  'cinema',
  'page',
]

export function cinemaRouteQuery(
  state: AdminCinemaRouteState,
  current: LocationQuery,
): LocationQuery {
  return mergeOwnedQuery(current, OWNED_QUERY_KEYS, {
    // Beside a cinema, the view is always written: a link that only names a
    // cinema opens it whatever the state of its photo.
    view: state.view === 'missing' && !state.cinema ? undefined : state.view,
    q: normalizeCinemaSearch(state.q) || undefined,
    provider: state.provider || undefined,
    sort: state.sort === 'showtimes' ? undefined : state.sort,
    direction:
      state.descending === sortsDescendingFirst(state.sort)
        ? undefined
        : state.descending
          ? 'desc'
          : 'asc',
    cinema: state.cinema || undefined,
  })
}

/** Lower-case words without accents nor punctuation. */
export function cinemaWords(value: string): string[] {
  return value
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLowerCase()
    .replace(/œ/g, 'oe')
    .split(/[^a-z0-9]+/)
    .filter(Boolean)
}

export function isSmallCinemaPhoto(width: number): boolean {
  return width < CINEMA_PHOTO_MIN_WIDTH
}

export function inCinemaView(
  cinema: AdminTheater,
  view: AdminCinemaView,
): boolean {
  if (view === 'all') return true
  if (view === 'missing') return !cinema.image
  if (!cinema.image) return false
  return view === 'with' || isSmallCinemaPhoto(cinema.image.width)
}

/** Cinemas of a chain whose name, city or postal code hold every typed word. */
export function searchCinemas(
  cinemas: readonly AdminTheater[],
  q: string,
  provider: Provider | '',
): AdminTheater[] {
  const words = cinemaWords(q)
  return cinemas.filter((cinema) => {
    if (provider && cinema.provider !== provider) return false
    if (!words.length) return true
    const text = cinemaWords(
      `${cinema.name} ${cinema.city} ${cinema.postal_code}`,
    ).join(' ')
    return words.every((word) => text.includes(word))
  })
}

/** Whether a link only names the cinema to open, leaving the filters to the page. */
export function namesOnlyCinema(query: LocationQuery): boolean {
  return (
    !!parseCinemaRoute(query).cinema &&
    !['view', 'q', 'provider'].some((key) => query[key] !== undefined)
  )
}

const countFormatter = new Intl.NumberFormat('fr-FR')

/** « 1 107 séances », with a noun that takes an « s ». */
export function cinemaCount(count: number, noun?: string): string {
  const value = countFormatter.format(count)
  return noun ? `${value} ${noun}${count > 1 ? 's' : ''}` : value
}

const collator = new Intl.Collator('fr', { numeric: true })

export function sortCinemas(
  cinemas: readonly AdminTheater[],
  sort: AdminCinemaSort,
  descending: boolean,
): AdminTheater[] {
  const direction = descending ? -1 : 1
  const compare = (a: AdminTheater, b: AdminTheater) => {
    switch (sort) {
      case 'name':
        return collator.compare(a.name, b.name)
      case 'city':
        return collator.compare(a.city, b.city)
      case 'provider':
        return collator.compare(
          cinemaProviderLabels[a.provider],
          cinemaProviderLabels[b.provider],
        )
      case 'width':
        return (a.image?.width ?? 0) - (b.image?.width ?? 0)
      default:
        return a.upcoming_showtimes - b.upcoming_showtimes
    }
  }
  return cinemas.toSorted(
    (a, b) =>
      direction * compare(a, b) ||
      collator.compare(a.name, b.name) ||
      collator.compare(a.theater_id, b.theater_id),
  )
}
