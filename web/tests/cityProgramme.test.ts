import assert from 'node:assert/strict'
import test from 'node:test'
import type {
  CityProgrammeMovie,
  CityProgrammeShowtime,
  CityProgrammeTheater,
} from '../app/types/api.ts'
import {
  arrondissement,
  cityMovieGroups,
  cityMovieParams,
  cityProgrammeParams,
  citySessions,
  citySummary,
  cityViewQuery,
  compactRuntime,
  filmLinkTheaters,
  movieFacts,
  isRatedCityView,
  parseCityView,
  periodDates,
  periodLabel,
  sessionBoxText,
  shortDay,
  showsCityControls,
  soleVersion,
  theaterWithDistrict,
  usesCompactLayout,
} from '../app/utils/cityProgramme.ts'

const today = '2026-12-23'

function session(
  start: string,
  change: Partial<CityProgrammeShowtime> = {},
): CityProgrammeShowtime {
  return {
    provider: 'ugc',
    id: start,
    date: start.slice(0, 10),
    start_time: start,
    end_time: start,
    estimated_end_time: null,
    estimated_end_ads_minutes: null,
    language: 'VOSTFR',
    format: '2D',
    room: '',
    booking_url: null,
    ...change,
  }
}

function film(
  slug: string,
  change: Partial<CityProgrammeMovie> = {},
): CityProgrammeMovie {
  return {
    movie: {
      slug,
      title: slug,
      original_language: 'ja',
      runtime_minutes: 89,
      updated_at: '2026-01-01T00:00:00Z',
    },
    poster_url: null,
    backdrop_url: null,
    release_date: '1932-06-03',
    directors: [{ id: 7, name: 'Yasujirō Ozu' }],
    cycle_director_id: null,
    showtime_count: 1,
    first_start_time: `${today}T18:00:00Z`,
    last_start_time: `${today}T18:00:00Z`,
    days: [{ date: today, showtime_count: 1 }],
    detailed: true,
    theaters: [],
    ...change,
  }
}

function theater(id: string, postalCode: string): CityProgrammeTheater {
  return {
    provider: 'ugc',
    id,
    slug: id,
    name: 'Le Champo',
    address: '',
    postal_code: postalCode,
    city: 'Paris',
    showtime_count: 1,
  }
}

test('a city opens on every film of the week, and keeps a chosen day in its address', () => {
  const view = parseCityView({})
  assert.deepEqual(view, {
    selection: 'all',
    week: true,
    date: undefined,
    theaters: [],
    language: 'ALL',
    hours: '',
    wellRated: false,
    sort: 'showtimes',
    page: 1,
  })
  assert.deepEqual(cityViewQuery({}, view), {})
  assert.deepEqual(JSON.parse(JSON.stringify(cityProgrammeParams(view, ''))), {
    days: 7,
    sort: 'showtimes',
    limit: 40,
  })
  const day = { ...view, week: false, date: today }
  const query = cityViewQuery({}, day)
  assert.deepEqual(query, { date: today })
  assert.deepEqual(parseCityView(query), day)
  assert.equal(cityProgrammeParams(day, '').days, undefined)
  // A former explicit week reads the same and loses its parameter.
  assert.deepEqual(parseCityView({ period: 'week' }), view)
  assert.deepEqual(cityViewQuery({ period: 'week' }, view), {})
})

test('classics open by director', () => {
  const view = parseCityView({ selection: 'classics' })
  assert.equal(view.week, true)
  assert.equal(view.sort, 'cycles')
  assert.deepEqual(cityViewQuery({}, view), { selection: 'classics' })
})

test('every view reads back from its address and keeps foreign parameters', () => {
  const view = {
    selection: 'new',
    week: true,
    date: undefined,
    theaters: ['ugc-25', 'mk2-1'],
    language: 'VOSTFR',
    hours: 'soir',
    wellRated: true,
    sort: 'title',
    page: 3,
  } as const
  const query = cityViewQuery(
    { shared_theaters: 'ugc-25', date: '2026-12-25' },
    { ...view, theaters: [...view.theaters] },
  )
  assert.deepEqual(query, {
    shared_theaters: 'ugc-25',
    selection: 'new',
    theaters: 'ugc-25,mk2-1',
    language: 'VOSTFR',
    hours: 'soir',
    rating: '7.5',
    sort: 'title',
    page: '3',
  })
  assert.deepEqual(parseCityView(query), view)
})

