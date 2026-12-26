import assert from 'node:assert/strict'
import test from 'node:test'
import {
  SYNC_ACTIVE_DELAY,
  SYNC_IDLE_DELAY,
  useAdminSyncOverview,
} from '../app/composables/useAdminSyncOverview.ts'
import type {
  AdminSyncCurrentResponse,
  AdminSyncSourceRunsResponse,
  AdminSyncTarget,
  Provider,
} from '../app/types/api.ts'
import { sourceOverview, sourceRun, syncJob } from './helpers/syncOverview.ts'

const idle: AdminSyncCurrentResponse = {
  job: null,
  queue: [],
  retries: [],
  latest_run_id: '1',
}
const running: AdminSyncCurrentResponse = {
  ...idle,
  job: syncJob('ugc', { ugc: { state: 'running' } }),
}
const flush = () => new Promise((resolve) => setImmediate(resolve))

function setup() {
  const calls: string[] = []
  const server = {
    current: idle,
    fails: false,
    runs: (source: Provider): Promise<AdminSyncSourceRunsResponse> =>
      Promise.resolve({ runs: [sourceRun(source)] }),
  }
  const timers: { run: () => void; delay: number }[] = []
  const answer = <Value>(name: string, value: Value) => {
    calls.push(name)
    return server.fails
      ? Promise.reject(new Error('offline'))
      : Promise.resolve(value)
  }
  const overview = useAdminSyncOverview(
    {
      adminCurrentSync: () => answer('current', server.current),
      adminSyncOverview: () =>
        answer('overview', { sources: [sourceOverview('ugc')] }),
      adminSyncSourceRuns: (source) => {
        calls.push(`runs ${source}`)
        return server.runs(source)
      },
      adminStartSync: (target: AdminSyncTarget) => {
        const queued = server.current.job !== null
        return answer(`start ${target}`, {
          job: queued
            ? server.current.job
            : syncJob(target, { ugc: { state: 'running' } }),
          runs: [],
          queue: queued
            ? [
                {
                  target,
                  trigger: 'manual' as const,
                  enqueued_at: '2026-12-24T13:00:00Z',
                },
              ]
            : [],
        })
      },
    },
    {
      set: (run, delay) => {
        timers.push({ run, delay })
        return setTimeout(() => {}, 0)
      },
      clear: (timer) => {
        clearTimeout(timer)
      },
    },
  )
  return { calls, server, timers, overview }
}

test('follows slowly at rest and quickly while a sync runs', async () => {
  const { calls, server, timers, overview } = setup()
  overview.follow()
  await flush()
  assert.deepEqual(calls, ['current', 'overview'])
  assert.equal(overview.loaded.value, true)
  assert.equal(timers.at(-1)?.delay, SYNC_IDLE_DELAY)

  // Without any new result, the light request is enough.
  server.current = running
  timers.at(-1)?.run()
  await flush()
  server.current = { ...running }
  timers.at(-1)?.run()
  await flush()
  assert.equal(timers.at(-1)?.delay, SYNC_ACTIVE_DELAY)
  assert.deepEqual(calls.slice(2), ['current', 'overview', 'current'])
})

test('a new result also reads the runs of the open source again', async () => {
  const { calls, server, overview } = setup()
  await overview.refresh()
  overview.openSourceRuns('ugc')
  overview.openSourceRuns('ugc')
  await flush()
  assert.equal(overview.openRuns.value?.length, 1)
  server.current = { ...idle, latest_run_id: '2' }
  await overview.refresh()
  assert.deepEqual(calls, [
    'current',
    'overview',
    'runs ugc',
    'current',
    'overview',
    'runs ugc',
  ])
})

test('the runs of a source left meanwhile are dropped', async () => {
  const { server, overview } = setup()
  let release = () => {}
  server.runs = (source) =>
    source === 'ugc'
      ? new Promise((resolve) => {
          release = () => resolve({ runs: [sourceRun('ugc', { id: 'late' })] })
        })
      : Promise.resolve({ runs: [sourceRun(source, { id: 'right' })] })
  overview.openSourceRuns('ugc')
  overview.openSourceRuns('pathe')
  await flush()
  release()
  await flush()
  assert.equal(overview.openRuns.value?.[0]?.id, 'right')
})

test('a launch shows at once and the next one waits behind it', async () => {
  const { server, timers, overview } = setup()
  overview.follow()
  await flush()
  assert.equal(await overview.launch('ugc'), true)
  assert.equal(overview.current.value?.job?.target, 'ugc')
  assert.equal(timers.at(-1)?.delay, SYNC_ACTIVE_DELAY)
  server.current = running
  await overview.launch('pathe')
  assert.deepEqual(
    overview.current.value?.queue.map((entry) => entry.target),
    ['pathe'],
  )
  assert.equal(overview.launching.value.size, 0)
})

test('an answer asked before a launch does not undo it', async () => {
  const { overview } = setup()
  await overview.refresh()
  const refreshing = overview.refresh()
  await overview.launch('ugc')
  await refreshing
  assert.equal(overview.current.value?.job?.target, 'ugc')
})

test('a failure keeps what is shown, says so, and is retried', async () => {
  const { server, timers, overview } = setup()
  overview.follow()
  await flush()
  server.fails = true
  timers.at(-1)?.run()
  await flush()
  assert.notEqual(overview.loadError.value, '')
  assert.equal(overview.sources.value.length, 1)
  assert.equal(await overview.launch('ugc'), false)
  assert.notEqual(overview.launchError.value, '')
  server.fails = false
  timers.at(-1)?.run()
  await flush()
  assert.equal(overview.loadError.value, '')
})

test('nothing is asked for once paused or left', async () => {
  const { calls, timers, overview } = setup()
  overview.follow()
  await flush()
  const planned = timers.length
  overview.pause()
  await overview.refresh()
  assert.equal(timers.length, planned)
  overview.dispose()
  const before = calls.length
  await overview.refresh()
  assert.equal(calls.length, before)
})
