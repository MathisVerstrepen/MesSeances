import type { Provider } from '~/types/api'
import {
  adminSyncSourceRouteQuery,
  parseAdminSyncSourceRoute,
} from '~/utils/adminSyncSourceRoute'
import {
  filterAdminSyncSourceRows,
  matchesAdminSyncSourceTab,
  sortAdminSyncSourceRows,
  type AdminSyncSourceConnector,
  type AdminSyncSourceRow,
  type AdminSyncSourceTab,
} from '~/utils/adminSyncSources'
import { queriesEqual } from '~/utils/routeQuery'

const ROUTE_DELAY_MS = 300

/** Filters, open cinema and selection of the table; the URL keeps the first two. */
export function useAdminSyncSourceList(
  rows: Readonly<Ref<AdminSyncSourceRow[]>>,
  connectors: Readonly<Ref<AdminSyncSourceConnector[]>>,
) {
  const route = useRoute()
  const router = useRouter()
  const initial = parseAdminSyncSourceRoute(route.query)
  const connector = ref<Provider | null>(initial.connector)
  const tab = ref<AdminSyncSourceTab>(initial.tab)
  const search = ref(initial.search)
  /** The cinema chosen by the user; without one, the first of the list. */
  const chosenId = ref('')
  const checked = ref(new Set<string>())
  /** A cinema asked for by the URL that no list knows. */
  const missingCinema = ref('')

  const sorted = computed(() => sortAdminSyncSourceRows(rows.value))
  const scope = computed(() =>
    filterAdminSyncSourceRows(sorted.value, connector.value, search.value),
  )
  const visible = computed(() =>
    scope.value.filter((row) => matchesAdminSyncSourceTab(row, tab.value)),
  )
  const current = computed(
    () =>
      visible.value.find((row) => row.id === chosenId.value) ??
      visible.value[0] ??
      null,
  )
  const checkable = computed(() =>
    visible.value.filter((row) => row.state !== 'chain'),
  )
  const checkedRows = computed(() =>
    checkable.value.filter((row) => checked.value.has(row.id)),
  )

  function toggleChecked(row: AdminSyncSourceRow) {
    if (row.state === 'chain') return
    if (!checked.value.delete(row.id)) checked.value.add(row.id)
  }

  function checkAll(all: boolean) {
    checked.value = new Set(all ? checkable.value.map((row) => row.id) : [])
  }

  // An action only ever covers what the table shows.
  watch(checkable, (next) => {
    if (!checked.value.size) return
    const ids = new Set(next.map((row) => row.id))
    const kept = [...checked.value].filter((id) => ids.has(id))
    if (kept.length < checked.value.size) checked.value = new Set(kept)
  })

  /** Shows a cinema, giving up the filters that would hide it. */
  function reveal(id: string): boolean {
    const row = rows.value.find((item) => item.id === id)
    missingCinema.value = row ? '' : id
    if (!row) return false
    if (!visible.value.includes(row)) {
      connector.value = null
      tab.value = 'all'
      search.value = row.state === 'chain' ? row.name : ''
    }
    chosenId.value = id
    return true
  }

  let routeTimer: ReturnType<typeof setTimeout> | undefined

  function routeQuery() {
    return adminSyncSourceRouteQuery(route.query, {
      connector: connector.value,
      tab: tab.value,
      search: search.value,
      cinema: current.value?.id === chosenId.value ? chosenId.value : '',
    })
  }

  function scheduleRoute() {
    clearTimeout(routeTimer)
    routeTimer = setTimeout(() => {
      routeTimer = undefined
      const query = routeQuery()
      if (!queriesEqual(route.query, query)) void router.replace({ query })
    }, ROUTE_DELAY_MS)
  }

  /** Follows the URL. Returns true when it opens a cinema. */
  function applyRoute(): boolean {
    const next = parseAdminSyncSourceRoute(route.query)
    connector.value = connectors.value.some(
      ({ provider }) => provider === next.connector,
    )
      ? next.connector
      : null
    tab.value = next.tab
    if (next.search !== search.value.trim()) search.value = next.search
    if (!next.cinema) {
      chosenId.value = ''
      missingCinema.value = ''
      return false
    }
    return reveal(next.cinema)
  }

  watch([connector, tab, search, chosenId], scheduleRoute)
  onBeforeRouteLeave(() => clearTimeout(routeTimer))
  onBeforeUnmount(() => clearTimeout(routeTimer))

  return {
    connector,
    tab,
    search,
    chosenId,
    checked,
    missingCinema,
    scope,
    visible,
    current,
    checkedRows,
    checkable,
    toggleChecked,
    checkAll,
    /** True when the URL no longer says what the page shows. */
    isForeignRoute: () =>
      routeTimer === undefined && !queriesEqual(route.query, routeQuery()),
    applyRoute,
  }
}
