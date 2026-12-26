import type { AdminAccountItem, AdminAccountState } from '../types/api.ts'

export const adminAccountStateLabels = {
  complete: 'Complet',
  pending_email: 'E-mail à vérifier',
  pending_username: 'Pseudo à choisir',
  expired: 'Inscription expirée',
} satisfies Record<AdminAccountState, string>

const DAY = 24 * 60 * 60 * 1000
const INVALID_DATE = 'Date indisponible'

function parisFormat(options: Intl.DateTimeFormatOptions) {
  const formatter = new Intl.DateTimeFormat('fr-FR', {
    timeZone: 'Europe/Paris',
    ...options,
  })
  return (time: number) => formatter.format(time)
}

const numericDay = parisFormat({
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
})
const longDay = parisFormat({ day: 'numeric', month: 'long', year: 'numeric' })
const shortDay = parisFormat({ day: 'numeric', month: 'short' })
const shortDayYear = parisFormat({
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})
const year = parisFormat({ year: 'numeric' })
const clock = parisFormat({ hour: '2-digit', minute: '2-digit' })

/** « 26/12/2026 10:11 », in Paris time. */
export function formatAdminAccountDate(value: string): string {
  const time = Date.parse(value)
  return Number.isNaN(time)
    ? INVALID_DATE
    : `${numericDay(time)} ${clock(time)}`
}

/** « 26 décembre 2026 à 10:11 », in Paris time. */
export function formatAdminAccountLongDate(value: string | number): string {
  const time = new Date(value).getTime()
  return Number.isNaN(time) ? INVALID_DATE : `${longDay(time)} à ${clock(time)}`
}

/** « 26 déc. 10:11 », or « 26 déc. 2025 » for another year. */
export function formatAdminAccountShortDate(
  value: string,
  now: number,
): string {
  const time = Date.parse(value)
  if (Number.isNaN(time)) return INVALID_DATE
  return year(time) === year(now)
    ? `${shortDay(time)} ${clock(time)}`
    : shortDayYear(time)
}

/**
 * The address or username to look for. « Nom <adresse> », as copied from a mail
 * client, only keeps the address. Both are stored in lower case.
 */
export function cleanAdminAccountQuery(value: string): string {
  const address = /<([^<>]+)>/.exec(value)?.[1] ?? value
  return address
    .trim()
    .replace(/^mailto:/i, '')
    .toLowerCase()
}

export function matchesAdminAccount(
  account: AdminAccountItem,
  query: string,
): boolean {
  return (
    account.email.includes(query) || Boolean(account.username?.includes(query))
  )
}

export function isExactAdminAccount(
  account: AdminAccountItem,
  query: string,
): boolean {
  return account.email === query || account.username === query
}

/** Accounts that share the start of the address looked for, or use it as name. */
export function nearAdminAccounts(
  accounts: readonly AdminAccountItem[],
  query: string,
): AdminAccountItem[] {
  const start = query.split('@')[0] ?? ''
  if (start.length < 3) return []
  return accounts.filter(
    (account) =>
      account.email.split('@')[0] === start || account.username === start,
  )
}

/** The text around the first match, to highlight it without any HTML. */
export function splitAdminAccountMatch(
  text: string,
  query: string,
): [before: string, match: string, after: string] {
  const start = query ? text.indexOf(query) : -1
  if (start < 0) return [text, '', '']
  const end = start + query.length
  return [text.slice(0, start), text.slice(start, end), text.slice(end)]
}

export type AdminAccountView = 'all' | 'week' | 'incomplete'
export type AdminAccountMethod = 'all' | 'password' | 'google'

export function inAdminAccountView(
  account: AdminAccountItem,
  view: AdminAccountView,
  now: number,
): boolean {
  if (view === 'week') return now - Date.parse(account.created_at) < 7 * DAY
  return view === 'all' || account.state !== 'complete'
}

export function usesAdminAccountMethod(
  account: AdminAccountItem,
  method: AdminAccountMethod,
): boolean {
  if (method === 'password') return account.has_password
  return method === 'all' || account.google_linked
}

export type AdminAccountSortKey =
  | 'email'
  | 'username'
  | 'created'
  | 'verified'
  | 'state'
  | 'method'

export interface AdminAccountSort {
  key: AdminAccountSortKey
  descending: boolean
}

export const ADMIN_ACCOUNT_DEFAULT_SORT: AdminAccountSort = {
  key: 'created',
  descending: true,
}

/** A new column starts with its useful end: the newest dates, or A to Z. */
export function nextAdminAccountSort(
  current: AdminAccountSort,
  key: AdminAccountSortKey,
): AdminAccountSort {
  return {
    key,
    descending:
      current.key === key
        ? !current.descending
        : key === 'created' || key === 'verified',
  }
}

/** Registrations to look at first, then the complete accounts. */
const STATE_ORDER = {
  expired: 0,
  pending_email: 1,
  pending_username: 2,
  complete: 3,
} satisfies Record<AdminAccountState, number>

function sortValue(
  account: AdminAccountItem,
  key: AdminAccountSortKey,
): string | number | null {
  switch (key) {
    case 'email':
      return account.email
    case 'username':
      return account.username
    case 'created':
      return Date.parse(account.created_at)
    case 'verified':
      return account.email_verified_at && Date.parse(account.email_verified_at)
    case 'state':
      return STATE_ORDER[account.state]
    case 'method':
      return (account.has_password ? 0 : 2) + (account.google_linked ? 1 : 0)
  }
}

/** Missing values stay last; equal ones keep the order of the API. */
export function sortAdminAccounts(
  accounts: readonly AdminAccountItem[],
  { key, descending }: AdminAccountSort,
): AdminAccountItem[] {
  const direction = descending ? -1 : 1
  return accounts
    .map((account) => ({ account, value: sortValue(account, key) }))
    .sort((left, right) => {
      if (left.value === right.value) return 0
      if (left.value === null) return 1
      if (right.value === null) return -1
      return left.value < right.value ? -direction : direction
    })
    .map(({ account }) => account)
}
