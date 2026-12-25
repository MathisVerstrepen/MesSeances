import { computed, reactive, readonly, ref } from 'vue'
import type {
  AdminSaveSyncScheduleRequest,
  AdminSyncResponse,
  AdminSyncScheduleItem,
  AdminSyncSchedulesResponse,
  AdminSyncScheduleTarget,
} from '../types/api.ts'
import type { AdminSyncScheduleEntry } from '../utils/adminSyncSchedulePlan.ts'
import {
  adminSyncScheduleDraftFingerprint,
  adminSyncScheduleDraftFromItem,
  blankAdminSyncScheduleDraft,
  buildAdminSyncScheduleRequest,
  isAdminSyncScheduleTargetAvailable,
  validateAdminSyncScheduleDraft,
  type AdminSyncScheduleDraft,
} from '../utils/adminSyncSchedules.ts'
import {
  getApiErrorStatus,
  getFrenchAdminApiError,
} from './useMesSeancesApi.ts'

export const SYNC_SCHEDULES_REFRESH_DELAY = 60_000

interface SyncSchedulesApi {
  adminSyncSchedules: () => Promise<AdminSyncSchedulesResponse>
  adminSyncStatus: () => Promise<AdminSyncResponse>
  adminCreateSyncSchedule: (
    target: AdminSyncScheduleTarget,
    input: AdminSaveSyncScheduleRequest,
  ) => Promise<AdminSyncScheduleItem>
  adminUpdateSyncSchedule: (
    target: AdminSyncScheduleTarget,
    id: string,
    input: AdminSaveSyncScheduleRequest,
  ) => Promise<AdminSyncScheduleItem>
  adminDeleteSyncSchedule: (
    target: AdminSyncScheduleTarget,
    id: string,
  ) => Promise<void>
}

export interface SaveResult {
  saved: number
  refused: number
}

