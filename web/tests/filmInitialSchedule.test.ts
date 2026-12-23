import assert from 'node:assert/strict'
import test from 'node:test'
import type { MovieShowtimesResponse } from '../app/types/api.ts'
import {
  loadInitialFilmSchedule,
  NationwideInitialScheduleError,
} from '../app/utils/filmInitialSchedule.ts'

const REQUESTED_DATE = '2026-09-01'
const RESOLVED_DATE = '2026-09-02'

function schedule(
  date: string,
  availableDates: string[],
  marker: string,
): MovieShowtimesResponse {
  return {
    discovery: {
      window: {
        from: REQUESTED_DATE,
        through: '2026-09-07',
        timezone: 'Europe/Paris',
      },
      cities: [
        {
          name: 'Paris & proche',
          slug: 'paris & proche',
          theater_count: 2,
          showtime_count: 9,
        },
      ],
    },
    catalog_revision: 'r1',
    available_languages: [],
    available_formats: [],
    pagination: { page: 1, page_size: 10, total: 0, has_more: false },
    release_status: 'showing',
    movie: {
      slug: 'film-1',
      title: marker,
      original_language: null,
      runtime_minutes: 100,
      updated_at: `${date}T00:00:00Z`,
      poster_url: null,
      tmdb_id: null,
      imdb_id: null,
      metacritic_id: null,
      senscritique_id: null,
      overview: null,
      release_date: date,
      french_release_date: null,
      genres: [],
    },
    backdrop_url: null,
    date,
    currently_screened: true,
    available_dates: availableDates,
    theaters: [],
  }
}

test('configured SSR uses one bundle request for a date already available', async () => {
  const calls: string[] = []
  const scoped = schedule(REQUESTED_DATE, [REQUESTED_DATE], 'Paris')
  const nationwide = schedule(REQUESTED_DATE, [REQUESTED_DATE], 'France')
  const result = await loadInitialFilmSchedule({
    requestedDate: REQUESTED_DATE,
    today: REQUESTED_DATE,
    fetchScoped: async () => {
      throw new Error('public scoped request used')
    },
    fetchNationwide: async () => {
      throw new Error('public nationwide request used')
    },
    fetchBundle: async (date) => {
      calls.push(date)
      return { scoped, nationwide }
    },
  })

  assert.deepEqual(calls, [REQUESTED_DATE])
  assert.deepEqual(result, { scoped, nationwide, selectedDate: REQUESTED_DATE })
})

test('configured SSR keeps the fallback date chosen by its only bundle request', async () => {
  const calls: string[] = []
  const finalScoped = schedule(RESOLVED_DATE, [RESOLVED_DATE], 'Final Paris')
  const finalNationwide = schedule(
    RESOLVED_DATE,
    [RESOLVED_DATE],
    'Final France',
  )
  const result = await loadInitialFilmSchedule({
    requestedDate: REQUESTED_DATE,
    today: REQUESTED_DATE,
    fetchScoped: async () => {
      throw new Error('public scoped request used')
    },
    fetchNationwide: async () => {
      throw new Error('public nationwide request used')
    },
    fetchBundle: async (date) => {
      calls.push(date)
      return { scoped: finalScoped, nationwide: finalNationwide }
    },
  })

  assert.deepEqual(calls, [REQUESTED_DATE])
  assert.deepEqual(result, {
    scoped: finalScoped,
    nationwide: finalNationwide,
    selectedDate: RESOLVED_DATE,
  })
})

test('configured SSR selects today when no screening is left', async () => {
  const calls: string[] = []
  const ended = schedule('2026-08-20', ['2026-08-20'], 'France')
  const result = await loadInitialFilmSchedule({
    requestedDate: '2026-08-20',
    today: REQUESTED_DATE,
    fetchNationwide: async () => {
      throw new Error('public nationwide request used')
    },
    fetchBundle: async (date) => {
      calls.push(date)
      return { scoped: ended, nationwide: ended }
    },
  })

  assert.deepEqual(calls, ['2026-08-20'])
  assert.equal(result.selectedDate, REQUESTED_DATE)
})

