import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import * as analytics from '../app/utils/publicAnalytics.ts'
import type { ApiLoadOutcome } from '../app/utils/publicAnalytics.ts'
import { executeModule } from './helpers/renderVue.ts'

const source = await readFile(
  new URL('../app/composables/useMesSeancesApi.ts', import.meta.url),
  'utf8',
)

type FetchOptions = { method?: string; signal?: AbortSignal }
// Fixture payloads: the measured client never reads them.
type Payload = { total: number; items: never[] }

// The actual client composable, compiled for the browser with a fake $fetch
// and clock; the public analytics plugin is replaced by a recorder.
function client(
  respond: (url: string, options: FetchOptions) => Promise<Payload>,
  analyticsInstalled = true,
) {
  let clock = 0
  const reports: ApiLoadOutcome[] = []
  const api = executeModule<{
    useMesSeancesApi: typeof import('../app/composables/useMesSeancesApi.ts').useMesSeancesApi
  }>(
    source
      .replaceAll('import.meta.server', 'false')
      .replaceAll('import.meta.client', 'true'),
    {
      useRuntimeConfig: () => ({ public: { apiBase: '' } }),
      tryUseNuxtApp: () =>
        analyticsInstalled
          ? {
              _startApiLoad: () => (outcome: ApiLoadOutcome) =>
                reports.push(outcome),
            }
          : null,
      $fetch: (url: string, options: FetchOptions = {}) =>
        respond(url, options),
      performance: { now: () => clock },
      navigator: { onLine: true },
    },
    {
      '../utils/adminCinemaImages.ts': {},
      '../utils/publicAnalytics.ts': analytics,
    },
  ).useMesSeancesApi()
  return {
    api,
    reports,
    advance: (ms: number) => {
      clock += ms
    },
  }
}

test('public reads report one outcome per request, with duration and status', async () => {
  const slow = client(async () => {
    slow.advance(3500)
    return { total: 0, items: [] }
  })
  await slow.api.movies({ page: 1 })
  assert.deepEqual(slow.reports, [
    { ressource: 'films', durationMs: 3500, failed: false, offline: false },
  ])

  const failing = client(async () => {
    failing.advance(120)
    throw { status: 503 }
  })
  await assert.rejects(failing.api.theaters(), { status: 503 })
  assert.deepEqual(failing.reports, [
    {
      ressource: 'cinemas',
      durationMs: 120,
      status: 503,
      failed: true,
      offline: false,
    },
  ])
})

test('aborted, non-public and unmeasured reads report nothing', async () => {
  const controller = new AbortController()
  const aborted = client(async () => {
    controller.abort()
    throw new Error('aborted')
  })
  await assert.rejects(aborted.api.statistics({}, controller.signal))
  assert.deepEqual(aborted.reports, [])

  const admin = client(async () => ({ items: [], total: 0 }))
  await admin.api.adminTheaters({ limit: 20, offset: 0 })
  assert.deepEqual(admin.reports, [])

  const off = client(async () => ({ total: 0, items: [] }), false)
  await off.api.movies({ page: 1 })
  assert.deepEqual(off.reports, [])
})
