import assert from 'node:assert/strict'
import test from 'node:test'
import type { MovieShowtimesResponse, Showtime } from '../app/types/api.ts'
import { buildFilmJsonLd } from '../app/utils/filmJsonLd.ts'
import { serializeJsonLd } from '../app/utils/jsonLd.ts'

const movie = {
  slug: 'film-42',
  title: 'Film </script> &\u2028 séance',
  runtime_minutes: 118,
  original_language: null,
  updated_at: '2026-08-29T00:00:00Z',
  poster_url: 'https://image.tmdb.org/t/p/w500/poster.jpg',
  tmdb_id: 42,
  imdb_id: 'tt0000042',
  metacritic_id: null,
  senscritique_id: null,
  overview: '  Une histoire de cinéma.  ',
  release_date: '2026-08-20',
  french_release_date: null,
  genres: ['Drame'],
  directors: [{ id: 137427, name: 'Denis Villeneuve' }],
}

function showtime(id: string, start: string): Showtime {
  return {
    provider: 'ugc',
    id,
    movie,
    start_time: start,
    end_time: start.replace(':00:00+02:00', ':58:00+02:00'),
    estimated_end_time: null,
    estimated_end_ads_minutes: null,
    language: 'VOSTFR',
    format: '2D',
    room: '1',
    booking_url: null,
  }
}

function fixture(): MovieShowtimesResponse {
  return {
    catalog_revision: 'r1',
    available_languages: ['VOSTFR'],
    available_formats: ['2D'],
    pagination: { page: 1, page_size: 10, total: 3, has_more: false },
    release_status: 'showing',
    movie,
    backdrop_url: 'https://image.tmdb.org/t/p/w780/backdrop.jpg',
    date: '2026-08-29',
    currently_screened: true,
    available_dates: ['2026-08-29'],
    theaters: [
      {
        provider: 'ugc',
        id: 'ugc-1',
        slug: 'ugc-les-halles',
        name: 'UGC Les Halles',
        city: 'Paris',
        city_slug: 'paris',
        showtimes: [
          showtime('shared-id', '2026-08-29T18:00:00+02:00'),
          showtime('ugc-2', '2026-08-29T20:00:00+02:00'),
        ],
      },
      {
        provider: 'pathe',
        id: 'pathe-1',
        slug: 'pathe-wepler',
        name: 'Pathé Wepler',
        city: 'Paris',
        city_slug: 'paris',
        showtimes: [showtime('shared-id', '2026-08-29T19:00:00+02:00')],
      },
      {
        provider: 'cgr',
        id: 'cgr-empty',
        slug: 'cgr-empty',
        name: 'CGR vide',
        city: 'Paris',
        city_slug: 'paris',
        showtimes: [],
      },
    ],
  }
}

