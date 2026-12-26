import assert from 'node:assert/strict'
import test from 'node:test'
import type {
  AdminSyncConnector,
  AdminSyncSource,
  AdminSyncSourcesResponse,
  AdminSyncSourceTheater,
  Provider,
} from '../app/types/api.ts'
import {
  adminSyncSourceConnectors,
  adminSyncSourceProviderLabel,
  adminSyncSourceSeparators,
  buildAdminSyncSourceRows,
  filterAdminSyncSourceRows,
  matchesAdminSyncSourceTab,
  parisDate,
  publishedCinemasByCity,
  shortSourceDate,
  sortAdminSyncSourceRows,
} from '../app/utils/adminSyncSources.ts'

const SYNCED = '2026-12-24T08:00:00Z'
const SEEDED = '2026-11-25T08:00:00Z'

function theater(
  id: string,
  upcoming: number,
  first: string | null,
  past: string | null,
): AdminSyncSourceTheater {
  return {
    id,
    name: id,
    upcoming_showtimes: upcoming,
    first_upcoming_date: first,
    last_upcoming_date: first,
    last_past_date: past,
  }
}

function source(
  provider: Provider,
  key: string,
  name: string,
  city: string,
  more: Partial<AdminSyncSource> = {},
): AdminSyncSource {
  return {
    provider,
    key,
    name,
    enabled: true,
    created_at: SEEDED,
    updated_at: '2026-12-01T08:00:00Z',
    city,
    city_slug: city.toLowerCase(),
    ...more,
  }
}

function connector(
  provider: Provider,
  more: Partial<AdminSyncConnector> = {},
): AdminSyncConnector {
  return {
    provider,
    last_run_at: SYNCED,
    last_success_at: SYNCED,
    median_duration_seconds: 120,
    failures: [],
    ...more,
  }
}

const response: AdminSyncSourcesResponse = {
  today: '2026-12-24',
  sources: [
    source('scare', '1854', 'Café des Images (Hérouville)', 'Hérouville', {
      cnc_id: '195741',
      website: 'https://cafedesimages.example/',
      theater: theater('scare-1854', 12, '2026-12-24', '2026-12-23'),
    }),
    source('scare', '1000035', 'Le Balzac (Paris)', 'Paris', {
      cnc_id: '35',
      enabled: false,
      updated_at: SEEDED,
    }),
    source('scare', '3', 'Le Vieux (Paris)', 'Paris', { enabled: false }),
    source('scare', '4', 'Le Parc (Paris)', 'Paris', {
      theater: theater('scare-4', 0, null, '2026-12-02'),
    }),
    source('scare', '5', 'L’Écran (Paris)', 'Paris', {
      theater: theater('scare-5', 0, null, '2026-12-20'),
    }),
    source('scare', '6', 'Jamais (Paris)', 'Paris'),
    source('scare', '7', 'Saison (Paris)', 'Paris', {
      theater: theater('scare-7', 3, '2027-01-02', '2026-11-30'),
    }),
    source('scare', '8', 'Neuf (Paris)', 'Paris', {
      updated_at: '2026-12-24T09:00:00Z',
    }),
    source('ticketingcine', 'EMS0963', 'Amphi (Vienne)', 'Vienne', {
      theater: theater('ticketingcine-EMS0963', 4, '2026-12-24', '2026-12-23'),
    }),
  ],
  chains: [
    {
      provider: 'ugc',
      city: 'Paris',
      city_slug: 'paris',
      address: '7 place de la Rotonde, 75001 Paris',
      theater: {
        ...theater('ugc-10', 80, '2026-12-24', '2026-12-24'),
        name: 'UGC Les Halles',
      },
    },
  ],
  connectors: [
    connector('scare'),
    connector('ticketingcine', {
      failures: [
        {
          started_at: '2026-12-24T12:00:00Z',
          error_code: 'provider_sync_failed',
          source_key: 'EMS0963',
        },
      ],
    }),
  ],
}
const rows = buildAdminSyncSourceRows(response)
const keys = (list: readonly { key: string }[]) => list.map(({ key }) => key)

