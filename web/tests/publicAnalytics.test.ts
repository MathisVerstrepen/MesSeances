import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import {
  arrivalEventData,
  createPublicAnalytics,
  locationEventData,
  publicAnalyticsPage,
  publicAnalyticsReferrer,
  apiLoadResource,
  catalogEventData,
  DATE_TRACKER_KEY,
  dateEventData,
  detailsEventData,
  isAutomatedBrowser,
  LOAD_SLOW_MS,
  loadEventData,
  RESERVATION_TRACKER_KEY,
  reservationEventData,
  sanitizeEventData,
  sanitizeLocationEventData,
  searchEventData,
  selectionEventData,
  type LocationEventData,
  type PublicEvent,
  type PublicPageview,
  type ReservationEventData,
  type SlotSearch,
  type TrackerPayload,
} from '../app/utils/publicAnalytics.ts'

test('automated browsers are never measured', async () => {
  assert.equal(isAutomatedBrowser({ webdriver: true }), true)
  for (const webdriver of [false, undefined])
    assert.equal(isAutomatedBrowser({ webdriver }), false)
  // The plugin checks it before loading the tracker or providing trackers.
  const plugin = await readFile(
    new URL('../app/plugins/public-analytics.client.ts', import.meta.url),
    'utf8',
  )
  assert.match(
    plugin,
    /if \(!scriptUrl \|\| !website \|\| isAutomatedBrowser\(navigator\)\) return\n/u,
  )
  assert.ok(
    plugin.indexOf('isAutomatedBrowser(navigator)') <
      plugin.indexOf('window.__publicPageview ='),
  )
})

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
    ['/articles', 'Articles'],
    ['/articles/imax', 'Article IMAX'],
    ['/developpeurs', 'Développeurs'],
    ['/agents', 'Agents IA'],
    ['/contact', 'Contact'],
  ])
    assert.deepEqual(publicAnalyticsPage(path), { path, title })
  for (const path of [
    '/ville/Lille',
    '/ville/lille/',
    '/ville/lille/films',
    '/ville/lille/cinemas',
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
  for (const enseigne of [
    'ticketingcine',
    'scare',
    'webedia',
    'cotecine',
    'cinedigital',
    'notrebilletterie',
    'cinemasites',
    'arinasoft',
  ])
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
  special: 'ALL',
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
    speciales: 'non',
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
    special: 'film_team',
    submitted: false,
  })
  assert.equal(options?.autour, 'oui')
  assert.equal(options?.langue, 'VOSTFR')
  assert.equal(options?.format, 'IMAX')
  assert.equal(options?.pubs, 'exclues')
  assert.equal(options?.chevauchement, 'oui')
  assert.equal(options?.speciales, 'film_team')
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
    speciales: 'non',
    note: 'toutes',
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
      special: 'cine_club',
      wellRated: true,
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
    speciales: 'cine_club',
    note: '7.5',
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
          speciales: 'non',
          note: 'toutes',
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

test('cinema selection changes report how and how many, never which cinemas', () => {
  assert.deepEqual(
    selectionEventData({
      action: 'ajout',
      moyen: 'fenetre',
      contexte: 'autour',
      changed: 4,
      total: 4,
    }),
    {
      action: 'ajout',
      moyen: 'fenetre',
      contexte: 'autour',
      nombre: '2-5',
      total: '4-6',
    },
  )
  for (const [changed, nombre] of [
    [1, '1'],
    [5, '2-5'],
    [6, '>5'],
  ] as const)
    assert.equal(
      selectionEventData({
        action: 'ajout',
        moyen: 'liste',
        contexte: 'tous',
        changed,
        total: 1,
      })?.nombre,
      nombre,
    )
  for (const [total, bucket] of [
    [0, '0'],
    [1, '1'],
    [3, '2-3'],
    [7, '7-10'],
    [11, '>10'],
  ] as const)
    assert.equal(
      selectionEventData({
        action: 'retrait',
        moyen: 'carte',
        contexte: 'lieu',
        changed: 1,
        total,
      })?.total,
      bucket,
    )
  assert.equal(
    selectionEventData({
      action: 'ajout',
      moyen: 'fenetre',
      contexte: 'ville',
      changed: 0,
      total: 2,
    }),
    null,
  )
})

