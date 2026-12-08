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

// Reported once per attempt when it settles or is abandoned while pending;
// superseded callbacks never report. Coordinates are deliberately absent.
export type LocationOutcome = {
  result:
    | 'ok'
    | 'denied'
    | 'timeout'
    | 'unavailable'
    | 'unsupported'
    | 'abandoned'
  stage: 'coarse' | 'precise'
  durationMs: number
  accuracyMeters: number | null
}

type LocationResult = LocationOutcome['result']

// Browser access is injected and deferred until the mounted page activates nearby mode.
export function createCinemaDirectoryLocation(
  getGeolocation: () => Pick<Geolocation, 'getCurrentPosition'> | undefined,
  options: {
    onOutcome?: (outcome: LocationOutcome) => void
    now?: () => number
  } = {},
) {
  const now = options.now ?? (() => Date.now())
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
  let startedAt = 0
  let stage: LocationOutcome['stage'] = 'coarse'

  // Telemetry must never break location, so reporter failures are swallowed.
  function report(
    result: LocationResult,
    accuracyMeters: number | null = null,
  ) {
    try {
      options.onOutcome?.({
        result,
        stage,
        durationMs: Math.max(0, now() - startedAt),
        accuracyMeters,
      })
    } catch {
      // Ignored: the outcome is informational only.
    }
  }

  function clear() {
    if (locationStatus.value === 'requesting') report('abandoned')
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
    function fail(result: LocationResult, message: string) {
      if (!isCurrent()) return
      locationStatus.value = 'failed'
      locationError.value = message
      locationSlow.value = false
      report(result)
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
            fail('unavailable', UNAVAILABLE)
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
          report('ok', locationAccuracyMeters.value)
        },
        (error) => {
          if (!isCurrent()) return
          if (!precise && error.code !== 1) {
            stage = 'precise'
            locationSlow.value = true
            try {
              request(geolocation, true)
            } catch {
              fail('unavailable', UNAVAILABLE)
            }
            return
          }
          if (error.code === 1)
            fail(
              'denied',
              'Localisation refusée. Autorisez l’accès à votre position dans les réglages du navigateur, puis réessayez.',
            )
          else if (error.code === 3)
            fail(
              'timeout',
              'La localisation a pris trop de temps. Vérifiez que la localisation de l’appareil est activée, puis réessayez.',
            )
          else fail('unavailable', UNAVAILABLE)
        },
        precise ? PRECISE_POSITION_OPTIONS : COARSE_POSITION_OPTIONS,
      )
    }

    startedAt = now()
    stage = 'coarse'
    locationStatus.value = 'requesting'
    try {
      const geolocation = getGeolocation()
      if (!geolocation) {
        fail(
          'unsupported',
          'La localisation n’est pas disponible dans ce navigateur. Continuez avec la liste par ville.',
        )
        return
      }
      request(geolocation, false)
    } catch {
      fail('unavailable', UNAVAILABLE)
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
