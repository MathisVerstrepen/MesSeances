import { withSharedTheaterSelection } from './sharedTheaterSelection.ts'

/** Film page section listing the showtimes, for links about showtimes. */
export const FILM_SHOWTIMES_ANCHOR = '#schedule-heading'

/**
 * A film opens on the cinemas the visitor was looking at: the clicked
 * element's cinema, or the page's own cinemas. No cinema keeps the visitor's
 * saved selection. The day of the context is kept unless it is today, like
 * the rest of the site.
 */
export function filmTarget(
  movieSlug: string,
  theaterIds: readonly string[],
  date: string | null,
  today: string,
): string {
  const target = withSharedTheaterSelection(
    `/film/${encodeURIComponent(movieSlug)}`,
    theaterIds,
  )
  if (target === null) throw new Error('Invalid film target')
  if (!date || date === today) return target
  return `${target}${target.includes('?') ? '&' : '?'}date=${encodeURIComponent(date)}`
}

export function cinemaMovieTarget(
  movieSlug: string,
  theaterId: string,
): string {
  return filmTarget(movieSlug, [theaterId], null, '')
}