test('only public API reads have a load category', () => {
  for (const [url, ressource] of [
    ['http://localhost:8080/api/v1/movies', 'films'],
    ['/api/v1/movies?page=2&search=x', 'films'],
    ['/api/v1/movies/upcoming', 'prochainement'],
    ['/api/v1/movies/film-1/showtimes?date=2026-12-09', 'seances_film'],
    ['/api/v1/theaters', 'cinemas'],
    ['/api/v1/theaters/ugc-1/showtimes', 'seances_cinema'],
    ['/api/v1/theaters/ugc-1/activity', 'activite_cinema'],
    ['/api/v1/theaters/activity-preview', 'activite_cinema'],
    ['/api/v1/cities', 'villes'],
    ['/api/v1/cities/lille', 'villes'],
    ['/api/v1/cities/lille/programme?days=7', 'villes'],
    ['/api/v1/timeline', 'planning'],
    ['/api/v1/search/slot', 'recherche'],
    ['/api/v1/statistics/history/options', 'statistiques'],
  ] as const)
    assert.equal(apiLoadResource(url), ressource, url)
  for (const url of [
    '/api/v1/account/theaters',
    '/api/v1/auth/session',
    '/api/v1/admin/movies',
    '/api/v1/internal/movies/film-1/showtimes-bundle',
    '/api/v1/shortlinks',
    '/api/v1/movies/a/b/showtimes',
    '/films',
    'http://[bad',
  ])
    assert.equal(apiLoadResource(url), null, url)
  assert.equal(apiLoadResource('/api/v1/ratings/movies'), 'films')
  assert.equal(
    apiLoadResource('/api/v1/ratings/cities/lille/programme'),
    'villes',
  )
  assert.equal(apiLoadResource('/api/v1/ratings/averages'), null)
  assert.equal(apiLoadResource('/api/v1/movies', 'POST'), null)
  assert.equal(apiLoadResource('/api/v1/movies', 'get'), 'films')
})

test('load outcomes report only failures and slow reads, by category', () => {
  const base = {
    ressource: 'films',
    durationMs: 200,
    failed: false,
    offline: false,
  } as const
  assert.equal(loadEventData(base), null)
  assert.equal(loadEventData({ ...base, durationMs: LOAD_SLOW_MS - 1 }), null)
  assert.deepEqual(loadEventData({ ...base, durationMs: LOAD_SLOW_MS }), {
    ressource: 'films',
    resultat: 'lent',
    duree: '3-5s',
  })
  for (const [failure, resultat] of [
    [{ status: 404 }, 'introuvable'],
    [{ status: 429 }, 'limite'],
    [{ status: 400 }, 'erreur_client'],
    [{ status: 503 }, 'erreur_serveur'],
    [{}, 'reseau'],
    [{ offline: true }, 'hors_ligne'],
  ] as const)
    assert.equal(
      loadEventData({ ...base, failed: true, ...failure })?.resultat,
      resultat,
    )
  for (const [durationMs, duree] of [
    [999, '<1s'],
    [2999, '1-3s'],
    [9999, '5-10s'],
    [10000, '>10s'],
  ] as const)
    assert.equal(
      loadEventData({ ...base, failed: true, durationMs })?.duree,
      duree,
    )
  assert.equal(loadEventData({ ...base, durationMs: Number.NaN }), null)
})

test('load events are bound to the public page where the request started', () => {
  const owner = createPublicAnalytics(BASE, '')
  const events: (PublicPageview | PublicEvent | null)[] = []
  const track = (payload: PublicEvent) => {
    events.push(owner.beforeSend('event', { ...payload }))
  }
  const slow = {
    ressource: 'seances_film',
    resultat: 'lent',
    duree: '3-5s',
  } as const
  // Settles during the navigation to /films: queued, sent with its own page.
  owner.queueLoadEvent(slow, '/film/un-film')
  owner.settle('/films', true)
  owner.flushEvents(track)
  // A read started on a private page is dropped.
  owner.queueLoadEvent(slow, '/compte/planning')
  // Queued, then the route settles on a private page: dropped.
  owner.queueLoadEvent(slow, '/films')
  owner.settle('/compte', true)
  owner.settle('/films', true)
  owner.flushEvents(track)
  assert.deepEqual(
    events.map((event) =>
      event && 'name' in event ? [event.name, event.url, event.data] : null,
    ),
    [['chargement', '/film/un-film', { ...slow, page: 'film' }]],
  )
})

