import type { LocationQuery } from 'vue-router'
import {
  adminTMDBMatchedSearch,
  adminTMDBMatchesTab,
  type AdminTMDBMatchesTab,
} from './adminTmdbMatches.ts'
import {
  enumQueryValue,
  mergeOwnedQuery,
  positiveSafeInteger,
  singularQueryValue,
} from './routeQuery.ts'

export const UNRESOLVED_FILTERS = [
  'all',
  'with',
  'without',
  'non_film',
] as const
export type UnresolvedFilter = (typeof UNRESOLVED_FILTERS)[number]

export interface AdminTMDBRouteState {
  tab: AdminTMDBMatchesTab
  filter: UnresolvedFilter
  /** Search and page of the matched films, both applied by the API. */
  search: string
  matchedPage: number
}

// `page`, `rejected_page` and `groups_page` came from the paged lists: an old
// link still opens the right tab, without them.
const OWNED_QUERY_KEYS = [
  'tab',
  'filter',
  'non_film',
  'q',
  'matched_page',
  'page',
  'rejected_page',
  'groups_page',
] as const

const MAX_MATCHED_PAGE = 1_000_000

export function parseAdminTMDBRoute(query: LocationQuery): AdminTMDBRouteState {
  const page = positiveSafeInteger(singularQueryValue(query.matched_page)) ?? 1
  return {
    tab: adminTMDBMatchesTab(singularQueryValue(query.tab)),
    filter:
      singularQueryValue(query.non_film) === '1'
        ? 'non_film'
        : (enumQueryValue(singularQueryValue(query.filter), [
            'with',
            'without',
          ]) ?? 'all'),
    search: adminTMDBMatchedSearch(singularQueryValue(query.q)),
    matchedPage: page <= MAX_MATCHED_PAGE ? page : 1,
  }
}

export function adminTMDBRouteQuery(
  query: LocationQuery,
  state: AdminTMDBRouteState,
): LocationQuery {
  return mergeOwnedQuery(query, OWNED_QUERY_KEYS, {
    tab: state.tab === 'unresolved' ? undefined : state.tab,
    filter:
      state.filter === 'with' || state.filter === 'without'
        ? state.filter
        : undefined,
    non_film: state.filter === 'non_film' ? '1' : undefined,
    q: state.search || undefined,
    matched_page: state.matchedPage > 1 ? String(state.matchedPage) : undefined,
  })
}