test('labels every connector like the schedules', () => {
  for (const [provider, label] of [
    ['scare', 'SCARE'],
    ['ticketingcine', 'TicketingCiné'],
    ['webedia', 'Webedia'],
    ['cotecine', 'Cotecine'],
    ['cinedigital', 'Ciné Digital'],
    ['notrebilletterie', 'Notre-Billetterie'],
    ['cinemasites', 'Sites de cinémas'],
    ['arinasoft', 'ArinaSoft'],
  ] as const)
    assert.equal(adminSyncSourceProviderLabel(provider), label)
})

test('says what each cinema needs', () => {
  assert.deepEqual(
    rows.map(({ key, state, stateLabel }) => [key, state, stateLabel]),
    [
      ['1854', 'active', ''],
      ['1000035', 'new', 'À activer'],
      ['3', 'disabled', 'Désactivé'],
      ['4', 'silent', 'Sans séance · 02/12'],
      ['5', 'silent', 'Sans séance · 20/12'],
      ['6', 'silent', 'Non publié · 23 j'],
      ['7', 'reopening', 'Reprise le 02/01'],
      ['8', 'waiting', 'Attend la synchro'],
      ['EMS0963', 'blocked', 'Bloque TicketingCiné'],
      ['10', 'chain', 'Toujours actif'],
    ],
  )
  const [first] = rows
  assert.equal(first?.id, 'scare-1854')
  assert.equal(first?.name, 'Café des Images')
  assert.equal(first?.site, 'cafedesimages.example')
})

test('counts each connector, without its chains and before any filter', () => {
  assert.deepEqual(
    adminSyncSourceConnectors(rows, response.connectors).map((item) => [
      item.provider,
      item.enabled,
      item.total,
      item.added,
      item.silent,
      item.failures.length,
    ]),
    [
      ['ticketingcine', 1, 1, 0, 0, 1],
      ['scare', 6, 8, 1, 3, 0],
    ],
  )
})

test('searches name, city, key and CNC number without accents, chains included', () => {
  const search = (text: string, provider: Provider | null = null) =>
    keys(filterAdminSyncSourceRows(rows, provider, text))
  assert.deepEqual(search('cafe des'), ['1854'])
  assert.deepEqual(search("l'ecran"), ['5'])
  assert.deepEqual(search('herouville images'), ['1854'])
  assert.deepEqual(search('ems0963'), ['EMS0963'])
  assert.deepEqual(search('195741'), ['1854'])
  assert.deepEqual(search('halles paris'), ['10'])
  assert.deepEqual(search('halles paris', 'scare'), [])
  assert.equal(search('').includes('10'), false)
  assert.equal(search('', 'scare').length, 8)
})

test('each tab keeps one state', () => {
  const tab = (name: Parameters<typeof matchesAdminSyncSourceTab>[1]) =>
    keys(rows.filter((row) => matchesAdminSyncSourceTab(row, name)))
  assert.equal(tab('all').length, rows.length)
  assert.deepEqual(tab('failed'), ['EMS0963'])
  assert.deepEqual(tab('new'), ['1000035'])
  assert.deepEqual(tab('silent'), ['4', '5', '6'])
  assert.deepEqual(tab('disabled'), ['3'])
})

test('lists what needs attention first and separates each group', () => {
  const sorted = sortAdminSyncSourceRows(rows)
  assert.deepEqual(keys(sorted), [
    'EMS0963',
    '1000035',
    '5',
    '4',
    '6',
    '1854',
    '3',
    '8',
    '7',
    '10',
  ])
  assert.deepEqual(
    [...adminSyncSourceSeparators(sorted)],
    ['ticketingcine-EMS0963', 'scare-1000035', 'scare-6'],
  )
})

test('groups the published cinemas of a city, chains included', () => {
  assert.deepEqual(keys(publishedCinemasByCity(rows).get('paris') ?? []), [
    '5',
    '4',
    '7',
    '10',
  ])
})

test('writes dates in Paris, with the year when it is far away', () => {
  assert.equal(parisDate('2026-12-24T23:30:00Z'), '2026-12-25')
  assert.equal(shortSourceDate('2026-12-24', '2026-12-24'), '24/12')
  assert.equal(shortSourceDate('2028-02-01', '2026-12-24'), '01/02/28')
  assert.equal(shortSourceDate(null), '—')
})
