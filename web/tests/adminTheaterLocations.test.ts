import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import type {
  AdminTheaterLocationCandidate,
  AdminTheaterPosition,
} from '../app/types/api.ts'
import { cinemaProviderLabels } from '../app/utils/adminCinemaFilters.ts'
import {
  boundsOf,
  locationFeatures,
} from '../app/utils/adminTheaterLocationMap.ts'
import { readLocationInput } from '../app/utils/adminTheaterLocationPoint.ts'
import {
  batchAction,
  candidateDetail,
  candidateTitle,
  chosenPoint,
  filterLocations,
  followingId,
  formatMove,
  formatPoint,
  geocodingScope,
  isLongMove,
  isTrustedInBatch,
  locationTag,
  proposedChoice,
  storedCandidates,
  summarizeRun,
  type AdminLocationFilters,
} from '../app/utils/adminTheaterLocations.ts'
import {
  readLocationShortcut,
  type LocationShortcutKey,
} from '../app/utils/adminTheaterLocationShortcuts.ts'
import { createSnapshotQueue } from '../app/utils/adminTheaterLocationSnapshots.ts'

const source = (path: string) =>
  readFile(new URL(`../app/${path}`, import.meta.url), 'utf8')

function cinema(
  id: string,
  change: Partial<AdminTheaterPosition> = {},
): AdminTheaterPosition {
  return {
    provider: 'ugc',
    provider_theater_id: id,
    theater_id: `ugc-${id}`,
    slug: `ugc-${id}`,
    name: `Cinéma ${id}`,
    address: '1 rue de Béthune',
    postal_code: '59000',
    city: 'Lille',
    status: 'matched',
    updated_at: '2026-12-01T00:00:00Z',
    suggestion: null,
    can_accept_suggestion: false,
    upcoming_showtimes: 10,
    published: true,
    latitude: 50.63,
    longitude: 3.06,
    label: '1 Rue de Béthune 59000 Lille',
    score: 0.97,
    ...change,
  }
}

function missing(
  id: string,
  change: Partial<AdminTheaterPosition> = {},
): AdminTheaterPosition {
  const { latitude, longitude, label, score, ...rest } = cinema(id)
  void [latitude, longitude, label, score]
  return {
    ...rest,
    status: 'none',
    updated_at: null,
    published: false,
    issue: 'new',
    ...change,
  }
}

function ambiguous(id: string, sameCity: boolean): AdminTheaterPosition {
  return missing(id, {
    status: 'ambiguous',
    updated_at: '2026-12-01T00:00:00Z',
    issue: 'ambiguous',
    can_accept_suggestion: true,
    suggestion: {
      label: 'Rue de Béthune 59000 Lille',
      score: 0.684,
      latitude: 50.6,
      longitude: 3.1,
      postal_code: '59000',
      city: 'Lille',
      type: 'street',
      same_city: sameCity,
    },
  })
}

const candidate = (
  change: Partial<AdminTheaterLocationCandidate> = {},
): AdminTheaterLocationCandidate => ({
  label: '2 Rue Neuve 59000 Lille',
  score: 0.9,
  latitude: 50.64,
  longitude: 3.07,
  postal_code: '59000',
  city: 'Lille',
  type: 'housenumber',
  same_city: true,
  ...change,
})

const ids = (rows: readonly AdminTheaterPosition[]) =>
  rows.map((row) => row.provider_theater_id)

test('reads coordinates with a dot or a comma', () => {
  for (const text of [
    '44.6419, -1.1118',
    ' 44.6419 -1.1118 ',
    '44,6419, -1,1118',
    '44,6419;-1,1118',
    '44.6419,-1.1118',
    '(44.6419, -1.1118)',
    '44.6419°, -1.1118°',
  ])
    assert.deepEqual(
      readLocationInput(text),
      { kind: 'point', point: { latitude: 44.6419, longitude: -1.1118 } },
      text,
    )
  assert.deepEqual(readLocationInput('-90,0 180,0'), {
    kind: 'point',
    point: { latitude: -90, longitude: 180 },
  })
  assert.deepEqual(readLocationInput('90.0001 0.5'), {
    kind: 'error',
    message: 'La latitude doit être comprise entre -90 et 90.',
  })
  assert.deepEqual(readLocationInput('0.5 -180.0001'), {
    kind: 'error',
    message: 'La longitude doit être comprise entre -180 et 180.',
  })
})

