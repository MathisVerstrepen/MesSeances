import assert from 'node:assert/strict'
import test from 'node:test'
import {
  adminTMDBRouteQuery,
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
