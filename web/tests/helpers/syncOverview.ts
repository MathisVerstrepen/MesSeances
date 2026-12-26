import type {
  AdminSyncJob,
  AdminSyncProviderStatus,
  AdminSyncSourceOverview,
  AdminSyncSourceRun,
  Provider,
} from '../../app/types/api.ts'
import { ADMIN_SYNC_SCHEDULE_PROVIDERS } from '../../app/utils/adminSyncScheduleTargets.ts'

export interface RunOptions {
  id?: string
  startedAt?: string
  seconds?: number
  showtimes?: number
  cinemas?: number
  tmdbFailures?: number
  failed?: boolean
}

export function sourceRun(
  target: Provider,
  options: RunOptions = {},
): AdminSyncSourceRun {
  const startedAt = options.startedAt ?? '2026-12-24T11:05:00Z'
  const run: AdminSyncSourceRun = {
    id: options.id ?? '10',
    target,
    trigger: 'scheduled',
    occurrence: {
      schedule_id: '1',
      schedule_revision: 1,
      scheduled_for: startedAt,
      attempt: 0,
    },
    state: options.failed ? 'failed' : 'succeeded',
    started_at: startedAt,
    finished_at: new Date(
      Date.parse(startedAt) + (options.seconds ?? 91) * 1000,
    ).toISOString(),
  }
  if (options.failed)
    return {
      ...run,
      error_code: 'provider_sync_failed',
      error_detail: 'invalid movie poster',
    }
  return {
    ...run,
    outcome: {
      sync: {
        version: 1,
        cinemas: options.cinemas ?? 77,
        movies: 254,
        new_movies: 0,
        requests: 4531,
        showtimes: options.showtimes ?? 27382,
        new_showtimes: 18,
        generated_at: startedAt,
      },
      enrichment: {
        status: options.tmdbFailures ? 'degraded' : 'complete',
        counts: {
          reused: 253,
          matched: 1,
          review_required: 2,
          unmatched: 0,
          failed: options.tmdbFailures ?? 0,
        },
      },
    },
  }
}

/** A source that succeeded today and a week ago. */
export function sourceOverview(
  target: Provider,
  changes: Partial<AdminSyncSourceOverview> = {},
): AdminSyncSourceOverview {
  const success = sourceRun(target)
  return {
    target,
    last_run: success,
    failures: 0,
    last_success: success,
    reference: sourceRun(target, {
      id: '1',
      startedAt: '2026-12-17T11:05:00Z',
      showtimes: 28399,
      cinemas: 77,
    }),
    attention: [],
    missing_cinemas: [],
    median_duration_seconds: 60,
    points: [],
    ...changes,
  }
}

export function syncJob(
  target: AdminSyncJob['target'],
  statuses: Partial<Record<Provider, AdminSyncProviderStatus>>,
  startedAt = '2026-12-24T13:00:00Z',
): AdminSyncJob {
  const providers = Object.fromEntries(
    ADMIN_SYNC_SCHEDULE_PROVIDERS.map((provider) => [
      provider,
      statuses[provider] ?? { state: 'not_requested' },
    ]),
  )
  return {
    id: 'job',
    target,
    trigger: 'manual',
    state: 'running',
    started_at: startedAt,
    finished_at: null,
    from: '2026-12-24',
    through: '2027-07-01',
    // SAFETY: every provider was listed just above.
    providers: providers as AdminSyncJob['providers'],
  }
}
