import type {
  AdminTheaterGeocodingJob,
  AdminTheaterPosition,
} from '~/types/api'

type Api = Pick<
  ReturnType<typeof useMesSeancesApi>,
  | 'adminTheaterPositions'
  | 'adminTheaterGeocodingStatus'
  | 'adminStartTheaterGeocoding'
>

export const GEOCODING_POLL_DELAY = 2000

/** Every cinema with its position, and the IGN run that fills the gaps. */
export function useAdminTheaterLocations(api: Api) {
  const items = shallowRef<AdminTheaterPosition[]>([])
  const loaded = ref(false)
  const loading = ref(false)
  const loadError = ref('')
  const job = ref<AdminTheaterGeocodingJob | null>(null)
  const jobLoaded = ref(false)
  const jobError = ref('')
  const starting = ref(false)
  /** The run that ended while the page was open. */
  const endedJobId = ref<string | null>(null)

  let disposed = false
  let loadId = 0
  let jobRequestId = 0
  let pollTimer: ReturnType<typeof setTimeout> | undefined

  async function load() {
    const id = ++loadId
    loading.value = true
    try {
      const response = await api.adminTheaterPositions()
      if (disposed || id !== loadId) return
      items.value = response.items
      loaded.value = true
      loadError.value = ''
    } catch (cause) {
      if (!disposed && id === loadId)
        loadError.value = getFrenchAdminApiError(cause)
    } finally {
      if (id === loadId) loading.value = false
    }
  }

  /** Shows a saved change at once; a list requested before it is forgotten. */
  function patch(id: string, change: Partial<AdminTheaterPosition>) {
    if (loading.value) {
      loadId += 1
      loading.value = false
    }
    items.value = items.value.map((item) =>
      item.theater_id === id ? { ...item, ...change } : item,
    )
  }

  function schedulePoll() {
    clearTimeout(pollTimer)
    if (disposed || job.value?.state !== 'running') return
    pollTimer = setTimeout(() => void loadJob(), GEOCODING_POLL_DELAY)
  }

  function applyJob(next: AdminTheaterGeocodingJob | null) {
    const wasRunning = job.value?.state === 'running'
    const isNew = jobLoaded.value && next?.id !== job.value?.id
    job.value = next
    jobLoaded.value = true
    jobError.value = ''
    if (!next || next.state === 'running' || !(wasRunning || isNew)) return
    endedJobId.value = next.id
    // A failed run may also have placed some cinemas.
    void load()
  }

  async function loadJob() {
    const id = ++jobRequestId
    clearTimeout(pollTimer)
    try {
      const response = await api.adminTheaterGeocodingStatus()
      if (!disposed && id === jobRequestId) applyJob(response.job)
    } catch (cause) {
      if (!disposed && id === jobRequestId)
        jobError.value = getFrenchAdminApiError(cause)
    } finally {
      if (id === jobRequestId) schedulePoll()
    }
  }

  async function start() {
    if (starting.value || job.value?.state === 'running') return
    const id = ++jobRequestId
    clearTimeout(pollTimer)
    starting.value = true
    jobError.value = ''
    try {
      const response = await api.adminStartTheaterGeocoding()
      if (!disposed && id === jobRequestId) applyJob(response.job)
    } catch (cause) {
      if (disposed) return
      // Started meanwhile, by a synchronization or another tab.
      if (getApiErrorStatus(cause) === 409) await loadJob()
      else jobError.value = getFrenchAdminApiError(cause)
    } finally {
      starting.value = false
      schedulePoll()
    }
  }

  function dispose() {
    disposed = true
    clearTimeout(pollTimer)
  }

  return {
    items,
    loaded,
    loading,
    loadError,
    job,
    jobLoaded,
    jobError,
    starting,
    endedJobId,
    load,
    patch,
    loadJob,
    start,
    dispose,
  }
}
