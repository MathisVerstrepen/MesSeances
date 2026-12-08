import type { LocationOutcome } from '~/utils/cinemaDirectoryLocation'
import {
  locationEventData,
  type LocationEventSource,
} from '~/utils/publicAnalytics'

// Captures the Nuxt app during setup: geolocation callbacks run outside it.
// Without configured analytics the plugin installs no tracker and this is inert.
export function useLocationAnalytics(source: LocationEventSource) {
  const app = useNuxtApp()
  return (outcome: LocationOutcome) =>
    app._trackLocationEvent?.(locationEventData(outcome, source))
}