test('builds compact shared-reference graph and retains every showtime without mutation or ID deduplication', () => {
  const schedule = fixture()
  const before = structuredClone(schedule)
  const movieUrl = 'https://messeances.fr/film/film-42'
  const document = buildFilmJsonLd(schedule, {
    movieUrl,
    siteUrl: 'https://messeances.fr',
    datePublished: '2026-08-20',
    tmdbUrl: 'https://www.themoviedb.org/movie/42',
  })

  assert.deepEqual(schedule, before)
  assert.equal(document['@context'], 'https://schema.org')

  const movieNode = document['@graph'].find((node) => node['@type'] === 'Movie')
  assert.deepEqual(movieNode, {
    '@type': 'Movie',
    '@id': `${movieUrl}#movie`,
    name: movie.title,
    url: movieUrl,
    duration: 'PT118M',
    description: 'Une histoire de cinéma.',
    datePublished: '2026-08-20',
    genre: ['Drame'],
    director: [{ '@type': 'Person', name: 'Denis Villeneuve' }],
    image: [
      'https://image.tmdb.org/t/p/w500/poster.jpg',
      'https://image.tmdb.org/t/p/w780/backdrop.jpg',
    ],
    sameAs: 'https://www.themoviedb.org/movie/42',
  })

  const theaters = document['@graph'].filter(
    (node) => node['@type'] === 'MovieTheater',
  )
  assert.deepEqual(theaters, [
    {
      '@type': 'MovieTheater',
      '@id': 'https://messeances.fr/cinema/ugc-les-halles#cinema',
      address: {
        '@type': 'PostalAddress',
        addressLocality: 'Paris',
        addressCountry: 'FR',
      },
      name: 'UGC Les Halles',
      url: 'https://messeances.fr/cinema/ugc-les-halles',
    },
    {
      '@type': 'MovieTheater',
      '@id': 'https://messeances.fr/cinema/pathe-wepler#cinema',
      address: {
        '@type': 'PostalAddress',
        addressLocality: 'Paris',
        addressCountry: 'FR',
      },
      name: 'Pathé Wepler',
      url: 'https://messeances.fr/cinema/pathe-wepler',
    },
  ])
  assert.equal(
    new Set(theaters.map((theater) => theater['@id'])).size,
    theaters.length,
  )

  const events = document['@graph'].filter(
    (node) => node['@type'] === 'ScreeningEvent',
  )
  assert.equal(events.length, 3)
  for (const event of events) {
    assert.deepEqual(
      Object.keys(event).sort(),
      [
        '@type',
        'endDate',
        'eventAttendanceMode',
        'eventStatus',
        'image',
        'location',
        'name',
        'startDate',
        'subtitleLanguage',
        'videoFormat',
        'workPresented',
      ].sort(),
    )
    assert.deepEqual(event.workPresented, { '@id': `${movieUrl}#movie` })
    assert.equal(event.eventStatus, 'https://schema.org/EventScheduled')
    assert.equal(
      event.eventAttendanceMode,
      'https://schema.org/OfflineEventAttendanceMode',
    )
    assert.equal(event.image, 'https://image.tmdb.org/t/p/w500/poster.jpg')
    assert.equal(event.subtitleLanguage, 'fr')
    assert.equal(event.videoFormat, '2D')
  }
  assert.deepEqual(
    events.map((event) => event.location?.['@id']),
    [
      'https://messeances.fr/cinema/ugc-les-halles#cinema',
      'https://messeances.fr/cinema/ugc-les-halles#cinema',
      'https://messeances.fr/cinema/pathe-wepler#cinema',
    ],
  )
  assert.deepEqual(
    events.map((event) => event.name),
    [
      `${movie.title} à UGC Les Halles`,
      `${movie.title} à UGC Les Halles`,
      `${movie.title} à Pathé Wepler`,
    ],
  )
  assert.deepEqual(
    events.map((event) => event.startDate),
    [
      '2026-08-29T18:00:00+02:00',
      '2026-08-29T20:00:00+02:00',
      '2026-08-29T19:00:00+02:00',
    ],
  )
})

test('keeps breadcrumb identities and serializes script-breaking characters safely', () => {
  const document = buildFilmJsonLd(fixture(), {
    movieUrl: 'https://messeances.fr/film/film-42',
    siteUrl: 'https://messeances.fr/base-path',
  })
  const breadcrumb = document['@graph'].find(
    (node) => node['@type'] === 'BreadcrumbList',
  )

  assert.deepEqual(breadcrumb, {
    '@type': 'BreadcrumbList',
    '@id': 'https://messeances.fr/film/film-42#breadcrumb',
    itemListElement: [
      {
        '@type': 'ListItem',
        position: 1,
        name: 'Accueil',
        item: 'https://messeances.fr/',
      },
      {
        '@type': 'ListItem',
        position: 2,
        name: 'Films',
        item: 'https://messeances.fr/films',
      },
      {
        '@type': 'ListItem',
        position: 3,
        name: movie.title,
        item: 'https://messeances.fr/film/film-42',
      },
    ],
  })

  const serialized = serializeJsonLd(document)
  assert.doesNotMatch(serialized, /[<>&\u2028\u2029]/u)
  assert.match(serialized, /\\u003C\/script\\u003E/u)
  assert.match(serialized, /\\u0026/u)
  assert.match(serialized, /\\u2028/u)
})

test('keeps unknown Megarama events but omits their endDate without recomputing from catalog runtime', () => {
  const schedule = fixture()
  const theater = schedule.theaters[0]!
  const unknown = { ...theater.showtimes[0]!, provider: 'megarama' as const }
  unknown.end_time = unknown.start_time
  theater.showtimes = [
    unknown,
    { ...unknown, id: 'known', end_time: '2026-08-29T20:10:00+02:00' },
  ]
  schedule.theaters = [theater]
  const events = buildFilmJsonLd(schedule, {
    movieUrl: 'https://messeances.fr/film/film-42',
    siteUrl: 'https://messeances.fr',
  })['@graph'].filter((node) => node['@type'] === 'ScreeningEvent')
  assert.equal(events.length, 2)
  assert.equal(events[0]!.startDate, unknown.start_time)
  assert.equal(Object.hasOwn(events[0]!, 'endDate'), false)
  assert.equal(events[1]!.endDate, '2026-08-29T20:10:00+02:00')
})

