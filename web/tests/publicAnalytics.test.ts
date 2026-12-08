import assert from 'node:assert/strict'
import test from 'node:test'
import {
  createPublicAnalytics,
  locationEventData,
  publicAnalyticsPage,
  publicAnalyticsReferrer,
  sanitizeLocationEventData,
  type LocationEventData,
  type PublicEvent,
  type PublicPageview,
  type TrackerPayload,
} from '../app/utils/publicAnalytics.ts'

test('public analytics routes fail closed and referrers discard sensitive fields', () => {
  for (const path of [
    '/connexion',
    '/Compte',
    '/%63ompte',
    '/admin',
    '/api',
    '/unknown',
    '/film/a%2fb',
    '/films?email=x',
    '/films#token=x',
  ])
    assert.equal(publicAnalyticsPage(path), null)
  assert.equal(publicAnalyticsPage('/films', false), null)
  assert.equal(publicAnalyticsPage('/film/un-film')?.title, 'Film')
  assert.equal(
    publicAnalyticsReferrer(
      'https://user:pass@example.org/private?token=x#x',
      'https://local.test',
    ),
    'https://example.org',
  )
  assert.equal(
    publicAnalyticsReferrer('https://local.test/compte', 'https://local.test'),
    '',
  )
})

test('manual pageviews are one-use, sanitized, route-bound and not replayed after delay', () => {
  const owner = createPublicAnalytics(
    { website: 'test', hostname: 'local.test', language: 'fr', screen: '1x1' },
    '',
  )
  const sent: (PublicPageview | null)[] = []
  const track = (payload: PublicPageview) => {
    sent.push(owner.beforeSend('event', { ...payload }))
  }
  owner.settle('/films', true)
  owner.send(track)
  owner.send(track)
  owner.pause()
  owner.settle('/films', true) // canceled navigation
  owner.send(track)
  assert.equal(sent.length, 1)
  assert.equal(owner.beforeSend('event', { url: '/films' }), null)
  owner.pause()
  owner.settle('/compte', true)
  owner.send(track)
  owner.settle('/films', true)
  owner.send(track)
  assert.equal(sent.length, 2)
  assert.equal(sent[1]?.referrer, '')
  owner.settle('/recherche', true)
  owner.pause()
  owner.settle('/verification', true)
  owner.send(track)
  assert.equal(sent.length, 2)
  owner.settle('/planning', true)
  owner.send((payload) => {
    assert.equal(
      owner.beforeSend('identify', { ...payload, id: 'secret' }),
      null,
    )
  })
})

const BASE = {
  website: 'test',
  hostname: 'local.test',
  language: 'fr',
  screen: '1x1',
} as const

const OK_EVENT: LocationEventData = {
  resultat: 'ok',
  etape: 'approx',
  duree: '<2s',
  source: 'page',
  precision: '<100m',
}

test('location outcomes map to fixed categories without coordinates', () => {
  assert.deepEqual(
    locationEventData(
      { result: 'ok', stage: 'coarse', durationMs: 1999, accuracyMeters: 99 },
      'page',
    ),
    OK_EVENT,
  )
  for (const [durationMs, duree] of [
    [2000, '2-6s'],
    [5999, '2-6s'],
    [6000, '6-15s'],
    [15000, '15-30s'],
    [30000, '>30s'],
  ] as const)
    assert.equal(
      locationEventData(
        { result: 'timeout', stage: 'precise', durationMs, accuracyMeters: 5 },
        'selecteur',
      ).duree,
      duree,
    )
  for (const [accuracyMeters, precision] of [
    [100, '100m-1km'],
    [1000, '1-10km'],
    [10000, '>10km'],
  ] as const)
    assert.equal(
      locationEventData(
        { result: 'ok', stage: 'precise', durationMs: 0, accuracyMeters },
        'page',
      ).precision,
      precision,
    )
  assert.deepEqual(
    locationEventData(
      { result: 'ok', stage: 'precise', durationMs: 0, accuracyMeters: null },
      'page',
    ),
    { resultat: 'ok', etape: 'precise', duree: '<2s', source: 'page' },
  )
  for (const [result, resultat] of [
    ['denied', 'refus'],
    ['timeout', 'delai'],
    ['unavailable', 'indisponible'],
    ['unsupported', 'non_supporte'],
    ['abandoned', 'abandon'],
  ] as const)
    assert.deepEqual(
      locationEventData(
        { result, stage: 'coarse', durationMs: 0, accuracyMeters: 20 },
        'selecteur',
      ),
      { resultat, etape: 'approx', duree: '<2s', source: 'selecteur' },
    )
})

