import {
  cinemaRouteQuery,
  parseCinemaRoute,
  type AdminCinemaRouteState,
} from '~/utils/adminCinemaFilters'
import { queriesEqual } from '~/utils/routeQuery'

// Browsers limit how often a page may rewrite its address.
const WRITE_DELAY_MS = 250

/**
 * Filters, sort and open cinema. The page follows them at once; the URL is
 * written shortly after, and read again only when it changes on its own.
 */
export function useAdminCinemaRoute() {
  const route = useRoute()
  const router = useRouter()
  const state = ref<AdminCinemaRouteState>(parseCinemaRoute(route.query))
  let timer: ReturnType<typeof setTimeout> | undefined
  // Only a phone opens a cinema over the page, with its own history entry.
  let pushed = false
  // That entry is written only after the route's session check.
  let opening: Promise<unknown> | undefined
  let closing = false

  function write(push = false) {
    clearTimeout(timer)
    timer = undefined
    const query = cinemaRouteQuery(state.value, route.query)
    if (queriesEqual(route.query, query)) return
    if (push) opening = router.push({ query })
    else void router.replace({ query })
  }

  function update(patch: Partial<AdminCinemaRouteState>) {
    state.value = { ...state.value, ...patch }
    clearTimeout(timer)
    timer = setTimeout(write, WRITE_DELAY_MS)
  }

  function openOver(cinema: string) {
    if (timer !== undefined) write()
    state.value = { ...state.value, cinema }
    pushed = true
    write(true)
  }

  async function closeOver() {
    if (!pushed) return update({ cinema: '' })
    if (closing) return
    closing = true
    // Going back before the entry exists would leave the page.
    await opening
    closing = false
    if (timer !== undefined) clearTimeout(timer)
    timer = undefined
    router.back()
  }

  watch(
    () => route.query,
    (query) => {
      if (timer !== undefined) return
      const next = parseCinemaRoute(query)
      if (!next.cinema) pushed = false
      // What the page wrote itself comes back normalized: a space being typed
      // at the end of the search must stay.
      const own = parseCinemaRoute(cinemaRouteQuery(state.value, {}))
      if (JSON.stringify(next) !== JSON.stringify(own)) state.value = next
    },
  )
  onBeforeUnmount(() => clearTimeout(timer))

  return { state, update, openOver, closeOver }
}

export type AdminCinemaRoute = ReturnType<typeof useAdminCinemaRoute>