test('reads the point of map links, the pin before the view', () => {
  const point = { latitude: 44.6419, longitude: -1.1118 }
  for (const link of [
    'https://www.google.com/maps/place/Cin%C3%A9ma/@44.7,-1.2,17z/data=!3m1!4b1!4m6!3m5!1s0x0:0x1!8m2!3d44.6419!4d-1.1118!16s',
    'https://www.google.fr/maps/@44.6419,-1.1118,17z',
    'https://www.google.com/maps?q=44.6419,-1.1118',
    'https://www.google.com/maps/search/?api=1&query=44.6419%2C-1.1118',
    'https://www.google.com/maps/search/44.6419,+-1.1118?entry=tts',
    'https://www.google.com/maps/place/44.6419%2C-1.1118',
    'https://www.openstreetmap.org/?mlat=44.6419&mlon=-1.1118#map=17/44.7/-1.2',
    'https://www.openstreetmap.org/#map=17/44.6419/-1.1118',
    'https://maps.apple.com/?ll=44.6419,-1.1118',
    'www.google.com/maps/@44.6419,-1.1118,17z',
  ])
    assert.deepEqual(readLocationInput(link), { kind: 'point', point }, link)
  for (const [link, message] of [
    ['https://maps.app.goo.gl/abc', /Lien court/],
    ['https://goo.gl/maps/abc', /Lien court/],
    ['https://www.google.com/maps/place/Lille', /Aucune coordonnée/],
    ['https://example.com/100%', /Aucune coordonnée/],
    ['https://www.google.com/maps?q=144.5,-1.1', /latitude/],
  ] as const) {
    const read = readLocationInput(link)
    assert.equal(read.kind, 'error', link)
    if (read.kind === 'error') assert.match(read.message, message)
  }
})

test('searches everything else as an address', () => {
  assert.deepEqual(readLocationInput('  '), { kind: 'empty' })
  for (const text of ['12 rue Neuve, Lorient', '59000 Lille', '12 15'])
    assert.deepEqual(readLocationInput(text), { kind: 'address', text })
  assert.deepEqual(readLocationInput('12   rue\tNeuve'), {
    kind: 'address',
    text: '12 rue Neuve',
  })
  for (const text of ['ab', '(rue)'])
    assert.equal(readLocationInput(text).kind, 'error', text)
})

test('lists what is to do, to check or everything, the busiest first', () => {
  const items = [
    cinema('1', { upcoming_showtimes: 5, status: 'manual' }),
    missing('2', { upcoming_showtimes: 2 }),
    missing('3', { upcoming_showtimes: 9, issue: 'address_changed' }),
    cinema('4', { upcoming_showtimes: 90, check: { reason: 'low_score' } }),
    cinema('5', {
      upcoming_showtimes: 1,
      check: { reason: 'near_theater' },
      city: 'Évreux',
      provider: 'pathe',
    }),
  ]
  const base = { view: 'all', search: '', provider: '', reason: '' } as const
  const list = (change: Partial<AdminLocationFilters>, kept?: string) =>
    ids(filterLocations(items, { ...base, ...change }, kept))
  assert.deepEqual(list({}), ['4', '3', '1', '2', '5'])
  assert.deepEqual(list({ view: 'todo' }), ['3', '2'])
  // A precise doubt comes before a low score, however busy the cinema is.
  assert.deepEqual(list({ view: 'check' }), ['5', '4'])
  assert.deepEqual(list({ view: 'todo', reason: 'new' }), ['2'])
  assert.deepEqual(list({ view: 'check', reason: 'low_score' }), ['4'])
  assert.deepEqual(list({ reason: 'manual' }), ['1'])
  assert.deepEqual(list({ reason: 'ign' }), ['4', '5'])
  assert.deepEqual(list({ reason: 'none' }), ['3', '2'])
  assert.deepEqual(list({ provider: 'pathe' }), ['5'])
  assert.deepEqual(list({ search: 'evreux bethune' }), ['5'])
  assert.deepEqual(list({ view: 'todo', search: 'xyz' }, 'ugc-1'), ['1'])
  assert.equal(followingId(items, 'ugc-2'), 'ugc-3')
  assert.equal(followingId(items, 'ugc-5'), 'ugc-4')
  assert.equal(followingId(items.slice(0, 1), 'ugc-1'), null)
})

test('names the reason or the origin of a position', () => {
  const near = cinema('1', {
    status: 'manual',
    city: 'Limoges',
    check: {
      reason: 'near_theater',
      distance_meters: 23,
      near_name: 'Limoges - Le Lido',
    },
  })
  assert.deepEqual(locationTag(near, 'check'), {
    text: '23 m : Le Lido',
    tone: 'alert',
  })
  assert.deepEqual(locationTag(near, 'all'), {
    text: 'Manuelle',
    tone: 'manual',
  })
  for (const [item, text] of [
    [missing('1'), 'Nouveau'],
    [missing('1', { issue: 'address_changed' }), 'Adresse changée'],
    [missing('1', { issue: 'not_found' }), 'Introuvable'],
    [ambiguous('1', true), 'Ambigu 68 %'],
    [ambiguous('1', false), 'Autre commune'],
    [cinema('1', { check: { reason: 'low_score' }, score: 0.72 }), 'IGN 72 %'],
    [cinema('1', { check: { reason: 'other_street' } }), 'Autre rue'],
  ] as const)
    assert.equal(locationTag(item, 'check').text, text)
})

