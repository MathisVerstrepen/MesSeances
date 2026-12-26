import assert from 'node:assert/strict'
import test from 'node:test'
import {
  useAdminSyncSources,
  type AdminSyncSourcesApi,
} from '../app/composables/useAdminSyncSources.ts'
import type {
  AdminSyncResponse,
  AdminSyncSourcesResponse,
  Provider,
} from '../app/types/api.ts'

const idle: AdminSyncResponse = { job: null, runs: [], queue: [] }

function queued(...targets: Provider[]): AdminSyncResponse {
  return {
    ...idle,
    queue: targets.map((target) => ({
      target,
      trigger: 'manual',
      enqueued_at: '2026-12-24T08:00:00Z',
    })),
  }
}

function setup(overrides: Partial<AdminSyncSourcesApi> = {}) {
  const calls: string[] = []
  const response: AdminSyncSourcesResponse = {
    today: '2026-12-24',
    chains: [],
    sources: (['webedia', 'scare'] as const).map((provider) => ({
      provider,
      key: '1',
      name: `Rex ${provider}`,
      enabled: false,
      created_at: '2026-11-25T08:00:00Z',
      updated_at: '2026-11-25T08:00:00Z',
      city: 'Foix',
      city_slug: 'foix',
    })),
    connectors: (['webedia', 'scare'] as const).map((provider) => ({
      provider,
      last_run_at: null,
      last_success_at: null,
      median_duration_seconds: null,
      failures: [],
    })),
  }
  const launched: Provider[] = []
  const store = useAdminSyncSources({
    adminSyncSources: async () => {
      calls.push('list')
      return response
    },
    adminSyncSourceShowtimes: async () => {
      calls.push('showtimes')
      return { from: '', today: '', through: '', theaters: {} }
    },
    adminSetSyncSources: async (sources, enabled) => {
      calls.push(
        `${enabled ? 'enable' : 'disable'} ${sources.map(({ provider, key }) => `${provider}/${key}`).join(' ')}`,
      )
      return { updated: sources.length }
    },
    adminSyncStatus: async () => idle,
    adminSyncSchedules: async () => ({
      timezone: 'Europe/Paris',
      available_targets: [],
      schedules: [],
    }),
    adminQueueSync: async (target) => {
      calls.push(`sync ${target}`)
      launched.push(target)
      return queued(...launched)
    },
    ...overrides,
  })
  return { store, calls, response }
}

const refused = {
  status: 404,
  data: { error: { code: 'sync_source_not_found', message: 'private' } },
}

test('changes the cinemas in one request, then queues each sync and reads the list again', async () => {
  const { store, calls } = setup()
  await store.load()
  calls.length = 0
  const { rows } = store
  assert.equal(
    await store.run({
      rows: rows.value,
      enabled: true,
      launches: ['webedia', 'scare'],
    }),
    true,
  )
  assert.deepEqual(calls, [
    'enable webedia/1 scare/1',
    'sync webedia',
    'sync scare',
    'list',
    'showtimes',
  ])
  assert.equal(
    store.notice.value,
    '2 cinémas activés · 2 synchronisations lancées',
  )
  assert.deepEqual(
    [...store.activity.value],
    [
      ['webedia', 'queued'],
      ['scare', 'queued'],
    ],
  )
  assert.equal(store.busy.value, false)
})

test('a refused change launches nothing', async () => {
  const { store, calls } = setup({
    adminSetSyncSources: () => Promise.reject(refused),
  })
  await store.load()
  assert.equal(
    await store.run({
      rows: store.rows.value,
      enabled: true,
      launches: ['webedia'],
    }),
    false,
  )
  assert.equal(calls.includes('sync webedia'), false)
  assert.equal(store.notice.value, '')
  assert.notEqual(store.actionError.value, '')
  assert.doesNotMatch(store.actionError.value, /private/)
})

test('a refused launch says what was already done', async () => {
  const { store } = setup({ adminQueueSync: () => Promise.reject(refused) })
  await store.load()
  assert.equal(
    await store.run({
      rows: store.rows.value.slice(0, 1),
      enabled: true,
      launches: ['webedia'],
    }),
    false,
  )
  assert.equal(store.notice.value, 'Rex webedia activé')
  assert.notEqual(store.actionError.value, '')
})

test('a list that cannot be read keeps the last one', async () => {
  let fails = false
  const { response } = setup()
  const { store } = setup({
    adminSyncSources: async () => {
      if (fails) throw refused
      return response
    },
    adminSyncSourceShowtimes: () => Promise.reject(refused),
  })
  await store.load()
  assert.equal(store.rows.value.length, 2)
  assert.equal(store.showtimes.value, null)
  fails = true
  await store.load()
  assert.equal(store.rows.value.length, 2)
  assert.notEqual(store.loadError.value, '')
  assert.equal(store.loading.value, false)
})

test('the list is read again when a sync ends', async () => {
  let status = queued('scare')
  const { store, calls } = setup({ adminSyncStatus: async () => status })
  await store.load()
  await store.readSync()
  assert.equal(store.syncing.value, true)
  const run = (id: string): AdminSyncResponse['runs'][number] => ({
    id,
    target: 'scare',
    state: 'succeeded',
    trigger: 'manual',
    started_at: '2026-12-24T08:00:00Z',
    finished_at: '2026-12-24T08:01:00Z',
    from: '2026-12-24',
    through: '2026-12-31',
    providers: Object.create(null),
  })
  calls.length = 0
  await store.readSync()
  assert.deepEqual(calls, [])
  status = { ...idle, runs: [run('1')] }
  await store.readSync()
  assert.deepEqual(calls.slice(0, 1), ['list'])
  calls.length = 0
  status = { ...idle, runs: [run('2'), run('1')] }
  await store.readSync()
  assert.deepEqual(calls.slice(0, 1), ['list'])
  assert.equal(store.syncing.value, false)
})
