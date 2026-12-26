import type {
  AdminMovieItem,
  AdminMoviesResponse,
  AdminTheatersResponse,
} from '~/types/api'
import {
  ADMIN_MENU_MIN_SEARCH,
  ADMIN_MENU_RESULTS,
  adminMenuCinema,
  adminMenuFilm,
  adminMenuPages,
  shareAdminMenuResults,
  type AdminMenuSection,
} from '~/utils/adminMenuSearch'

const SEARCH_DELAY = 200
const MAX_SEARCH = 200

/** Pages, films and cinemas matching what is typed in the menu. */
export function useAdminMenuSearch() {
  const api = useMesSeancesApi()
  const { summary } = useAdminSummary()
  const typed = ref('')
  const text = computed(() => typed.value.trim().slice(0, MAX_SEARCH))
  const films = shallowRef<AdminMoviesResponse | null>(null)
  const cinemas = shallowRef<AdminTheatersResponse | null>(null)
  /** The text the films and cinemas shown answer to. */
  const answered = ref('')
  const failed = ref<string[]>([])
  let timer: ReturnType<typeof setTimeout> | undefined
  let request: AbortController | undefined

  const searchable = computed(() => text.value.length >= ADMIN_MENU_MIN_SEARCH)
  const pending = computed(
    () => searchable.value && answered.value !== text.value,
  )

  async function search() {
    const wanted = text.value
    request?.abort()
    const current = new AbortController()
    request = current
    const [foundFilms, foundCinemas] = await Promise.allSettled([
      api.adminMovies(
        {
          search: wanted,
          limit: ADMIN_MENU_RESULTS,
          offset: 0,
          override_status: 'all',
          sort: 'showtime_count',
          direction: 'desc',
        },
        current.signal,
      ),
      api.adminSearchTheaters(wanted, ADMIN_MENU_RESULTS, current.signal),
    ])
    if (current.signal.aborted) return
    films.value = foundFilms.status === 'fulfilled' ? foundFilms.value : null
    cinemas.value =
      foundCinemas.status === 'fulfilled' ? foundCinemas.value : null
    failed.value = [
      foundFilms.status === 'rejected' ? 'films' : '',
      foundCinemas.status === 'rejected' ? 'cinémas' : '',
    ].filter(Boolean)
    answered.value = wanted
  }

  watch(text, () => {
    clearTimeout(timer)
    request?.abort()
    if (searchable.value) timer = setTimeout(() => void search(), SEARCH_DELAY)
    else {
      films.value = null
      cinemas.value = null
      failed.value = []
      answered.value = ''
    }
  })
  onBeforeUnmount(() => {
    clearTimeout(timer)
    request?.abort()
  })

  const sections = computed((): AdminMenuSection[] => {
    const connectors =
      summary.value?.sync_sources?.connectors.map(({ provider }) => provider) ??
      []
    const foundFilms: AdminMovieItem[] = films.value?.items ?? []
    const foundCinemas = cinemas.value?.items ?? []
    const shown = shareAdminMenuResults(foundFilms.length, foundCinemas.length)
    return [
      adminMenuPages(text.value),
      {
        label: 'Films',
        results: foundFilms.slice(0, shown.films).map(adminMenuFilm),
        total: films.value?.total ?? 0,
      },
      {
        label: 'Cinémas',
        results: foundCinemas
          .slice(0, shown.cinemas)
          .map((cinema) => adminMenuCinema(cinema, connectors)),
        total: cinemas.value?.total ?? 0,
      },
    ].filter((section) => section.results.length)
  })

  return { typed, text, sections, pending, failed, retry: search }
}
