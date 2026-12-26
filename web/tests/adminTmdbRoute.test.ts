import assert from 'node:assert/strict'
import test from 'node:test'
import type {
  AdminLocalMovieGroup,
  AdminPendingMatch,
} from '../app/types/api.ts'
import {
  adminTMDBRouteQuery,
  findRequestedFilm,
  parseAdminTMDBRoute,
} from '../app/utils/adminTmdbRoute.ts'

test('reads the tab, filter, search and page of a link', () => {
  assert.deepEqual(parseAdminTMDBRoute({}), {
    tab: 'unresolved',
    filter: 'all',
    search: '',
    matchedPage: 1,
  })
  assert.deepEqual(
    parseAdminTMDBRoute({
      tab: 'matched',
      q: '  Alien_%  ',
      matched_page: '3',
      filter: 'without',
    }),
    { tab: 'matched', filter: 'without', search: 'Alien_%', matchedPage: 3 },
  )
  assert.equal(
    parseAdminTMDBRoute({ filter: 'with', non_film: '1' }).filter,
    'non_film',
  )
})

test('falls back on defaults for unusable values', () => {
  for (const matched_page of ['0', '-1', '1.5', 'x', '1000001', '99999999999'])
    assert.equal(
      parseAdminTMDBRoute({ matched_page }).matchedPage,
      1,
      matched_page,
    )
  assert.equal(parseAdminTMDBRoute({ tab: 'nope' }).tab, 'unresolved')
  assert.equal(parseAdminTMDBRoute({ filter: 'non_film' }).filter, 'all')
  assert.equal(parseAdminTMDBRoute({ non_film: '0' }).filter, 'all')
})

test('writes only what differs from the default and keeps foreign parameters', () => {
  const query = {
    page: '4',
    rejected_page: '2',
    groups_page: '7',
    non_film: '1',
    other: 'keep',
  }
  const state = parseAdminTMDBRoute(query)
  assert.deepEqual(adminTMDBRouteQuery(query, state), {
    non_film: '1',
    other: 'keep',
  })
  assert.deepEqual(
    adminTMDBRouteQuery(query, {
      tab: 'matched',
      filter: 'with',
      search: 'Alien',
      matchedPage: 2,
    }),
    {
      tab: 'matched',
      filter: 'with',
      q: 'Alien',
      matched_page: '2',
      other: 'keep',
    },
  )
})

test('finds the list of a film named by a link', () => {
  // SAFETY: the search only reads these identifiers.
  const match = (source_movie_id: string, movie_id?: string) =>
    ({
      source_provider: 'pathe',
      source_movie_id,
      movie_id,
    }) as AdminPendingMatch
  const lists = {
    unresolved: [match('dada', '12'), match('dada-vo', '12')],
    nonFilm: [match('karaoke', '40')],
    rejected: [match('opera')],
    // SAFETY: as above.
    groups: [{ local_movie_id: 'local-film-7' } as AdminLocalMovieGroup],
  }
  const found = (id: string) => {
    const film = findRequestedFilm(id, lists)
    return film && [film.tab, film.filter, film.key]
  }
  assert.deepEqual(found('pathe:dada-vo'), [
    'unresolved',
    'all',
    'pathe:dada-vo',
  ])
  assert.deepEqual(found('12'), ['unresolved', 'all', 'pathe:dada'])
  assert.deepEqual(found('40'), ['unresolved', 'non_film', 'pathe:karaoke'])
  assert.deepEqual(found('pathe:opera'), ['rejected', 'all', 'pathe:opera'])
  assert.deepEqual(found('local-film-7'), [
    'groups',
    'all',
    'group:local-film-7',
  ])
  assert.equal(found('pathe:parti'), null)
  assert.equal(found('undefined'), null)
})

test('the address drops the film once it is read', () => {
  const query = { film: 'pathe:dada', filter: 'with' }
  assert.deepEqual(adminTMDBRouteQuery(query, parseAdminTMDBRoute(query)), {
    filter: 'with',
  })
})
