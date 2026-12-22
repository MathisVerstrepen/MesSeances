import assert from 'node:assert/strict'
import test from 'node:test'
import type { SessionType, TimelineResponse } from '../app/types/api.ts'
import {
  hiddenSession,
  hideableSessionTypes,
  isHideableSessionType,
  sessionLabel,
  sessionType,
  sessionTypeLabel,
  withoutHiddenSessions,
} from '../app/utils/nonFilm.ts'

test('labels everything but an ordinary film', () => {
  const labels: Array<[SessionType, string]> = [
    [{ non_film: { category: 'activity', kind: 'game' } }, 'Activité · Jeu'],
    [{ non_film: { category: 'talk', kind: 'lecture' } }, 'Conférence'],
    [{ non_film: { category: 'talk', kind: 'encounter' } }, 'Rencontre'],
    [{ non_film: { category: 'stage', kind: 'show' } }, 'Spectacle sur place'],
    [
      { non_film: { category: 'stage', kind: 'comedy' } },
      'Spectacle sur place · Humour',
    ],
    [{ special_screening: 'film_lecture' }, 'Ciné-conférence'],
    [{ special_screening: 'surprise' }, 'Film surprise'],
    [{ non_film: null, special_screening: null }, ''],
    [{}, ''],
  ]
  for (const [session, label] of labels)
    assert.equal(sessionTypeLabel(session), label)
  assert.equal(sessionTypeLabel(null), '')
  assert.equal(sessionTypeLabel(undefined), '')
})

test('labels a session held before the French release', () => {
  assert.equal(sessionLabel(null, true), 'Avant-première')
  assert.equal(sessionLabel({}, true), 'Avant-première')
  assert.equal(sessionLabel({}, false), '')
  assert.equal(sessionLabel(undefined, undefined), '')
  // What the page is comes first.
  assert.equal(
    sessionLabel({ special_screening: 'film_lecture' }, true),
    'Ciné-conférence',
  )
})

test('keeps only what sets a page apart from an ordinary film', () => {
  assert.equal(sessionType({ non_film: null, special_screening: null }), null)
  assert.deepEqual(sessionType({ special_screening: 'surprise' }), {
    special_screening: 'surprise',
  })
  const talk = { category: 'talk', kind: 'lecture' } as const
  assert.deepEqual(sessionType({ non_film: talk }), { non_film: talk })
})

test('hides only the session types the account removes', () => {
  const activity: SessionType = {
    non_film: { category: 'activity', kind: 'workshop' },
  }
  const lecture: SessionType = { special_screening: 'film_lecture' }
  assert.equal(hiddenSession(activity, new Set(['activity'])), true)
  assert.equal(hiddenSession(activity, new Set(['talk', 'stage'])), false)
  assert.equal(hiddenSession(activity, new Set()), false)
  assert.equal(hiddenSession(lecture, new Set(['film_lecture'])), true)
  assert.equal(hiddenSession(lecture, new Set(['surprise', 'talk'])), false)
  assert.equal(hiddenSession({ non_film: null }, new Set(['activity'])), false)
  assert.equal(hiddenSession(undefined, new Set(['activity'])), false)
  assert.deepEqual(
    hideableSessionTypes.map((type) => type.value),
    ['activity', 'talk', 'stage', 'film_lecture', 'surprise'],
  )
  assert.equal(isHideableSessionType('surprise'), true)
  assert.equal(isHideableSessionType('hidden'), false)
})

function session(
  slug: string,
  type: SessionType,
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
      ...type,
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

test('removes hidden sessions from a timeline without touching films', () => {
  const game: SessionType = {
    non_film: { category: 'activity', kind: 'game' },
  }
  const surprise: SessionType = { special_screening: 'surprise' }
  const timeline: TimelineResponse = {
    date: '2026-12-21',
    timezone: 'Europe/Paris',
    window_start_time: '2026-12-21T07:00:00Z',
    window_end_time: '2026-12-22T01:00:00Z',
    theaters: [
      theater('a', [
        session('film-1', {}),
        session('film-2', game),
        session('film-3', surprise),
      ]),
      theater('b', [session('film-2', game)]),
    ],
  }
  assert.equal(withoutHiddenSessions(timeline, new Set()), timeline)
  const projected = withoutHiddenSessions(
    timeline,
    new Set(['activity', 'surprise']),
  )
  assert.deepEqual(
    projected.theaters.map((item) => [
      item.id,
      item.showtimes.map((showtime) => showtime.movie.slug),
    ]),
    [['a', ['film-1']]],
  )
  assert.equal(timeline.theaters[0]?.showtimes.length, 3)
})
