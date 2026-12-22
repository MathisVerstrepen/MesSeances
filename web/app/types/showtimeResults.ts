import type {
  Provider,
  SessionLabel,
  SessionType,
  ShowtimeFormat,
  ShowtimeLanguage,
} from './api'
import type { ResolvedShowtimeEnd } from '../utils/showtimeEnd'

export type ResultGrouping = 'movie' | 'chronological'
export type ResultLayout = 'lines' | 'boxes'
export type ShowtimeResultScope = 'multi-theater' | 'single-theater'
/** Order of the film groups: first screening, or alphabetical title. */
export type ShowtimeMovieOrder = 'first-showtime' | 'title'

export interface ShowtimeResultViewModel {
  key: string
  showtimeId: string
  provider: Provider
  movieKey: string
  movieSlug: string
  movieTitle: string
  movieOriginalLanguage: string | null
  movieRuntimeMinutes: number
  /** Activity, talk, on-site show or special screening; null for a film. */
  movieSessionType?: SessionType | null
  /** Session held before the film's French release. */
  advanceScreening?: boolean
  /** What the cinema adds to this session. */
  labels?: readonly SessionLabel[]
  theaterName: string
  theaterId: string
  theaterSlug: string
  theaterCity: string
  citySlug: string
  /** Cinema day of the listing the showtime belongs to. */
  serviceDate: string | null
  advertisedStartTime: string
  effectiveStartTime: string
  end: ResolvedShowtimeEnd | null
  language: ShowtimeLanguage
  format: ShowtimeFormat
  room: string
  bookingUrl: string | null
  /** Film page on the cinema's own website, opened by the cinema logo. */
  movieUrl: string | null
  posterUrl: string | null
  backdropUrl: string | null
}

export interface ShowtimeMovieResultGroup {
  key: string
  results: ShowtimeResultViewModel[]
}
