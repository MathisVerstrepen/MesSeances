import type { LocationQuery } from 'vue-router'
import type { Provider } from '../types/api.ts'
import type { AdminSyncSourceTab } from './adminSyncSources.ts'
import {
  enumQueryValue,
  mergeOwnedQuery,
  searchQueryValue,
  singularQueryValue,
} from './routeQuery.ts'
import { ADMIN_SYNC_SCHEDULE_PROVIDERS } from './adminSyncScheduleTargets.ts'

export interface AdminSyncSourceRouteState {
  connector: Provider | null
  tab: AdminSyncSourceTab
  search: string
  /** Public identifier of the cinema to open. */
  cinema: string
}

const TAB_VALUES = {
  echec: 'failed',
  'a-activer': 'new',
  'sans-seance': 'silent',
  desactives: 'disabled',
} as const satisfies Record<string, AdminSyncSourceTab>
const TABS = Object.entries(TAB_VALUES)
const CINEMA_ID = /^[A-Za-z0-9_-]{1,160}$/

export function parseAdminSyncSourceRoute(
  query: LocationQuery,
): AdminSyncSourceRouteState {
  const tab = singularQueryValue(query.etat)
  const cinema = singularQueryValue(query.cinema) ?? ''
  return {
    connector:
      enumQueryValue(
        singularQueryValue(query.source),
        ADMIN_SYNC_SCHEDULE_PROVIDERS,
      ) ?? null,
    tab: TABS.find(([value]) => value === tab)?.[1] ?? 'all',
    search: searchQueryValue(query.q),
    cinema: CINEMA_ID.test(cinema) ? cinema : '',
  }
}

export function adminSyncSourceRouteQuery(
  query: LocationQuery,
  state: AdminSyncSourceRouteState,
): LocationQuery {
  return mergeOwnedQuery(query, ['source', 'etat', 'q', 'cinema'], {
    source: state.connector ?? undefined,
    etat: TABS.find(([, tab]) => tab === state.tab)?.[0],
    q: state.search.trim() || undefined,
    cinema: state.cinema || undefined,
  })
}
