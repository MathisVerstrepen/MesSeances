import type {
  AdminSyncAttention,
  AdminSyncFailureCode,
  AdminSyncSourceOverview,
  AdminSyncSourceRun,
  Provider,
} from '../types/api.ts'
import { matchesScheduleSearch } from './adminSyncSchedulePlan.ts'
import { SCHEDULE_FAILURE_LABELS } from './adminSyncScheduleRuns.ts'
import {
  ADMIN_SYNC_SCHEDULE_PROVIDERS,
  ADMIN_SYNC_SCHEDULE_TARGET_LABELS,
} from './adminSyncScheduleTargets.ts'
import { formatCount } from './adminTmdbReview.ts'
import {
  formatPastRun,
  formatRunDate,
  formatScheduleDuration,
} from './adminSyncScheduleTime.ts'

export type SyncOverviewFilter = 'all' | 'failed' | 'attention'

/** `+18`, `−97`, and `zero` when nothing changed. */
export function formatSigned(value: number, zero = '0'): string {
  if (value === 0) return zero
  return `${value > 0 ? '+' : '−'}${formatCount(Math.abs(value))}`
}

export function changePercent(current: number, before: number): number | null {
  return before === 0 ? null : ((current - before) / before) * 100
}

/** `−26 %`, `±0 %`. */
export function formatPercent(change: number | null): string {
  return change === null ? '—' : `${formatSigned(Math.round(change), '±0')} %`
}

export function readSource(
  value: string | null | undefined | readonly (string | null)[],
): Provider | null {
  return (
    ADMIN_SYNC_SCHEDULE_PROVIDERS.find((provider) => provider === value) ?? null
  )
}

export function sourceName(source: Provider): string {
  return ADMIN_SYNC_SCHEDULE_TARGET_LABELS[source]
}

export function isFailedSource(source: AdminSyncSourceOverview): boolean {
  return source.last_run?.state === 'failed'
}

export function matchesOverviewFilter(
  source: AdminSyncSourceOverview,
  filter: SyncOverviewFilter,
): boolean {
  if (filter === 'failed') return isFailedSource(source)
  return filter === 'all' || source.attention.length > 0
}

export function matchesOverviewSearch(
  source: AdminSyncSourceOverview,
  search: string,
): boolean {
  return matchesScheduleSearch(sourceName(source.target), search)
}

/** Failures first, then what deserves a look, then the canonical order. */
export function problemsFirst(
  sources: readonly AdminSyncSourceOverview[],
): AdminSyncSourceOverview[] {
  const rank = (source: AdminSyncSourceOverview) => {
    if (isFailedSource(source)) return 0
    return source.attention.length ? 1 : 2
  }
  return [...sources].sort((left, right) => rank(left) - rank(right))
}

export function runDuration(run: AdminSyncSourceRun): string {
  const seconds =
    run.finished_at === null
      ? Number.NaN
      : (Date.parse(run.finished_at) - Date.parse(run.started_at)) / 1000
  return Number.isFinite(seconds) ? formatScheduleDuration(seconds) : ''
}

/** `12:05 · 1 min 31`. */
export function describeLastRun(run: AdminSyncSourceRun, now: number): string {
  return [formatPastRun(Date.parse(run.started_at), now), runDuration(run)]
    .filter(Boolean)
    .join(' · ')
}

/** `Échec ×3`, counted since the last success. */
export function describeFailures(failures: number): string {
  return failures > 1 ? `Échec ×${failures}` : 'Échec'
}

export function failureLabel(code: AdminSyncFailureCode | undefined): string {
  return SCHEDULE_FAILURE_LABELS[code ?? 'none']
}

/** What started a run, or the attempt when a schedule had to retry. */
export function describeTrigger(run: AdminSyncSourceRun): string {
  if (run.target === 'all') return 'Tout'
  const attempt = run.occurrence?.attempt ?? 0
  if (attempt > 0 || (run.occurrence && run.state === 'failed'))
    return `Essai ${attempt + 1}/3`
  return run.trigger === 'manual' ? 'Manuelle' : 'Planifiée'
}

/** `Auj. 12:05`, `17/12 12:05`. */
export function formatRunHeading(run: AdminSyncSourceRun, now: number): string {
  const instant = Date.parse(run.started_at)
  const short = formatPastRun(instant, now)
  return short === formatRunDate(instant) ? short : `Auj. ${short}`
}

export interface ComparisonLine {
  label: string
  current: string
  before: string
  gap: string
  flagged: boolean
  /** First line of the TMDB counters. */
  separated: boolean
}

function counters(run: AdminSyncSourceRun | null) {
  const sync = run?.outcome?.sync
  const counts = run?.outcome?.enrichment.counts
  return {
    showtimes: sync?.showtimes,
    cinemas: sync?.cinemas,
    movies: sync?.movies,
    newShowtimes: sync?.new_showtimes,
    newMovies: sync?.new_movies,
    dates: sync?.dates,
    requests: sync?.requests,
    skipped: sync?.skipped,
    reused: counts?.reused,
    matched: counts?.matched,
    review: counts?.review_required,
    unmatched: counts?.unmatched,
    failed: counts?.failed,
  }
}

type Counter = keyof ReturnType<typeof counters>

const COUNTERS: { key: Counter | 'duration'; label: string }[] = [
  { key: 'showtimes', label: 'Séances' },
  { key: 'cinemas', label: 'Cinémas' },
  { key: 'movies', label: 'Films' },
  { key: 'newShowtimes', label: 'Nouvelles séances' },
  { key: 'newMovies', label: 'Nouveaux films' },
  { key: 'duration', label: 'Durée' },
  { key: 'requests', label: 'Requêtes' },
  { key: 'dates', label: 'Dates' },
  { key: 'skipped', label: 'Éléments ignorés' },
  { key: 'reused', label: 'TMDB réutilisés' },
  { key: 'matched', label: 'TMDB associés' },
  { key: 'review', label: 'TMDB à valider' },
  { key: 'unmatched', label: 'TMDB sans résultat' },
  { key: 'failed', label: 'TMDB échecs' },
]

/**
 * Counters of a run beside those of a week earlier. The attention reasons come
 * from the API and only apply to the last run.
 */
export function compareRuns(
  run: AdminSyncSourceRun,
  reference: AdminSyncSourceRun | null,
  attention: readonly AdminSyncAttention[] = [],
): ComparisonLine[] {
  const current = counters(run)
  const before = counters(reference)
  return COUNTERS.flatMap(({ key, label }): ComparisonLine[] => {
    if (key === 'duration')
      return [
        {
          label,
          current: runDuration(run) || '—',
          before: reference ? runDuration(reference) || '—' : '',
          gap: '',
          flagged: false,
          separated: false,
        },
      ]
    const value = current[key]
    const past = before[key]
    // Some counters only exist for some sources.
    if (value === undefined && past === undefined) return []
    const compared = value !== undefined && past !== undefined
    let gap = ''
    if (compared && key === 'showtimes')
      gap = formatPercent(changePercent(value, past))
    else if (compared) gap = formatSigned(value - past, '=')
    return [
      {
        label,
        current: value === undefined ? '—' : formatCount(value),
        before: past === undefined ? (reference ? '—' : '') : formatCount(past),
        gap,
        flagged:
          (key === 'showtimes' && attention.includes('showtimes')) ||
          (key === 'cinemas' && compared && value < past) ||
          (key === 'failed' && (value ?? 0) > 0),
        separated: key === 'reused',
      },
    ]
  })
}