test('settles in batch only what is stored, and trusts only what looks right', () => {
  assert.equal(batchAction(ambiguous('1', true)), 'accept')
  assert.equal(batchAction(missing('1')), null)
  assert.equal(batchAction(cinema('1')), null)
  const low = cinema('1', { check: { reason: 'low_score' } })
  const near = cinema('1', { check: { reason: 'near_theater' } })
  assert.equal(batchAction(low), 'verify')
  assert.equal(batchAction(near), 'verify')
  assert.deepEqual(
    [ambiguous('1', true), ambiguous('1', false), low, near].map(
      isTrustedInBatch,
    ),
    [true, false, true, false],
  )
  assert.deepEqual(
    geocodingScope([
      missing('1'),
      missing('2', { issue: 'address_changed' }),
      missing('3', { issue: 'not_found' }),
      ambiguous('4', true),
      cinema('5', { check: { reason: 'address_changed' } }),
    ]),
    { ambiguous: 1, unsearched: 2, total: 3 },
  )
})

test('proposes the best address of the same town, and leaves good positions alone', () => {
  const foreign = candidate({ same_city: false, city: 'Loos' })
  assert.deepEqual(proposedChoice(missing('1'), []), { kind: 'none' })
  assert.deepEqual(proposedChoice(missing('1'), [foreign]), { kind: 'none' })
  assert.deepEqual(proposedChoice(missing('1'), [foreign, candidate()]), {
    kind: 'candidate',
    index: 1,
  })
  assert.deepEqual(proposedChoice(cinema('1'), [candidate()]), {
    kind: 'current',
  })
  const doubtful = cinema('1', { check: { reason: 'near_theater' } })
  assert.deepEqual(proposedChoice(doubtful, [candidate()]), {
    kind: 'candidate',
    index: 0,
  })
  // A street, a low score or the same place are no reason to move it.
  for (const change of [
    { type: 'street' },
    { score: 0.7 },
    { latitude: 50.63001, longitude: 3.06 },
  ])
    assert.deepEqual(proposedChoice(doubtful, [candidate(change)]), {
      kind: 'current',
    })
  assert.deepEqual(
    chosenPoint(doubtful, [candidate()], { kind: 'candidate', index: 0 }),
    { latitude: 50.64, longitude: 3.07 },
  )
  assert.equal(storedCandidates(ambiguous('1', true))[0]?.score, 0.684)
  assert.deepEqual(storedCandidates(cinema('1')), [])
})

test('describes candidates, moves and runs', () => {
  assert.equal(candidateTitle(candidate()), '2 Rue Neuve')
  assert.equal(candidateDetail(candidate()), 'Numéro · 90 %')
  assert.equal(
    candidateTitle(
      candidate({
        label: 'Rue Neuve 59120 Loos',
        city: 'Loos',
        postal_code: '59120',
        same_city: false,
      }),
    ),
    'Rue Neuve, Loos',
  )
  assert.equal(formatMove(0.0234), '23 m')
  assert.equal(formatMove(2.46), '2,5 km')
  assert.equal(
    formatPoint({ latitude: 44.6419, longitude: -1.1118 }),
    '44,641900, -1,111800',
  )
  const far = { latitude: 50.65, longitude: 3.06 }
  assert.equal(isLongMove(cinema('1'), far), true)
  assert.equal(
    isLongMove(cinema('1'), { latitude: 50.635, longitude: 3.06 }),
    false,
  )
  // Nothing public moves.
  assert.equal(isLongMove(cinema('1', { published: false }), far), false)
  assert.equal(
    summarizeRun({
      id: '1',
      state: 'succeeded',
      started_at: '',
      finished_at: '',
      error_code: null,
      summary: {
        selected: 24,
        skipped: 1490,
        matched: 14,
        ambiguous: 9,
        not_found: 1,
        failed: 0,
        written: 24,
      },
    }),
    '14 trouvés · 9 à trancher · 1 introuvable',
  )
})

