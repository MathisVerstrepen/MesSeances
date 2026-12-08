import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import { computed, nextTick, ref, watch, type Ref } from 'vue'
import type { useNearbyTheaterSelection } from '../app/composables/useNearbyTheaterSelection.ts'
import * as location from '../app/utils/cinemaDirectoryLocation.ts'
import type { LocationOutcome } from '../app/utils/cinemaDirectoryLocation.ts'
import * as distance from '../app/utils/theaterDistance.ts'
import { executeModule } from './helpers/renderVue.ts'

const source = (
  await readFile(
    new URL('../app/composables/useNearbyTheaterSelection.ts', import.meta.url),
    'utf8',
  )
).replaceAll('import.meta.client', 'true')

const LILLE = { latitude: 50.6292, longitude: 3.0573 }
const THEATERS = [
  {
    id: 'arras',
    name: 'Arras',
    city: 'Arras',
    latitude: 50.291,
    longitude: 2.7775,
  },
  {
    id: 'lille',
    name: 'Lille',
    city: 'Lille',
    latitude: 50.6365,
    longitude: 3.0635,
  },
  {
    id: 'unlocated',
    name: 'Sans adresse',
    city: 'Lille',
    latitude: null,
    longitude: null,
  },
  {
    id: 'amiens',
    name: 'Amiens',
    city: 'Amiens',
    latitude: 49.8941,
    longitude: 2.2958,
  },
  {
    id: 'roubaix',
    name: 'Roubaix',
    city: 'Roubaix',
    latitude: 50.6942,
    longitude: 3.1746,
  },
]

type Request = {
  success: PositionCallback
  failure: PositionErrorCallback | null | undefined
}

