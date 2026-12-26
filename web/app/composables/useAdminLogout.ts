/** Logout, from the home page or from the menu of any other. */
export function useAdminLogout() {
  const api = useMesSeancesApi()
  const router = useRouter()
  const loggingOut = useState('admin-logging-out', () => false)
  const logoutError = useState('admin-logout-error', () => '')

  async function logout() {
    if (loggingOut.value) return
    loggingOut.value = true
    logoutError.value = ''
    try {
      // Through the home page, which shows a failure: a page with unsaved
      // changes can still refuse to be left while the session lasts.
      if (router.currentRoute.value.path !== '/admin')
        await router.push('/admin')
      if (router.currentRoute.value.path !== '/admin') return
      await api.adminLogout()
      clearNuxtState('admin-summary')
      await router.push('/admin/login')
    } catch (error) {
      logoutError.value = getFrenchAdminApiError(error)
    } finally {
      loggingOut.value = false
    }
  }

  return { loggingOut, logoutError, logout }
}