/** The schedules, their unsaved changes and the single save of the page. */
export function useAdminSyncSchedules(api: SyncSchedulesApi) {
  const entries = ref<AdminSyncScheduleEntry[]>([])
  const availableTargets = ref<AdminSyncScheduleTarget[]>([])
  const loaded = ref(false)
  const loading = ref(false)
  const loadError = ref('')
  const syncStatus = ref<AdminSyncResponse | null>(null)
  const syncStatusError = ref('')
  const saving = ref(false)
  const saveResult = ref<SaveResult | null>(null)
  const pendingEntries = computed(() =>
    entries.value.filter((entry) => entry.dirty || entry.removed),
  )
  let disposed = false
  let nextKey = 0
  /** Changes with every edit, so that a late answer never overwrites one. */
  let version = 0

  function newEntry(
    target: AdminSyncScheduleTarget,
    persisted: AdminSyncScheduleItem | null,
    draft: AdminSyncScheduleDraft,
  ): AdminSyncScheduleEntry {
    nextKey += 1
    return reactive({
      key: persisted ? `schedule-${persisted.id}` : `new-${nextKey}`,
      target,
      persisted,
      draft,
      dirty: persisted === null,
      removed: false,
      error: '',
    })
  }

  function markDirty(entry: AdminSyncScheduleEntry) {
    entry.dirty =
      entry.persisted === null ||
      adminSyncScheduleDraftFingerprint(entry.draft) !==
        adminSyncScheduleDraftFingerprint(
          adminSyncScheduleDraftFromItem(entry.persisted),
        )
  }

  function touch() {
    version += 1
    saveResult.value = null
  }

  function applyList(response: AdminSyncSchedulesResponse) {
    availableTargets.value = [...response.available_targets]
    const known = new Map(
      entries.value.map((entry) => [entry.persisted?.id, entry]),
    )
    const listed = new Set<string>()
    const next = response.schedules.map((item) => {
      listed.add(item.id)
      const entry = known.get(item.id)
      if (!entry)
        return newEntry(item.target, item, adminSyncScheduleDraftFromItem(item))
      entry.persisted = item
      if (!entry.dirty) entry.draft = adminSyncScheduleDraftFromItem(item)
      markDirty(entry)
      return entry
    })
    // A pending change stays, even on a schedule deleted from elsewhere.
    entries.value = [
      ...next,
      ...entries.value.filter(
        (entry) =>
          entry.dirty && (!entry.persisted || !listed.has(entry.persisted.id)),
      ),
    ]
  }

  async function load() {
    if (loading.value || saving.value || disposed) return
    loading.value = true
    const started = version
    try {
      const response = await api.adminSyncSchedules()
      if (disposed || started !== version) return
      applyList(response)
      loaded.value = true
      loadError.value = ''
    } catch {
      if (disposed) return
      loadError.value =
        'Les planifications n’ont pas pu être chargées. Le service est temporairement indisponible. Réessayez.'
    } finally {
      loading.value = false
    }
  }

  /** Last runs of the sources without a schedule. */
  async function loadSyncStatus() {
    try {
      const response = await api.adminSyncStatus()
      if (disposed) return
      syncStatus.value = response
      syncStatusError.value = ''
    } catch (error) {
      if (disposed) return
      syncStatusError.value = getFrenchAdminApiError(error)
    }
  }

  /** Reloads everything, unless a change is waiting to be saved. */
  async function refresh() {
    if (pendingEntries.value.length) return
    saveResult.value = null
    await Promise.all([load(), loadSyncStatus()])
  }

  function isAvailable(target: AdminSyncScheduleTarget): boolean {
    return isAdminSyncScheduleTargetAvailable(target, availableTargets.value)
  }

  /** A disabled schedule of an unavailable source cannot be enabled. */
  function canToggle(entry: AdminSyncScheduleEntry): boolean {
    return (
      !saving.value &&
      !entry.removed &&
      (entry.draft.enabled || isAvailable(entry.target))
    )
  }

  function edit(
    entry: AdminSyncScheduleEntry,
    changes: Partial<AdminSyncScheduleDraft>,
  ) {
    if (saving.value || entry.removed) return
    if (changes.enabled && !canToggle(entry)) return
    touch()
    entry.draft = { ...entry.draft, ...changes }
    entry.error = ''
    markDirty(entry)
  }

  function add(
    target: AdminSyncScheduleTarget,
    time = '',
  ): AdminSyncScheduleEntry | null {
    if (saving.value) return null
    touch()
    const entry = newEntry(target, null, {
      ...blankAdminSyncScheduleDraft(),
      time,
    })
    entries.value.push(entry)
    return entry
  }

  /** Deletion waits for the save; a schedule never saved just goes away. */
  function remove(entry: AdminSyncScheduleEntry) {
    if (saving.value) return
    touch()
    if (entry.persisted) {
      entry.removed = true
      entry.error = ''
    } else {
      entries.value = entries.value.filter((other) => other.key !== entry.key)
    }
  }

  /** Forgets the pending changes of one schedule. */
  function restore(entry: AdminSyncScheduleEntry) {
    if (!entry.persisted) {
      remove(entry)
      return
    }
    if (saving.value) return
    touch()
    entry.draft = adminSyncScheduleDraftFromItem(entry.persisted)
    entry.removed = false
    entry.dirty = false
    entry.error = ''
  }

  function restoreAll() {
    for (const entry of pendingEntries.value) restore(entry)
  }

  async function saveEntry(entry: AdminSyncScheduleEntry): Promise<void> {
    if (entry.removed && entry.persisted) {
      try {
        await api.adminDeleteSyncSchedule(entry.target, entry.persisted.id)
      } catch (error) {
        // Already deleted from elsewhere: that is what was asked for.
        if (getApiErrorStatus(error) !== 404) throw error
      }
      if (!disposed)
        entries.value = entries.value.filter((other) => other.key !== entry.key)
      return
    }
    const request = buildAdminSyncScheduleRequest(entry.draft)
    const saved = entry.persisted
      ? await api.adminUpdateSyncSchedule(
          entry.target,
          entry.persisted.id,
          request,
        )
      : await api.adminCreateSyncSchedule(entry.target, request)
    // The history only comes with the list.
    entry.persisted = { ...saved, history: entry.persisted?.history }
    entry.draft = adminSyncScheduleDraftFromItem(saved)
    entry.dirty = false
  }

  function refusal(entry: AdminSyncScheduleEntry): string {
    if (entry.removed) return ''
    const { errors, valid } = validateAdminSyncScheduleDraft(entry.draft)
    if (!valid) return errors.time ?? errors.weekdays ?? errors.expression ?? ''
    return entry.draft.enabled && !isAvailable(entry.target)
      ? 'Cette synchronisation est temporairement indisponible. Désactivez la planification pour l’enregistrer.'
      : ''
  }

  /**
   * One request per changed schedule, one after the other. A refused change
   * stays pending with its error and does not hold back the others.
   */
  async function save() {
    if (saving.value || disposed || !pendingEntries.value.length) return
    touch()
    saving.value = true
    const rank = (entry: AdminSyncScheduleEntry) =>
      entry.removed ? 0 : entry.persisted ? 1 : 2
    const waiting = [...pendingEntries.value].sort(
      (left, right) => rank(left) - rank(right),
    )
    const result: SaveResult = { saved: 0, refused: 0 }
    for (const entry of waiting) {
      entry.error = refusal(entry)
      if (entry.error) {
        result.refused += 1
        continue
      }
      try {
        await saveEntry(entry)
        result.saved += 1
      } catch (error) {
        entry.error = getFrenchAdminApiError(error)
        result.refused += 1
        // Nothing else can be saved once the session is over.
        if (getApiErrorStatus(error) === 401) break
      }
      if (disposed) return
    }
    saving.value = false
    saveResult.value = result
    if (result.saved) await load()
  }

  function dispose() {
    disposed = true
  }

  return {
    entries,
    availableTargets: readonly(availableTargets),
    loaded: readonly(loaded),
    loading: readonly(loading),
    loadError: readonly(loadError),
    syncStatus,
    syncStatusError: readonly(syncStatusError),
    saving: readonly(saving),
    saveResult: readonly(saveResult),
    pendingEntries,
    load,
    loadSyncStatus,
    refresh,
    canToggle,
    edit,
    add,
    remove,
    restore,
    restoreAll,
    save,
    dispose,
  }
}
