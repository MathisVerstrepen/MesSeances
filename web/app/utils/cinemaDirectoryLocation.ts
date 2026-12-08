import { ref } from 'vue'
import {
  isValidGeographicPoint,
  type GeographicPoint,
} from './theaterDistance.ts'

const UNAVAILABLE =
  'Position indisponible. Vérifiez que la localisation est activée, puis réessayez.'

// A coarse network position is enough to sort cinemas and usually answers in a
// few seconds. Some devices never answer in coarse mode (Android with Google
// location accuracy off, slow desktop providers), so a coarse timeout or
// unavailable error falls back once to the precise provider (GPS/fused) with a
// longer budget. Browsers start each timeout only after permission is granted,
// so the fallback never shows a second permission prompt.
const COARSE_POSITION_OPTIONS: PositionOptions = {
  enableHighAccuracy: false,
  timeout: 6000,
  maximumAge: 600000,
}
const PRECISE_POSITION_OPTIONS: PositionOptions = {
  enableHighAccuracy: true,
  timeout: 20000,
  maximumAge: 600000,
}

// Browser access is injected and deferred until the mounted page activates nearby mode.
export function createCinemaDirectoryLocation(
  getGeolocation: () => Pick<Geolocation, 'getCurrentPosition'> | undefined,
) {
  const locationStatus = ref<'idle' | 'requesting' | 'active' | 'failed'>(
    'idle',
  )
  const locationError = ref('')
  // True while the precise fallback runs, so the page can explain the wait.
  const locationSlow = ref(false)
  const userPosition = ref<GeographicPoint | null>(null)
  const locationAccuracyMeters = ref<number | null>(null)
  let nearby = false
  let disposed = false
  let requestId = 0

  function clear() {
    requestId++
    userPosition.value = null
    locationAccuracyMeters.value = null
    locationStatus.value = 'idle'
    locationError.value = ''
    locationSlow.value = false
  }

  function retry() {
    if (disposed || !nearby || locationStatus.value === 'requesting') return
    clear()
    const id = requestId
    const isCurrent = () =>
      !disposed &&
      nearby &&
      id === requestId &&
      locationStatus.value === 'requesting'
    function fail(message: string) {
      if (!isCurrent()) return
      locationStatus.value = 'failed'
      locationError.value = message
      locationSlow.value = false
    }

    function request(
      geolocation: Pick<Geolocation, 'getCurrentPosition'>,
      precise: boolean,
    ) {
      geolocation.getCurrentPosition(
        (position) => {
          if (!isCurrent()) return
          const point = {
            latitude: position.coords.latitude,
            longitude: position.coords.longitude,
          }
          if (!isValidGeographicPoint(point)) {
            fail(UNAVAILABLE)
            return
          }
          userPosition.value = point
          locationAccuracyMeters.value =
            Number.isFinite(position.coords.accuracy) &&
            position.coords.accuracy >= 0
              ? position.coords.accuracy
              : null
          locationStatus.value = 'active'
          locationSlow.value = false
        },
        (error) => {
          if (!isCurrent()) return
          if (!precise && error.code !== 1) {
            locationSlow.value = true
            try {
              request(geolocation, true)
            } catch {
              fail(UNAVAILABLE)
            }
            return
          }
          fail(
            error.code === 1
              ? 'Localisation refusée. Autorisez l’accès à votre position dans les réglages du navigateur, puis réessayez.'
              : error.code === 3
                ? 'La localisation a pris trop de temps. Vérifiez que la localisation de l’appareil est activée, puis réessayez.'
                : UNAVAILABLE,
          )
        },
        precise ? PRECISE_POSITION_OPTIONS : COARSE_POSITION_OPTIONS,
      )
    }

    locationStatus.value = 'requesting'
    try {
      const geolocation = getGeolocation()
      if (!geolocation) {
        fail(
          'La localisation n’est pas disponible dans ce navigateur. Continuez avec la liste par ville.',
        )
        return
      }
      request(geolocation, false)
    } catch {
      fail(UNAVAILABLE)
    }
  }

  function setNearbyMode(enabled: boolean) {
    if (disposed || nearby === enabled) return
    nearby = enabled
    if (enabled) retry()
    else clear()
  }

  function dispose() {
    disposed = true
    clear()
  }

  return {
    locationStatus,
    locationError,
    locationSlow,
    userPosition,
    locationAccuracyMeters,
    setNearbyMode,
    retry,
    dispose,
  }
}