function position(point = LILLE, accuracy = 30): GeolocationPosition {
  return {
    coords: {
      ...point,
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

// One shared tab: useState survives page instances, each page has its own lifecycle.
function tab() {
  const states = new Map<string, Ref<unknown>>()
  const requests: Request[] = []
  const outcomes: { source: string; outcome: LocationOutcome }[] = []
  function page(
    saved: { ids?: string[]; initialized?: boolean; source?: string } = {},
  ) {
    const unmount: (() => void)[] = []
    const ids = saved.ids ?? []
    const selection = {
      theaters: ref(THEATERS),
      activeTheaterIds: ref(ids),
      activeTheaters: ref(
        THEATERS.filter((theater) => ids.includes(theater.id)),
      ),
      isInitialized: ref(saved.initialized ?? true),
      selectionScopeKey: ref(0),
    }
    const module = executeModule<{
      useNearbyTheaterSelection: typeof useNearbyTheaterSelection
    }>(
      source,
      {
        computed,
        watch,
        navigator: {
          geolocation: {
            getCurrentPosition: (
              success: PositionCallback,
              failure?: PositionErrorCallback | null,
            ) => {
              requests.push({ success, failure })
            },
          },
        },
        useState: <T>(key: string, init: () => T) => {
          if (!states.has(key)) states.set(key, ref(init()))
          return states.get(key)
        },
        useLocationAnalytics: (name: string) => (outcome: LocationOutcome) =>
          outcomes.push({ source: name, outcome }),
        onBeforeUnmount: (callback: () => void) => unmount.push(callback),
      },
      {
        '~/utils/cinemaDirectoryLocation': location,
        '~/utils/theaterDistance': distance,
      },
    )
    // SAFETY: the fixture provides every selection field the composable reads.
    const nearby = module.useNearbyTheaterSelection(
      selection as never,
      // SAFETY: the tests pass allowlisted telemetry sources only.
      (saved.source ?? 'film') as never,
    )
    return {
      nearby,
      saved: selection,
      unmount: () => {
        for (const callback of unmount) callback()
      },
    }
  }
  return { page, requests, outcomes }
}

test('nearby cinemas are located ones within the radius, nearest first and capped', () => {
  assert.deepEqual(
    distance
      .nearbyTheaterRows(THEATERS, LILLE)
      .map((row) => [row.theater.id, Math.round(row.distanceKm ?? -1)]),
    [
      ['lille', 1],
      ['roubaix', 11],
      ['arras', 43],
    ],
  )
  const crowded = Array.from({ length: 120 }, (_, index) => ({
    id: `t${index}`,
    name: `T${index}`,
    city: 'Lille',
    latitude: LILLE.latitude + index * 0.001,
    longitude: LILLE.longitude,
  }))
  const rows = distance.nearbyTheaterRows(crowded, LILLE)
  assert.equal(rows.length, distance.NEARBY_THEATER_LIMIT)
  assert.equal(rows[0]!.theater.id, 't0')
  assert.equal(rows.at(-1)!.theater.id, 't99')
  assert.deepEqual(
    distance.nearbyTheaterRows(THEATERS, { latitude: 43.3, longitude: 5.37 }),
    [],
  )
})

test('nearby mode is offered only without a selection and substitutes nearby cinemas', async () => {
  const { page, requests, outcomes } = tab()
  const selected = page({ ids: ['amiens'] })
  assert.equal(selected.nearby.available.value, false)
  const loading = page({ initialized: false })
  assert.equal(loading.nearby.available.value, false)

  const { nearby, saved } = page()
  assert.equal(nearby.available.value, true)
  assert.equal(nearby.active.value, false)
  assert.deepEqual(nearby.selection.activeTheaterIds.value, [])
  assert.equal(requests.length, 0)

  nearby.start()
  assert.equal(nearby.status.value, 'requesting')
  requests[0]!.success(position())
  await nextTick()
  assert.equal(nearby.active.value, true)
  assert.deepEqual(nearby.selection.activeTheaterIds.value, [
    'lille',
    'roubaix',
    'arras',
  ])
  assert.deepEqual(
    nearby.selection.activeTheaters.value.map((theater) => theater.id),
    ['lille', 'roubaix', 'arras'],
  )
  assert.equal(Math.round(nearby.distances.value.get('roubaix') ?? 0), 11)
  assert.equal(nearby.accuracyMeters.value, 30)
  assert.deepEqual(
    outcomes.map(({ source, outcome }) => [source, outcome.result]),
    [['film', 'ok']],
  )

  // Choosing cinemas wins over the nearby substitute.
  saved.activeTheaterIds.value = ['amiens']
  assert.equal(nearby.available.value, false)
  assert.deepEqual(nearby.selection.activeTheaterIds.value, ['amiens'])
  saved.activeTheaterIds.value = []
  assert.equal(nearby.active.value, true)
})

test('the position stays in tab memory for later pages until turned off', async () => {
  const { page, requests, outcomes } = tab()
  const first = page()
  first.nearby.start()
  requests[0]!.success(position())
  await nextTick()
  first.unmount()

  // Another page kind (planning, search) reuses the same tab position.
  const planning = page({ source: 'planning' })
  assert.equal(planning.nearby.active.value, true)
  planning.unmount()

  const second = page()
  assert.equal(second.nearby.active.value, true)
  assert.equal(second.nearby.status.value, 'idle')
  assert.equal(requests.length, 1)
  second.nearby.stop()
  assert.equal(second.nearby.active.value, false)
  assert.deepEqual(second.nearby.selection.activeTheaterIds.value, [])

  const third = page({ source: 'recherche' })
  assert.equal(third.nearby.active.value, false)
  third.nearby.start()
  assert.equal(requests.length, 2)
  requests[1]!.success(position())
  await nextTick()
  assert.deepEqual(
    outcomes.map(({ source }) => source),
    ['film', 'recherche'],
  )
})

test('no cinema nearby keeps the nationwide schedule and failures permit retry', async () => {
  const { page, requests } = tab()
  const { nearby } = page()
  nearby.start()
  requests[0]!.failure?.({
    code: 1,
    message: '',
    PERMISSION_DENIED: 1,
    POSITION_UNAVAILABLE: 2,
    TIMEOUT: 3,
  })
  assert.equal(nearby.status.value, 'failed')
  assert.match(nearby.error.value, /Localisation refusée/)
  assert.equal(nearby.active.value, false)

  nearby.start()
  assert.equal(requests.length, 2)
  requests[1]!.success(position({ latitude: 43.3, longitude: 5.37 }))
  await nextTick()
  assert.equal(nearby.noneNearby.value, true)
  assert.equal(nearby.active.value, false)
  assert.deepEqual(nearby.selection.activeTheaterIds.value, [])
  nearby.stop()
  assert.equal(nearby.noneNearby.value, false)
})

test('leaving the page abandons a pending request and ignores its late answer', async () => {
  const { page, requests, outcomes } = tab()
  const first = page()
  first.nearby.start()
  first.unmount()
  requests[0]!.success(position())
  await nextTick()
  assert.equal(page().nearby.active.value, false)
  assert.deepEqual(
    outcomes.map(({ outcome }) => outcome.result),
    ['abandoned'],
  )
})
