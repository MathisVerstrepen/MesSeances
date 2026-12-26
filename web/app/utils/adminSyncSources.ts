import type {
  AdminSyncConnector,
  AdminSyncConnectorFailure,
  AdminSyncSource,
  AdminSyncSourceTheater,
  AdminSyncSourcesResponse,
  Provider,
} from '../types/api.ts'
import { ADMIN_SYNC_SCHEDULE_TARGET_LABELS } from './adminSyncScheduleTargets.ts'

/** Order of the connectors on the page, the largest first. */
const CONNECTOR_ORDER: readonly Provider[] = [
  'ticketingcine',
  'webedia',
  'cinedigital',
  'scare',
  'cotecine',
  'arinasoft',
  'notrebilletterie',
  'cinemasites',
]
const connectorOrder = (provider: Provider) => {
  const index = CONNECTOR_ORDER.indexOf(provider)
  return index < 0 ? CONNECTOR_ORDER.length : index
}
const DAY_MS = 86_400_000
/** A first showtime this far away, in days, is announced as a reopening. */
const REOPENING_DAYS = 7

export type AdminSyncSourceState =
  | 'blocked'
  | 'new'
  | 'silent'
  | 'waiting'
  | 'disabled'
  | 'reopening'
  | 'chain'
  | 'active'

export type AdminSyncSourceTab =
  | 'all'
  | 'failed'
  | 'new'
  | 'silent'
  | 'disabled'

export interface AdminSyncSourceRow {
  /** Public identifier of the cinema, published or not. */
  id: string
  provider: Provider
  connector: string
  key: string
  name: string
  city: string
  citySlug: string
  address: string
  website: string
  /** Host of the website, without its protocol. */
  site: string
  cncId: string
  enabled: boolean
  /** Last change of the activation; empty for a chain. */
  changedAt: string
  published: boolean
  upcoming: number
  firstDate: string | null
  lastDate: string | null
  lastPastDate: string | null
  state: AdminSyncSourceState
  /** Text of the state column; empty for a cinema without anything to say. */
  stateLabel: string
  searchText: string
}

export interface AdminSyncSourceConnector {
  provider: Provider
  label: string
  total: number
  enabled: number
  added: number
  silent: number
  /** Failures since the last success, newest first. */
  failures: AdminSyncConnectorFailure[]
  lastRunAt: string | null
  lastSuccessAt: string | null
  medianSeconds: number | null
}

export function adminSyncSourceProviderLabel(provider: Provider): string {
  return ADMIN_SYNC_SCHEDULE_TARGET_LABELS[provider]
}

function normalized(value: string): string {
  return value
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .replaceAll('’', "'")
    .toLocaleLowerCase('fr-FR')
}

/** Sources are named « Cinéma (Ville) »; the city has its own column. */
function nameWithoutCity(name: string): string {
  return name.replace(/(\S)\s*\([^()]*\)$/, '$1')
}

function websiteHost(website: string): string {
  if (!URL.canParse(website)) return ''
  const { host, pathname } = new URL(website)
  return `${host}${pathname === '/' ? '' : pathname.replace(/\/$/, '')}`
}

export function daysBetween(from: string, to: string): number {
  return Math.round((Date.parse(to) - Date.parse(from)) / DAY_MS)
}

const parisDay = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Europe/Paris' })

/** `2026-12-24` for an instant, in Paris. */
export function parisDate(instant: string): string {
  return parisDay.format(new Date(instant))
}

/** `24/12`, or `24/12/28` for a date more than a year away. */
export function shortSourceDate(date: string | null, today = ''): string {
  if (!date) return '—'
  const [year = '', month = '', day = ''] = date.split('-')
  const far = today !== '' && daysBetween(today, date) > 365
  return `${day}/${month}${far ? `/${year.slice(2)}` : ''}`
}

/** `24/12/2026`. */
export function longSourceDate(date: string | null): string {
  return date ? date.split('-').reverse().join('/') : '—'
}