test('public filtered fallback preserves independent scoped and nationwide evidence', async () => {
  const calls: string[] = []
  const initialScoped = schedule(
    REQUESTED_DATE,
    [RESOLVED_DATE],
    'Initial Paris',
  )
  const finalScoped = schedule(RESOLVED_DATE, [RESOLVED_DATE], 'Final Paris')
  const finalNationwide = schedule(
    RESOLVED_DATE,
    [RESOLVED_DATE],
    'Final France',
  )
  const result = await loadInitialFilmSchedule({
    requestedDate: REQUESTED_DATE,
    today: REQUESTED_DATE,
    fetchScoped: async (date) => {
      calls.push(`scoped:${date}`)
      return date === REQUESTED_DATE ? initialScoped : finalScoped
    },
    fetchNationwide: async (date) => {
      calls.push(`nationwide:${date}`)
      return date === REQUESTED_DATE
        ? schedule(date, [RESOLVED_DATE], 'Discarded France')
        : finalNationwide
    },
  })

  assert.deepEqual(calls, [
    `nationwide:${REQUESTED_DATE}`,
    `scoped:${REQUESTED_DATE}`,
    `scoped:${RESOLVED_DATE}`,
    `nationwide:${RESOLVED_DATE}`,
  ])
  assert.deepEqual(result, {
    scoped: finalScoped,
    nationwide: finalNationwide,
    selectedDate: RESOLVED_DATE,
  })
})

test('distinct public filters load scoped and neutral nationwide responses', async () => {
  const calls: string[] = []
  const scoped = schedule(REQUESTED_DATE, [REQUESTED_DATE], 'Paris')
  const nationwide = schedule(REQUESTED_DATE, [REQUESTED_DATE], 'France')
  await loadInitialFilmSchedule({
    requestedDate: REQUESTED_DATE,
    today: REQUESTED_DATE,
    fetchScoped: async (date) => {
      calls.push(`scoped:${date}`)
      return scoped
    },
    fetchNationwide: async (date) => {
      calls.push(`nationwide:${date}`)
      return nationwide
    },
  })
  assert.deepEqual(calls, [
    `nationwide:${REQUESTED_DATE}`,
    `scoped:${REQUESTED_DATE}`,
  ])
})

test('blank-secret nationwide failure preserves resolved-date upstream error behavior', async () => {
  const upstreamCause = Object.assign(new Error('upstream unavailable'), {
    status: 502,
  })
  await assert.rejects(
    loadInitialFilmSchedule({
      requestedDate: REQUESTED_DATE,
      today: REQUESTED_DATE,
      fetchScoped: async (date) => schedule(date, [RESOLVED_DATE], 'Paris'),
      fetchNationwide: async (date) => {
        if (date === REQUESTED_DATE)
          return schedule(date, [RESOLVED_DATE], 'Discarded France')
        throw upstreamCause
      },
    }),
    (error) =>
      error instanceof NationwideInitialScheduleError &&
      error.selectedDate === RESOLVED_DATE &&
      error.upstreamCause === upstreamCause,
  )
})

test('client evidence-only loading resolves fallback dates without fetching Paris', async () => {
  const calls: string[] = []
  const result = await loadInitialFilmSchedule({
    requestedDate: REQUESTED_DATE,
    today: REQUESTED_DATE,
    fetchNationwide: async (date) => {
      calls.push(date)
      return schedule(date, [RESOLVED_DATE], 'France')
    },
  })
  assert.deepEqual(calls, [REQUESTED_DATE, RESOLVED_DATE])
  assert.equal(result.selectedDate, RESOLVED_DATE)
  assert.equal(result.nationwide.date, RESOLVED_DATE)
  assert.deepEqual(result.scoped.theaters, [])
})
