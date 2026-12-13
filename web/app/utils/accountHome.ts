import type { AccountView } from '../types/account.ts'
import type { PlanningItem } from '../types/planning.ts'
import {
  addCalendarDays,
  formatDateLabel,
  formatParisTime,
  parisCalendarDate,
} from './date.ts'
import {
  planningTheaterName,
  upcomingPlanningItems,
} from './personalPlanning.ts'

/** The account home looks past the planning page's week for the next showtime. */
const PLANNING_HORIZON_DAYS = 366
const NEAR_DAYS = 7

const parisDayMonth = new Intl.DateTimeFormat('fr-FR', {
  timeZone: 'Europe/Paris',
  weekday: 'short',
  day: 'numeric',
  month: 'short',
})

export interface NextShowtimeSummary {
  when: string
  title: string
  theater: string
  /** The cinema no longer publishes it. */
  unlisted: boolean
  /** Other upcoming planned showtimes. */
  others: number
}

/** Title of the most recent item by `date`, or '' when there is none. */
export function latestTitle<T extends { title: string }>(
  items: readonly T[],
  date: (item: T) => string,
): string {
  let latest: T | undefined
  let latestTime = -Infinity
  for (const item of items) {
    const time = Date.parse(date(item))
    if (Number.isFinite(time) && time > latestTime) {
      latest = item
      latestTime = time
    }
  }
  return latest?.title ?? ''
}

export function nextShowtimeSummary(
  items: readonly PlanningItem[],
  now: number,
): NextShowtimeSummary | null {
  const upcoming = upcomingPlanningItems(items, now, PLANNING_HORIZON_DAYS)
  const next = upcoming[0]
  if (!next) return null
  const today = parisCalendarDate(new Date(now).toISOString())
  const day = parisCalendarDate(next.start_time)
  const date =
    day < addCalendarDays(today, NEAR_DAYS)
      ? formatDateLabel(day, today)
      : parisDayMonth.format(new Date(next.start_time))
  return {
    when: `${date} · ${formatParisTime(next.start_time)}`,
    title: next.movie_title,
    theater: planningTheaterName(next),
    unlisted: next.listed === false,
    others: upcoming.length - 1,
  }
}

export function signInMethodLabels(
  account: Pick<AccountView, 'google_linked' | 'has_password'>,
): string[] {
  const labels: string[] = []
  if (account.google_linked) labels.push('Google')
  if (account.has_password) labels.push('Mot de passe')
  return labels
}

export function filmCountLabel(count: number): string {
  return count > 1 ? 'films' : 'film'
}

export function unreadLabel(count: number): string {
  return count > 1 ? 'non lues' : 'non lue'
}

export function otherShowtimesLabel(count: number): string {
  return count > 1
    ? `+${count} autres séances prévues`
    : '+1 autre séance prévue'
}
