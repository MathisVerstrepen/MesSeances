import type {
  Movie,
  Provider,
  Showtime,
  TimelineShowtime,
  TimelineTheater,
} from '../types/api.ts'
import type { ShowtimeInspectorItem } from '../types/showtimeInspector.ts'
import type { ShowtimeResultViewModel } from '../types/showtimeResults.ts'
import { filmTarget } from './cinemaMovieTarget.ts'
import { resolveShowtimeEnd } from './showtimeEnd.ts'
import { theaterDisplayName } from './theaterDisplayName.ts'

type InspectorShowtime = Pick<
  Showtime,
  | 'id'
  | 'provider'
  | 'start_time'
  | 'end_time'
  | 'estimated_end_time'
  | 'estimated_end_ads_minutes'
  | 'language'
  | 'format'
  | 'room'
  | 'booking_url'
  | 'movie_url'
  | 'advance_screening'
  | 'labels'
> & {
  movie: Pick<Movie, 'slug' | 'title' | 'runtime_minutes' | 'original_language'>
}

export interface InspectorTheater {
  id: string
  provider: Provider
  slug: string
  name: string
  city: string
  citySlug: string
}

export function showtimeInspectorKey(theaterId: string, showtimeId: string) {
  return `${theaterId}:${showtimeId}`
}

export function showtimeInspectorItem(
  showtime: InspectorShowtime,
  theater: InspectorTheater,
  context: {
    serviceDate: string | null
    posterUrl: string | null
    backdropUrl: string | null
  },
): ShowtimeInspectorItem {
  return {
    key: showtimeInspectorKey(theater.id, showtime.id),
    showtimeId: showtime.id,
    provider: showtime.provider,
    theaterId: theater.id,
    theaterProvider: theater.provider,
    theaterSlug: theater.slug,
    theaterName: theaterDisplayName(theater),
    city: theater.city,
    citySlug: theater.citySlug,
    movieSlug: showtime.movie.slug,
    movieTitle: showtime.movie.title,
    movieOriginalLanguage: showtime.movie.original_language,
    movieRuntimeMinutes: showtime.movie.runtime_minutes,
    advanceScreening: showtime.advance_screening === true,
    labels: showtime.labels ?? [],
    serviceDate: context.serviceDate,
    advertisedStartTime: showtime.start_time,
    end: resolveShowtimeEnd(showtime),
    language: showtime.language,
    format: showtime.format,
    room: showtime.room,
    bookingUrl: showtime.booking_url,
    movieUrl: showtime.movie_url ?? null,
    posterUrl: context.posterUrl,
    backdropUrl: context.backdropUrl,
  }
}

export function timelineInspectorItem(
  showtime: TimelineShowtime,
  theater: TimelineTheater,
  serviceDate: string,
): ShowtimeInspectorItem {
  return showtimeInspectorItem(
    showtime,
    {
      id: theater.id,
      provider: theater.provider,
      slug: theater.slug,
      name: theater.name,
      city: theater.city,
      citySlug: theater.city_slug,
    },
    {
      serviceDate,
      posterUrl: showtime.poster_url,
      backdropUrl: showtime.backdrop_url,
    },
  )
}

export function showtimeResultInspectorItem(
  result: ShowtimeResultViewModel,
): ShowtimeInspectorItem {
  return {
    key: showtimeInspectorKey(result.theaterId, result.showtimeId),
    showtimeId: result.showtimeId,
    provider: result.provider,
    theaterId: result.theaterId,
    theaterProvider: result.provider,
    theaterSlug: result.theaterSlug,
    theaterName: result.theaterName,
    city: result.theaterCity,
    citySlug: result.citySlug,
    movieSlug: result.movieSlug,
    movieTitle: result.movieTitle,
    movieOriginalLanguage: result.movieOriginalLanguage,
    movieRuntimeMinutes: result.movieRuntimeMinutes,
    advanceScreening: result.advanceScreening === true,
    labels: result.labels ?? [],
    serviceDate: result.serviceDate,
    advertisedStartTime: result.advertisedStartTime,
    end: result.end,
    language: result.language,
    format: result.format,
    room: result.room,
    bookingUrl: result.bookingUrl,
    movieUrl: result.movieUrl,
    posterUrl: result.posterUrl,
    backdropUrl: result.backdropUrl,
  }
}

// Links leave the date out when it is today, like the rest of the site.
function withDate(path: string, date: string | null, today: string) {
  return date && date !== today ? `${path}?date=${date}` : path
}

export function inspectorFilmPath(item: ShowtimeInspectorItem) {
  return item.movieSlug ? `/film/${encodeURIComponent(item.movieSlug)}` : ''
}

export function inspectorCinemaPath(item: ShowtimeInspectorItem) {
  return item.theaterSlug
    ? `/cinema/${encodeURIComponent(item.theaterSlug)}`
    : ''
}

export function inspectorCityPath(item: ShowtimeInspectorItem) {
  return item.citySlug
    ? `/ville/${encodeURIComponent(item.citySlug)}/cinemas`
    : ''
}

/**
 * Destinations of the panel links. A link to the page being viewed is left
 * out: the panel then shows plain text instead.
 */
export function inspectorLinks(
  item: ShowtimeInspectorItem,
  currentPath: string,
  today: string,
) {
  const film = inspectorFilmPath(item)
  const cinema = inspectorCinemaPath(item)
  const city = inspectorCityPath(item)
  return {
    // The film at the showtime's cinema, like every film link from a cinema.
    film:
      film && film !== currentPath
        ? filmTarget(item.movieSlug, [item.theaterId], item.serviceDate, today)
        : '',
    cinema:
      cinema && cinema !== currentPath
        ? withDate(cinema, item.serviceDate, today)
        : '',
    city: city && city !== currentPath ? city : '',
  }
}
