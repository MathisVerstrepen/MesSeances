import {
  ADMIN_MOVIE_ROUTE_KEYS,
  adminMovieRouteQuery,
  parseAdminMovieRouteQuery,
  type AdminMovieRouteState,
  type AdminMovieView,
} from '~/utils/adminMovies'
import { mergeOwnedQuery, queriesEqual } from '~/utils/routeQuery'

const SEARCH_DELAY_MS = 350

/** Filters, sort and page of the movie editor, kept in the URL. */
export function useAdminMovieRoute() {
  const route = useRoute()
  const router = useRouter()
  const state = shallowRef<AdminMovieRouteState>(
    parseAdminMovieRouteQuery(route.query),
  )
  const search = ref(state.value.q)
  let searchTimer: ReturnType<typeof setTimeout> | undefined
  let mounted = false

  function routeQuery(next: AdminMovieRouteState) {
    const ownedValues = Object.fromEntries(
      Object.entries(adminMovieRouteQuery(next)),
    )
    return mergeOwnedQuery(route.query, ADMIN_MOVIE_ROUTE_KEYS, ownedValues)
  }

  async function replaceRoute(next: AdminMovieRouteState) {
    const query = routeQuery(next)
    if (!queriesEqual(route.query, query)) await router.replace({ query })
  }

  async function pushRoute(next: AdminMovieRouteState) {
    const query = routeQuery(next)
    if (!queriesEqual(route.query, query)) await router.push({ query })
  }

  function updateSearch() {
    clearTimeout(searchTimer)
    searchTimer = setTimeout(() => {
      searchTimer = undefined
      void replaceRoute({ ...state.value, q: search.value.trim(), page: 1 })
    }, SEARCH_DELAY_MS)
  }

  function updateFilters(next: AdminMovieRouteState) {
    void replaceRoute({ ...next, page: 1 })
  }

  function selectView(view: AdminMovieView) {
    void pushRoute({ ...state.value, view, page: 1 })
  }

  function changePage(page: number) {
    void pushRoute({ ...state.value, page })
  }

  async function applyRoute() {
    const next = parseAdminMovieRouteQuery(route.query)
    const canonical = routeQuery(next)
    if (!queriesEqual(route.query, canonical)) {
      await router.replace({ query: canonical })
      return
    }
    // The text being typed is ahead of the URL: only follow other navigations.
    if (searchTimer === undefined && next.q !== search.value.trim())
      search.value = next.q
    state.value = next
  }

  watch(
    () => route.query,
    () => {
      if (mounted) void applyRoute()
    },
  )
  onMounted(() => {
    mounted = true
    void applyRoute()
  })
  onBeforeUnmount(() => {
    mounted = false
    clearTimeout(searchTimer)
  })

  return {
    state,
    search,
    updateSearch,
    updateFilters,
    selectView,
    changePage,
  }
}

export type AdminMovieRoute = ReturnType<typeof useAdminMovieRoute>
