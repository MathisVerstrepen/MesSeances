import type { HideableSessionType } from './api'
export type AccountState =
  | 'anonymous'
  | 'pending_email'
  | 'pending_username'
  | 'complete'

declare global {
  interface Window {
    __takeAccountToken?: (path?: string) => string
  }
}

export interface AccountView {
  email: string
  username: string | null
  has_password: boolean
  google_linked: boolean
  // Owner-relative revision route, set for complete accounts with a photo.
  avatar_url: string | null
}

export interface AccountSession {
  enabled: boolean
  state: AccountState
  account: AccountView | null
}

export interface AccountDetails extends AccountView {
  google_email: string | null
  pending_email: string | null
  allowed_methods: ('password' | 'google')[]
}

export interface AccountAvatarResult {
  avatar_url: string | null
}

export interface AccountTheaterPreferences {
  username: string
  revision: string
  theater_ids: string[]
}

export interface SaveAccountTheaterPreferences {
  expected_username: string
  expected_revision: string
  theater_ids: string
}

export type AccountAction =
  | 'password_add'
  | 'password_change'
  | 'email_change'
  | 'google_link'
  | 'google_unlink'
  | 'delete_account'

export interface AccountContinuation {
  action: AccountAction
  target: string | null
  expires_at: string
}

export type GoogleStart =
  | { mode: 'login' }
  | { mode: 'link'; grant: string }
  | { mode: 'reauth'; action: AccountAction; target?: string }

/**
 * Where an account sees a type of session: everywhere, only on each cinema's
 * own page, or nowhere.
 */
export type SessionVisibility = 'show' | 'reduce' | 'hide'

export type SessionVisibilities = Record<HideableSessionType, SessionVisibility>

/** Session types the account hides or reduces, or the defaults until it chooses. */
export interface AccountDisplayPreferences {
  username: string
  hidden_non_film_categories: HideableSessionType[]
  reduced_non_film_categories: HideableSessionType[]
}

export interface SaveAccountDisplayPreferences {
  expected_username: string
  /** Comma-separated types, each in one list at most. */
  hidden_non_film_categories: string
  reduced_non_film_categories: string
}