test('unknown values fall back to the default view', () => {
  assert.deepEqual(
    parseCityView({
      selection: 'x',
      period: 'x',
      date: '2026-02-31',
      language: 'x',
      hours: 'x',
      sort: 'x',
      page: '-1',
    }),
    parseCityView({}),
  )
  assert.equal(parseCityView({ page: '9999' }).page, 10)
  assert.deepEqual(parseCityView({ theaters: 'a,,b,a' }).theaters, ['a', 'b'])
  // A date wins over the week.
  assert.equal(parseCityView({ period: 'week', date: today }).week, false)
})

test('filters reach the API, for the list and for one opened film', () => {
  const view = parseCityView({
    theaters: 'a,b',
    language: 'VF',
    hours: 'apres-midi',
    selection: 'new',
    page: '2',
  })
  const filters = {
    theaters: 'a,b',
    language: 'VF',
    start_after: '12:00',
    start_before: '18:00',
    exclude_types: 'debate',
  }
  assert.deepEqual(cityMovieParams(view, 'debate', 'film-1', today), {
    ...filters,
    movie: 'film-1',
    date: today,
  })
  const list = cityProgrammeParams(view, 'debate')
  assert.deepEqual({ ...list, ...filters }, list)
  assert.equal(list.limit, 80)
  // Hiding watched films happens in the page, which then needs them all.
  assert.equal(cityProgrammeParams(view, '', true).limit, 400)
})

test('a view by rating waits for the weights to ask for it', () => {
  const view = parseCityView({ sort: 'rating', rating: '7.5' })
  assert.equal(isRatedCityView(view), true)
  assert.equal(isRatedCityView(parseCityView({})), false)
  const waiting = cityProgrammeParams(view, '')
  assert.equal(waiting.sort, 'showtimes')
  assert.equal(waiting.minimum_rating, undefined)
  const weights = { ignored: 'ugc' }
  const rated = cityProgrammeParams(view, '', false, weights)
  assert.equal(rated.sort, 'rating')
  assert.equal(rated.minimum_rating, 7.5)
  assert.equal(rated.ignored, 'ugc')
  // The public list takes no weights.
  assert.equal(
    cityProgrammeParams(parseCityView({}), '', false, weights).ignored,
    undefined,
  )
  const small = { compact: false, upcoming_movie_count: 2 }
  assert.equal(showsCityControls(small, parseCityView({})), false)
  assert.equal(showsCityControls(small, view), true)
})

test('small cities keep the simple layout for a day of every film', () => {
  const day = parseCityView({ date: today })
  assert.equal(usesCompactLayout({ compact: false }, day), false)
  assert.equal(usesCompactLayout({ compact: true }, day), true)
  for (const query of [
    {},
    { date: today, selection: 'classics' },
    { date: today, sort: 'cycles' },
  ])
    assert.equal(
      usesCompactLayout({ compact: false }, parseCityView(query)),
      true,
    )
})

test('tabs and filters show from fifteen films in the week, or once used', () => {
  const view = parseCityView({ date: today })
  const shows = (count: number, compact = false, query = {}) =>
    showsCityControls(
      { compact, upcoming_movie_count: count },
      { ...view, ...query },
    )
  assert.equal(shows(14), false)
  assert.equal(shows(15), true)
  assert.equal(shows(3, true), true)
  assert.equal(shows(3, false, { selection: 'new' }), true)
  assert.equal(shows(3, false, { language: 'VF' }), true)
  assert.equal(shows(3, false, { hours: 'soir' }), true)
  assert.equal(shows(3, false, { theaters: ['ugc-25'] }), false)
})

test('districts exist only for Paris, Lyon and Marseille', () => {
  for (const [code, expected] of [
    ['75005', '5e'],
    ['75001', '1er'],
    ['75116', '16e'],
    ['69009', '9e'],
    ['69100', ''],
    ['13016', '16e'],
    ['13090', ''],
    ['39100', ''],
    ['', ''],
  ])
    assert.equal(arrondissement(code!), expected, code)
  assert.equal(theaterWithDistrict(theater('a', '75005')), 'Le Champo (5e)')
  assert.equal(theaterWithDistrict(theater('a', '39100')), 'Le Champo')
})

test('French wording follows periods and counts', () => {
  assert.equal(periodLabel('2026-12-23', '2026-12-29'), 'du 23 au 29 décembre')
  assert.equal(
    periodLabel('2026-12-29', '2027-01-04'),
    'du 29 décembre au 4 janvier',
  )
  const programme = {
    from: today,
    through: '2026-12-29',
    total: 1,
    showtime_count: 40,
    theater_count: 3,
  }
  assert.equal(
    citySummary(programme, { week: true, selection: 'classics' }, true),
    '1 classique dans 3 cinémas, du 23 au 29 décembre.',
  )
  assert.equal(
    citySummary(programme, { week: false, selection: 'all' }, false),
    'Mercredi 23 décembre : 40 séances dans 3 cinémas.',
  )
})

