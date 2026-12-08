import { createCinemaDirectoryLocation } from '~/utils/cinemaDirectoryLocation'
import type { LocationEventSource } from '~/utils/publicAnalytics'
import {
  NEARBY_THEATER_RADIUS_KM,
  nearbyTheaterRows,
  type GeographicPoint,
} from '~/utils/theaterDistance'

type PageCinemaSelection = ReturnType<typeof usePageCinemaSelection>

interface NearbyOrigin {
  point: GeographicPoint
  accuracyMeters: number | null
}

// "Autour de moi" for pages without any cinema selection. The position stays in
// tab memory only (never storage, URL, cookie or API), so later pages keep the
// mode until it is turned off or the tab reloads. Only the IDs of nearby
// cinemas reach the API, exactly like a saved cinema selection.
export function useNearbyTheaterSelection(
  saved: PageCinemaSelection,
  source: LocationEventSource,
) {
  const origin = useState<NearbyOrigin | null>(
    'nearby-theaters:origin',
    () => null,
  )
  const location = createCinemaDirectoryLocation(
    () => (import.meta.client ? navigator.geolocation : undefined),
    { onOutcome: useLocationAnalytics(source) },
  )
  const available = computed(
    () =>
      saved.isInitialized.value && saved.activeTheaterIds.value.length === 0,
  )
  const rows = computed(() =>
    available.value && origin.value
      ? nearbyTheaterRows(saved.theaters.value, origin.value.point)
      : null,
  )
  const active = computed(() => !!rows.value?.length)
  const activeTheaterIds = computed(() =>
    rows.value?.length
      ? rows.value.map((row) => row.theater.id)
      : saved.activeTheaterIds.value,
  )
  const activeTheaters = computed(() =>
    rows.value?.length
      ? rows.value.map((row) => row.theater)
      : saved.activeTheaters.value,
  )
  const distances = computed(
    () =>
      new Map(rows.value?.map((row) => [row.theater.id, row.distanceKm]) ?? []),
  )

  watch(location.userPosition, (point) => {
    if (point)
      origin.value = {
        point,
        accuracyMeters: location.locationAccuracyMeters.value,
      }
  })
  onBeforeUnmount(() => location.dispose())

  return {
    selection: { ...saved, activeTheaterIds, activeTheaters },
    available,
    active,
    noneNearby: computed(() => rows.value?.length === 0),
    distances,
    accuracyMeters: computed(() => origin.value?.accuracyMeters ?? null),
    radiusKm: NEARBY_THEATER_RADIUS_KM,
    status: location.locationStatus,
    error: location.locationError,
    slow: location.locationSlow,
    start() {
      if (location.locationStatus.value === 'idle') location.setNearbyMode(true)
      else location.retry()
    },
    stop() {
      origin.value = null
      location.setNearbyMode(false)
    },
  }
}

export type NearbyTheaterSelection = ReturnType<
  typeof useNearbyTheaterSelection
>
