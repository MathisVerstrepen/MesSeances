import assert from 'node:assert/strict'
import test from 'node:test'
import type { TimelineShowtime, TimelineTheater } from '../app/types/api.ts'
import type { ShowtimeResultViewModel } from '../app/types/showtimeResults.ts'
import {
  inspectorLinks,
  showtimeResultInspectorItem,
  timelineInspectorItem,
} from '../app/utils/showtimeInspector.ts'
import { renderVue } from './helpers/renderVue.ts'
import * as booking from '../app/utils/bookingUrl.ts'

const showtime: TimelineShowtime = {
  provider: 'ugc',
  id: 'ugc-showing-1',
  movie: {
    slug: 'camembert',
    title: 'Camembert',
    original_language: 'fr',
    runtime_minutes: 92,
    updated_at: '2026-12-01T00:00:00Z',
  },
  start_time: '2026-12-02T13:20:00+01:00',
  end_time: '2026-12-02T15:11:00+01:00',
  estimated_end_time: null,
  estimated_end_ads_minutes: null,
  language: 'VF',
  format: '2D',
  room: 'Salle 5',
  booking_url: 'https://www.ugc.fr/reservation.html?id=1',
  movie_url: 'https://www.ugc.fr/film.html?id=1',
  start_offset_minutes: 320,
  duration_minutes: 111,
  poster_url: 'poster',
  backdrop_url: 'backdrop',
}

const theater: TimelineTheater = {
  provider: 'ugc',
  id: 'ugc-25',
  slug: 'ugc-cine-cite-lille',
  name: 'UGC Ciné Cité Lille',
  city: 'Lille',
  city_slug: 'lille',
  accepted_passes: [],
  showtimes: [showtime],
}

test('timeline and result showtimes describe the same panel item', () => {
  const item = timelineInspectorItem(showtime, theater, '2026-12-02')
  assert.equal(
    timelineInspectorItem(
      showtime,
      { ...theater, name: 'Megarama', city: 'Annecy' },
      '2026-12-02',
    ).theaterName,
    'Megarama Annecy',
  )
  assert.equal(item.key, 'ugc-25:ugc-showing-1')
  assert.equal(item.theaterSlug, 'ugc-cine-cite-lille')
  assert.equal(item.citySlug, 'lille')
  assert.equal(item.serviceDate, '2026-12-02')
  assert.equal(item.posterUrl, 'poster')
  assert.equal(item.advanceScreening, false)
  assert.equal(
    timelineInspectorItem(
      { ...showtime, advance_screening: true },
      theater,
      '2026-12-02',
    ).advanceScreening,
    true,
  )
  assert.deepEqual(item.labels, [])
  assert.deepEqual(
    timelineInspectorItem(
      { ...showtime, labels: ['debate'] },
      theater,
      '2026-12-02',
    ).labels,
    ['debate'],
  )
  // The cinema logo of the panel opens the film on the cinema's own source.
  assert.equal(item.movieUrl, 'https://www.ugc.fr/film.html?id=1')
  assert.deepEqual(item.end, {
    time: '2026-12-02T15:11:00+01:00',
    estimated: false,
    adsMinutes: null,
  })

  const result: ShowtimeResultViewModel = {
    key: 'ugc:ugc-showing-1',
    showtimeId: 'ugc-showing-1',
    provider: 'ugc',
    movieKey: 'ugc:camembert',
    movieSlug: 'camembert',
    movieTitle: 'Camembert',
    movieOriginalLanguage: 'fr',
    movieRuntimeMinutes: 92,
    theaterName: 'UGC Ciné Cité Lille',
    theaterId: 'ugc-25',
    theaterSlug: 'ugc-cine-cite-lille',
    theaterCity: 'Lille',
    citySlug: 'lille',
    serviceDate: '2026-12-02',
    advertisedStartTime: showtime.start_time,
    effectiveStartTime: showtime.start_time,
    end: item.end,
    language: 'VF',
    format: '2D',
    room: 'Salle 5',
    bookingUrl: showtime.booking_url,
    movieUrl: showtime.movie_url,
    posterUrl: 'poster',
    backdropUrl: 'backdrop',
  }
  assert.deepEqual(showtimeResultInspectorItem(result), item)
})

