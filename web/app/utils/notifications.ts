import type {
  AccountNotification,
  DigestFrequency,
  NotificationDirector,
  NotificationKind,
  NotificationMovie,
  NotificationRule,
  NotificationRuleDraft,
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
import { theaterDisplayName } from './theaterDisplayName.ts'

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

// Old and new times of a moved showtime; the old one drops its day when
// unchanged: "17h00" → "aujourd’hui à 18h00".
function planningMove(
  previous: string,
  current: string,
  now: Date,
): ShowtimeChange {
  return {
    from:
      parisCalendarDate(previous) === parisCalendarDate(current)
        ? formatParisTime(previous)
        : planningWhen(previous, now),
    to: planningWhen(current, now),
  }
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
      context: 'Programme du jour',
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
        context: 'Séance déplacée',
        headline: `${first.movie_title} : séance déplacée`,
        detail: first.theater_name,
        target,
        change: planningMove(first.previous_start_time, first.start_time, now),
      }
    return {
      context: 'Séance retirée',
      headline: `${first.movie_title} : séance retirée par le cinéma`,
      detail: `Prévue ${planningWhen(first.start_time, now)} · ${first.theater_name}`,
      target,
    }
  }
  return {
    context: 'Rappel',
    headline: `${first.movie_title}, ${planningWhen(first.start_time, now)}`,
    detail: first.theater_name,
    target,
  }
}

/** Old and new times of a moved showtime. */
export interface ShowtimeChange {
  from: string
  to: string
}

export interface NotificationPresentation {
  /** Short type label, such as "Watchlist" or "Rappel". */
  context: string
  headline: string
  detail: string
  target: string
  /** Shown before the detail of a moved showtime. */
  change?: ShowtimeChange
}

/** "de Jacques Demy", "d’Agnès Varda". */
export function ofName(name: string): string {
  return /^[aeiouyàâäéèêëîïôöùûü]/i.test(name) ? `d’${name}` : `de ${name}`
}

function plural(count: number, singular: string, pluralForm: string) {
  return count === 1 ? singular : pluralForm
}

/** "au Majestic", "aux Arcades", "à UGC Ciné Cité". */
export function atPlace(name: string): string {
  const match = /^(les?)\s+(\S.*)$/i.exec(name)
  if (!match) return `à ${name}`
  return `${match[1]?.toLowerCase() === 'le' ? 'au' : 'aux'} ${match[2]}`
}