test('keeps typing, buttons and the map free of shortcuts', () => {
  const key = (value: string, change: Partial<LocationShortcutKey> = {}) => ({
    key: value,
    code: '',
    ctrlKey: false,
    metaKey: false,
    altKey: false,
    ...change,
  })
  assert.equal(readLocationShortcut(key('ArrowDown'), 'other'), 'next')
  assert.equal(readLocationShortcut(key('ArrowDown'), 'control'), 'next')
  assert.equal(readLocationShortcut(key('ArrowDown'), 'map'), null)
  assert.equal(readLocationShortcut(key('ArrowDown'), 'field'), null)
  assert.equal(readLocationShortcut(key('Enter'), 'control'), null)
  assert.equal(readLocationShortcut(key('Enter'), 'other'), 'open')
  // AZERTY: the 2 key types « é » without Shift.
  const second = key('é', { code: 'Digit2' })
  assert.equal(readLocationShortcut(second, 'other'), 'second')
  assert.equal(readLocationShortcut(second, 'field'), null)
  for (const focus of ['field', 'control', 'map', 'other'] as const) {
    assert.equal(
      readLocationShortcut(key('Enter', { ctrlKey: true }), focus),
      'save-next',
    )
    assert.equal(
      readLocationShortcut(key('s', { ctrlKey: true }), focus),
      'save',
    )
  }
  assert.equal(readLocationShortcut(key('f', { ctrlKey: true }), 'other'), null)
  assert.equal(readLocationShortcut(key('1', { altKey: true }), 'other'), null)
})

test('maps public positions, without the open cinema', () => {
  const items = [cinema('1'), cinema('2', { status: 'manual' }), missing('3')]
  const { features } = locationFeatures(items, 'ugc-1')
  assert.deepEqual(
    features.map((feature) => feature.properties),
    [{ id: 'ugc-2', name: 'Cinéma 2', manual: true }],
  )
  assert.deepEqual(features[0]?.geometry.coordinates, [3.06, 50.63])
  assert.equal(boundsOf([]), null)
  assert.deepEqual(
    boundsOf([
      { latitude: 1, longitude: 5 },
      { latitude: 3, longitude: 2 },
    ]),
    [
      [2, 1],
      [5, 3],
    ],
  )
})

test('draws the small maps one at a time and forgets the ones scrolled away', async () => {
  const drawn: number[] = []
  let release = () => {}
  const queue = createSnapshotQueue(async ({ latitude }) => {
    drawn.push(latitude)
    if (latitude === 1)
      await new Promise<void>((resolve) => {
        release = resolve
      })
    if (latitude === 2) throw new Error('lost context')
    return null
  })
  const results: string[] = []
  for (const latitude of [1, 2, 3, 4])
    queue.request(`ugc-${latitude}`, { latitude, longitude: 0 }, (image) =>
      results.push(`${latitude}:${image}`),
    )
  queue.cancel('ugc-3')
  assert.deepEqual(drawn, [1])
  release()
  await new Promise((resolve) => setTimeout(resolve, 5))
  assert.deepEqual(drawn, [1, 2, 4])
  assert.deepEqual(results, ['1:null', '2:null', '4:null'])
  queue.dispose()
})

test('keeps the page authenticated, literal and with every source name', async () => {
  const [page, toolbar, panel, header] = await Promise.all([
    source('pages/admin/theater-locations.vue'),
    source('components/admin/AdminLocationsToolbar.vue'),
    source('components/admin/AdminLocationPanel.vue'),
    source('components/admin/AdminLocationsHeader.vue'),
  ])
  assert.match(page, /definePageMeta\(\{ middleware: 'admin-auth' \}\)/)
  assert.match(toolbar, /cinemaProviderLabels/)
  assert.match(panel, /cinemaProviderLabels\[open\.provider\]/)
  assert.equal(cinemaProviderLabels.cineode, 'Cinéode')
  for (const text of [page, toolbar, panel, header])
    assert.doesNotMatch(text, /\bv-html\b/)
  // The seven counters of the last run.
  for (const counter of [
    'selected',
    'skipped',
    'matched',
    'ambiguous',
    'not_found',
    'failed',
    'written',
  ])
    assert.match(header, new RegExp(`summary\\.${counter}\\b`))
})

test('polls a running geocoding every two seconds and stops with the page', async () => {
  const [composable, api, page] = await Promise.all([
    source('composables/useAdminTheaterLocations.ts'),
    source('composables/useMesSeancesApi.ts'),
    source('pages/admin/theater-locations.vue'),
  ])
  assert.match(composable, /GEOCODING_POLL_DELAY = 2000/)
  assert.match(composable, /job\.value\?\.state !== 'running'\) return/)
  assert.match(
    composable,
    /function dispose\(\) \{[^}]*clearTimeout\(pollTimer\)/,
  )
  assert.match(page, /onBeforeUnmount\(\(\) => \{\s*dispose\(\)/)
  assert.match(api, /\/api\/v1\/admin\/theater-locations\/geocoding-runs/)
  for (const code of [
    'theater_geocoding_in_progress',
    'theater_geocoding_unavailable',
    'theater_geocoding_failed',
    'theater_candidates_failed',
  ])
    assert.match(api, new RegExp(`code === '${code}'`))
})
