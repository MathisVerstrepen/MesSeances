import {
  selectionEventData,
  type SelectionChange,
} from '~/utils/publicAnalytics'

// Captures the Nuxt app during setup: selections are saved asynchronously.
// Without configured analytics the plugin installs no tracker and this is inert.
export function useCinemaSelectionAnalytics() {
  const app = useNuxtApp()
  return (change: SelectionChange) => {
    const data = selectionEventData(change)
    if (data) app._trackPageEvent?.({ name: 'selection_cinemas', data })
  }
}
