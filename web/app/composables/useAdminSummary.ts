import type { AdminSummaryResponse } from '~/types/api'
import { buildAdminHomeRows } from '~/utils/adminHome'

/** What waits behind each admin page, shared by the home page and the menu. */
export function useAdminSummary() {
  const api = useMesSeancesApi()
  const summary = useState<AdminSummaryResponse | null>(
    'admin-summary',
    () => null,
  )
  const readAt = useState('admin-summary-read-at', () => 0)
  const loading = useState('admin-summary-loading', () => false)
  const error = useState('admin-summary-error', () => '')

  /** The API answers from its own copy, a minute old at most, unless asked. */
  async function load(refresh = false) {
    if (loading.value) return
    loading.value = true
    try {
      summary.value = await api.adminSummary(refresh)
      readAt.value = Date.now()
      error.value = ''
    } catch (cause) {
      error.value = getFrenchAdminApiError(cause)
    } finally {
      loading.value = false
    }
  }

  const rows = computed(() =>
    summary.value ? buildAdminHomeRows(summary.value, readAt.value) : null,
  )

  return { summary, rows, readAt, loading, error, load }
}
