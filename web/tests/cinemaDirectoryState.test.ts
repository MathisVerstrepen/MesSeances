import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { computed, effectScope, watch } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import {
  cinemaDirectoryQuery,
  parseCinemaDirectoryQuery,
} from '../app/utils/cinemaDirectoryQuery.ts'
import {
  createCinemaDirectoryLocation,
  type LocationOutcome,
} from '../app/utils/cinemaDirectoryLocation.ts'

const PLACE_DEFAULTS = {
  region: '',
  department: '',
  city: '',
  arrondissement: null,
  radius: 10,
} as const

function locationHarness(
  options?: Parameters<typeof createCinemaDirectoryLocation>[1],
) {
  const requests: {
    success: PositionCallback
    failure: PositionErrorCallback | null | undefined
    options: PositionOptions | undefined
  }[] = []
  const location = createCinemaDirectoryLocation(
    () => ({
      getCurrentPosition(success, failure, options) {
        requests.push({ success, failure, options })
      },
    }),
    options,
  )
  return { location, requests }
}

function position(latitude = 50, accuracy = 20): GeolocationPosition {
  return {
    coords: {
      latitude,
      longitude: 3,
      accuracy,
      altitude: null,
      altitudeAccuracy: null,
      heading: null,
      speed: null,
      toJSON: () => ({}),
    },
    timestamp: 0,
    toJSON: () => ({}),
  }
}

function locationError(code: number): GeolocationPositionError {
  return {
    code,
    message: '',
    PERMISSION_DENIED: 1,
    POSITION_UNAVAILABLE: 2,
    TIMEOUT: 3,
  }
}

test('directory query restores all independent mode combinations and omits defaults', () => {
  for (const view of ['list', 'map'] as const) {
    for (const location of ['city', 'nearby'] as const) {
      const query = cinemaDirectoryQuery(
        {},
        { view, location, search: ' Lille ' },
      )
      assert.deepEqual(parseCinemaDirectoryQuery(query), {
        view,
        location,
        search: 'Lille',
        chains: [],
        technologies: [],
        ...PLACE_DEFAULTS,
      })
      assert.equal(query.view, view === 'map' ? 'map' : undefined)
      assert.equal(query.location, location === 'nearby' ? 'nearby' : undefined)
    }
  }
  assert.deepEqual(cinemaDirectoryQuery({}), {})
  assert.deepEqual(parseCinemaDirectoryQuery({}), {
    view: 'list',
    location: 'city',
    search: '',
    chains: [],
    technologies: [],
    ...PLACE_DEFAULTS,
  })
})

test('directory query removes invalid, empty, repeated and explicit default values', () => {
  for (const value of [
    undefined,
    null,
    '',
    'unknown',
    ['map'],
    ['nearby', 'nearby'],
  ]) {
    assert.deepEqual(cinemaDirectoryQuery({ view: value, location: value }), {})
  }
  assert.deepEqual(
    cinemaDirectoryQuery({
      view: 'list',
      location: 'city',
      q: ['Lille', 'Paris'],
    }),
    {},
  )
  assert.deepEqual(
    cinemaDirectoryQuery({ view: 'map', location: ['nearby', 'nearby'] }),
    { view: 'map' },
  )
  assert.deepEqual(
    cinemaDirectoryQuery({ view: ['map', 'map'], location: 'nearby' }),
    { location: 'nearby' },
  )
})

test('directory changes preserve unrelated query values and do not mutate input', () => {
  const query = {
    q: ' Lille ',
    view: 'map',
    location: 'nearby',
    tag: ['one', null, 'two'],
    flag: null,
  }
  const before = structuredClone(query)
  assert.deepEqual(cinemaDirectoryQuery(query, { view: 'list' }), {
    q: 'Lille',
    location: 'nearby',
    tag: query.tag,
    flag: null,
  })
  assert.deepEqual(cinemaDirectoryQuery(query, { location: 'city' }), {
    q: 'Lille',
    view: 'map',
    tag: query.tag,
    flag: null,
  })
  assert.deepEqual(cinemaDirectoryQuery(query, { search: '' }), {
    view: 'map',
    location: 'nearby',
    tag: query.tag,
    flag: null,
  })
  assert.deepEqual(query, before)
})

