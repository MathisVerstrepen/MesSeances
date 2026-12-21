import assert from 'node:assert/strict'
import test from 'node:test'
import type { NonFilm, TimelineResponse } from '../app/types/api.ts'
import {
  hiddenNonFilm,
  hideableNonFilmCategories,
  isNonFilmCategory,
  nonFilmLabel,
  withoutHiddenNonFilm,
} from '../app/utils/nonFilm.ts'

test('labels an activity by category and kind', () => {
  assert.equal(
    nonFilmLabel({ category: 'activity', kind: 'game' }),
    'Activité · Jeu',
  )
  assert.equal(
    nonFilmLabel({ category: 'activity', kind: 'visit' }),
    'Activité · Visite',
  )
  assert.equal(nonFilmLabel(null), '')
  assert.equal(nonFilmLabel(undefined), '')
})

test('hides only the categories the account removes', () => {
  const activity = {
    non_film: { category: 'activity', kind: 'workshop' },
  } as const
  assert.equal(hiddenNonFilm(activity, new Set(['activity'])), true)
  assert.equal(hiddenNonFilm(activity, new Set()), false)
  assert.equal(hiddenNonFilm({ non_film: null }, new Set(['activity'])), false)
  assert.equal(hiddenNonFilm({}, new Set(['activity'])), false)
  assert.deepEqual(
    hideableNonFilmCategories.map((category) => category.value),
    ['activity'],
  )
  assert.equal(isNonFilmCategory('activity'), true)
  assert.equal(isNonFilmCategory('talk'), false)
})

function session(
  slug: string,
  nonFilm: NonFilm | null,
): TimelineResponse['theaters'][number]['showtimes'][number] {
  return {
    id: `${slug}-session`,
    provider: 'ugc',
    movie: {
      slug,
      title: slug,
      original_language: null,
      runtime_minutes: 90,
      updated_at: '2026-12-21T00:00:00Z',
      non_film: nonFilm,
    },
    start_time: '2026-12-21T16:00:00Z',
    end_time: '2026-12-21T17:30:00Z',
    estimated_end_time: null,
    estimated_end_ads_minutes: null,
    language: 'VF',
    format: '2D',
    room: '',
    booking_url: null,
    movie_url: null,
    start_offset_minutes: 600,
    duration_minutes: 90,
    poster_url: null,
    backdrop_url: null,
  }
}

function theater(
  id: string,
  showtimes: TimelineResponse['theaters'][number]['showtimes'],
): TimelineResponse['theaters'][number] {
  return {
    provider: 'ugc',
    id,
    slug: id,
    name: id,
    city: 'Lille',
    city_slug: 'lille',
    accepted_passes: [],
    showtimes,
  }
}

test('removes hidden activities from a timeline without touching films', () => {
  const game: NonFilm = { category: 'activity', kind: 'game' }
  const timeline: TimelineResponse = {
    date: '2026-12-21',
    timezone: 'Europe/Paris',
    window_start_time: '2026-12-21T07:00:00Z',
    window_end_time: '2026-12-22T01:00:00Z',
    theaters: [
      theater('a', [session('film-1', null), session('film-2', game)]),
      theater('b', [session('film-2', game)]),
    ],
  }
  assert.equal(withoutHiddenNonFilm(timeline, new Set()), timeline)
  const projected = withoutHiddenNonFilm(timeline, new Set(['activity']))
  assert.deepEqual(
    projected.theaters.map((item) => [
      item.id,
      item.showtimes.map((showtime) => showtime.movie.slug),
    ]),
    [['a', ['film-1']]],
  )
  assert.equal(timeline.theaters[0]?.showtimes.length, 2)
})
