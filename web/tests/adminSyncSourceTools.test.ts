import assert from 'node:assert/strict'
import test from 'node:test'
import type { AdminSyncConnectorFailure } from '../app/types/api.ts'
import {
  adminSyncSourceImpact,
  describeConnectorFailure,
  expectedSyncDuration,
  isTypedCount,
  needsTypedCount,
} from '../app/utils/adminSyncSourceActions.ts'
import { adminSyncSourceBars } from '../app/utils/adminSyncSourceBars.ts'
import {
  adminSyncSourceRouteQuery,
  parseAdminSyncSourceRoute,
} from '../app/utils/adminSyncSourceRoute.ts'
import {
  readAdminSyncSourceShortcut,
  type AdminSyncSourceFocus,
} from '../app/utils/adminSyncSourceShortcuts.ts'
import {
  adminSyncSourceConnectors,
  buildAdminSyncSourceRows,
} from '../app/utils/adminSyncSources.ts'

const rows = buildAdminSyncSourceRows({
  today: '2026-12-24',
  chains: [],
  connectors: [],
  sources: (['webedia', 'webedia', 'scare', 'scare'] as const).map(
    (provider, index) => ({
      provider,
      key: `K${index}`,
      name: `Cinéma ${index}`,
      enabled: index !== 3,
      created_at: '2026-11-25T08:00:00Z',
      updated_at: '2026-12-01T08:00:00Z',
      city: 'Paris',
      city_slug: 'paris',
      theater: {
        id: `${provider}-K${index}`,
        name: '',
        upcoming_showtimes: index * 10,
        first_upcoming_date: '2026-12-24',
        last_upcoming_date: '2026-12-31',
        last_past_date: null,
      },
    }),
  ),
})
const connectors = adminSyncSourceConnectors(
  rows,
  (['webedia', 'scare'] as const).map((provider) => ({
    provider,
    last_run_at: null,
    last_success_at: null,
    median_duration_seconds: null,
    failures: [],
  })),
)

test('measures a change and names the connectors left without cinema', () => {
  const impact = adminSyncSourceImpact(rows.slice(0, 2), connectors)
  assert.equal(impact.count, 2)
  assert.equal(impact.enabled, 2)
  assert.equal(impact.upcoming, 10)
  assert.equal(impact.allDisabled, false)
  assert.deepEqual(
    impact.connectors.map(({ provider, count, emptied }) => [
      provider,
      count,
      emptied,
    ]),
    [['webedia', 2, true]],
  )
  const kept = adminSyncSourceImpact(
    [...rows.slice(1, 2), ...rows.slice(3)],
    [...connectors],
  )
  assert.deepEqual(
    kept.connectors.map(({ emptied }) => emptied),
    [false, false],
  )
  assert.equal(
    adminSyncSourceImpact(rows.slice(3), connectors).allDisabled,
    true,
  )
})

test('asks to type the number from 20 cinemas', () => {
  assert.equal(needsTypedCount(19), false)
  assert.equal(needsTypedCount(20), true)
  assert.equal(isTypedCount('1 024', 1024), true)
  assert.equal(isTypedCount('102', 1024), false)
  assert.equal(isTypedCount('', 20), false)
})

test('announces the usual duration of a sync', () => {
  const run = '2026-12-24T08:00:00Z'
  assert.equal(
    expectedSyncDuration({ lastRunAt: run, medianSeconds: 250 }),
    '≈ 4 min',
  )
  assert.equal(
    expectedSyncDuration({ lastRunAt: run, medianSeconds: 5 }),
    '≈ 1 min',
  )
  assert.equal(
    expectedSyncDuration({ lastRunAt: run, medianSeconds: null }),
    '—',
  )
  assert.equal(
    expectedSyncDuration({ lastRunAt: null, medianSeconds: null }),
    'première fois',
  )
})

test('explains a connector failure', () => {
  const failure = (
    more: Partial<AdminSyncConnectorFailure>,
  ): AdminSyncConnectorFailure => ({
    started_at: '2026-12-24T08:00:00Z',
    error_code: 'provider_sync_failed',
    ...more,
  })
  assert.equal(
    describeConnectorFailure(
      failure({
        category: 'http_status',
        http_status: 404,
        operation: 'cinemas',
      }),
    ),
    'HTTP 404 sur la liste des cinémas',
  )
  assert.equal(
    describeConnectorFailure(
      failure({ category: 'transport', operation: 'unknown' }),
    ),
    'Connexion impossible',
  )
  assert.notEqual(describeConnectorFailure(failure({})), '')
})

test('draws one bar per day with showtimes, past and upcoming apart', () => {
  const days = Array.from({ length: 28 }, () => 0)
  days[13] = 2
  days[14] = 4
  assert.deepEqual(adminSyncSourceBars(days, 280, 21, 2), {
    past: 'M130.0 21v-10.0h8.0v10.0z',
    upcoming: 'M140.0 21v-20.0h8.0v20.0z',
    today: 140,
  })
  assert.deepEqual(adminSyncSourceBars([], 280, 21, 2).past, '')
})

test('shortcuts stay silent in a field, and Space acts on a focused button', () => {
  const read = (
    key: string,
    focus: AdminSyncSourceFocus = 'other',
    held: { ctrlKey?: boolean; altKey?: boolean } = {},
  ) =>
    readAdminSyncSourceShortcut(
      { key, ctrlKey: false, metaKey: false, altKey: false, ...held },
      focus,
    )
  assert.equal(read('ArrowDown'), 'next')
  assert.equal(read('ArrowUp', 'control'), 'previous')
  assert.equal(read(' '), 'check')
  assert.equal(read(' ', 'control'), null)
  assert.equal(read('A'), 'enable')
  assert.equal(read('d'), 'disable')
  assert.equal(read('/'), 'search')
  assert.equal(read('a', 'other', { ctrlKey: true }), 'check-all')
  assert.equal(read('d', 'other', { ctrlKey: true }), null)
  assert.equal(read('a', 'other', { altKey: true }), null)
  for (const key of ['a', 'd', ' ', '/', 'ArrowDown', 'Escape'])
    assert.equal(read(key, 'field'), null, key)
  assert.equal(read('a', 'field', { ctrlKey: true }), null)
})

test('the URL keeps the filters and the open cinema, and ignores bad values', () => {
  const state = parseAdminSyncSourceRoute({
    source: 'webedia',
    etat: 'sans-seance',
    q: 'lyon',
    cinema: 'webedia-P3757',
  })
  assert.deepEqual(state, {
    connector: 'webedia',
    tab: 'silent',
    search: 'lyon',
    cinema: 'webedia-P3757',
  })
  assert.deepEqual(
    { ...adminSyncSourceRouteQuery({ autre: '1' }, state) },
    {
      autre: '1',
      source: 'webedia',
      etat: 'sans-seance',
      q: 'lyon',
      cinema: 'webedia-P3757',
    },
  )
  assert.deepEqual(
    parseAdminSyncSourceRoute({
      source: 'nope',
      etat: 'nope',
      cinema: 'a b@c',
    }),
    { connector: null, tab: 'all', search: '', cinema: '' },
  )
})
