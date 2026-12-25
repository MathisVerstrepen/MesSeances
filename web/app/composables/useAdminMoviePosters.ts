import { readonly, ref } from 'vue'
import type {
  AdminMoviePoster,
  AdminMoviePostersResponse,
} from '../types/api.ts'
import { safePosterUrl } from '../utils/safeImageUrl.ts'

/** Moving through the list must not call TMDB for every movie passed over. */
export const ADMIN_MOVIE_POSTER_DELAY_MS = 200

export function useAdminMoviePosters(
  fetchPosters: (
    id: string,
    signal: AbortSignal,
  ) => Promise<AdminMoviePostersResponse>,
  delay = ADMIN_MOVIE_POSTER_DELAY_MS,
) {
  const posters = ref<readonly AdminMoviePoster[]>([])
  const status = ref<'idle' | 'loading' | 'ready' | 'error'>('idle')
  const cache = new Map<string, readonly AdminMoviePoster[]>()
  let activeRequest: AbortController | null = null
  let timer: ReturnType<typeof setTimeout> | undefined

  function reset() {
    clearTimeout(timer)
    activeRequest?.abort()
    activeRequest = null
    posters.value = []
    status.value = 'idle'
  }

  /** Shows a movie: from the cache, or once the selection settles. */
  function show(id: string) {
    reset()
    const cached = cache.get(id)
    if (cached) {
      posters.value = cached
      status.value = 'ready'
      return
    }
    status.value = 'loading'
    timer = setTimeout(() => void load(id), delay)
  }

  async function load(id: string) {
    reset()
    const controller = new AbortController()
    activeRequest = controller
    status.value = 'loading'
    try {
      const response = await fetchPosters(id, controller.signal)
      if (controller.signal.aborted || activeRequest !== controller) return
      const seen = new Set<string>()
      const loaded = response.posters.filter((poster) => {
        const url = safePosterUrl(poster.url)
        if (
          !url?.startsWith('https://image.tmdb.org/t/p/w500/') ||
          seen.has(url)
        )
          return false
        seen.add(url)
        return true
      })
      cache.set(id, loaded)
      posters.value = loaded
      status.value = 'ready'
    } catch {
      if (controller.signal.aborted || activeRequest !== controller) return
      status.value = 'error'
    } finally {
      if (activeRequest === controller) activeRequest = null
    }
  }

  return {
    posters: readonly(posters),
    status: readonly(status),
    show,
    load,
    reset,
  }
}
