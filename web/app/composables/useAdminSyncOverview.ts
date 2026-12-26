import { computed, ref, shallowRef } from 'vue'
import type {
  AdminSyncCurrentResponse,
  AdminSyncOverviewResponse,
  AdminSyncResponse,
  AdminSyncSourceOverview,
  AdminSyncSourceRun,
  AdminSyncSourceRunsResponse,
  AdminSyncTarget,
  Provider,
} from '../types/api.ts'
import { resultsMark } from '../utils/adminSyncOverviewPlan.ts'
import { getFrenchAdminApiError } from './useMesSeancesApi.ts'

/** While something runs or waits. */
export const SYNC_ACTIVE_DELAY = 2000
/** Otherwise: a schedule may start at any time. */
export const SYNC_IDLE_DELAY = 15_000

interface SyncOverviewApi {
  adminCurrentSync: () => Promise<AdminSyncCurrentResponse>
  adminSyncOverview: () => Promise<AdminSyncOverviewResponse>
  adminSyncSourceRuns: (
    source: Provider,
  ) => Promise<AdminSyncSourceRunsResponse>
  adminStartSync: (target: AdminSyncTarget) => Promise<AdminSyncResponse>
}

interface Scheduler {
  set: (run: () => void, delay: number) => ReturnType<typeof setTimeout>
  clear: (timer: ReturnType<typeof setTimeout> | undefined) => void
}

const browserScheduler: Scheduler = {
  set: (run, delay) => setTimeout(run, delay),
  clear: (timer) => clearTimeout(timer),
}

/**
 * State of the sources, followed with a light request: the results are only
 * read again when a source has new ones.
 */
export function useAdminSyncOverview(
  api: SyncOverviewApi,
  scheduler = browserScheduler,
) {
  const sources = shallowRef<AdminSyncSourceOverview[]>([])
  const current = shallowRef<AdminSyncCurrentResponse | null>(null)
  const loaded = ref(false)
  const loading = ref(false)
  const loadError = ref('')
  const launching = ref(new Set<AdminSyncTarget>())
  const launchError = ref('')

  const openSource = ref<Provider | null>(null)
  const openRuns = shallowRef<AdminSyncSourceRun[] | null>(null)
  const runsError = ref('')

  const active = computed(
    () => Boolean(current.value?.job) || Boolean(current.value?.queue.length),
  )
  let following = false
  let disposed = false
  let timer: ReturnType<typeof setTimeout> | undefined
  /** What the displayed results were read for. */
  let shownMark: string | null = null
  /** A launch makes the answers already on their way obsolete. */
  let version = 0

  function plan() {
    scheduler.clear(timer)
    if (!following || disposed) return
    timer = scheduler.set(
      () => void refresh(),
      active.value ? SYNC_ACTIVE_DELAY : SYNC_IDLE_DELAY,
    )
  }

  async function loadRuns(source: Provider) {
    try {
      const { runs } = await api.adminSyncSourceRuns(source)
      if (disposed || openSource.value !== source) return
      openRuns.value = runs
      runsError.value = ''
    } catch (error) {
      if (disposed || openSource.value !== source) return
      runsError.value = getFrenchAdminApiError(error)
    }
  }

  /** The runs of the open source, read again with every new result. */
  function openSourceRuns(source: Provider | null) {
    if (openSource.value === source) return
    openSource.value = source
    openRuns.value = null
    runsError.value = ''
    if (source) void loadRuns(source)
  }

  async function refresh() {
    if (loading.value || disposed) return
    scheduler.clear(timer)
    loading.value = true
    const started = version
    try {
      const status = await api.adminCurrentSync()
      if (disposed) return
      if (started === version) current.value = status
      const mark = resultsMark(status)
      if (mark !== shownMark) {
        const overview = await api.adminSyncOverview()
        if (disposed) return
        sources.value = overview.sources
        shownMark = mark
        if (openSource.value) void loadRuns(openSource.value)
      }
      loaded.value = true
      loadError.value = ''
    } catch (error) {
      if (!disposed) loadError.value = getFrenchAdminApiError(error)
    } finally {
      loading.value = false
      plan()
    }
  }

  /** Starts at once, or waits its turn behind the running sync. */
  async function launch(target: AdminSyncTarget): Promise<boolean> {
    if (launching.value.has(target) || disposed) return false
    launching.value.add(target)
    launchError.value = ''
    try {
      const { job, queue } = await api.adminStartSync(target)
      if (disposed) return false
      version += 1
      current.value = {
        job,
        queue,
        retries: current.value?.retries ?? [],
        latest_run_id: current.value?.latest_run_id ?? null,
      }
      return true
    } catch (error) {
      if (!disposed) launchError.value = getFrenchAdminApiError(error)
      return false
    } finally {
      launching.value.delete(target)
      plan()
    }
  }

  function follow() {
    following = true
    void refresh()
  }

  /** A hidden page asks for nothing. */
  function pause() {
    following = false
    scheduler.clear(timer)
  }

  function dispose() {
    disposed = true
    pause()
  }

  return {
    sources,
    current,
    loaded,
    loading,
    loadError,
    launching,
    launchError,
    openRuns,
    runsError,
    openSourceRuns,
    retryRuns: () => {
      if (openSource.value) void loadRuns(openSource.value)
    },
    refresh,
    launch,
    follow,
    pause,
    dispose,
  }
}
