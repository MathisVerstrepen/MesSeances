import {
  ADMIN_TMDB_MATCH_SEARCH_DEBOUNCE_MS,
  adminTMDBMatchedSearch,
  type AdminTMDBMatchesTab,
} from '~/utils/adminTmdbMatches'
import {
  adminTMDBRouteQuery,
  parseAdminTMDBRoute,
  type AdminTMDBRouteState,
  type UnresolvedFilter,
} from '~/utils/adminTmdbRoute'
import { queriesEqual } from '~/utils/routeQuery'

/** Tab, filter, search and page of the TMDB identities, kept in the URL. */
export function useAdminTmdbRoute() {
  const route = useRoute()
  const router = useRouter()
  const state = computed(() => parseAdminTMDBRoute(route.query))
  /** What is typed: the URL follows once typing stops. */
  const searchInput = ref(state.value.search)
  let searchTimer: ReturnType<typeof setTimeout> | undefined

  function queryWith(change: Partial<AdminTMDBRouteState>) {
    return adminTMDBRouteQuery(route.query, { ...state.value, ...change })
  }

  function selectTab(tab: AdminTMDBMatchesTab) {
    if (tab === state.value.tab) return
    router.push({ query: queryWith({ tab }) })
  }

  function changeMatchedPage(matchedPage: number) {
    router.push({ query: queryWith({ matchedPage }) })
  }

  function changeFilter(filter: UnresolvedFilter) {
    router.replace({ query: queryWith({ filter }) })
  }

  /** Another tab and filter at once, as a link to one film asks. */
  async function showList(
    list: Pick<AdminTMDBRouteState, 'tab' | 'filter'>,
  ): Promise<void> {
    await router.replace({ query: queryWith(list) })
  }

  function updateMatchedSearch(value: string) {
    searchInput.value = value
    clearTimeout(searchTimer)
    searchTimer = setTimeout(() => {
      const search = adminTMDBMatchedSearch(value)
      if (search === state.value.search) return
      router.replace({ query: queryWith({ search, matchedPage: 1 }) })
    }, ADMIN_TMDB_MATCH_SEARCH_DEBOUNCE_MS)
  }

  watch(
    () => state.value.search,
    (search) => {
      if (adminTMDBMatchedSearch(searchInput.value) === search) return
      clearTimeout(searchTimer)
      searchInput.value = search
    },
  )
  onMounted(() => {
    const canonical = queryWith({})
    if (!queriesEqual(route.query, canonical))
      router.replace({ query: canonical })
  })
  onBeforeUnmount(() => clearTimeout(searchTimer))

  return {
    state,
    searchInput,
    selectTab,
    changeMatchedPage,
    changeFilter,
    showList,
    updateMatchedSearch,
  }
}
