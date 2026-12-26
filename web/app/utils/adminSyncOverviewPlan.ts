import type {
  AdminSyncCurrentResponse,
  AdminSyncJob,
  AdminSyncQueueEntry,
  AdminSyncScheduleItem,
  AdminSyncSourceOverview,
  Provider,
} from '../types/api.ts'
import { readSource } from './adminSyncOverview.ts'
import {
  ADMIN_SYNC_SCHEDULE_PROVIDERS,
  ADMIN_SYNC_SCHEDULE_TARGET_LABELS,
} from './adminSyncScheduleTargets.ts'

/**
 * The API does not publish any progress inside a source: everything below is an
 * estimate from the median duration of the last 14 days.
 */
export type SourceDurations = ReadonlyMap<Provider, number>

const SECOND = 1000
/** An estimate never announces the end before it comes. */
const MAX_RATIO = 0.97

export function readDurations(
  sources: readonly AdminSyncSourceOverview[],
): SourceDurations {
  return new Map(
    sources.flatMap((source) =>
      source.median_duration_seconds === null
        ? []
        : [[source.target, source.median_duration_seconds]],
    ),
  )
}

/** A source that never succeeded takes as long as the others usually do. */
export function estimateDuration(
  source: Provider,
  durations: SourceDurations,
): number {
  const known = durations.get(source)
  if (known !== undefined) return known
  const others = [...durations.values()].sort((left, right) => left - right)
  return others[Math.floor(others.length / 2)] ?? 0
}

/** Duration of every source, one after the other. */
export function estimateAll(durations: SourceDurations): number {
  return ADMIN_SYNC_SCHEDULE_PROVIDERS.reduce(
    (total, source) => total + estimateDuration(source, durations),
    0,
  )
}

export interface SyncStep {
  source: Provider
  state: 'running' | 'pending' | 'succeeded' | 'failed' | 'skipped'
  /** Estimated while pending. */
  startsAt: number | null
  /** Elapsed, final, or estimated while pending. */
  seconds: number | null
  /** Estimated share already done, for the running source only. */
  ratio: number | null
}

export interface WaitingSync {
  target: AdminSyncQueueEntry['target']
  name: string
  position: number
  manual: boolean
  scheduledFor: number | null
  /** Estimated, like the end. */
  startsAt: number
  endsAt: number
}

export interface SyncPlan {
  job: AdminSyncJob | null
  all: boolean
  /** Sources of the running job, in execution order. */
  steps: SyncStep[]
  done: number
  current: SyncStep | null
  elapsed: number
  ratio: number
  endsAt: number | null
  queue: WaitingSync[]
}

export function targetName(target: AdminSyncQueueEntry['target']): string {
  return target === 'all'
    ? 'Tout synchroniser'
    : ADMIN_SYNC_SCHEDULE_TARGET_LABELS[target]
}

function secondsBetween(start: string | undefined, end: number): number | null {
  const seconds = (end - Date.parse(start ?? '')) / SECOND
  return Number.isFinite(seconds) ? Math.max(0, seconds) : null
}

interface JobSteps {
  steps: SyncStep[]
  endsAt: number
}

function readSteps(
  job: AdminSyncJob,
  durations: SourceDurations,
  now: number,
): JobSteps {
  let cursor = now
  const steps = ADMIN_SYNC_SCHEDULE_PROVIDERS.flatMap((source): SyncStep[] => {
    const status = job.providers[source]
    if (!status || status.state === 'not_requested') return []
    const expected = estimateDuration(source, durations)
    if (status.state === 'pending') {
      const startsAt = cursor
      cursor += expected * SECOND
      return [
        { source, state: 'pending', startsAt, seconds: expected, ratio: null },
      ]
    }
    const started =
      status.started_at ??
      (job.target === 'all' ? status.outcome?.sync.generated_at : undefined) ??
      (job.target === source ? job.started_at : undefined)
    const running = status.state === 'running'
    const seconds = secondsBetween(
      started,
      running ? now : Date.parse(status.finished_at ?? ''),
    )
    if (running) cursor += Math.max(0, expected - (seconds ?? 0)) * SECOND
    return [
      {
        source,
        state: status.state,
        startsAt: started ? Date.parse(started) : null,
        seconds,
        ratio:
          running && expected > 0 && seconds !== null
            ? Math.min(MAX_RATIO, seconds / expected)
            : null,
      },
    ]
  })
  return { steps, endsAt: cursor }
}

/** Where the running job stands and when each waiting one should start. */
export function planSyncs(
  current: AdminSyncCurrentResponse | null,
  durations: SourceDurations,
  now: number,
): SyncPlan {
  const job = current?.job?.state === 'running' ? current.job : null
  const { steps, endsAt } = job
    ? readSteps(job, durations, now)
    : { steps: [], endsAt: now }
  const elapsed = secondsBetween(job?.started_at, now) ?? 0
  const remaining = (endsAt - now) / SECOND
  let cursor = endsAt
  const queue = (current?.queue ?? []).map((entry, index): WaitingSync => {
    const startsAt = cursor
    const source = readSource(entry.target)
    if (source) cursor += estimateDuration(source, durations) * SECOND
    else if (entry.target === 'all') cursor += estimateAll(durations) * SECOND
    return {
      target: entry.target,
      name: targetName(entry.target),
      position: index + 1,
      manual: entry.trigger === 'manual',
      scheduledFor: entry.scheduled_for
        ? Date.parse(entry.scheduled_for)
        : null,
      startsAt,
      endsAt: cursor,
    }
  })
  const total = elapsed + remaining
  return {
    job,
    all: job?.target === 'all',
    steps,
    done: steps.filter(
      (step) => step.state !== 'pending' && step.state !== 'running',
    ).length,
    current:
      steps.find((step) => step.state === 'running') ??
      steps.find((step) => step.state === 'pending') ??
      null,
    elapsed,
    ratio: total > 0 ? Math.min(MAX_RATIO, elapsed / total) : 0,
    // Without any known duration nothing can be announced.
    endsAt: job && durations.size ? endsAt : null,
    queue,
  }
}

export type SourceActivity =
  | { kind: 'idle' }
  | { kind: 'running'; step: SyncStep }
  | { kind: 'pending'; step: SyncStep }
  | { kind: 'queued'; waiting: WaitingSync }

export function readActivity(plan: SyncPlan, source: Provider): SourceActivity {
  const step = plan.steps.find((item) => item.source === source)
  if (step?.state === 'running') return { kind: 'running', step }
  if (step?.state === 'pending') return { kind: 'pending', step }
  const waiting = plan.queue.find((item) => item.target === source)
  return waiting ? { kind: 'queued', waiting } : { kind: 'idle' }
}

export interface DelayedSchedule {
  name: string
  at: number
}

/** Schedules due while every source is being synchronized: they will wait. */
export function delayedSchedules(
  items: readonly AdminSyncScheduleItem[],
  from: number,
  through: number,
): DelayedSchedule[] {
  return items
    .flatMap((item) =>
      item.enabled
        ? item.next_runs.map((run) => ({
            name: targetName(item.target),
            at: Date.parse(run),
          }))
        : [],
    )
    .filter(({ at }) => at >= from && at < through)
    .sort((left, right) => left.at - right.at)
}

/** Changes as soon as a source has new results to load. */
export function resultsMark(current: AdminSyncCurrentResponse | null): string {
  const done = Object.entries(current?.job?.providers ?? {})
    .filter(([, status]) => ['succeeded', 'failed'].includes(status.state))
    .map(([source]) => source)
  return [current?.latest_run_id ?? '', current?.job?.id ?? '', ...done].join()
}