test('memory history restores independent modes, replaces search and does not retry on unrelated changes', async () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/cinemas', component: {} }],
  })
  await router.push('/cinemas?tag=kept')
  const { location, requests } = locationHarness()
  const scope = effectScope()
  const state = computed(() =>
    parseCinemaDirectoryQuery(router.currentRoute.value.query),
  )
  scope.run(() =>
    watch(
      () => state.value.location,
      (mode) => location.setNearbyMode(mode === 'nearby'),
      { flush: 'sync' },
    ),
  )
  async function traverse(direction: 'back' | 'forward') {
    await new Promise<void>((resolve) => {
      const remove = router.afterEach(() => {
        remove()
        resolve()
      })
      router[direction]()
    })
  }
  try {
    await router.push({
      query: cinemaDirectoryQuery(router.currentRoute.value.query, {
        view: 'map',
      }),
    })
    await router.push({
      query: cinemaDirectoryQuery(router.currentRoute.value.query, {
        location: 'nearby',
      }),
    })
    assert.equal(requests.length, 1)
    requests[0]!.failure?.(locationError(1))
    await router.replace({
      query: cinemaDirectoryQuery(router.currentRoute.value.query, {
        chains: ['ugc', 'cgr'],
      }),
    })
    assert.equal(requests.length, 1)
    assert.equal(location.locationStatus.value, 'failed')
    await router.replace({
      query: cinemaDirectoryQuery(router.currentRoute.value.query, {
        chains: [],
      }),
    })
    assert.equal(requests.length, 1)
    await router.replace({
      query: cinemaDirectoryQuery(router.currentRoute.value.query, {
        search: 'Lille',
      }),
    })
    await router.push({
      query: cinemaDirectoryQuery(router.currentRoute.value.query, {
        view: 'list',
      }),
    })
    assert.equal(requests.length, 1)
    assert.equal(location.locationStatus.value, 'failed')
    await traverse('back')
    assert.deepEqual(state.value, {
      view: 'map',
      location: 'nearby',
      search: 'Lille',
      chains: [],
      technologies: [],
      ...PLACE_DEFAULTS,
    })
    assert.equal(requests.length, 1)
    await traverse('back')
    assert.deepEqual(state.value, {
      view: 'map',
      location: 'city',
      search: '',
      chains: [],
      technologies: [],
      ...PLACE_DEFAULTS,
    })
    assert.equal(location.locationStatus.value, 'idle')
    await traverse('back')
    assert.deepEqual(state.value, {
      view: 'list',
      location: 'city',
      search: '',
      chains: [],
      technologies: [],
      ...PLACE_DEFAULTS,
    })
    await traverse('forward')
    await traverse('forward')
    assert.deepEqual(state.value, {
      view: 'map',
      location: 'nearby',
      search: 'Lille',
      chains: [],
      technologies: [],
      ...PLACE_DEFAULTS,
    })
    assert.equal(requests.length, 2)
    requests[1]!.success(position())
    assert.deepEqual(router.currentRoute.value.query, {
      tag: 'kept',
      q: 'Lille',
      view: 'map',
      location: 'nearby',
    })
  } finally {
    scope.stop()
    location.dispose()
  }
})

test('location is inert before mount activation, requests once, and retains active state across same-mode synchronization', () => {
  const { location, requests } = locationHarness()
  location.retry()
  location.setNearbyMode(false)
  assert.equal(requests.length, 0)
  location.setNearbyMode(true)
  location.retry()
  location.setNearbyMode(true)
  assert.equal(requests.length, 1)
  assert.deepEqual(requests[0]!.options, {
    enableHighAccuracy: false,
    timeout: 6000,
    maximumAge: 600000,
  })
  requests[0]!.success(position())
  assert.equal(location.locationStatus.value, 'active')
  assert.deepEqual(location.userPosition.value, { latitude: 50, longitude: 3 })
  assert.equal(location.locationAccuracyMeters.value, 20)
  location.setNearbyMode(true)
  assert.equal(requests.length, 1)
  location.setNearbyMode(false)
  assert.equal(location.userPosition.value, null)
  assert.equal(location.locationAccuracyMeters.value, null)
})

test('denial fails at once while coarse timeout and unavailable fall back once to precise positioning', () => {
  const { location, requests } = locationHarness()
  location.setNearbyMode(true)
  requests[0]!.failure?.(locationError(1))
  assert.equal(requests.length, 1)
  assert.equal(location.locationStatus.value, 'failed')
  assert.equal(location.locationSlow.value, false)
  assert.ok(location.locationError.value.includes('Localisation refusée'))

  for (const code of [2, 3]) {
    const { location, requests } = locationHarness()
    location.setNearbyMode(true)
    requests[0]!.failure?.(locationError(code))
    assert.equal(requests.length, 2)
    assert.deepEqual(requests[1]!.options, {
      enableHighAccuracy: true,
      timeout: 20000,
      maximumAge: 600000,
    })
    assert.equal(location.locationStatus.value, 'requesting')
    assert.equal(location.locationError.value, '')
    assert.equal(location.locationSlow.value, true)
    location.retry()
    assert.equal(requests.length, 2)
    requests[1]!.success(position())
    assert.equal(location.locationStatus.value, 'active')
    assert.equal(location.locationSlow.value, false)
    assert.deepEqual(location.userPosition.value, {
      latitude: 50,
      longitude: 3,
    })
  }
})

