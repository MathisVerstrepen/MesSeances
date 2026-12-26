import { computed, ref, shallowRef } from 'vue'
import type {
  AdminSetSyncSourcesResponse,
  AdminSyncResponse,
  AdminSyncSchedulesResponse,
  AdminSyncSourceRef,
  AdminSyncSourceShowtimesResponse,
  AdminSyncSourcesResponse,
  Provider,
} from '../types/api.ts'
import { countLabel } from '../utils/adminTmdbReview.ts'
import {
  adminSyncSourceConnectors,
  buildAdminSyncSourceRows,
  type AdminSyncSourceRow,
} from '../utils/adminSyncSources.ts'
import { getFrenchAdminApiError } from './useMesSeancesApi.ts'

/** Delay between two readings of the sync state, busy or not. */
export const SYNC_ACTIVE_DELAY = 5_000
export const SYNC_IDLE_DELAY = 60_000

export interface AdminSyncSourcesApi {
  adminSyncSources: () => Promise<AdminSyncSourcesResponse>
  adminSyncSourceShowtimes: () => Promise<AdminSyncSourceShowtimesResponse>
  adminSetSyncSources: (
    sources: readonly AdminSyncSourceRef[],
    enabled: boolean,
  ) => Promise<AdminSetSyncSourcesResponse>
  adminSyncStatus: () => Promise<AdminSyncResponse>
  adminSyncSchedules: () => Promise<AdminSyncSchedulesResponse>
  adminQueueSync: (target: Provider) => Promise<AdminSyncResponse>
}

export interface AdminSyncSourceAction {
  /** Cinemas to change; none for a plain relaunch. */
  rows: readonly AdminSyncSourceRow[]
  enabled: boolean
  /** Connectors to sync afterwards, one after the other. */
  launches: readonly Provider[]
}

export type AdminSyncSourceActivity = 'running' | 'queued'

/** The sources, their showtimes, the running syncs and the actions on them. */
export function useAdminSyncSources(api: AdminSyncSourcesApi) {
  const response = shallowRef<AdminSyncSourcesResponse | null>(null)
  const showtimes = shallowRef<AdminSyncSourceShowtimesResponse | null>(null)
  const sync = shallowRef<AdminSyncResponse | null>(null)
  const nextRuns = shallowRef(new Map<string, string>())
  const loading = ref(false)
  const loadError = ref('')
  const actionError = ref('')
  const notice = ref('')
  const busy = ref(false)

  const rows = computed(() =>
    response.value ? buildAdminSyncSourceRows(response.value) : [],
  )
  const connectors = computed(() =>
    adminSyncSourceConnectors(rows.value, response.value?.connectors ?? []),
  )
  const activity = computed(() => {
    const states = new Map<string, AdminSyncSourceActivity>()
    for (const { provider } of connectors.value) {
      const state = sync.value?.job?.providers[provider]?.state
      if (state === 'running') states.set(provider, 'running')
      else if (
        state === 'pending' ||
        sync.value?.queue.some(
          ({ target }) => target === provider || target === 'all',
        )
      )
        states.set(provider, 'queued')
    }
    return states
  })
  const syncing = computed(
    () => !!sync.value && (!!sync.value.job || sync.value.queue.length > 0),
  )

  async function loadShowtimes() {
    try {
      showtimes.value = await api.adminSyncSourceShowtimes()
    } catch {
      // The table stays useful without its bars.
    }
  }

  async function loadNextRuns() {
    try {
      const { schedules } = await api.adminSyncSchedules()
      const next = new Map<string, string>()
      for (const { target, enabled, next_runs } of schedules) {
        const [run] = enabled ? next_runs : []
        const known = next.get(target)
        if (run && (!known || Date.parse(run) < Date.parse(known)))
          next.set(target, run)
      }
      nextRuns.value = next
    } catch {
      // Only one line of the selection panel depends on it.
    }
  }

  /** Reads the list again, then its showtimes without holding the list back. */
  async function load() {
    loading.value = true
    try {
      response.value = await api.adminSyncSources()
      loadError.value = ''
      void loadShowtimes()
    } catch (error) {
      loadError.value = getFrenchAdminApiError(error)
    } finally {
      loading.value = false
    }
  }

  function applySync(next: AdminSyncResponse) {
    const previous = sync.value
    sync.value = next
    if (previous && next.runs[0]?.id !== previous.runs[0]?.id) void load()
  }

  async function readSync() {
    try {
      applySync(await api.adminSyncStatus())
    } catch {
      // Read again at the next delay.
    }
  }

  async function change({ rows: changed, enabled }: AdminSyncSourceAction) {
    if (!changed.length) return ''
    const { updated } = await api.adminSetSyncSources(
      changed.map(({ provider, key }) => ({ provider, key })),
      enabled,
    )
    const verb = enabled ? 'activé' : 'désactivé'
    return changed.length === 1
      ? `${changed[0]?.name} ${verb}`
      : `${countLabel(updated, 'cinéma')} ${verb}${updated > 1 ? 's' : ''}`
  }

  /** Changes the cinemas, then launches the syncs. True when all went well. */
  async function run(action: AdminSyncSourceAction): Promise<boolean> {
    if (busy.value) return false
    busy.value = true
    actionError.value = ''
    notice.value = ''
    const done: string[] = []
    let launched = 0
    let succeeded = false
    try {
      const changed = await change(action)
      if (changed) done.push(changed)
      for (const provider of action.launches) {
        applySync(await api.adminQueueSync(provider))
        launched += 1
      }
      succeeded = true
    } catch (error) {
      actionError.value = getFrenchAdminApiError(error)
    }
    if (launched)
      done.push(
        `${countLabel(launched, 'synchronisation')} lancée${launched > 1 ? 's' : ''}`,
      )
    await load()
    notice.value = done.join(' · ')
    busy.value = false
    return succeeded
  }

  return {
    response,
    showtimes,
    nextRuns,
    loading,
    loadError,
    actionError,
    notice,
    busy,
    rows,
    connectors,
    activity,
    syncing,
    load,
    loadNextRuns,
    readSync,
    run,
  }
}
