import type { AdminSyncSourceOverview, Provider } from '../types/api.ts'
import {
  changePercent,
  formatPercent,
  formatSigned,
  isFailedSource,
  sourceName,
} from './adminSyncOverview.ts'
import { countLabel, formatCount } from './adminTmdbReview.ts'
import {
  readActivity,
  type SourceActivity,
  type SyncPlan,
} from './adminSyncOverviewPlan.ts'

export type OverviewTone = 'failed' | 'attention' | 'succeeded' | 'empty'

export interface OverviewCell {
  text: string
  flagged: boolean
}

export interface OverviewRow {
  key: Provider
  name: string
  source: AdminSyncSourceOverview
  tone: OverviewTone
  activity: SourceActivity
  /** The counters are those of an older run: the last one failed. */
  stale: boolean
  showtimes: string
  change: OverviewCell
  cinemas: OverviewCell
  newShowtimes: string
  newMovies: string
  review: OverviewCell
}

const EMPTY = '—'

function readTone(source: AdminSyncSourceOverview): OverviewTone {
  if (!source.last_run) return 'empty'
  if (isFailedSource(source)) return 'failed'
  return source.attention.length ? 'attention' : 'succeeded'
}

/** Counters of the last success, against those of a week before it. */
export function buildOverviewRow(
  source: AdminSyncSourceOverview,
  plan: SyncPlan,
): OverviewRow {
  const outcome = source.last_success?.outcome
  const before = source.reference?.outcome
  const gap = outcome && before ? outcome.sync.cinemas - before.sync.cinemas : 0
  const counts = outcome?.enrichment.counts
  const failed = counts?.failed ?? 0
  const flagged = (reason: AdminSyncSourceOverview['attention'][number]) =>
    source.attention.includes(reason)
  return {
    key: source.target,
    name: sourceName(source.target),
    source,
    tone: readTone(source),
    activity: readActivity(plan, source.target),
    stale: isFailedSource(source),
    showtimes: outcome ? formatCount(outcome.sync.showtimes) : EMPTY,
    change: {
      text: formatPercent(
        outcome && before
          ? changePercent(outcome.sync.showtimes, before.sync.showtimes)
          : null,
      ),
      flagged: flagged('showtimes'),
    },
    cinemas: {
      text: outcome
        ? `${formatCount(outcome.sync.cinemas)}${gap ? ` (${formatSigned(gap)})` : ''}`
        : EMPTY,
      flagged: flagged('cinemas'),
    },
    newShowtimes: outcome ? formatSigned(outcome.sync.new_showtimes) : EMPTY,
    newMovies: outcome ? formatSigned(outcome.sync.new_movies) : EMPTY,
    review: flagged('enrichment')
      ? { text: countLabel(failed, 'échec'), flagged: true }
      : {
          text: counts ? formatCount(counts.review_required) : EMPTY,
          flagged: false,
        },
  }
}

export interface AttentionLine {
  title: string
  details: string[]
}

/** What the panel says about a source that succeeded with less than usual. */
export function describeAttention(
  source: AdminSyncSourceOverview,
  formatDate: (instant: string) => string,
): AttentionLine[] {
  const outcome = source.last_success?.outcome
  const { reference } = source
  const before = reference?.outcome
  return source.attention.map((reason): AttentionLine => {
    if (reason === 'enrichment') {
      const failed = outcome?.enrichment.counts?.failed ?? 0
      return {
        title: `${countLabel(failed, 'échec')} TMDB`,
        details: [],
      }
    }
    if (reason === 'showtimes')
      return {
        title: `${formatPercent(
          outcome && before
            ? changePercent(outcome.sync.showtimes, before.sync.showtimes)
            : null,
        )} de séances`,
        details:
          outcome && before && reference
            ? [
                `${formatCount(outcome.sync.showtimes)} au lieu de ${formatCount(before.sync.showtimes)} le ${formatDate(reference.started_at)}`,
              ]
            : [],
      }
    const missing = source.missing_cinemas
    const count =
      missing.length ||
      Math.max(0, (before?.sync.cinemas ?? 0) - (outcome?.sync.cinemas ?? 0))
    return {
      title: `${countLabel(count, 'cinéma')} absent${count > 1 ? 's' : ''}`,
      details: missing.map(
        (cinema) =>
          `${[cinema.name, cinema.city].filter(Boolean).join(', ')} · vu le ${formatDate(cinema.last_seen_at)}`,
      ),
    }
  })
}

/** What a finished sync says aloud. */
export function announceResult(source: AdminSyncSourceOverview): string {
  const name = sourceName(source.target)
  if (isFailedSource(source)) return `${name} : échec.`
  return source.attention.length
    ? `${name} : terminée, à regarder.`
    : `${name} : terminée.`
}
