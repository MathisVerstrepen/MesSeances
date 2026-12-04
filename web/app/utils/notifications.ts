import type {
  AccountNotification,
  NotificationKind,
  NotificationRule,
  NotificationScope,
  PlanningAlert,
  PlanningNotificationKind,
} from '../types/notifications.ts'
import { cinemaMovieTarget } from './cinemaMovieTarget.ts'
import {
  addCalendarDays,
  formatLongDate,
  formatParisTime,
  parisCalendarDate,
} from './date.ts'

export const PLANNING_NOTIFICATION_KINDS = [
  'planning_reminder',
  'planning_change',
  'planning_summary',
] as const satisfies readonly PlanningNotificationKind[]

export function isPlanningNotificationKind(
  kind: NotificationKind,
): kind is PlanningNotificationKind {
  return PLANNING_NOTIFICATION_KINDS.some((planning) => planning === kind)
}

/** 30 → "30 min", 60 → "1 h", 1440 → "1 jour". */
export function planningLeadLabel(minutes: number): string {
  if (minutes >= 1440 && minutes % 1440 === 0) {
    const days = minutes / 1440
    return `${days} ${plural(days, 'jour', 'jours')}`
  }
  if (minutes >= 60 && minutes % 60 === 0) return `${minutes / 60} h`
  return `${minutes} min`
}

// "aujourd’hui", "demain" or "mardi 8 décembre".
function planningDay(iso: string, now: Date): string {
  const day = parisCalendarDate(iso)
  const today = parisCalendarDate(now.toISOString())
  if (day === today) return 'aujourd’hui'
  if (day === addCalendarDays(today, 1)) return 'demain'
  return formatLongDate(day)
}

// "aujourd’hui à 20h15", "demain à 18h00" or "mardi 8 décembre à 20h15".
function planningWhen(iso: string, now: Date): string {
  return `${planningDay(iso, now)} à ${formatParisTime(iso)}`
}

// "aujourd’hui, 17h00 → 18h00" within a day, both full dates otherwise.
function planningMove(previous: string, current: string, now: Date): string {
  if (parisCalendarDate(previous) === parisCalendarDate(current))
    return `${planningDay(current, now)}, ${formatParisTime(previous)} → ${formatParisTime(current)}`
  return `${planningWhen(previous, now)} → ${planningWhen(current, now)}`
}

function planningTarget(alert: PlanningAlert | null | undefined): string {
  const date = alert?.date || alert?.showtimes[0]?.service_date
  return date ? `/compte/planning?date=${date}` : '/compte/planning'
}

function presentPlanning(
  item: AccountNotification,
  now: Date,
): NotificationPresentation {
  const alert = item.planning
  const first = alert?.showtimes[0]
  const target = planningTarget(alert)
  if (!alert || !first)
    return {
      context: 'Mon planning',
      headline: 'Consultez votre planning',
      detail: '',
      target,
    }
  if (item.kind === 'planning_summary') {
    const listed = alert.showtimes.map(
      (showtime) =>
        `${formatParisTime(showtime.start_time)} ${showtime.movie_title}`,
    )
    const others = alert.total - listed.length
    return {
      context: 'Mon planning · Aujourd’hui',
      headline:
        alert.total === 1
          ? 'Votre séance aujourd’hui'
          : `Vos ${alert.total} séances aujourd’hui`,
      detail:
        others > 0
          ? `${listed.join(', ')} et ${others} ${plural(others, 'autre', 'autres')}`
          : listed.length > 1
            ? `${listed.slice(0, -1).join(', ')} et ${listed.at(-1)}`
            : (listed[0] ?? ''),
      target,
    }
  }
  if (item.kind === 'planning_change') {
    if (alert.change === 'moved' && first.previous_start_time)
      return {
        context: 'Mon planning · Horaire modifié',
        headline: `${first.movie_title} : ${planningMove(first.previous_start_time, first.start_time, now)}`,
        detail: first.theater_name,
        target,
      }
    return {
      context: 'Mon planning · Séance déprogrammée',
      headline: `${first.movie_title} : la séance prévue ${planningWhen(first.start_time, now)} n’est plus programmée`,
      detail: first.theater_name,
      target,
    }
  }
  return {
    context: 'Mon planning · Rappel',
    headline: `${first.movie_title}, ${planningWhen(first.start_time, now)}`,
    detail: first.theater_name,
    target,
  }
}

export interface NotificationPresentation {
  context: string
  headline: string
  detail: string
  target: string
}

function plural(count: number, singular: string, pluralForm: string) {
  return count === 1 ? singular : pluralForm
}

function theaterLabel(item: AccountNotification): string {
  const first = item.theaters[0]?.name
  const others = item.theater_count - (first ? 1 : 0)
  if (!first)
    return `${item.theater_count} ${plural(item.theater_count, 'cinéma', 'cinémas')}`
  if (others <= 0) return first
  return `${first} et ${others} ${plural(others, 'autre cinéma', 'autres cinémas')}`
}

function movieList(item: AccountNotification): string {
  const titles = item.movies.map((movie) => movie.title)
  const others = item.movie_count - titles.length
  if (!titles.length) return ''
  if (others > 0)
    return `${titles.join(', ')} et ${others} ${plural(others, 'autre', 'autres')}`
  if (titles.length === 1) return titles[0] ?? ''
  return `${titles.slice(0, -1).join(', ')} et ${titles.at(-1)}`
}

