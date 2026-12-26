import { ref, shallowRef } from 'vue'
import type {
  AdminAccountItem,
  AdminAccountsQuery,
  AdminAccountsResponse,
} from '../types/api.ts'
import {
  getApiErrorCode,
  getApiErrorStatus,
  getFrenchAdminApiError,
} from './useMesSeancesApi.ts'

export const ADMIN_ACCOUNTS_PAGE_SIZE = 100
/** Full readings of the list before settling for one that moved meanwhile. */
export const ADMIN_ACCOUNTS_MAX_READINGS = 3

interface AdminAccountsApi {
  adminAccounts: (
    query: AdminAccountsQuery,
    signal?: AbortSignal,
  ) => Promise<AdminAccountsResponse>
}

/** One reading of the whole list, page after page. */
interface Reading {
  number: number
  /** By address, which is unique: a row pushed to the next page is not doubled. */
  accounts: Map<string, AdminAccountItem>
  offset: number
  total: number | null
  /** An account was created or deleted between two pages. */
  moved: boolean
}

const newReading = (number: number): Reading => ({
  number,
  accounts: new Map(),
  offset: 0,
  total: null,
  moved: false,
})

function describeFailure(cause: unknown): string {
  if (getApiErrorStatus(cause) === 401)
    return 'Session expirée. Reconnectez-vous à l’administration.'
  const code = getApiErrorCode(cause)
  return code === 'admin_accounts_unavailable' || code === 'admin_unavailable'
    ? getFrenchAdminApiError(cause)
    : 'Impossible de charger les comptes : le service n’a pas répondu correctement. Réessayez.'
}

/**
 * Every account, held in memory only: they are searched here so that no address
 * is ever sent in a URL. The list is usable from the first page.
 */
export function useAdminAccounts(api: AdminAccountsApi) {
  const items = shallowRef<readonly AdminAccountItem[]>([])
  const total = ref(0)
  const loading = ref(true)
  /** The first page is there. */
  const loaded = ref(false)
  /** Every page is there. */
  const complete = ref(false)
  const error = ref('')
  /** Time of the reading, for the filters that depend on it. */
  const readAt = ref(0)
  let reading = newReading(1)
  let request: AbortController | undefined
  let disposed = false

  function clear() {
    reading = newReading(1)
    items.value = []
    total.value = 0
    loaded.value = false
    complete.value = false
    error.value = ''
  }

  function publish() {
    items.value = [...reading.accounts.values()]
    total.value = reading.total ?? 0
    readAt.value = Date.now()
    loaded.value = true
  }

  async function read() {
    if (disposed) return
    request?.abort()
    const controller = new AbortController()
    request = controller
    const obsolete = () =>
      disposed || controller.signal.aborted || request !== controller
    loading.value = true
    error.value = ''
    try {
      while (!complete.value) {
        const page = await api.adminAccounts(
          { limit: ADMIN_ACCOUNTS_PAGE_SIZE, offset: reading.offset },
          controller.signal,
        )
        if (obsolete()) return
        if (reading.total !== null && reading.total !== page.total)
          reading.moved = true
        reading.total = page.total
        reading.offset += ADMIN_ACCOUNTS_PAGE_SIZE
        for (const account of page.items)
          reading.accounts.set(account.email, account)
        const last = !page.items.length || reading.offset >= page.total
        // Another reading only replaces the list once it is whole.
        if (reading.number === 1 || last) publish()
        if (!last) continue
        // The pages are cut by position, so a creation repeats a row and hides
        // the new one, and a deletion skips a row: the list is read again.
        const whole = !reading.moved && reading.accounts.size === reading.total
        if (whole || reading.number === ADMIN_ACCOUNTS_MAX_READINGS)
          complete.value = true
        else reading = newReading(reading.number + 1)
      }
    } catch (cause) {
      if (!obsolete()) error.value = describeFailure(cause)
    } finally {
      if (!obsolete()) loading.value = false
    }
  }

  /** Reads the list from the start. */
  function load() {
    if (disposed) return Promise.resolve()
    clear()
    return read()
  }

  /** Asks again for the page that failed, keeping the previous ones. */
  function resume() {
    return loading.value ? Promise.resolve() : read()
  }

  function dispose() {
    disposed = true
    request?.abort()
    request = undefined
    clear()
    loading.value = false
  }

  return {
    items,
    total,
    loading,
    loaded,
    complete,
    error,
    readAt,
    load,
    resume,
    dispose,
  }
}
