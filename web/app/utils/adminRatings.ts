import type {
  AdminRatingOutcome,
  AdminRatingProblem,
  AdminRatingRun,
  AdminRatingSite,
  AdminRatingSource,
} from '../types/api.ts'
import { formatScheduleDuration } from './adminSyncScheduleTime.ts'

/** In the order of the ratings on a film page. */
export const adminRatingSiteNames = {
  allocine: 'AlloCiné',
  ugc: 'UGC',
  senscritique: 'SensCritique',
  imdb: 'IMDb',
  letterboxd: 'Letterboxd',
} satisfies Record<AdminRatingSource, string>

export const adminRatingOutcomes = {
  succeeded: 'Réussie',
  blocked: 'Accès refusé par le site',
  mass_loss: 'Trop de notes auraient disparu',
  repeated_failures: 'Cinq pages illisibles de suite',
  timeout: 'Durée maximale dépassée',
  failed: 'Lecture impossible',
} satisfies Record<AdminRatingOutcome, string>

export const adminRatingProblems = {
  failed: 'Illisible',
  mismatch: 'Autre film',
  not_found: 'Introuvable',
} satisfies Record<AdminRatingProblem['status'], string>

/** The worker looks for due sites every 5 minutes. */
const LATE_MS = 15 * 60_000

const order = Object.keys(adminRatingSiteNames)

export function sortAdminRatingSites(
  sites: readonly AdminRatingSite[],
): AdminRatingSite[] {
  return [...sites].sort(
    (left, right) => order.indexOf(left.source) - order.indexOf(right.source),
  )
}

export interface AdminRatingState {
  tone: 'succeeded' | 'failed' | 'attention' | 'running' | 'pending' | 'empty'
  label: string
  /** Why the last run failed. */
  cause: string
}

/** How the reading of a site goes, from its last run and the next one. */
export function adminRatingState(
  site: AdminRatingSite,
  now: number,
): AdminRatingState {
  const state = (
    tone: AdminRatingState['tone'],
    label: string,
    cause = '',
  ): AdminRatingState => ({ tone, label, cause })
  const [last] = site.runs
  if (site.running) return state('running', 'En cours')
  if (!site.enabled) return state('empty', 'Désactivé')
  if (last?.outcome && last.outcome !== 'succeeded')
    return state('failed', 'Échec', adminRatingOutcomes[last.outcome])
  if (site.next_run_at && now - Date.parse(site.next_run_at) > LATE_MS)
    return state('attention', 'En retard')
  if (last && !last.finished_at) return state('attention', 'Interrompu')
  if (!last && !site.last_success_at) return state('pending', 'En attente')
  return state('succeeded', 'À jour')
}

/** Films a run has read so far. */
export function adminRatingRead(run: AdminRatingRun): number {
  return run.rated + run.unrated + run.not_found + run.mismatch + run.failed
}

/** `12 min 04`; empty for a run without an end. */
export function adminRatingDuration(run: AdminRatingRun): string {
  return run.finished_at
    ? formatScheduleDuration(
        (Date.parse(run.finished_at) - Date.parse(run.started_at)) / 1000,
      )
    : ''
}

/** Films whose page could not be used. */
export function adminRatingProblemCount({ films }: AdminRatingSite): number {
  return films.failed + films.mismatch + films.not_found
}

/** Screened films never read: no known page, or waiting for their first time. */
export function adminRatingUnread(
  { films }: AdminRatingSite,
  total: number,
): number {
  const read =
    films.rated +
    films.unrated +
    films.not_found +
    films.mismatch +
    films.failed
  return Math.max(0, total - read)
}