test('location event data admits only exact allowlisted categories', () => {
  assert.deepEqual(sanitizeLocationEventData({ ...OK_EVENT }), OK_EVENT)
  for (const source of ['film', 'planning', 'recherche'])
    assert.deepEqual(sanitizeLocationEventData({ ...OK_EVENT, source }), {
      ...OK_EVENT,
      source,
    })
  const { precision: _precision, ...withoutPrecision } = OK_EVENT
  assert.deepEqual(
    sanitizeLocationEventData(withoutPrecision),
    withoutPrecision,
  )
  const withLatitude = { ...OK_EVENT, latitude: '50' }
  for (const value of [
    null,
    undefined,
    withLatitude,
    { ...OK_EVENT, precision: '12m' },
    { ...OK_EVENT, duree: '3s' },
    { ...OK_EVENT, source: 'compte' },
    { ...withoutPrecision, resultat: 'delai', precision: '<100m' },
    { resultat: 'ok', etape: 'approx', duree: '<2s' },
    Object.assign(Object.create({ source: 'page' }), {
      resultat: 'ok',
      etape: 'approx',
      duree: '<2s',
    }),
  ])
    assert.equal(sanitizeLocationEventData(value), null)
})

test('location events wait for an eligible page, are one-use and never reach private pages', () => {
  const owner = createPublicAnalytics(BASE, '')
  const events: (PublicPageview | PublicEvent | null)[] = []
  const track = (payload: PublicEvent) => {
    events.push(owner.beforeSend('event', { ...payload }))
  }
  const expected: PublicEvent = {
    ...BASE,
    url: '/cinemas',
    title: 'Cinémas',
    referrer: '',
    name: 'localisation',
    data: OK_EVENT,
  }

  // Before the first settle (initial load) the event waits.
  owner.queueLocationEvent(OK_EVENT)
  owner.flushEvents(track)
  assert.equal(events.length, 0)
  owner.settle('/cinemas', true)
  owner.flushEvents(track)
  owner.flushEvents(track)
  assert.deepEqual(events, [expected])
  assert.equal(owner.beforeSend('event', { ...expected }), null)

  // A pending navigation keeps the event for the next eligible page.
  owner.pause()
  // Precision is admitted only with a position, so this one is rejected.
  owner.queueLocationEvent({ ...OK_EVENT, resultat: 'abandon' })
  owner.queueLocationEvent({
    resultat: 'abandon',
    etape: 'precise',
    duree: '6-15s',
    source: 'page',
  })
  owner.flushEvents(track)
  assert.equal(events.length, 1)
  owner.settle('/films', true)
  owner.flushEvents(track)
  assert.equal(events.length, 2)
  assert.deepEqual(events[1], {
    ...expected,
    data: {
      resultat: 'abandon',
      etape: 'precise',
      duree: '6-15s',
      source: 'page',
    },
  })

  // Settling on a private page drops pending events.
  owner.pause()
  owner.queueLocationEvent(OK_EVENT)
  owner.settle('/compte', true)
  owner.settle('/cinemas', true)
  owner.flushEvents(track)
  assert.equal(events.length, 2)

  // The queue is bounded.
  owner.pause()
  for (let index = 0; index < 8; index++) owner.queueLocationEvent(OK_EVENT)
  owner.settle('/cinemas', true)
  owner.flushEvents(track)
  assert.equal(events.length, 7)
})

test('before-send rejects altered location events and identities', () => {
  const owner = createPublicAnalytics(BASE, '')
  owner.settle('/cinemas', true)
  const altered: ((payload: PublicEvent) => TrackerPayload)[] = [
    (payload) => {
      const data = { ...payload.data, latitude: '50' }
      return { ...payload, data }
    },
    (payload) => ({ ...payload, data: { ...payload.data, duree: '>30s' } }),
    (payload) => ({ ...payload, name: 'autre' }),
    (payload) => ({ ...payload, url: '/compte' }),
    (payload) => ({ ...payload, id: 'secret' }),
    (payload) => {
      const { data: _data, ...rest } = payload
      return rest
    },
  ]
  const results: (PublicPageview | PublicEvent | null)[] = []
  for (const alter of altered) {
    owner.queueLocationEvent(OK_EVENT)
    owner.flushEvents((payload) => {
      results.push(owner.beforeSend('event', alter(payload)))
    })
  }
  owner.queueLocationEvent(OK_EVENT)
  owner.flushEvents((payload) => {
    results.push(owner.beforeSend('identify', { ...payload }))
  })
  assert.deepEqual(results, Array(altered.length + 1).fill(null))

  // The approved copy is detached from the tracker's object.
  const approved: (PublicPageview | PublicEvent | null)[] = []
  owner.queueLocationEvent(OK_EVENT)
  owner.flushEvents((payload) => {
    approved.push(owner.beforeSend('event', { ...payload }))
    payload.data.resultat = 'refus'
  })
  const copy = approved[0]
  assert.ok(copy && 'name' in copy)
  assert.equal(copy.data.resultat, 'ok')
})