test('film facts skip what is unknown and what a cycle already says', () => {
  assert.deepEqual(movieFacts(film('film-1')), ['Yasujirō Ozu', '1932', '1h29'])
  assert.deepEqual(movieFacts(film('film-1'), true), ['1932', '1h29'])
  assert.deepEqual(
    movieFacts(film('film-1', { directors: [], release_date: null })),
    ['1h29'],
  )
  assert.equal(compactRuntime(0), '')
  assert.equal(compactRuntime(45), '45 min')
  assert.equal(compactRuntime(125), '2h05')
})

test('a session box holds one version and one badge', () => {
  const movie = { original_language: 'ja' }
  const box = (change: Partial<CityProgrammeShowtime>, advance = false) =>
    sessionBoxText(session(`${today}T18:00:00Z`, change), movie, advance)
  assert.deepEqual(box({}), { version: 'VOSTFR', badge: '' })
  assert.deepEqual(box({ format: 'IMAX' }), {
    version: 'VOSTFR',
    badge: 'IMAX',
  })
  assert.deepEqual(box({ format: 'IMAX', labels: ['debate'] }), {
    version: 'VOSTFR IMAX',
    badge: 'Débat',
  })
  assert.deepEqual(box({ advance_screening: true }), {
    version: 'VOSTFR',
    badge: 'AVP',
  })
  // Said once on the film when every session is held before the release.
  assert.equal(box({ advance_screening: true }, true).badge, '')
})

test('sessions of several cinemas share one order and one version', () => {
  const item = film('film-1', {
    theaters: [
      {
        id: 'b',
        showtime_count: 1,
        movie_url: null,
        showtimes: [session(`${today}T20:00:00Z`)],
      },
      {
        id: 'a',
        showtime_count: 1,
        movie_url: 'https://example.test/film',
        showtimes: [session(`${today}T18:00:00Z`)],
      },
    ],
  })
  const sessions = citySessions(item)
  assert.deepEqual(
    sessions.map(({ theaterId }) => theaterId),
    ['a', 'b'],
  )
  assert.equal(soleVersion(sessions, item.movie), 'VOST')
  sessions[0]!.showtime = { ...sessions[0]!.showtime, language: 'VF' }
  assert.equal(soleVersion(sessions, item.movie), '')
  assert.equal(soleVersion([], item.movie), '')
})

test('film links keep a readable number of cinemas', () => {
  const theaters = Array.from({ length: 30 }, (_, index) => ({
    id: `t-${index}`,
    showtime_count: 1,
    movie_url: null,
    showtimes: [],
  }))
  assert.equal(filmLinkTheaters(film('film-1', { theaters })).length, 10)
})

test('director cycles lead, then the other films with their own count', () => {
  const programme = {
    cycles: [
      {
        director: { id: 7, name: 'Yasujirō Ozu' },
        movie_count: 5,
        theater_ids: ['a'],
      },
      {
        director: { id: 8, name: 'Agnès Varda' },
        movie_count: 4,
        theater_ids: ['a', 'b'],
      },
    ],
    items: [],
    theaters: [theater('a', '75005'), theater('b', '75006')],
  }
  const movies = [
    film('ozu', { cycle_director_id: 7 }),
    film('varda', { cycle_director_id: 8 }),
    film('other'),
  ]
  assert.deepEqual(
    cityMovieGroups(programme, movies, 20, 'classics').map(
      ({ title, detail, theaterId, movies: films }) => [
        title,
        detail,
        theaterId,
        films.length,
      ],
    ),
    [
      ['Yasujirō Ozu', '5 films, tous au Champo (5e)', 'a', 1],
      ['Agnès Varda', '4 films, 2 cinémas', null, 1],
      ['Autres classiques', '11 films', null, 1],
    ],
  )
  // Without any cycle, the list needs no heading.
  const [only] = cityMovieGroups(
    { ...programme, cycles: [] },
    [film('other')],
    1,
    'all',
  )
  assert.equal(only?.title, '')
})

test('periods list their dates across a month end', () => {
  assert.deepEqual(periodDates('2026-12-30', '2027-01-01'), [
    '2026-12-30',
    '2026-12-31',
    '2027-01-01',
  ])
  assert.match(shortDay(today), /^Mer\.? 23/)
})