test('estimated and unknown events omit endDate with absent, source and enriched runtime', () => {
  for (const runtime of [0, 93, 118]) {
    for (const provider of ['cineville', 'mk2'] as const) {
      const schedule = fixture()
      schedule.movie.runtime_minutes = runtime
      const theater = schedule.theaters[0]!
      theater.provider = provider
      theater.id = provider === 'mk2' ? 'mk2-0004' : 'cineville-707'
      theater.slug = theater.id
      const showing = {
        ...theater.showtimes[0]!,
        provider,
        language: provider === 'mk2' ? ('' as const) : ('VF' as const),
        room: '',
        movie: { ...movie, runtime_minutes: runtime },
      }
      theater.showtimes = [
        { ...showing, end_time: showing.start_time },
        {
          ...showing,
          id: 'estimated',
          end_time: showing.start_time,
          estimated_end_time: '2026-08-29T18:13:00Z',
          estimated_end_ads_minutes: 15,
        },
        { ...showing, id: 'invalid', end_time: 'invalid' },
      ]
      schedule.theaters = [theater]
      const graph = buildFilmJsonLd(schedule, {
        movieUrl: 'https://messeances.fr/film/film-42',
        siteUrl: 'https://messeances.fr',
      })['@graph']
      const events = graph.filter((node) => node['@type'] === 'ScreeningEvent')
      assert.equal(events.length, 3)
      for (const event of events) {
        assert.equal(event.startDate, showing.start_time)
        assert.equal(Object.hasOwn(event, 'endDate'), false)
      }
      const movieNode = graph.find((node) => node['@type'] === 'Movie')!
      assert.equal(movieNode.duration, runtime ? `PT${runtime}M` : undefined)
    }
  }
})

test('describes a talk or an on-site show as events without a film', () => {
  const movieUrl = 'https://messeances.fr/film/film-42'
  const schedule = fixture()
  const talk = { category: 'talk', kind: 'lecture' } as const
  schedule.movie = { ...movie, non_film: talk }
  for (const theater of schedule.theaters)
    theater.showtimes = theater.showtimes.map((item) => ({
      ...item,
      movie: { ...item.movie, non_film: talk },
    }))
  const graph = buildFilmJsonLd(schedule, {
    movieUrl,
    siteUrl: 'https://messeances.fr',
  })['@graph']

  assert.deepEqual([...new Set(graph.map((node) => node['@type']))].sort(), [
    'BreadcrumbList',
    'Event',
    'MovieTheater',
  ])
  const events = graph.filter((node) => node['@type'] === 'Event')
  assert.equal(events.length, 3)
  // Subtitles, video format and the presented work belong to film screenings.
  assert.deepEqual(events[0], {
    '@type': 'Event',
    name: `${movie.title} à UGC Les Halles`,
    url: movieUrl,
    description: 'Une histoire de cinéma.',
    startDate: '2026-08-29T18:00:00+02:00',
    endDate: '2026-08-29T18:58:00+02:00',
    location: { '@id': 'https://messeances.fr/cinema/ugc-les-halles#cinema' },
    eventStatus: 'https://schema.org/EventScheduled',
    eventAttendanceMode: 'https://schema.org/OfflineEventAttendanceMode',
    image: 'https://image.tmdb.org/t/p/w500/poster.jpg',
  })
})

test('keeps a film lecture as the screening of a film', () => {
  const schedule = fixture()
  schedule.movie = { ...movie, special_screening: 'film_lecture' }
  const types = buildFilmJsonLd(schedule, {
    movieUrl: 'https://messeances.fr/film/film-42',
    siteUrl: 'https://messeances.fr',
  })['@graph'].map((node) => node['@type'])
  assert.equal(types.includes('Movie'), true)
  assert.equal(types.includes('ScreeningEvent'), true)
  assert.equal(types.includes('Event'), false)
})