test('panel links carry the cinema day and never point at the current page', () => {
  const item = timelineInspectorItem(showtime, theater, '2026-12-04')
  // The film opens at the showtime's cinema, like every film link from one.
  assert.deepEqual(inspectorLinks(item, '/planning', '2026-12-02'), {
    film: '/film/camembert?shared_theaters=ugc-25&date=2026-12-04',
    cinema: '/cinema/ugc-cine-cite-lille?date=2026-12-04',
    city: '/ville/lille/cinemas',
  })

  const today = timelineInspectorItem(showtime, theater, '2026-12-02')
  assert.deepEqual(inspectorLinks(today, '/recherche', '2026-12-02'), {
    film: '/film/camembert?shared_theaters=ugc-25',
    cinema: '/cinema/ugc-cine-cite-lille',
    city: '/ville/lille/cinemas',
  })
  assert.equal(inspectorLinks(today, '/film/camembert', '2026-12-02').film, '')
  assert.equal(
    inspectorLinks(today, '/cinema/ugc-cine-cite-lille', '2026-12-02').cinema,
    '',
  )
  assert.equal(
    inspectorLinks(today, '/ville/lille/cinemas', '2026-12-02').city,
    '',
  )
  assert.equal(
    inspectorLinks(today, '/ville/lille', '2026-12-02').city,
    '/ville/lille/cinemas',
  )

  const unknown = { ...today, theaterSlug: '', citySlug: '' }
  assert.deepEqual(inspectorLinks(unknown, '/planning', '2026-12-02'), {
    film: '/film/camembert?shared_theaters=ugc-25',
    cinema: '',
    city: '',
  })
})

test('booking links opening the details panel keep their real href', async () => {
  const props = {
    provider: 'cgr',
    url: 'https://achat.cgrcinemas.fr/cgr-lille/r/123',
    ariaLabel: 'Séance de 13h20 au CGR Lille, réserver',
    detailsLabel: 'Séance de 13h20 au CGR Lille',
    detailsControls: 'showtime-inspector',
    detailsExpanded: false,
  }
  const html = await renderVue('components/BookingLink.vue', props, {
    '~/utils/bookingUrl': booking,
  })
  assert.match(html, /<a\b/)
  assert.ok(html.includes(`href="${props.url}"`))
  assert.match(html, /target="_blank" rel="noopener noreferrer"/)
  assert.ok(
    html.includes(
      'aria-label="Séance de 13h20 au CGR Lille, réserver, voir les détails de la séance"',
    ),
  )
  assert.match(html, /aria-controls="showtime-inspector"/)
  assert.match(html, /aria-expanded="false"/)

  const website = await renderVue(
    'components/BookingLink.vue',
    { ...props, provider: 'megarama', url: 'https://roubaix.megarama.fr/' },
    { '~/utils/bookingUrl': booking },
  )
  assert.ok(
    website.includes(
      'aria-label="Séance de 13h20 au CGR Lille, Site du cinéma Megarama, voir les détails de la séance"',
    ),
  )

  const unavailable = await renderVue(
    'components/BookingLink.vue',
    { ...props, url: null, detailsExpanded: true },
    { '~/utils/bookingUrl': booking },
  )
  assert.match(unavailable, /<button[^>]*type="button"/)
  assert.ok(
    unavailable.includes(
      'aria-label="Séance de 13h20 au CGR Lille, réservation indisponible, voir les détails de la séance"',
    ),
  )
  assert.match(unavailable, /aria-expanded="true"/)
  assert.doesNotMatch(unavailable, /<a\b|href=|aria-disabled/)
})
