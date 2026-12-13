import type { Provider, ShowtimeFormat, ShowtimeLanguage } from './api'

/** A showtime of the personal planning, copied when it was added. */
export interface PlanningItem {
  id: string
  showtime_id: string
  provider: Provider
  theater_id: string
  theater_provider: Provider
  theater_slug: string
  theater_name: string
  city: string
  city_slug: string
  movie_slug: string
  movie_title: string
  movie_original_language: string | null
  movie_runtime_minutes: number
  service_date: string
  start_time: string
  end_time: string
  estimated_end_time: string | null
  estimated_end_ads_minutes: number | null
  language: ShowtimeLanguage
  format: ShowtimeFormat
  room: string
  booking_url: string | null
  /** Film page on the cinema's own website, only while still listed. */
  movie_url: string | null
  poster_url: string | null
  backdrop_url: string | null
  /**
   * True while the cinema still publishes the showtime, false when it
   * publishes that day without it, null when unknown (past days).
   */
  listed: boolean | null
  created_at: string
}

/** Unavailable hours, in Paris wall-clock time ("HH:MM", end up to 24:00). */
export interface PlanningBlock {
  id: string
  label: string
  start: string
  end: string
  /** Set for a one-off block. */
  date: string | null
  /** ISO weekdays (1 = Monday) of a weekly block. */
  weekdays: number[]
  created_at: string
}

export interface PersonalPlanning {
  username: string
  items: PlanningItem[]
  blocks: PlanningBlock[]
  max_items: number
  max_blocks: number
  /** View the planning opens with when a link names none. */
  default_view: PlanningView
}

export interface PlanningBlockDraft {
  label: string
  start: string
  end: string
  date: string | null
  weekdays: number[]
}

export type PlanningView = 'jour' | '3-jours' | 'semaine' | 'mois'
