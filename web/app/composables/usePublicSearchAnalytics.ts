import {
  catalogEventData,
  searchEventData,
  type CatalogChange,
  type SlotSearch,
} from '~/utils/publicAnalytics'

// Captures the Nuxt app during setup: searches settle in async callbacks.
// Without configured analytics the plugin installs no tracker and this is inert.
export function usePublicSearchAnalytics() {
  const app = useNuxtApp()
  return {
    slotSearch(search: SlotSearch) {
      const data = searchEventData(search)
      if (data) app._trackPageEvent?.({ name: 'recherche', data })
    },
    catalogChange(change: CatalogChange) {
      app._trackPageEvent?.({
        name: 'filtres_films',
        data: catalogEventData(change),
      })
    },
  }
}
