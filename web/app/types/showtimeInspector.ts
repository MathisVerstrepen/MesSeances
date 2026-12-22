import type {
  SessionLabel,
  Provider,
  ShowtimeFormat,
  ShowtimeLanguage,
} from './api'
import type { ResolvedShowtimeEnd } from '../utils/showtimeEnd'

/** Everything the showtime details panel renders, whatever page opened it. */
export interface ShowtimeInspectorItem {
  /** Unique per theater and showtime; also stored in the history entry. */
  key: string
  showtimeId: string
  provider: Provider
  theaterId: string
  theaterProvider: Provider
  theaterSlug: string
  theaterName: string
  city: string
  citySlug: string
  movieSlug: string
  movieTitle: string
  movieOriginalLanguage: string | null
  movieRuntimeMinutes: number
  /** Session held before the film's French release. */
  advanceScreening?: boolean
  /** What the cinema adds to this session. */
  labels?: readonly SessionLabel[]
  /** Cinema day the showtime belongs to, when the page knows it. */
  serviceDate: string | null
  advertisedStartTime: string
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