test('precise fallback failures retain intent without retry loops and permit explicit retry', () => {
  for (const [code, message] of [
    [1, 'Localisation refusée'],
    [2, 'Position indisponible'],
    [3, 'trop de temps'],
  ] as const) {
    const { location, requests } = locationHarness()
    location.setNearbyMode(true)
    requests[0]!.failure?.(locationError(3))
    requests[1]!.failure?.(locationError(code))
    assert.equal(location.locationStatus.value, 'failed')
    assert.equal(location.locationSlow.value, false)
    assert.ok(location.locationError.value.includes(message))
    location.setNearbyMode(true)
    assert.equal(requests.length, 2)
    location.retry()
    assert.equal(requests.length, 3)
    assert.equal(requests[2]!.options?.enableHighAccuracy, false)
    assert.equal(location.locationError.value, '')
    requests[0]!.success(position(20))
    requests[1]!.success(position(20))
    assert.equal(location.userPosition.value, null)
    requests[2]!.success(position())
    assert.equal(location.locationStatus.value, 'active')
  }
})

test('stale coarse failures cannot start a fallback and stale fallbacks cannot restore position', () => {
  const { location, requests } = locationHarness()
  location.setNearbyMode(true)
  location.setNearbyMode(false)
  requests[0]!.failure?.(locationError(3))
  assert.equal(requests.length, 1)
  assert.equal(location.locationSlow.value, false)

  location.setNearbyMode(true)
  requests[1]!.failure?.(locationError(3))
  assert.equal(requests.length, 3)
  location.setNearbyMode(false)
  assert.equal(location.locationSlow.value, false)
  requests[2]!.success(position())
  assert.equal(location.locationStatus.value, 'idle')
  assert.equal(location.userPosition.value, null)

  location.setNearbyMode(true)
  requests[3]!.failure?.(locationError(2))
  location.dispose()
  requests[4]!.success(position())
  requests[4]!.failure?.(locationError(3))
  assert.equal(requests.length, 5)
  assert.equal(location.locationStatus.value, 'idle')
  assert.equal(location.locationError.value, '')
})

test('a throwing precise fallback fails safely', () => {
  let calls = 0
  let failure: PositionErrorCallback | null | undefined
  const location = createCinemaDirectoryLocation(() => ({
    getCurrentPosition(_success, error) {
      calls++
      if (calls > 1) throw new Error('browser unavailable')
      failure = error
    },
  }))
  location.setNearbyMode(true)
  failure?.(locationError(3))
  assert.equal(calls, 2)
  assert.equal(location.locationStatus.value, 'failed')
  assert.equal(location.locationSlow.value, false)
  assert.ok(location.locationError.value.includes('Position indisponible'))
})

test('missing and throwing browser geolocation fail safely without automatic retries', () => {
  for (const getGeolocation of [
    () => undefined,
    () => {
      throw new Error('browser unavailable')
    },
  ]) {
    let calls = 0
    const location = createCinemaDirectoryLocation(() => {
      calls++
      return getGeolocation()
    })
    assert.equal(calls, 0)
    location.setNearbyMode(true)
    assert.equal(location.locationStatus.value, 'failed')
    location.setNearbyMode(true)
    assert.equal(calls, 1)
  }
})

test('stale success and error callbacks cannot restore position after city switch, reentry or unmount', () => {
  const { location, requests } = locationHarness()
  location.setNearbyMode(true)
  location.setNearbyMode(false)
  requests[0]!.success(position())
  requests[0]!.failure?.(locationError(1))
  assert.equal(location.locationStatus.value, 'idle')
  assert.equal(location.userPosition.value, null)
  location.setNearbyMode(true)
  requests[0]!.success(position())
  requests[0]!.failure?.(locationError(1))
  assert.equal(location.locationStatus.value, 'requesting')
  assert.equal(location.userPosition.value, null)
  location.dispose()
  requests[1]!.success(position())
  requests[1]!.failure?.(locationError(1))
  location.setNearbyMode(true)
  location.retry()
  assert.equal(requests.length, 2)
  assert.equal(location.locationStatus.value, 'idle')
  assert.equal(location.userPosition.value, null)
  assert.equal(location.locationError.value, '')
})

test('invalid browser coordinates fail and invalid accuracy is not retained', () => {
  const { location, requests } = locationHarness()
  location.setNearbyMode(true)
  requests[0]!.success(position(91))
  assert.equal(location.locationStatus.value, 'failed')
  assert.equal(location.userPosition.value, null)
  location.retry()
  requests[1]!.success(position(50, Number.NaN))
  assert.equal(location.locationStatus.value, 'active')
  assert.equal(location.locationAccuracyMeters.value, null)
})

