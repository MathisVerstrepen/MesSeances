import { computed, ref, shallowRef } from 'vue'
import type {
  AdminTheater,
  AdminTheaterImageResult,
  AdminTheatersResponse,
} from '../types/api.ts'

export interface AdminCinemasOptions {
  load: (signal: AbortSignal) => Promise<AdminTheatersResponse>
  errorMessage: (cause: unknown) => string
}

/** Every cinema with its photo, read once and kept up to date by the page. */
export function useAdminCinemas(options: AdminCinemasOptions) {
  const items = shallowRef<AdminTheater[]>([])
  const importsEnabled = ref(false)
  const loaded = ref(false)
  const loading = ref(false)
  const error = ref('')
  const byId = computed(
    () => new Map(items.value.map((item) => [item.theater_id, item])),
  )
  let request: AbortController | null = null

  async function load(): Promise<boolean> {
    request?.abort()
    const current = new AbortController()
    request = current
    loading.value = true
    error.value = ''
    try {
      const response = await options.load(current.signal)
      if (request !== current) return false
      const known = byId.value
      // A photo saved while the list was read is newer than the list.
      items.value = response.items.map((item) => {
        const { image_revision: revision, image } =
          known.get(item.theater_id) ?? item
        return revision > item.image_revision
          ? { ...item, image_revision: revision, image }
          : item
      })
      importsEnabled.value = response.imports_enabled
      loaded.value = true
      return true
    } catch (cause) {
      if (request === current) error.value = options.errorMessage(cause)
      return false
    } finally {
      if (request === current) {
        request = null
        loading.value = false
      }
    }
  }

  function apply(cinema: string, result: AdminTheaterImageResult) {
    items.value = items.value.map((item) =>
      item.theater_id === cinema && result.image_revision >= item.image_revision
        ? {
            ...item,
            image_revision: result.image_revision,
            image: result.image,
          }
        : item,
    )
  }

  function dispose() {
    request?.abort()
    request = null
  }

  return {
    items,
    byId,
    importsEnabled,
    loaded,
    loading,
    error,
    load,
    apply,
    dispose,
  }
}

export type AdminCinemas = ReturnType<typeof useAdminCinemas>