export function presentNotification(
  item: AccountNotification,
  now = new Date(),
): NotificationPresentation {
  if (isPlanningNotificationKind(item.kind)) return presentPlanning(item, now)
  const movie = item.movies[0]
  const theater = item.theaters[0]
  if (item.kind === 'director_screening') {
    const director = item.director?.name ?? 'un réalisateur suivi'
    return {
      context: `Réalisateur · ${director}`,
      headline: `${movie?.title ?? `Un film de ${director}`} est programmé à ${theaterLabel(item)}`,
      detail: '',
      target: movie
        ? theater
          ? cinemaMovieTarget(movie.slug, theater.id)
          : `/film/${encodeURIComponent(movie.slug)}`
        : '/compte/notifications',
    }
  }
  if (item.kind === 'watchlist_screening') {
    return {
      context: 'Watchlist',
      headline: `${movie?.title ?? 'Un film de votre watchlist'} est programmé à ${theaterLabel(item)}`,
      detail: '',
      target: movie
        ? theater
          ? cinemaMovieTarget(movie.slug, theater.id)
          : `/film/${encodeURIComponent(movie.slug)}`
        : '/compte/watchlist',
    }
  }
  const single = item.movie_count === 1 && movie
  return {
    context: 'Activité des cinémas',
    headline: single
      ? `${movie.title} arrive à ${theaterLabel(item)}`
      : `${item.movie_count} ${plural(item.movie_count, 'nouveau film', 'nouveaux films')} à ${theaterLabel(item)}`,
    detail: single ? '' : movieList(item),
    target: '/compte/activite',
  }
}

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

export function formatNotificationTime(createdAt: string, now: Date): string {
  const created = new Date(createdAt)
  const elapsed = now.getTime() - created.getTime()
  if (!Number.isFinite(elapsed)) return ''
  if (elapsed < MINUTE) return 'à l’instant'
  if (elapsed < HOUR) return `il y a ${Math.floor(elapsed / MINUTE)} min`
  if (elapsed < DAY) return `il y a ${Math.floor(elapsed / HOUR)} h`
  if (elapsed < 2 * DAY) return 'hier'
  if (elapsed < 7 * DAY) return `il y a ${Math.floor(elapsed / DAY)} j`
  return new Intl.DateTimeFormat('fr-FR', {
    timeZone: 'Europe/Paris',
    day: 'numeric',
    month: 'short',
  }).format(created)
}

export function notificationKindLabel(kind: NotificationKind): string {
  if (kind === 'planning_reminder') return 'Rappel avant mes séances'
  if (kind === 'planning_change')
    return 'Séance de mon planning déprogrammée ou déplacée'
  if (kind === 'planning_summary') return 'Résumé du jour de mon planning'
  if (kind === 'director_screening') return 'Film d’un réalisateur programmé'
  return kind === 'watchlist_screening'
    ? 'Film de ma watchlist programmé'
    : 'Nouveautés dans des cinémas'
}

export function notificationRuleTitle(
  rule: Pick<NotificationRule, 'kind' | 'director' | 'lead_minutes'>,
): string {
  if (rule.kind === 'director_screening' && rule.director)
    return `Films de ${rule.director.name}`
  if (rule.kind === 'planning_reminder' && rule.lead_minutes)
    return `Rappel ${planningLeadLabel(rule.lead_minutes)} avant mes séances`
  return notificationKindLabel(rule.kind)
}

/** What a planning alert covers, in place of a cinema scope. */
export function planningRuleDescription(
  kind: PlanningNotificationKind,
): string {
  if (kind === 'planning_reminder') return 'Pour chaque séance de mon planning'
  if (kind === 'planning_change') return 'Séances à venir de mon planning'
  return 'Chaque matin à 7h30, s’il y a des séances dans la journée'
}

export function notificationScopeLabel(
  scope: NotificationScope,
  theaterCount: number,
): string {
  const count = `${theaterCount} ${plural(theaterCount, 'cinéma', 'cinémas')}`
  if (scope === 'followed') return `Mes cinémas suivis (${count})`
  if (scope === 'preferred') return `Mes cinémas sélectionnés (${count})`
  return `Sélection personnalisée (${count})`
}

export function notificationRuleTheaterCount(
  rule: Pick<NotificationRule, 'theater_scope' | 'theater_ids'>,
  followedCount: number,
  preferredCount: number,
): number {
  if (rule.theater_scope === 'followed') return followedCount
  if (rule.theater_scope === 'preferred') return preferredCount
  return rule.theater_ids.length
}

export function unreadBadge(count: number): string {
  if (count <= 0) return ''
  return count > 99 ? '99+' : String(count)
}

export function normalizeTheaterSearch(value: string): string {
  return value
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, ' ')
    .trim()
}

export function filterNotificationTheaters<
  T extends { id: string; name: string; city: string },
>(theaters: readonly T[], query: string, limit = 30): T[] {
  const terms = normalizeTheaterSearch(query).split(' ').filter(Boolean)
  if (!terms.length) return []
  const matches: T[] = []
  for (const theater of theaters) {
    const haystack = normalizeTheaterSearch(`${theater.name} ${theater.city}`)
    if (terms.every((term) => haystack.includes(term))) {
      matches.push(theater)
      if (matches.length >= limit) break
    }
  }
  return matches
}
