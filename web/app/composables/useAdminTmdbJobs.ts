import type {
  AdminTMDBMetadataRefreshJob,
  AdminTMDBMetadataRefreshSummary,
  AdminTMDBRerunJob,
  AdminTMDBRerunSummary,
} from '~/types/api'
import {
  adminTMDBMetadataRefreshPresentation,
  adminTMDBRerunPresentation,
  shouldRefreshAdminTMDBMatchLists,
  shouldRefreshAdminTMDBRerunLists,
} from '~/utils/adminTmdbMatches'

const POLL_DELAY = 2000

interface TaskOptions<Job extends { state: string; started_at: string }, S> {
  start: () => Promise<{ job: Job | null }>
  status: () => Promise<{ job: Job | null }>
  present: (job: Job | null) => {
    running: boolean
    summary: S | null
    error: string
  }
  /** Whether a job seen running just ended in a way that changed the lists. */
  changedLists: (
    observedRunningStartedAt: string | null,
    job: Job | null,
    refreshed: ReadonlySet<string>,
  ) => boolean
  onListsChanged: () => void
}

/** A server job started from here or elsewhere, polled while it runs. */
function useServerTask<Job extends { state: string; started_at: string }, S>(
  options: TaskOptions<Job, S>,
) {
  const job = shallowRef<Job | null>(null)
  const summary = shallowRef<S | null>(null)
  const error = ref('')
  const starting = ref(false)
  const statusPending = ref(false)
  const running = computed(
    () => starting.value || job.value?.state === 'running',
  )
  const refreshed = new Set<string>()
  let observedRunningStartedAt: string | null = null
  let timer: ReturnType<typeof setTimeout> | undefined
  let mounted = true

  function schedule() {
    clearTimeout(timer)
    if (!mounted || job.value?.state !== 'running') return
    timer = setTimeout(() => void load(), POLL_DELAY)
  }

  function apply(next: Job | null) {
    const changed = options.changedLists(
      observedRunningStartedAt,
      next,
      refreshed,
    )
    const presentation = options.present(next)
    job.value = next
    summary.value = presentation.summary
    error.value = presentation.error
    observedRunningStartedAt = presentation.running
      ? (next?.started_at ?? null)
      : null
    if (changed && next) {
      refreshed.add(next.started_at)
      options.onListsChanged()
    }
  }

  async function load(): Promise<{ job: Job | null } | null> {
    if (statusPending.value) return null
    clearTimeout(timer)
    statusPending.value = true
    try {
      const response = await options.status()
      if (!mounted) return null
      apply(response.job)
      return response
    } catch (cause) {
      if (mounted) error.value = getFrenchAdminApiError(cause)
      return null
    } finally {
      statusPending.value = false
      schedule()
    }
  }

  async function start() {
    if (running.value || statusPending.value) return
    clearTimeout(timer)
    const previous = job.value?.started_at
    starting.value = true
    error.value = ''
    summary.value = null
    try {
      const response = await options.start()
      if (mounted) apply(response.job)
    } catch (cause) {
      if (!mounted) return
      const message = getFrenchAdminApiError(cause)
      // The job may run although the answer to its start was lost.
      const recovered = (await load())?.job
      if (!mounted || recovered?.state === 'running') return
      if (recovered && recovered.started_at !== previous) {
        if (!refreshed.has(recovered.started_at)) {
          refreshed.add(recovered.started_at)
          options.onListsChanged()
        }
        return
      }
      error.value = message
    } finally {
      starting.value = false
      schedule()
    }
  }

  onMounted(() => void load())
  onBeforeUnmount(() => {
    mounted = false
    clearTimeout(timer)
  })

  return { running, summary, error, statusPending, start }
}

/** The two TMDB jobs of the page: match again, and refresh the metadata. */
export function useAdminTmdbJobs(onListsChanged: () => void) {
  const api = useMesSeancesApi()
  const rerun = useServerTask<AdminTMDBRerunJob, AdminTMDBRerunSummary>({
    start: () => api.adminRerunTMDBMatches(),
    status: () => api.adminTMDBRerunStatus(),
    present: adminTMDBRerunPresentation,
    changedLists: shouldRefreshAdminTMDBRerunLists,
    onListsChanged,
  })
  const metadata = useServerTask<
    AdminTMDBMetadataRefreshJob,
    AdminTMDBMetadataRefreshSummary
  >({
    start: () => api.adminRefreshTMDBMetadata(),
    status: () => api.adminTMDBMetadataRefreshStatus(),
    present: adminTMDBMetadataRefreshPresentation,
    changedLists: shouldRefreshAdminTMDBMatchLists,
    onListsChanged,
  })
  const running = computed(() => rerun.running.value || metadata.running.value)
  return { rerun, metadata, running }
}

export type AdminTmdbJobs = ReturnType<typeof useAdminTmdbJobs>
