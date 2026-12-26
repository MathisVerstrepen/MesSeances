import type { AdminMovieItem, AdminTheater, Provider } from '../types/api.ts'
import { cinemaProviderLabels } from './adminCinemaFilters.ts'
import { adminMovieLink } from './adminHome.ts'
import { countLabel } from './adminTmdbReview.ts'
import { findAdminTools, type AdminLink } from './adminTools.ts'

/** Films and cinemas shown together: what fits without scrolling. */
export const ADMIN_MENU_RESULTS = 8
export const ADMIN_MENU_MIN_SEARCH = 2

export interface AdminMenuAction {
  label: string
  to: AdminLink
  /** Something is missing there. */
  missing?: boolean
}

export interface AdminMenuResult {
  key: string
  title: string
  detail: string
  /** Null for a film without a poster, absent for what never has one. */
  poster?: string | null
  /** The first one is what Enter opens. */
  actions: [AdminMenuAction, ...AdminMenuAction[]]
}

export interface AdminMenuSection {
  label: string
  results: AdminMenuResult[]
  total: number
}

/** Where the identity of a film is decided: matched, grouped or still open. */
function identityLink(film: AdminMovieItem): AdminLink {
  const path = '/admin/tmdb-matches'
  // The page finds a TMDB ID typed in its search.
  if (film.tmdb_id)
    return { path, query: { tab: 'matched', q: String(film.tmdb_id) } }
  if (film.local_movie_id)
    return { path, query: { tab: 'groups', film: film.local_movie_id } }
  return { path, query: { film: film.id } }
}

export function adminMenuFilm(film: AdminMovieItem): AdminMenuResult {
  const { title, release_date: release, poster_url: poster } = film.values
  return {
    key: `film-${film.id}`,
    title,
    detail: [
      release?.slice(0, 4),
      film.showtime_count
        ? countLabel(film.showtime_count, 'séance')
        : 'Aucune séance',
    ]
      .filter(Boolean)
      .join(' · '),
    poster,
    actions: [
      { label: 'Métadonnées', to: adminMovieLink(film.id, title) },
      { label: 'Identité', to: identityLink(film) },
    ],
  }
}

/** `connectors`: the providers whose cinemas are chosen one by one. */
export function adminMenuCinema(
  cinema: AdminTheater,
  connectors: readonly Provider[],
): AdminMenuResult {
  const query = { cinema: cinema.theater_id }
  return {
    key: `cinema-${cinema.theater_id}`,
    title: cinema.name,
    detail: [cinema.city, cinemaProviderLabels[cinema.provider]]
      .filter(Boolean)
      .join(' · '),
    actions: [
      cinema.image
        ? { label: 'Photo', to: { path: '/admin/cinemas', query } }
        : {
            label: 'Sans photo',
            to: { path: '/admin/cinemas', query },
            missing: true,
          },
      { label: 'Position', to: { path: '/admin/theater-locations', query } },
      ...(connectors.includes(cinema.provider)
        ? [{ label: 'Source', to: { path: '/admin/sync-sources', query } }]
        : []),
    ],
  }
}

export function adminMenuPages(search: string): AdminMenuSection {
  const results = findAdminTools(search).map(
    (tool): AdminMenuResult => ({
      key: `page-${tool.key}`,
      title: tool.name,
      detail: '',
      actions: [{ label: 'Ouvrir', to: { path: tool.path } }],
    }),
  )
  return { label: 'Pages', results, total: results.length }
}

/** Shares the rows between films and cinemas: half each, or what one leaves. */
export function shareAdminMenuResults(films: number, cinemas: number) {
  const half = ADMIN_MENU_RESULTS / 2
  const shownFilms = Math.min(
    films,
    Math.max(half, ADMIN_MENU_RESULTS - cinemas),
  )
  return {
    films: shownFilms,
    cinemas: Math.min(cinemas, ADMIN_MENU_RESULTS - shownFilms),
  }
}