test('account prompts and sharing carry an action and the page category only', () => {
  const owner = createPublicAnalytics(BASE, '')
  const events: (PublicPageview | PublicEvent | null)[] = []
  const track = (payload: PublicEvent) => {
    events.push(owner.beforeSend('event', { ...payload }))
  }
  owner.settle('/film/un-film', true)
  owner.queuePageEvent({
    name: 'incitation_compte',
    data: { action: 'watchlist' },
  })
  owner.queuePageEvent({ name: 'partage', data: { action: 'copie' } })
  owner.settle('/cinema/un-cinema', true)
  owner.queuePageEvent({ name: 'partage', data: { action: 'ouverture' } })
  owner.flushEvents(track)
  assert.deepEqual(
    events.map((event) =>
      event && 'name' in event ? [event.name, event.url, event.data] : null,
    ),
    [
      [
        'incitation_compte',
        '/film/un-film',
        { action: 'watchlist', page: 'film' },
      ],
      ['partage', '/film/un-film', { action: 'copie', page: 'film' }],
      ['partage', '/cinema/un-cinema', { action: 'ouverture', page: 'cinema' }],
    ],
  )
  for (const [name, data] of [
    ['incitation_compte', { action: 'connexion', page: 'film' }],
    ['incitation_compte', { action: 'vu', page: 'film', email: 'x' }],
    ['partage', { action: 'copie', page: 'film', lien: 'https://x' }],
    ['partage', { action: 'natif', page: 'film' }],
    ['partage', { action: 'arrivee', page: 'film' }],
  ] as const)
    assert.equal(sanitizeEventData(name, data), null)
  // A private page never sends either.
  owner.settle('/compte', true)
  owner.queuePageEvent({
    name: 'incitation_compte',
    data: { action: 'entete' },
  })
  owner.settle('/films', true)
  owner.flushEvents(track)
  assert.equal(events.length, 3)
})

test('details openings report the link the panel shows, never the showtime', () => {
  const startTime = '2026-12-09T11:00:00Z'
  for (const [kind, lien] of [
    ['booking', 'reservation'],
    ['website', 'site'],
    [null, 'aucun'],
  ] as const) {
    const data = detailsEventData({ provider: 'ugc', kind, startTime }, NOW)
    assert.deepEqual(data, { enseigne: 'ugc', lien, delai: '1-3h' })
    const event = { ...data, page: 'film' }
    assert.deepEqual(sanitizeEventData('detail_seance', event), event)
  }
  assert.deepEqual(
    detailsEventData({ provider: 'ugc', kind: null, startTime: '' }, NOW),
    { enseigne: 'ugc', lien: 'aucun' },
  )
  // Only the panel can lack a link.
  assert.equal(
    sanitizeEventData('reservation', { ...RESERVATION, lien: 'aucun' }),
    null,
  )
})

test('campaign names keep to short words', () => {
  for (const name of [
    'jean@example.test',
    'jean.dupont',
    'un nom',
    'a_b',
    '-duel',
    'duel--x',
    '0612345678',
    'été',
    'a'.repeat(41),
  ]) {
    const search = new URLSearchParams({
      utm_source: 'x',
      utm_medium: 'social',
      utm_campaign: name,
    })
    assert.equal(arrivalEventData(`?${search}`, '')?.campagne, 'autre', name)
    const event = { source: 'x', moyen: 'lien', campagne: name, page: 'film' }
    assert.equal(sanitizeEventData('arrivee', event), null, name)
  }
})

test('arrivals name a known origin, never an unknown received value', () => {
  for (const [search, expected] of [
    ['?utm_source=partage', { source: 'partage' }],
    ['?utm_source=ig&utm_medium=social', { source: 'instagram' }],
    ['?utm_source=chatgpt.com', { source: 'chatgpt' }],
    [
      '?date=2026-12-30&utm_source=X&utm_medium=social&utm_campaign=Duel',
      { source: 'x', campagne: 'duel' },
    ],
    // A new campaign needs no code change.
    [
      '?utm_source=threads&utm_medium=social&utm_campaign=oscars-2027',
      { source: 'threads', campagne: 'oscars-2027' },
    ],
    // Only social links are ours.
    [
      '?utm_source=qwant&utm_medium=referral&utm_campaign=promo',
      { source: 'qwant', campagne: 'autre' },
    ],
    [
      '?utm_source=jean@example.test&utm_campaign=secret',
      { source: 'autre', campagne: 'autre' },
    ],
  ] as const)
    assert.deepEqual(
      // A link tells more than the application it was opened from.
      arrivalEventData(search, 'android-app://com.twitter.android/'),
      { ...expected, moyen: 'lien' },
    )
  for (const [referrer, source] of [
    ['android-app://com.google.android.googlequicksearchbox/', 'google'],
    ['android-app://com.google.android.googlequicksearchbox/https/x', 'google'],
    ['android-app://com.instagram.android', 'instagram'],
    ['android-app://org.example.private/', 'autre'],
  ] as const)
    assert.deepEqual(arrivalEventData('?utm_campaign=duel', referrer), {
      source,
      moyen: 'application',
    })
  // The cinemas of a page are not an origin: internal links carry them too.
  for (const search of ['', '?utm_source=', '?shared_theaters=ugc-25'])
    assert.equal(arrivalEventData(search, 'https://www.google.com/'), null)
  const event = { source: 'x', moyen: 'lien', campagne: 'noel', page: 'film' }
  assert.deepEqual(sanitizeEventData('arrivee', event), event)
  for (const altered of [
    { ...event, moyen: 'application' },
    { ...event, source: 'x.com' },
    { ...event, utm_term: 'x' },
  ])
    assert.equal(sanitizeEventData('arrivee', altered), null)
})
