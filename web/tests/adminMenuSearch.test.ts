import assert from 'node:assert/strict'
import test from 'node:test'
import type { AdminMovieItem, AdminTheater } from '../app/types/api.ts'
import {
  adminMenuCinema,
  adminMenuFilm,
  adminMenuPages,
  shareAdminMenuResults,
} from '../app/utils/adminMenuSearch.ts'

const values = {
  title: 'Les Lumières de la ville',
  runtime_minutes: 87,
  release_date: '1931-02-06',
  genres: [],
  overview: null,
  poster_url: null,
  backdrop_url: null,
  trailer_vf_youtube_key: null,
  trailer_vo_youtube_key: null,
  non_film: null,
}
const film: AdminMovieItem = {
  id: '3398',
  updated_at: '',
  showtime_count: 6,
  tmdb_id: 901,
  local_movie_id: null,
  automatic: values,
  values,
  overridden_fields: [],
}
const cinema: AdminTheater = {
  provider: 'ticketingcine',
  provider_theater_id: 'EMS0883',
  theater_id: 'ticketingcine-EMS0883',
  slug: '',
  name: 'Ciné Lumière',
  address: '',
  postal_code: '26100',
  city: 'Romans-sur-Isère',
  upcoming_showtimes: 30,
  image_revision: 0,
  image: null,
}

test('a film opens its record, and its identity where it is decided', () => {
  const result = adminMenuFilm(film)
  assert.equal(result.detail, '1931 · 6 séances')
  assert.equal(result.poster, null)
  assert.deepEqual(result.actions[0], {
    label: 'Métadonnées',
    to: {
      path: '/admin/movies',
      query: { q: 'Les Lumières de la ville', film: '3398' },
    },
  })
  const identity = (change: Partial<AdminMovieItem>) =>
    adminMenuFilm({ ...film, ...change }).actions[1]?.to.query
  assert.deepEqual(identity({}), { tab: 'matched', q: '901' })
  assert.deepEqual(identity({ tmdb_id: null }), { film: '3398' })
  assert.deepEqual(
    identity({ tmdb_id: null, local_movie_id: 'local-film-186' }),
    { tab: 'groups', film: 'local-film-186' },
  )
  assert.equal(
    adminMenuFilm({
      ...film,
      showtime_count: 0,
      values: { ...values, release_date: null },
    }).detail,
    'Aucune séance',
  )
})

test('a cinema opens its photo, its position, and its source when it has one', () => {
  const query = { cinema: 'ticketingcine-EMS0883' }
  const result = adminMenuCinema(cinema, ['ticketingcine'])
  assert.equal(result.detail, 'Romans-sur-Isère · TicketingCiné')
  assert.equal(result.poster, undefined)
  assert.deepEqual(result.actions, [
    {
      label: 'Sans photo',
      missing: true,
      to: { path: '/admin/cinemas', query },
    },
    { label: 'Position', to: { path: '/admin/theater-locations', query } },
    { label: 'Source', to: { path: '/admin/sync-sources', query } },
  ])
  const image = { url: '/x', width: 1, height: 1, size_bytes: 1 }
  assert.deepEqual(
    adminMenuCinema({ ...cinema, provider: 'pathe', image }, [
      'ticketingcine',
    ]).actions.map(({ label }) => label),
    ['Photo', 'Position'],
  )
})

test('pages come with a single action', () => {
  const { results, total } = adminMenuPages('plan')
  assert.equal(total, 1)
  assert.equal(results[0]?.title, 'Planification')
  assert.deepEqual(results[0]?.actions[0].to, { path: '/admin/sync-schedules' })
})

test('films and cinemas share the rows, each taking what the other leaves', () => {
  assert.deepEqual(shareAdminMenuResults(8, 8), { films: 4, cinemas: 4 })
  assert.deepEqual(shareAdminMenuResults(2, 8), { films: 2, cinemas: 6 })
  assert.deepEqual(shareAdminMenuResults(8, 1), { films: 7, cinemas: 1 })
  assert.deepEqual(shareAdminMenuResults(0, 0), { films: 0, cinemas: 0 })
})