test('each attempt reports one outcome with stage, duration and accuracy, never stale ones', () => {
  let clock = 1000
  const outcomes: LocationOutcome[] = []
  const { location, requests } = locationHarness({
    onOutcome: (outcome) => outcomes.push(outcome),
    now: () => clock,
  })
  const outcome = (
    result: LocationOutcome['result'],
    stage: LocationOutcome['stage'],
    durationMs = 0,
    accuracyMeters: number | null = null,
  ): LocationOutcome => ({ result, stage, durationMs, accuracyMeters })

  location.setNearbyMode(true)
  clock += 1500
  requests[0]!.success(position(50, 35))
  assert.deepEqual(outcomes, [outcome('ok', 'coarse', 1500, 35)])
  location.setNearbyMode(false)
  assert.equal(outcomes.length, 1)

  location.setNearbyMode(true)
  clock += 6000
  requests[1]!.failure?.(locationError(3))
  assert.equal(outcomes.length, 1)
  clock += 20000
  requests[2]!.failure?.(locationError(3))
  assert.deepEqual(outcomes[1], outcome('timeout', 'precise', 26000))

  location.retry()
  requests[3]!.failure?.(locationError(2))
  clock += 3000
  requests[4]!.success(position(50, Number.NaN))
  assert.deepEqual(outcomes[2], outcome('ok', 'precise', 3000))

  location.setNearbyMode(false)
  location.setNearbyMode(true)
  requests[5]!.failure?.(locationError(3))
  clock += 4000
  location.setNearbyMode(false)
  assert.deepEqual(outcomes[3], outcome('abandoned', 'precise', 4000))
  requests[6]!.success(position())
  requests[5]!.failure?.(locationError(1))
  assert.equal(outcomes.length, 4)

  location.setNearbyMode(true)
  requests[7]!.failure?.(locationError(1))
  assert.deepEqual(outcomes[4], outcome('denied', 'coarse'))
  location.retry()
  location.dispose()
  assert.deepEqual(outcomes[5], outcome('abandoned', 'coarse'))
  requests[8]!.success(position())
  assert.equal(requests.length, 9)
  assert.equal(outcomes.length, 6)
})

test('unsupported, throwing and invalid positions report their result and reporter errors stay contained', () => {
  const results: LocationOutcome['result'][] = []
  const onOutcome = (outcome: LocationOutcome) => results.push(outcome.result)
  createCinemaDirectoryLocation(() => undefined, { onOutcome }).setNearbyMode(
    true,
  )
  createCinemaDirectoryLocation(
    () => {
      throw new Error('browser unavailable')
    },
    { onOutcome },
  ).setNearbyMode(true)
  const { location, requests } = locationHarness({ onOutcome })
  location.setNearbyMode(true)
  requests[0]!.success(position(91))
  assert.deepEqual(results, ['unsupported', 'unavailable', 'unavailable'])

  const broken = locationHarness({
    onOutcome: () => {
      throw new Error('tracker unavailable')
    },
  })
  broken.location.setNearbyMode(true)
  broken.requests[0]!.success(position())
  assert.equal(broken.location.locationStatus.value, 'active')
  broken.location.setNearbyMode(false)
  broken.location.setNearbyMode(true)
  broken.requests[1]!.failure?.(locationError(1))
  assert.equal(broken.location.locationStatus.value, 'failed')
  broken.location.retry()
  broken.location.dispose()
  assert.equal(broken.location.locationStatus.value, 'idle')
})

test('page wires route-derived display, push navigation, mounted activation and disposal', async () => {
  const page = await readFile(
    new URL('../app/pages/cinemas.vue', import.meta.url),
    'utf8',
  )
  assert.match(
    page,
    /const routeState = computed\(\(\) => parseCinemaDirectoryQuery\(route\.query\)\)/,
  )
  assert.match(page, /function navigate[\s\S]*?router\.push\(\{ query \}\)/)
  assert.match(
    page,
    /watch\(\s*isNearby,[\s\S]*?if \(isMounted\) location\.setNearbyMode[\s\S]*?flush: 'sync'/,
  )
  assert.match(
    page,
    /onMounted\(async \(\) => \{\s*isMounted = true\s*location\.setNearbyMode/,
  )
  assert.match(page, /onBeforeUnmount\([\s\S]*?location\.dispose\(\)/)
  assert.match(page, /if \(isNearby\.value\) location\.retry\(\)/)
  assert.doesNotMatch(page, /localStorage|sessionStorage|console\./)
})
