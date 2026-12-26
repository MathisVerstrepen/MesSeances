import assert from 'node:assert/strict'
import test from 'node:test'
import type { AdminSyncScheduleItem } from '../app/types/api.ts'
import {
  delayedSchedules,
  estimateAll,
  estimateDuration,
  planSyncs,
  readDurations,
  resultsMark,
} from '../app/utils/adminSyncOverviewPlan.ts'
import { sourceOverview, syncJob } from './helpers/syncOverview.ts'

const now = Date.parse('2026-12-24T13:10:00Z')
const at = (minutes: number) => now + minutes * 60_000
const iso = (minutes: number) => new Date(at(minutes)).toISOString()

test('a source without any success takes as long as the others', () => {
  const durations = readDurations([
    sourceOverview('ugc', { median_duration_seconds: 30 }),
    sourceOverview('pathe', { median_duration_seconds: 60 }),
    sourceOverview('cgr', { median_duration_seconds: 300 }),
    sourceOverview('mk2', { median_duration_seconds: null }),
  ])
  assert.equal(estimateDuration('pathe', durations), 60)
  assert.equal(estimateDuration('mk2', durations), 60)
  assert.equal(estimateAll(durations), 30 + 60 + 300 + 20 * 60)
  assert.equal(estimateAll(new Map()), 0)
})

test('nothing runs and nothing waits', () => {
  const plan = planSyncs(null, new Map(), now)
  assert.deepEqual(
    [plan.job, plan.steps.length, plan.queue.length, plan.endsAt, plan.current],
    [null, 0, 0, null, null],
  )
})

test('a run of every source announces each start and its end', () => {
  const job = syncJob(
    'all',
    {
      ugc: {
        state: 'succeeded',
        started_at: iso(-10),
        finished_at: iso(-6),
      },
      kinepolis: { state: 'failed', started_at: iso(-6), finished_at: iso(-5) },
      pathe: { state: 'running', started_at: iso(-1) },
      cgr: { state: 'pending' },
      megarama: { state: 'pending' },
    },
    iso(-10),
  )
  const plan = planSyncs(
    {
      job,
      queue: [
        {
          target: 'ugc',
          trigger: 'scheduled',
          scheduled_for: iso(-2),
          enqueued_at: iso(-2),
        },
        { target: 'all', trigger: 'manual', enqueued_at: iso(0) },
        {
          target: 'tmdb_metadata_refresh',
          trigger: 'scheduled',
          scheduled_for: iso(-1),
          enqueued_at: iso(-1),
        },
      ],
      retries: [],
      latest_run_id: '4',
    },
    new Map([
      ['ugc', 240],
      ['pathe', 180],
      ['cgr', 60],
      ['megarama', 120],
    ]),
    now,
  )
  assert.equal(plan.all, true)
  assert.equal(plan.done, 2)
  assert.equal(plan.current?.source, 'pathe')
  assert.equal(plan.current?.ratio, 1 / 3)
  assert.deepEqual(
    plan.steps.map((step) => [step.source, step.state, step.startsAt]),
    [
      ['ugc', 'succeeded', at(-10)],
      ['kinepolis', 'failed', at(-6)],
      ['pathe', 'running', at(-1)],
      ['cgr', 'pending', at(2)],
      ['megarama', 'pending', at(3)],
    ],
  )
  assert.equal(plan.steps[0]?.seconds, 240)
  assert.equal(plan.endsAt, at(5))
  assert.equal(plan.elapsed, 600)
  assert.equal(plan.ratio, 600 / 900)
  assert.deepEqual(
    plan.queue.map((item) => [item.position, item.name, item.startsAt]),
    [
      [1, 'UGC', at(5)],
      [2, 'Tout synchroniser', at(9)],
      [3, 'Métadonnées TMDB', plan.queue[1]?.endsAt],
    ],
  )
  assert.equal(plan.queue[0]?.scheduledFor, at(-2))
  assert.equal(plan.queue[1]?.manual, true)
})

test('an estimate that is exceeded never announces the end', () => {
  const plan = planSyncs(
    {
      job: syncJob('ugc', { ugc: { state: 'running' } }, iso(-10)),
      queue: [],
      retries: [],
      latest_run_id: null,
    },
    new Map([['ugc', 60]]),
    now,
  )
  // The start of the only source is the one of its run.
  assert.equal(plan.current?.seconds, 600)
  assert.equal(plan.current?.ratio, 0.97)
  assert.equal(plan.ratio, 0.97)
  assert.equal(plan.endsAt, now)
})

test('a finished job is not a running one', () => {
  const job = { ...syncJob('ugc', {}), state: 'succeeded' as const }
  const plan = planSyncs(
    { job, queue: [], retries: [], latest_run_id: '1' },
    new Map(),
    now,
  )
  assert.equal(plan.job, null)
})

test('results are read again when a source or a run ends, not before', () => {
  const current = (state: 'pending' | 'running' | 'succeeded') => ({
    job: syncJob('all', { ugc: { state }, pathe: { state: 'pending' } }),
    queue: [],
    retries: [],
    latest_run_id: '7',
  })
  assert.equal(resultsMark(current('pending')), resultsMark(current('running')))
  assert.notEqual(
    resultsMark(current('running')),
    resultsMark(current('succeeded')),
  )
  assert.notEqual(
    resultsMark({ job: null, queue: [], retries: [], latest_run_id: '7' }),
    resultsMark({ job: null, queue: [], retries: [], latest_run_id: '8' }),
  )
})

test('lists the enabled schedules due before the end', () => {
  const schedule = (
    target: AdminSyncScheduleItem['target'],
    minutes: number[],
    enabled = true,
  ): AdminSyncScheduleItem => ({
    id: target,
    target,
    revision: 1,
    enabled,
    schedule: { kind: 'daily', time: '14:00' },
    next_runs: minutes.map(iso),
    updated_at: iso(0),
  })
  assert.deepEqual(
    delayedSchedules(
      [
        schedule('ugc', [30, 1470]),
        schedule('pathe', [10]),
        schedule('cgr', [20], false),
        schedule('tmdb_upcoming_movies', [60]),
      ],
      now,
      at(60),
    ),
    [
      { name: 'Pathé', at: at(10) },
      { name: 'UGC', at: at(30) },
    ],
  )
})
