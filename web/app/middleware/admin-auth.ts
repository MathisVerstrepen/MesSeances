import { adminLoginLocation } from '~/utils/adminReturnPath'

export default defineNuxtRouteMiddleware(async (to) => {
  if (import.meta.server) return

  try {
    const session = await useMesSeancesApi().adminSession()
    if (!session.authenticated)
      return navigateTo(adminLoginLocation(to.fullPath))
  } catch {
    // Une panne ou une administration désactivée doit rester visible sur la page cible.
  }
})