// "au Majestic et 2 autres cinémas", or "dans 3 cinémas" without names.
function theaterPlace(item: AccountNotification): string {
  const theater = item.theaters[0]
  const first = theater ? theaterDisplayName(theater) : undefined
  const others = item.theater_count - (first ? 1 : 0)
  if (!first)
    return `dans ${item.theater_count} ${plural(item.theater_count, 'cinéma', 'cinémas')}`
  if (others <= 0) return atPlace(first)
  return `${atPlace(first)} et ${others} ${plural(others, 'autre cinéma', 'autres cinémas')}`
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

/** One cinema: the film there; several or none: the film page. */
export function notificationFilmTarget(
  item: Pick<AccountNotification, 'theaters' | 'theater_count'>,
  movie: Pick<NotificationMovie, 'slug'>,
): string {
  const theater = item.theaters[0]
  return theater && item.theater_count === 1
    ? cinemaMovieTarget(movie.slug, theater.id)
    : `/film/${encodeURIComponent(movie.slug)}`
}

export function presentNotification(
  item: AccountNotification,
  now = new Date(),
): NotificationPresentation {
  if (isPlanningNotificationKind(item.kind)) return presentPlanning(item, now)
  const movie = item.movies[0]
  if (item.kind === 'director_screening') {
    const director = item.director?.name ?? 'un réalisateur suivi'
    return {
      context: `Réalisateur · ${director}`,
      headline: `${movie?.title ?? `Un film ${ofName(director)}`} est programmé ${theaterPlace(item)}`,
      detail: '',
      target: movie
        ? notificationFilmTarget(item, movie)
        : '/compte/notifications',
    }
  }
  if (item.kind === 'watchlist_screening') {
    return {
      context: 'Watchlist',
      headline: `${movie?.title ?? 'Un film de votre watchlist'} est programmé ${theaterPlace(item)}`,
      detail: '',
      target: movie ? notificationFilmTarget(item, movie) : '/compte/watchlist',
    }
  }
  const single = item.movie_count === 1 && movie
  return {
    context: 'Nouveautés',
    headline: single
      ? `${movie.title} arrive ${theaterPlace(item)}`
      : `${item.movie_count} ${plural(item.movie_count, 'nouveau film', 'nouveaux films')} ${theaterPlace(item)}`,
    detail: single ? '' : movieList(item),
    // One film opens that film, like watchlist and director alerts; several
    // open the activity feed. Push and email links follow the same rule.
    target: single ? notificationFilmTarget(item, movie) : '/compte/activite',
  }
}

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

/** Rare, actionable alerts that stand out in the list. */
export function isImportantNotification(kind: NotificationKind): boolean {
  return (
    kind === 'watchlist_screening' ||
    kind === 'director_screening' ||
    kind === 'planning_change'
  )
}

/** Countdown to a showtime within the next day: "Dans 45 min", "Dans 1 h 30". */
export function startsInLabel(start: string, now: Date): string {
  const minutes = Math.round(
    (new Date(start).getTime() - now.getTime()) / MINUTE,
  )
  if (!Number.isFinite(minutes) || minutes <= 0 || minutes > 24 * 60) return ''
  if (minutes < 60) return `Dans ${minutes} min`
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  if (hours >= 3 || rest === 0) return `Dans ${hours} h`
  return `Dans ${hours} h ${String(rest).padStart(2, '0')}`
}

export type NotificationDateGroup = 'today' | 'yesterday' | 'week' | 'older'

const DATE_GROUP_LABELS = {
  today: 'Aujourd’hui',
  yesterday: 'Hier',
  week: 'Cette semaine',
  older: 'Plus ancien',
} as const satisfies Record<NotificationDateGroup, string>

/** Paris day bucket of a notification: today, yesterday, the past week, older. */
export function notificationDateGroup(
  createdAt: string,
  now: Date,
): NotificationDateGroup {
  const day = parisCalendarDate(createdAt)
  const today = parisCalendarDate(now.toISOString())
  if (day === today) return 'today'
  if (day === addCalendarDays(today, -1)) return 'yesterday'
  // ISO calendar dates compare in order as strings.
  if (day >= addCalendarDays(today, -6)) return 'week'
  return 'older'
}

/** Consecutive notifications by date bucket, newest first like the inbox. */
export function groupNotificationsByDate<T extends { created_at: string }>(
  items: readonly T[],
  now: Date,
): { key: NotificationDateGroup; label: string; items: T[] }[] {
  const groups: { key: NotificationDateGroup; label: string; items: T[] }[] = []
  for (const item of items) {
    const key = notificationDateGroup(item.created_at, now)
    const last = groups.at(-1)
    if (last?.key === key) last.items.push(item)
    else groups.push({ key, label: DATE_GROUP_LABELS[key], items: [item] })
  }
  return groups
}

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

/** Wizard steps of an alert, from its type to its delivery channels. */
export type NotificationRuleStep =
  | 'type'
  | 'director'
  | 'lead'
  | 'cinemas'
  | 'channels'

const RULE_STEPS = {
  cinema_activity: ['type', 'cinemas', 'channels'],
  watchlist_screening: ['type', 'cinemas', 'channels'],
  director_screening: ['type', 'director', 'cinemas', 'channels'],
  planning_reminder: ['type', 'lead', 'channels'],
  planning_change: ['type', 'channels'],
  planning_summary: ['type', 'channels'],
} as const satisfies Record<NotificationKind, readonly NotificationRuleStep[]>

export function notificationRuleSteps(
  kind: NotificationKind,
): readonly NotificationRuleStep[] {
  return RULE_STEPS[kind]
}

const KIND_LABELS = {
  cinema_activity: 'Nouveautés',
  watchlist_screening: 'Ma watchlist',
  director_screening: 'Un réalisateur',
  planning_reminder: 'Rappel avant séance',
  planning_change: 'Séance modifiée',
  planning_summary: 'Programme du jour',
} as const satisfies Record<NotificationKind, string>

export function notificationKindLabel(kind: NotificationKind): string {
  return KIND_LABELS[kind]
}

export function notificationRuleTitle(
  rule: Pick<NotificationRule, 'kind' | 'director' | 'lead_minutes'>,
): string {
  if (rule.kind === 'director_screening' && rule.director)
    return `Films ${ofName(rule.director.name)}`
  if (rule.kind === 'planning_reminder' && rule.lead_minutes)
    return `Rappel ${planningLeadLabel(rule.lead_minutes)} avant mes séances`
  if (rule.kind === 'planning_change') return 'Séance modifiée ou retirée'
  return notificationKindLabel(rule.kind)
}

/** What a planning alert covers, in place of a cinema scope. */
export function planningRuleDescription(
  kind: PlanningNotificationKind,
): string {
  if (kind === 'planning_reminder') return 'Chaque séance de mon planning'
  if (kind === 'planning_change') return 'Séances à venir de mon planning'
  return 'Chaque matin à 7h30, s’il y a des séances'
}

/** "Le Méliès, Le Majestic et 2 autres". */
export function nameList(
  names: readonly string[],
  total = names.length,
  shown = 2,
): string {
  const listed = names.slice(0, shown)
  const others = total - listed.length
  if (others > 0)
    return `${listed.join(', ')} et ${others} ${plural(others, 'autre', 'autres')}`
  if (listed.length < 2) return listed[0] ?? ''
  return `${listed.slice(0, -1).join(', ')} et ${listed.at(-1)}`
}

/** "3 cinémas suivis", or the names of a custom selection. */
export function notificationScopeSummary(
  scope: NotificationScope,
  count: number,
  names: readonly string[] = [],
): string {
  if (scope === 'followed')
    return count
      ? `${count} ${plural(count, 'cinéma suivi', 'cinémas suivis')}`
      : 'Aucun cinéma suivi'
  if (scope === 'preferred')
    return count
      ? `${count} ${plural(count, 'cinéma sélectionné', 'cinémas sélectionnés')}`
      : 'Aucun cinéma sélectionné'
  if (names.length) return nameList(names, count)
  return `${count} ${plural(count, 'cinéma choisi', 'cinémas choisis')}`
}

/** The cinemas of an alert inside a sentence: "vos 3 cinémas suivis". */
export function notificationScopePhrase(
  scope: NotificationScope,
  count: number,
  names: readonly string[] = [],
): string {
  if (scope === 'followed')
    return count === 1
      ? 'votre cinéma suivi'
      : `vos ${count ? `${count} ` : ''}cinémas suivis`
  if (scope === 'preferred')
    return count === 1
      ? 'votre cinéma sélectionné'
      : `vos ${count ? `${count} ` : ''}cinémas sélectionnés`
  if (count === 1 && names[0]) return names[0]
  return `${count} ${plural(count, 'cinéma choisi', 'cinémas choisis')}`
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

export interface NotificationSentencePart {
  text: string
  /** Wizard step that edits this part of the alert. */
  step?: NotificationRuleStep
}

/** Plain-language summary of an alert, as shown before saving it. */
export function notificationRuleSentence(rule: {
  kind: NotificationKind
  director?: NotificationDirector | null
  lead_minutes?: number | null
  include_returns?: boolean
  /** From notificationScopePhrase. */
  cinemas: string
}): NotificationSentencePart[] {
  const cinemas: NotificationSentencePart = {
    text: rule.cinemas,
    step: 'cinemas',
  }
  switch (rule.kind) {
    case 'cinema_activity':
      return [
        { text: 'On vous prévient de ' },
        { text: 'chaque nouveau film', step: 'type' },
        { text: ' programmé dans ' },
        cinemas,
        { text: rule.include_returns ? ', reprises incluses.' : '.' },
      ]
    case 'watchlist_screening':
      return [
        { text: 'On vous prévient quand ' },
        { text: 'un film de votre watchlist', step: 'type' },
        { text: ' est programmé dans ' },
        cinemas,
        { text: '.' },
      ]
    case 'director_screening':
      return [
        { text: 'On vous prévient quand ' },
        {
          text: `un film ${rule.director ? ofName(rule.director.name) : 'de ce réalisateur'}`,
          step: 'director',
        },
        { text: ' est programmé dans ' },
        cinemas,
        { text: '.' },
      ]
    case 'planning_reminder':
      return [
        { text: 'On vous rappelle ' },
        { text: 'chaque séance de votre planning', step: 'type' },
        { text: ' ' },
        {
          text: `${planningLeadLabel(rule.lead_minutes ?? 60)} avant`,
          step: 'lead',
        },
        { text: '.' },
      ]
    case 'planning_change':
      return [
        { text: 'On vous prévient si une séance de votre planning est ' },
        { text: 'déplacée ou retirée', step: 'type' },
        { text: '.' },
      ]
    case 'planning_summary':
      return [
        { text: 'Chaque matin à 7h30', step: 'type' },
        { text: ', on vous envoie vos séances du jour.' },
      ]
  }
}

/** When a reminder fires for a showtime at 20h15: "à 19h15", "la veille à 20h15". */
export function planningReminderExample(
  leadMinutes: number,
  showtimeMinutes = 20 * 60 + 15,
): string {
  let minutes = showtimeMinutes - leadMinutes
  let days = 0
  while (minutes < 0) {
    minutes += 1440
    days++
  }
  const clock = `${Math.floor(minutes / 60)}h${String(minutes % 60).padStart(2, '0')}`
  if (days === 1) return `la veille à ${clock}`
  if (days > 1) return `${days} jours avant à ${clock}`
  return `à ${clock}`
}

export const NOTIFICATION_KINDS = [
  'cinema_activity',
  'watchlist_screening',
  'director_screening',
  ...PLANNING_NOTIFICATION_KINDS,
] as const satisfies readonly NotificationKind[]

export interface UnavailableNotificationKind {
  kind: NotificationKind
  /** Shown in place of the type's description. */
  reason: string
}

/** Alert types that cannot be created now, and why. */
export function unavailableNotificationKinds(
  rules: readonly Pick<NotificationRule, 'kind' | 'lead_minutes'>[],
  limits: {
    atLimit: boolean
    directorAtLimit: boolean
    reminderLeads: readonly number[]
  },
): UnavailableNotificationKind[] {
  // Each reminder delay is used once.
  const usedLeads = new Set(
    rules.flatMap((rule) =>
      rule.kind === 'planning_reminder' && rule.lead_minutes
        ? [rule.lead_minutes]
        : [],
    ),
  )
  function reason(kind: NotificationKind): string {
    // One change alert and one morning summary per account.
    if (
      (kind === 'planning_change' || kind === 'planning_summary') &&
      rules.some((rule) => rule.kind === kind)
    )
      return 'Déjà active'
    if (
      kind === 'planning_reminder' &&
      limits.reminderLeads.every((lead) => usedLeads.has(lead))
    )
      return 'Tous les délais sont utilisés'
    // Director alerts have their own budget.
    if (kind === 'director_screening' ? limits.directorAtLimit : limits.atLimit)
      return 'Nombre maximal d’alertes atteint'
    return ''
  }
  return NOTIFICATION_KINDS.flatMap((kind) => {
    const text = reason(kind)
    return text ? [{ kind, reason: text }] : []
  })
}

export interface NotificationRuleSuggestion {
  key: string
  label: string
  rule: Pick<NotificationRuleDraft, 'kind' | 'theater_scope' | 'lead_minutes'>
}

/** Common alerts the account does not have yet, created in a few clicks. */
export function notificationRuleSuggestions(
  rules: readonly Pick<NotificationRule, 'kind'>[],
  context: {
    followedCount: number
    preferredCount: number
    reminderLeads: readonly number[]
    unavailable: readonly UnavailableNotificationKind[]
  },
  limit = 3,
): NotificationRuleSuggestion[] {
  const has = (kind: NotificationKind) =>
    rules.some((rule) => rule.kind === kind)
  const scope = context.followedCount
    ? 'followed'
    : context.preferredCount
      ? 'preferred'
      : null
  const cinemas =
    scope === 'followed' ? 'mes cinémas suivis' : 'mes cinémas sélectionnés'
  const candidates: NotificationRuleSuggestion[] = []
  if (scope && !has('watchlist_screening'))
    candidates.push({
      key: 'watchlist',
      label: `Ma watchlist dans ${cinemas}`,
      rule: { kind: 'watchlist_screening', theater_scope: scope },
    })
  if (!has('planning_reminder') && context.reminderLeads.includes(60))
    candidates.push({
      key: 'reminder',
      label: 'Rappel 1 h avant mes séances',
      rule: {
        kind: 'planning_reminder',
        theater_scope: 'none',
        lead_minutes: 60,
      },
    })
  if (!has('planning_change'))
    candidates.push({
      key: 'change',
      label: 'Séance modifiée ou retirée',
      rule: { kind: 'planning_change', theater_scope: 'none' },
    })
  if (!has('planning_summary'))
    candidates.push({
      key: 'summary',
      label: 'Programme du jour à 7h30',
      rule: { kind: 'planning_summary', theater_scope: 'none' },
    })
  if (scope && !has('cinema_activity'))
    candidates.push({
      key: 'activity',
      label: `Nouveautés de ${cinemas}`,
      rule: { kind: 'cinema_activity', theater_scope: scope },
    })
  return candidates
    .filter(
      (candidate) =>
        !context.unavailable.some((item) => item.kind === candidate.rule.kind),
    )
    .slice(0, limit)
}

export const DIGEST_FREQUENCIES = [
  { value: 'off', label: 'Désactivé', hint: 'Aucun e-mail.' },
  {
    value: 'daily',
    label: 'Chaque matin',
    hint: 'Vers 8 h, seulement s’il y a du nouveau.',
  },
  {
    value: 'weekly',
    label: 'Le mercredi',
    hint: 'Le jour des sorties, vers 8 h, seulement s’il y a du nouveau.',
  },
] as const satisfies readonly {
  value: DigestFrequency
  label: string
  hint: string
}[]

/** "Chaque matin vers 8 h", for a digest frequency at a glance. */
export function digestFrequencySummary(frequency: DigestFrequency): string {
  if (frequency === 'daily') return 'Chaque matin vers 8 h'
  if (frequency === 'weekly') return 'Le mercredi vers 8 h'
  return 'Désactivé'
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
