import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import {
  createPublicAnalytics,
  locationEventData,
  publicAnalyticsPage,
  publicAnalyticsReferrer,
  catalogEventData,
  DATE_TRACKER_KEY,
  dateEventData,
  RESERVATION_TRACKER_KEY,
  reservationEventData,
  sanitizeEventData,
  sanitizeLocationEventData,
  searchEventData,
  type LocationEventData,
  type PublicEvent,
  type PublicPageview,
  type ReservationEventData,
  type SlotSearch,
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
  for (const [path, title] of [
    ['/ville/lille', 'Séances par ville'],
    ['/ville/lille/cinemas', 'Cinémas par ville'],
    ['/articles', 'Articles'],
    ['/articles/imax', 'Article IMAX'],
    ['/agents', 'Agents IA'],
  ])
    assert.deepEqual(publicAnalyticsPage(path), { path, title })
  for (const path of [
    '/ville/Lille',
    '/ville/lille/',
    '/ville/lille/films',
    '/articles/autre',
    '/agents/x',
  ])
    assert.equal(publicAnalyticsPage(path), null)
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

const NOW = new Date('2026-12-09T10:00:00Z') // 11h00 in Paris

test('booking openings map to an enseigne, a link kind and a delay bucket only', () => {
  const opening = (startTime: string | null, kind = 'booking' as const) =>
    reservationEventData({ provider: 'ugc', kind, startTime }, NOW)
  for (const [startTime, delai] of [
    ['2026-12-09T09:45:00Z', '<1h'], // started a quarter of an hour ago
    ['2026-12-09T10:59:00Z', '<1h'],
    ['2026-12-09T11:00:00Z', '1-3h'],
    ['2026-12-09T12:59:00Z', '1-3h'],
    ['2026-12-09T13:00:00Z', 'aujourdhui'],
    ['2026-12-09T22:59:00Z', 'aujourdhui'], // 23h59 in Paris
    ['2026-12-09T23:00:00Z', 'demain'], // midnight in Paris
    ['2026-12-10T22:59:00Z', 'demain'],
    ['2026-12-10T23:00:00Z', '2-6j'],
    ['2026-12-15T22:59:00Z', '2-6j'],
    ['2026-12-15T23:00:00Z', '7j+'],
  ] as const)
    assert.deepEqual(opening(startTime), {
      enseigne: 'ugc',
      lien: 'reservation',
      delai,
    })
  for (const startTime of [null, '', 'demain'])
    assert.deepEqual(opening(startTime), {
      enseigne: 'ugc',
      lien: 'reservation',
    })
  assert.equal(
    reservationEventData(
      { provider: 'megarama', kind: 'website', startTime: null },
      NOW,
    ).lien,
    'site',
  )
})

const RESERVATION: ReservationEventData = {
  enseigne: 'pathe',
  lien: 'reservation',
  page: 'film',
  delai: 'demain',
}

test('reservation event data admits only exact allowlisted categories', () => {
  assert.deepEqual(
    sanitizeEventData('reservation', { ...RESERVATION }),
    RESERVATION,
  )
  const { delai: _delai, ...withoutDelay } = RESERVATION
  assert.deepEqual(sanitizeEventData('reservation', withoutDelay), withoutDelay)
  for (const enseigne of ['ticketingcine', 'scare', 'webedia', 'cotecine'])
    assert.deepEqual(
      sanitizeEventData('reservation', { ...RESERVATION, enseigne }),
      { ...RESERVATION, enseigne },
    )
  for (const value of [
    { ...RESERVATION, enseigne: 'independants' },
    { ...RESERVATION, lien: 'booking' },
    { ...RESERVATION, page: 'compte' },
    { ...RESERVATION, delai: '3h' },
    { ...RESERVATION, seance: 'showtime-1' },
    { ...RESERVATION, delai: undefined },
    { enseigne: 'pathe', lien: 'reservation' },
  ])
    assert.equal(sanitizeEventData('reservation', value), null)
  // Event names never share their schemas.
  assert.equal(sanitizeEventData('localisation', RESERVATION), null)
  assert.equal(sanitizeEventData('reservation', OK_EVENT), null)
})

test('reservation events are bound to the settled public page and never sent elsewhere', () => {
  const owner = createPublicAnalytics(BASE, 'https://example.org')
  const events: (PublicPageview | PublicEvent | null)[] = []
  const track = (payload: PublicEvent) => {
    events.push(owner.beforeSend('event', { ...payload }))
  }
  const { page: _page, ...opening } = RESERVATION

  // Before the first settle nothing is known about the page: dropped.
  owner.queuePageEvent({ name: 'reservation', data: opening })
  owner.settle('/film/un-film', true)
  owner.flushEvents(track)
  assert.equal(events.length, 0)

  // Sent with the page path and title, no referrer, and the page category.
  owner.queuePageEvent({ name: 'reservation', data: opening })
  owner.flushEvents(track)
  owner.flushEvents(track)
  assert.deepEqual(events, [
    {
      ...BASE,
      url: '/film/un-film',
      title: 'Film',
      referrer: '',
      name: 'reservation',
      data: RESERVATION,
    },
  ])

  for (const [path, page] of [
    ['/', 'accueil'],
    ['/cinema/un-cinema', 'cinema'],
    ['/ville/lille', 'ville'],
    ['/recherche', 'recherche'],
    ['/planning', 'planning'],
    ['/films', 'autre'],
  ] as const) {
    owner.settle(path, true)
    owner.queuePageEvent({ name: 'reservation', data: opening })
    owner.flushEvents(track)
    const event = events.at(-1)
    assert.ok(event && 'name' in event && event.name === 'reservation')
    assert.equal(event.url, path)
    assert.equal(event.data.page, page)
  }
  assert.equal(events.length, 7)

  // A pending navigation or a private page drops the opening.
  owner.pause()
  owner.queuePageEvent({ name: 'reservation', data: opening })
  owner.settle('/film/un-film', true)
  owner.flushEvents(track)
  owner.settle('/compte/planning', true)
  owner.queuePageEvent({ name: 'reservation', data: opening })
  owner.settle('/film/un-film', true)
  owner.flushEvents(track)
  assert.equal(events.length, 7)

  // Queued before the tracker loads, then dropped by a private page.
  owner.queuePageEvent({ name: 'reservation', data: opening })
  owner.settle('/compte', true)
  owner.settle('/film/un-film', true)
  owner.flushEvents(track)
  assert.equal(events.length, 7)

  // Invalid data never enters the queue.
  // SAFETY: deliberately invalid runtime input for the sanitizing gate.
  owner.queuePageEvent({
    name: 'reservation',
    data: { ...opening, enseigne: 'x' },
  } as never)
  owner.flushEvents(track)
  assert.equal(events.length, 7)
})

test('before-send rejects altered reservation events', () => {
  const owner = createPublicAnalytics(BASE, '')
  owner.settle('/film/un-film', true)
  const { page: _page, ...opening } = RESERVATION
  const altered: ((payload: PublicEvent) => TrackerPayload)[] = [
    (payload) => ({ ...payload, data: { ...payload.data, seance: 'x' } }),
    (payload) => ({ ...payload, data: { ...payload.data, page: 'cinema' } }),
    (payload) => ({ ...payload, name: 'localisation' }),
    (payload) => ({ ...payload, url: '/film/autre-film' }),
    (payload) => ({ ...payload, referrer: 'https://example.org' }),
  ]
  const results: (PublicPageview | PublicEvent | null)[] = []
  for (const alter of altered) {
    owner.queuePageEvent({ name: 'reservation', data: opening })
    owner.flushEvents((payload) => {
      results.push(owner.beforeSend('event', alter(payload)))
    })
  }
  assert.deepEqual(results, Array(altered.length).fill(null))
})

test('booking links inject the reservation tracker under the shared key', async () => {
  const source = await readFile(
    new URL('../app/components/BookingLink.vue', import.meta.url),
    'utf8',
  )
  assert.ok(source.includes(`'${RESERVATION_TRACKER_KEY}'`))
})

test('date choices map to a day offset and a means, never the date', () => {
  const today = '2026-12-09'
  for (const [date, ecart] of [
    ['2026-12-09', 'J'],
    ['2026-12-10', 'J+1'],
    ['2026-12-11', 'J+2'],
    ['2026-12-12', 'J+3-6'],
    ['2026-12-15', 'J+3-6'],
    ['2026-12-16', 'J+7-13'],
    ['2026-12-22', 'J+7-13'],
    ['2026-12-23', 'J+14+'],
    ['2027-01-05', 'J+14+'],
  ] as const)
    assert.deepEqual(dateEventData({ date, today, moyen: 'onglet' }), {
      ecart,
      moyen: 'onglet',
    })
  for (const date of ['2026-12-08', '2026-12-32', 'demain', ''])
    assert.equal(dateEventData({ date, today, moyen: 'calendrier' }), null)
})

const SEARCH: SlotSearch = {
  results: 12,
  broad: false,
  theaterCount: 3,
  nearby: false,
  date: '2026-12-10',
  today: '2026-12-09',
  startAfter: '19:00',
  finishBefore: '23:00',
  language: 'ALL',
  format: 'ALL',
  includeAds: true,
  allowOverlap: false,
  submitted: true,
}

test('slot searches map to categories only', () => {
  assert.deepEqual(searchEventData(SEARCH), {
    resultats: '6-20',
    cinemas: '2-5',
    autour: 'non',
    ecart: 'J+1',
    debut: 'soir',
    amplitude: '4-8h',
    langue: 'toutes',
    format: 'tous',
    pubs: 'incluses',
    chevauchement: 'non',
    declencheur: 'formulaire',
  })
  for (const [results, resultats] of [
    [null, 'erreur'],
    [0, '0'],
    [5, '1-5'],
    [20, '6-20'],
    [21, '21-50'],
    [51, '>50'],
  ] as const)
    assert.equal(searchEventData({ ...SEARCH, results })?.resultats, resultats)
  for (const [broad, theaterCount, cinemas] of [
    [true, 0, 'tous'],
    [false, 1, '1'],
    [false, 6, '6-20'],
    [false, 21, '>20'],
  ] as const)
    assert.equal(
      searchEventData({ ...SEARCH, broad, theaterCount })?.cinemas,
      cinemas,
    )
  // Service times run past midnight.
  for (const [startAfter, finishBefore, debut, amplitude] of [
    ['08:00', '09:45', 'matin', '<2h'],
    ['12:00', '15:00', 'apres-midi', '2-4h'],
    ['22:00', '02:00', 'nuit', '4-8h'],
    ['00:30', '02:00', 'nuit', '<2h'],
    ['10:00', '23:00', 'matin', '>8h'],
  ] as const) {
    const data = searchEventData({ ...SEARCH, startAfter, finishBefore })
    assert.equal(data?.debut, debut)
    assert.equal(data?.amplitude, amplitude)
  }
  const options = searchEventData({
    ...SEARCH,
    nearby: true,
    language: 'VOSTFR',
    format: 'IMAX',
    includeAds: false,
    allowOverlap: true,
    submitted: false,
  })
  assert.equal(options?.autour, 'oui')
  assert.equal(options?.langue, 'VOSTFR')
  assert.equal(options?.format, 'IMAX')
  assert.equal(options?.pubs, 'exclues')
  assert.equal(options?.chevauchement, 'oui')
  assert.equal(options?.declencheur, 'lien')
  for (const invalid of [
    { date: '2026-12-08' },
    { startAfter: '7h' },
    { finishBefore: '' },
    { theaterCount: 0 },
  ])
    assert.equal(searchEventData({ ...SEARCH, ...invalid }), null)
  const data = searchEventData(SEARCH)
  assert.ok(data)
  assert.deepEqual(sanitizeEventData('recherche', { ...data }), data)
})

test('catalog changes report filter usage, never the text, genres or directors', () => {
  const base = {
    total: 3,
    search: '',
    filters: { genres: [] },
    sort: 'showtimes_desc',
  } as const
  assert.deepEqual(catalogEventData(base), {
    texte: 'non',
    genres: '0',
    realisateurs: '0',
    duree: 'toutes',
    periode: 'aucune',
    cinemas: 'mes_cinemas',
    tri: 'showtimes_desc',
    resultats: '1-5',
  })
  const used = catalogEventData({
    total: null,
    search: ' dune ',
    filters: {
      genres: ['action', 'drame'],
      directors: ['42'],
      allTheaters: true,
      duration: 'long',
      date: '2026-12-12',
      dateTo: '2026-12-14',
    },
    sort: 'title_asc',
  })
  assert.deepEqual(used, {
    texte: 'oui',
    genres: '2+',
    realisateurs: '1+',
    duree: 'longue',
    periode: 'plage',
    cinemas: 'tous',
    tri: 'title_asc',
    resultats: 'erreur',
  })
  assert.doesNotMatch(JSON.stringify(used), /dune|action|drame|42|2026/)
  for (const [date, periode] of [
    ['today', 'aujourdhui'],
    ['tomorrow', 'demain'],
    ['weekend', 'weekend'],
    ['2026-12-12', 'date'],
  ] as const)
    assert.equal(
      catalogEventData({ ...base, filters: { genres: ['a'], date } }).periode,
      periode,
    )
  for (const [total, resultats] of [
    [0, '0'],
    [6, '6-20'],
    [21, '>20'],
  ] as const)
    assert.equal(catalogEventData({ ...base, total }).resultats, resultats)
  assert.equal(
    sanitizeEventData('filtres_films', { ...catalogEventData(base) })?.tri,
    'showtimes_desc',
  )
})

test('page-bound events carry the page category only when their schema has one', () => {
  const owner = createPublicAnalytics(BASE, '')
  const events: (PublicPageview | PublicEvent | null)[] = []
  const track = (payload: PublicEvent) => {
    events.push(owner.beforeSend('event', { ...payload }))
  }
  owner.settle('/cinema/un-cinema', true)
  owner.queuePageEvent({
    name: 'date_seances',
    data: { ecart: 'J+1', moyen: 'calendrier' },
  })
  owner.settle('/recherche', true)
  const search = searchEventData(SEARCH)
  assert.ok(search)
  owner.queuePageEvent({ name: 'recherche', data: search })
  owner.settle('/films', true)
  owner.queuePageEvent({
    name: 'filtres_films',
    data: catalogEventData({
      total: 0,
      search: '',
      filters: { genres: [] },
      sort: 'title_asc',
    }),
  })
  owner.flushEvents(track)
  assert.deepEqual(
    events.map((event) =>
      event && 'name' in event ? [event.name, event.url, event.data] : null,
    ),
    [
      [
        'date_seances',
        '/cinema/un-cinema',
        { ecart: 'J+1', moyen: 'calendrier', page: 'cinema' },
      ],
      ['recherche', '/recherche', search],
      [
        'filtres_films',
        '/films',
        {
          texte: 'non',
          genres: '0',
          realisateurs: '0',
          duree: 'toutes',
          periode: 'aucune',
          cinemas: 'mes_cinemas',
          tri: 'title_asc',
          resultats: '0',
        },
      ],
    ],
  )
  // A page category cannot be smuggled into an event without one.
  // SAFETY: deliberately invalid runtime input for the sanitizing gate.
  owner.queuePageEvent({
    name: 'recherche',
    data: { ...search, page: 'film' },
  } as never)
  // Nor a date bar choice sent from a private page.
  owner.settle('/compte/planning', true)
  owner.queuePageEvent({
    name: 'date_seances',
    data: { ecart: 'J', moyen: 'onglet' },
  })
  owner.settle('/films', true)
  owner.flushEvents(track)
  assert.equal(events.length, 3)
})

test('date bars inject the date tracker under the shared key', async () => {
  const source = await readFile(
    new URL('../app/components/ShowtimeDateBar.vue', import.meta.url),
    'utf8',
  )
  assert.ok(source.includes(`'${DATE_TRACKER_KEY}'`))
})
