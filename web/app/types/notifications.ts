/** Alerts driven by the personal planning, without cinema scope. */
export type PlanningNotificationKind =
  | 'planning_reminder'
  | 'planning_change'
  | 'planning_summary'
export type NotificationKind =
  | 'cinema_activity'
  | 'watchlist_screening'
  | 'director_screening'
  | PlanningNotificationKind
/** `none` belongs to planning alerts only. */
export type NotificationScope = 'followed' | 'preferred' | 'custom' | 'none'

/** A planned showtime as a planning alert announced it. */
export interface PlanningAlertShowtime {
  item_id: string
  movie_title: string
  movie_slug: string
  theater_name: string
  theater_slug: string
  service_date: string
  start_time: string
  /** Set when the cinema moved the showtime. */
  previous_start_time?: string
  poster_url: string | null
  backdrop_url: string | null
}

export interface PlanningAlert {
  change?: 'unlisted' | 'moved'
  lead_minutes?: number
  /** Paris day of a morning summary. */
  date?: string
  showtimes: PlanningAlertShowtime[]
  total: number
}

export interface NotificationMovie {
  slug: string
  title: string
  poster_url: string | null
  updated_at: string
}

export interface NotificationTheater {
  id: string
  slug: string
  name: string
  city: string
}

export interface NotificationStatus {
  username: string
  unread_count: number
  latest_id: string
}

export interface AccountNotification {
  id: string
  kind: NotificationKind
  rule_id: string | null
  created_at: string
  read: boolean
  event_count: number
  movie_count: number
  theater_count: number
  movies: NotificationMovie[]
  theaters: NotificationTheater[]
  /** Set for director alerts only. */
  director?: NotificationDirector | null
  /** Set for planning alerts only. */
  planning?: PlanningAlert | null
}

export interface NotificationDirector {
  id: string
  name: string
}

export interface DirectorSearchResult extends NotificationDirector {
  movie_count: number
}

export interface DirectorSearch {
  username: string
  directors: DirectorSearchResult[]
  external_status: 'disabled' | 'ready' | 'unavailable'
}

export interface AccountNotifications extends NotificationStatus {
  items: AccountNotification[]
  limit: number
  next_cursor: string | null
}

export interface NotificationRule {
  id: string
  kind: NotificationKind
  theater_scope: NotificationScope
  theater_ids: string[]
  include_returns: boolean
  enabled: boolean
  push: boolean
  email: boolean
  director?: NotificationDirector | null
  /** Minutes before the showtime, for planning reminders only. */
  lead_minutes?: number | null
  created_at: string
}

export interface NotificationRules {
  username: string
  rules: NotificationRule[]
  max_rules: number
  max_director_rules?: number
  max_custom_theaters: number
  /** Delays a planning reminder can use, in minutes. */
  reminder_leads?: number[]
}

export interface NotificationRuleDraft {
  kind: NotificationKind
  /** Required for director alerts, immutable afterwards. */
  director?: NotificationDirector | null
  theater_scope: NotificationScope
  theater_ids: string[]
  include_returns: boolean
  enabled: boolean
  push: boolean
  email: boolean
  /** Required for planning reminders. */
  lead_minutes?: number | null
}

export type DigestFrequency = 'off' | 'daily' | 'weekly'

export interface NotificationDigest {
  username: string
  frequency: DigestFrequency
  next_due_at: string | null
  last_sent_at: string | null
  available: boolean
}

export interface PushDevice {
  id: string
  label: string
  created_at: string
  last_success_at: string | null
}

export interface PushDevices {
  username: string
  available: boolean
  public_key: string
  devices: PushDevice[]
  max_devices: number
  current_id: string | null
}

export type NotificationTestChannel = 'push' | 'email'

export interface NotificationTestResult {
  channel: NotificationTestChannel
  delivered: number
  expired: number
  failed: number
}
