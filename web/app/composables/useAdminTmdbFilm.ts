import type { AdminPendingMatch, AdminTMDBSearchItem } from '~/types/api'
import {
  autoComparedResults,
  comparisonColumns,
  initialSearchQuery,
  reviewSourceKey,
  sameTitleInCatalog,
  searchedTMDBId,
  type CatalogTitle,
} from '~/utils/adminTmdbReview'

// Skimming the list with the arrows must not search for every film passed.
const OPEN_DELAY = 300

interface FilmSearch {
  query: string
  /** Last query sent, whose results are shown. */
  searched: string
  results: AdminTMDBSearchItem[]
  state: 'idle' | 'loading' | 'ready' | 'error'
  error: string
  compared: AdminTMDBSearchItem[]
  /** Films to compare were chosen by hand: a new search keeps them. */
  chosen: boolean
  selectedId: number | null
  catalog: CatalogTitle[]
}

/**
 * What is compared with the film shown: the matcher's films, those searched on
 * TMDB, and the same title elsewhere in the catalog. Kept for each film, so
 * coming back to one finds its comparison again.
 */
export function useAdminTmdbFilm(
  match: Readonly<Ref<AdminPendingMatch | null>>,
  upcoming: Readonly<Ref<AdminPendingMatch | null>> = ref(null),
) {
  const api = useMesSeancesApi()
  const { details, loadDetails } = useAdminTmdbReview()
  const films = new Map<string, FilmSearch>()
  let active = true
  let openTimer: ReturnType<typeof setTimeout> | undefined
  /** TMDB requests of the film shown, given up when another one opens. */
  let requests = new AbortController()

  const key = computed(() => (match.value ? reviewSourceKey(match.value) : ''))
  const film = shallowRef<FilmSearch | null>(null)

  function filmOf(item: AdminPendingMatch): FilmSearch {
    const itemKey = reviewSourceKey(item)
    let state = films.get(itemKey)
    if (!state) {
      state = reactive<FilmSearch>({
        query: initialSearchQuery(item),
        searched: '',
        results: [],
        state: 'idle',
        error: '',
        compared: [],
        chosen: false,
        selectedId: item.current_match
          ? null
          : (item.candidates[0]?.id ?? null),
        catalog: [],
      })
      films.set(itemKey, state)
    }
    return state
  }

  const columns = computed(() =>
    match.value && film.value
      ? comparisonColumns(match.value, film.value.compared, details.value)
      : [],
  )
  const selected = computed(
    () =>
      columns.value.find(
        (column) =>
          column.id === film.value?.selectedId && column.origin !== 'current',
      ) ?? null,
  )

  async function search(query = film.value?.query ?? '') {
    const item = match.value
    const state = film.value
    const text = query.trim()
    if (!item || !state || !text) return
    state.query = query
    state.searched = text
    state.state = 'loading'
    state.error = ''
    const id = searchedTMDBId(text)
    const { signal } = requests
    try {
      const [found, byId] = await Promise.all([
        api.adminTMDBSearch(text, signal),
        // A number is a title for some films, and an ID for the others.
        id === null ? null : api.adminTMDBMovie(id, signal).catch(() => null),
      ])
      if (!active || state.searched !== text) return
      state.results = byId
        ? [byId, ...found.items.filter((result) => result.id !== byId.id)]
        : found.items
      state.state = 'ready'
      if (!item.current_match && !item.candidates.length && !state.chosen) {
        state.compared = autoComparedResults(state.results)
        if (!state.compared.some((result) => result.id === state.selectedId))
          state.selectedId = null
        void loadDetails(
          state.compared.map((result) => result.id),
          signal,
        )
      }
    } catch (error) {
      if (!active || state.searched !== text) return
      if (signal.aborted) {
        // Searched again when the film is opened again.
        state.state = 'idle'
        return
      }
      state.results = []
      state.state = 'error'
      state.error =
        getApiErrorStatus(error) === 502
          ? 'TMDB ne répond pas. Réessayez.'
          : getFrenchAdminApiError(error)
    }
  }

  /** Same title already matched for another cinema: often the answer. */
  async function findInCatalog(item: AdminPendingMatch, state: FilmSearch) {
    try {
      const response = await api.adminPendingMatches(
        'matched',
        100,
        0,
        item.source_title,
      )
      if (active)
        state.catalog = sameTitleInCatalog(item.source_title, response.items)
    } catch {
      // An aid only: its absence must not look like an error of the film.
    }
  }

  function select(id: number) {
    if (!film.value || match.value?.current_match?.id === id) return
    film.value.selectedId = id
  }

  function compare(item: AdminTMDBSearchItem) {
    const state = film.value
    if (!state) return
    state.chosen = true
    if (!columns.value.some((column) => column.id === item.id))
      state.compared = [...state.compared, item]
    void loadDetails([item.id], requests.signal)
    select(item.id)
  }

  const knownIds = (item: AdminPendingMatch) =>
    item.current_match
      ? [item.current_match.id]
      : item.candidates.map((candidate) => candidate.id)

  watch(
    key,
    () => {
      clearTimeout(openTimer)
      requests.abort()
      requests = new AbortController()
      const { signal } = requests
      const item = match.value
      film.value = item ? filmOf(item) : null
      if (!item || !film.value) return
      const state = film.value
      openTimer = setTimeout(async () => {
        const first = state.state === 'idle'
        await Promise.all([
          loadDetails(
            [...knownIds(item), ...state.compared.map((result) => result.id)],
            signal,
          ),
          first ? search() : undefined,
          first && !item.current_match ? findInCatalog(item, state) : undefined,
        ])
        // The next film opens as soon as this one is decided.
        if (!signal.aborted && upcoming.value)
          void loadDetails(knownIds(upcoming.value), signal)
      }, OPEN_DELAY)
    },
    { immediate: true },
  )

  onBeforeUnmount(() => {
    active = false
    requests.abort()
    clearTimeout(openTimer)
  })

  return { film, columns, selected, search, select, compare, loadDetails }
}

export type AdminTmdbFilm = ReturnType<typeof useAdminTmdbFilm>