function sourceState(
  source: AdminSyncSource,
  connector: AdminSyncConnector | undefined,
  today: string,
): Pick<AdminSyncSourceRow, 'state' | 'stateLabel'> {
  const { theater, enabled } = source
  if (!enabled)
    return Date.parse(source.created_at) === Date.parse(source.updated_at)
      ? { state: 'new', stateLabel: 'À activer' }
      : { state: 'disabled', stateLabel: 'Désactivé' }
  if (connector?.failures[0]?.source_key === source.key)
    return {
      state: 'blocked',
      stateLabel: `Bloque ${adminSyncSourceProviderLabel(source.provider)}`,
    }
  if (theater?.upcoming_showtimes) {
    const first = theater.first_upcoming_date
    return first && daysBetween(today, first) >= REOPENING_DAYS
      ? {
          state: 'reopening',
          stateLabel: `Reprise le ${shortSourceDate(first, today)}`,
        }
      : { state: 'active', stateLabel: '' }
  }
  const success = connector?.last_success_at
  if (!success || Date.parse(source.updated_at) > Date.parse(success))
    return { state: 'waiting', stateLabel: 'Attend la synchro' }
  if (theater?.last_past_date)
    return {
      state: 'silent',
      stateLabel: `Sans séance · ${shortSourceDate(theater.last_past_date)}`,
    }
  const age = daysBetween(parisDate(source.updated_at), today)
  return {
    state: 'silent',
    stateLabel: `${theater ? 'Jamais de séance' : 'Non publié'} · ${age} j`,
  }
}

function programme(theater: AdminSyncSourceTheater | undefined) {
  return {
    published: theater !== undefined,
    upcoming: theater?.upcoming_showtimes ?? 0,
    firstDate: theater?.first_upcoming_date ?? null,
    lastDate: theater?.last_upcoming_date ?? null,
    lastPastDate: theater?.last_past_date ?? null,
  }
}

/** Every source and, after them, every cinema of the chains. */
export function buildAdminSyncSourceRows(
  response: AdminSyncSourcesResponse,
): AdminSyncSourceRow[] {
  const connectors = new Map(
    response.connectors.map((connector) => [connector.provider, connector]),
  )
  const sources = response.sources.map((source): AdminSyncSourceRow => {
    const { provider, key, city, website = '', cnc_id = '' } = source
    return {
      id: `${provider}-${key}`,
      provider,
      connector: adminSyncSourceProviderLabel(provider),
      key,
      name: nameWithoutCity(source.name) || key,
      city,
      citySlug: source.city_slug,
      address: source.address ?? '',
      website,
      site: websiteHost(website),
      cncId: cnc_id,
      enabled: source.enabled,
      changedAt: source.updated_at,
      ...programme(source.theater),
      ...sourceState(source, connectors.get(provider), response.today),
      searchText: normalized(`${source.name} ${city} ${key} ${cnc_id}`),
    }
  })
  const chains = response.chains.map((chain): AdminSyncSourceRow => {
    const { provider, city, theater } = chain
    return {
      id: theater.id,
      provider,
      connector: adminSyncSourceProviderLabel(provider),
      key: theater.id.slice(provider.length + 1),
      name: theater.name,
      city,
      citySlug: chain.city_slug,
      address: chain.address,
      website: '',
      site: '',
      cncId: '',
      enabled: true,
      changedAt: '',
      ...programme(theater),
      state: 'chain',
      stateLabel: 'Toujours actif',
      searchText: normalized(`${theater.name} ${city} ${theater.id}`),
    }
  })
  return [...sources, ...chains]
}

