import { computed, ref, type Ref } from 'vue'
import type { AdminAccountItem } from '../types/api.ts'
import {
  ADMIN_ACCOUNT_DEFAULT_SORT,
  cleanAdminAccountQuery,
  inAdminAccountView,
  isExactAdminAccount,
  matchesAdminAccount,
  nearAdminAccounts,
  nextAdminAccountSort,
  sortAdminAccounts,
  usesAdminAccountMethod,
  type AdminAccountMethod,
  type AdminAccountSortKey,
  type AdminAccountView,
} from '../utils/adminAccounts.ts'

/** Search, filters, sort and current account of the list, all in memory. */
export function useAdminAccountLookup(
  accounts: Readonly<Ref<readonly AdminAccountItem[]>>,
  now: Readonly<Ref<number>>,
) {
  const input = ref('')
  const view = ref<AdminAccountView>('all')
  const method = ref<AdminAccountMethod>('all')
  const sort = ref(ADMIN_ACCOUNT_DEFAULT_SORT)
  const chosen = ref<string | null>(null)

  const query = computed(() => cleanAdminAccountQuery(input.value))
  const matches = computed(() =>
    query.value
      ? accounts.value.filter((item) => matchesAdminAccount(item, query.value))
      : accounts.value,
  )
  const counts = computed(() => {
    const count = (key: AdminAccountView) =>
      matches.value.filter((item) => inAdminAccountView(item, key, now.value))
        .length
    return {
      all: matches.value.length,
      week: count('week'),
      incomplete: count('incomplete'),
    } satisfies Record<AdminAccountView, number>
  })
  /** The search matches nothing at all, whatever the filters. */
  const unknown = computed(
    () => query.value !== '' && matches.value.length === 0,
  )
  const rows = computed(() =>
    sortAdminAccounts(
      unknown.value
        ? nearAdminAccounts(accounts.value, query.value)
        : matches.value.filter(
            (item) =>
              inAdminAccountView(item, view.value, now.value) &&
              usesAdminAccountMethod(item, method.value),
          ),
      sort.value,
    ),
  )
  /** The chosen row, else the exact answer to the search, else the first row. */
  const current = computed(
    () =>
      rows.value.find((item) => item.email === chosen.value) ??
      (query.value
        ? rows.value.find((item) => isExactAdminAccount(item, query.value))
        : undefined) ??
      rows.value[0] ??
      null,
  )

  /** A new search opens its own result; clearing it keeps the open account. */
  function search(value: string) {
    const opened = current.value?.email ?? null
    const previous = query.value
    input.value = value
    if (query.value !== previous) chosen.value = query.value ? null : opened
  }

  function step(delta: -1 | 1) {
    const index = rows.value.findIndex((item) => item === current.value)
    const next = rows.value[index + delta]
    if (next) chosen.value = next.email
  }

  function sortBy(key: AdminAccountSortKey) {
    // The open account does not change with the order of the rows.
    chosen.value = current.value?.email ?? null
    sort.value = nextAdminAccountSort(sort.value, key)
  }

  function resetFilters() {
    view.value = 'all'
    method.value = 'all'
  }

  return {
    input,
    query,
    view,
    method,
    sort,
    chosen,
    counts,
    unknown,
    rows,
    current,
    search,
    step,
    sortBy,
    resetFilters,
  }
}
