import type {
  AdminSyncFailureCode,
  AdminSyncJob,
  AdminSyncProviderState,
  AdminSyncScheduleAttempt,
  AdminSyncScheduleRun,
  Provider,
} from '../types/api.ts'
import {
  formatPastRun,
  formatRunDate,
  formatScheduleDuration,
} from './adminSyncScheduleTime.ts'

export type RunTone = 'success' | 'failure' | 'neutral'

export interface RunSummary {
  tone: RunTone
  result: string
  detail: string
}

/** Below this, a late start is only the time taken to start. */
const WAIT_SECONDS = 5
export const HISTORY_CELLS = 14

export const SCHEDULE_FAILURE_LABELS = {
  none: 'Échec de synchronisation',
  client_creation_failed: 'Connexion au fournisseur impossible',
  provider_sync_failed: 'Récupération des données impossible',
  dataset_rejected: 'Données fournisseur invalides',
  replacement_failed: 'Publication des données impossible',
  canceled: 'Synchronisation interrompue',
  internal_failure: 'Erreur interne',
} satisfies Record<AdminSyncFailureCode, string>

const RESULTS = {
  not_requested: 'Non demandée',
  pending: 'En attente',
  running: 'En cours',
  succeeded: 'Réussie',
  failed: 'Échec',
  skipped: 'Ignorée',
} satisfies Record<AdminSyncProviderState, string>

export function runTone(state: AdminSyncProviderState | null): RunTone {
  if (state === 'succeeded') return 'success'
  return state === 'failed' ? 'failure' : 'neutral'
}

function elapsed(started: string, finished: string | null): string {
  const seconds =
    finished === null
      ? Number.NaN
      : (Date.parse(finished) - Date.parse(started)) / 1000
  return Number.isFinite(seconds) ? formatScheduleDuration(seconds) : ''
}

const joined = (...parts: string[]) => parts.filter(Boolean).join(' · ')

/** `Échec ×3`, `21/12 18:00 · 7 s`: the last attempt gives the result. */
export function summarizeScheduleRun(
  run: AdminSyncScheduleRun | null,
  now: number,
): RunSummary | null {
  const last = run?.attempts.at(-1)
  if (!run || !last) return null
  const failures = run.attempts.length
  return {
    tone: runTone(last.state),
    result:
      last.state === 'failed' && failures > 1
        ? `${RESULTS.failed} ×${failures}`
        : RESULTS[last.state],
    detail: joined(
      formatPastRun(Date.parse(run.scheduled_for), now),
      elapsed(last.started_at, last.finished_at),
    ),
  }
}

/** Last run of a source that no schedule starts. */
export function summarizeSourceRun(
  provider: Provider,
  run: AdminSyncJob | null,
  now: number,
): RunSummary | null {
  if (!run) return null
  const { state } = run.providers[provider]
  const trigger = run.trigger === 'manual' ? 'Manuelle' : 'Planifiée'
  return {
    tone: runTone(state),
    result: state === 'succeeded' ? trigger : RESULTS[state],
    detail: joined(
      formatPastRun(Date.parse(run.started_at), now),
      // The duration of a run of every source says nothing about this one.
      run.target === provider ? elapsed(run.started_at, run.finished_at) : '',
    ),
  }
}

export interface HistoryCell {
  tone: RunTone | 'empty'
  waited: boolean
  title: string
}

export function runWaited(run: AdminSyncScheduleRun): boolean {
  return (run.wait_seconds ?? 0) > WAIT_SECONDS
}

/** The last runs from the oldest to the newest, padded on the left. */
export function historyCells(
  runs: readonly AdminSyncScheduleRun[],
  now: number,
): HistoryCell[] {
  const cells = runs.slice(0, HISTORY_CELLS).map((run): HistoryCell => {
    const summary = summarizeScheduleRun(run, now)
    return {
      tone: summary?.tone ?? 'empty',
      waited: runWaited(run),
      title: joined(
        summary?.detail ?? '',
        summary?.result ?? '',
        runWaited(run)
          ? `attente ${formatScheduleDuration(run.wait_seconds ?? 0)}`
          : '',
      ),
    }
  })
  const empty: HistoryCell = { tone: 'empty', waited: false, title: '' }
  return [
    ...Array.from({ length: HISTORY_CELLS - cells.length }, () => empty),
    ...cells.reverse(),
  ]
}

/** Read out instead of the fourteen cells. */
export function describeHistory(runs: readonly AdminSyncScheduleRun[]): string {
  if (!runs.length) return 'Aucune exécution'
  const failures = runs.filter(
    (run) => run.attempts.at(-1)?.state === 'failed',
  ).length
  return `${runs.length} exécution${runs.length > 1 ? 's' : ''}, ${failures} échec${failures > 1 ? 's' : ''}`
}

export interface AttemptLine {
  id: string
  tone: RunTone
  at: string
  label: string
  duration: string
  error: { label: string; detail: string } | null
}

function attemptError(attempt: AdminSyncScheduleAttempt): AttemptLine['error'] {
  return attempt.state === 'failed'
    ? {
        label: SCHEDULE_FAILURE_LABELS[attempt.error_code ?? 'none'],
        detail: attempt.error_detail ?? '',
      }
    : null
}

/** Every attempt on its own line, newest first. */
export function listAttempts(
  runs: readonly AdminSyncScheduleRun[],
  count: number,
): AttemptLine[] {
  return runs
    .flatMap((run) =>
      run.attempts
        .map(
          (attempt): AttemptLine => ({
            id: `${run.scheduled_for}-${attempt.attempt}`,
            tone: runTone(attempt.state),
            // Always dated, unlike the table: the list covers several days.
            at: formatRunDate(Date.parse(attempt.started_at)),
            label: joined(
              RESULTS[attempt.state],
              run.attempts.length > 1 || attempt.attempt > 0
                ? `essai ${attempt.attempt + 1}/3`
                : '',
              attempt.attempt === 0 && runWaited(run)
                ? `attente ${formatScheduleDuration(run.wait_seconds ?? 0)}`
                : '',
            ),
            duration: elapsed(attempt.started_at, attempt.finished_at),
            error: attemptError(attempt),
          }),
        )
        .reverse(),
    )
    .slice(0, count)
}