export function adminSyncSourceConnectors(
  rows: readonly AdminSyncSourceRow[],
  connectors: readonly AdminSyncConnector[],
): AdminSyncSourceConnector[] {
  return connectors
    .map((connector) => {
      const { provider } = connector
      const own = rows.filter(
        (row) => row.provider === provider && row.state !== 'chain',
      )
      const count = (state: AdminSyncSourceState) =>
        own.filter((row) => row.state === state).length
      return {
        provider,
        label: adminSyncSourceProviderLabel(provider),
        total: own.length,
        enabled: own.filter((row) => row.enabled).length,
        added: count('new'),
        silent: count('silent'),
        failures: connector.failures,
        lastRunAt: connector.last_run_at,
        lastSuccessAt: connector.last_success_at,
        medianSeconds: connector.median_duration_seconds,
      }
    })
    .sort(
      (left, right) =>
        connectorOrder(left.provider) - connectorOrder(right.provider),
    )
}

/**
 * The rows of a connector matching every word of the search. The chains only
 * answer a search over every connector: nothing can be done on them.
 */
export function filterAdminSyncSourceRows(
  rows: readonly AdminSyncSourceRow[],
  connector: Provider | null,
  search: string,
): AdminSyncSourceRow[] {
  const words = normalized(search).split(/\s+/).filter(Boolean)
  return rows.filter(
    (row) =>
      (connector
        ? row.provider === connector && row.state !== 'chain'
        : words.length > 0 || row.state !== 'chain') &&
      words.every((word) => row.searchText.includes(word)),
  )
}

const TAB_STATES = {
  failed: 'blocked',
  new: 'new',
  silent: 'silent',
  disabled: 'disabled',
} satisfies Record<Exclude<AdminSyncSourceTab, 'all'>, AdminSyncSourceState>

export function matchesAdminSyncSourceTab(
  row: AdminSyncSourceRow,
  tab: AdminSyncSourceTab,
): boolean {
  return tab === 'all' || row.state === TAB_STATES[tab]
}

function rank({ state }: AdminSyncSourceRow): number {
  if (state === 'blocked') return 0
  if (state === 'new') return 1
  if (state === 'silent') return 2
  return state === 'chain' ? 4 : 3
}

const collator = new Intl.Collator('fr', { ignorePunctuation: true })

function compareRows(left: AdminSyncSourceRow, right: AdminSyncSourceRow) {
  const byRank = rank(left) - rank(right)
  if (byRank) return byRank
  if (left.state === 'new')
    return (
      connectorOrder(left.provider) - connectorOrder(right.provider) ||
      collator.compare(left.name, right.name)
    )
  if (left.state === 'silent') {
    // The last to have stopped first, then the oldest without any showtime.
    const byDate = (right.lastPastDate ?? '').localeCompare(
      left.lastPastDate ?? '',
    )
    if (byDate) return byDate
    if (!left.lastPastDate && left.changedAt !== right.changedAt)
      return Date.parse(left.changedAt) - Date.parse(right.changedAt)
  }
  return (
    collator.compare(left.name, right.name) ||
    collator.compare(left.city, right.city)
  )
}

/** What needs attention first, then by name. */
export function sortAdminSyncSourceRows(
  rows: readonly AdminSyncSourceRow[],
): AdminSyncSourceRow[] {
  return [...rows].sort(compareRows)
}

/** Rows followed by a thick line: the last of each group needing attention. */
export function adminSyncSourceSeparators(
  rows: readonly AdminSyncSourceRow[],
): Set<string> {
  const separators = new Set<string>()
  rows.forEach((row, index) => {
    const next = rows[index + 1]
    if (next && rank(row) < 3 && rank(row) !== rank(next))
      separators.add(row.id)
  })
  return separators
}

/** Published cinemas by city, by name. */
export function publishedCinemasByCity(
  rows: readonly AdminSyncSourceRow[],
): Map<string, AdminSyncSourceRow[]> {
  const cities = new Map<string, AdminSyncSourceRow[]>()
  for (const row of rows) {
    if (!row.published) continue
    const city = cities.get(row.citySlug)
    if (city) city.push(row)
    else cities.set(row.citySlug, [row])
  }
  for (const city of cities.values())
    city.sort((left, right) => collator.compare(left.name, right.name))
  return cities
}
