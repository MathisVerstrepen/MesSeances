import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import test from 'node:test'
import type { Provider, Theater } from '../app/types/api.ts'
import {
  buildTheaterFeatureCollection,
  theaterFeatureBounds,
  CINEMA_BRAND_COLORS,
  THEATER_PROVIDER_COLORS,
  THEATER_MAP_LEGEND,
  THEATER_PROVIDER_LABELS,
} from '../app/utils/theaterMap.ts'
import { haversineDistanceKm } from '../app/utils/theaterDistance.ts'

function theater(overrides: Partial<Theater> & Pick<Theater, 'id'>): Theater {
  return {
    provider: 'ugc',
    slug: overrides.id,
    name: overrides.id,
    address: '1 rue du cinéma',
    city: 'Lille',
    city_slug: 'lille',
    postal_code: '59000',
    available_dates: [],
    accepted_passes: [],
    latitude: 50.6292,
    longitude: 3.0573,
    ...overrides,
  }
}

test('defines an exhaustive provider palette', () => {
  const providers: Provider[] = [
    'ugc',
    'kinepolis',
    'pathe',
    'cgr',
    'megarama',
    'cineville',
    'mk2',
    'cinewest',
    'grandecran',
    'noecinemas',
    'veo',
    'majestic',
    'cineode',
    'cinemovida',
    'ocine',
    'ticketingcine',
    'scare',
    'webedia',
    'cotecine',
    'cinedigital',
    'notrebilletterie',
    'cinemasites',
    'arinasoft',
  ]
  assert.deepEqual(Object.keys(THEATER_PROVIDER_COLORS), providers)
  assert.deepEqual(THEATER_PROVIDER_COLORS, {
    ugc: '#0b5cad',
    kinepolis: '#7e22ce',
    pathe: '#d97706',
    cgr: '#c81e1e',
    megarama: '#ffff00',
    cineville: '#00bfa5',
    mk2: '#334155',
    cinewest: '#15803d',
    grandecran: '#ec4899',
    noecinemas: '#795548',
    veo: '#a3e635',
    majestic: '#fb8c73',
    cineode: '#06b6d4',
    cinemovida: '#4c0519',
    ocine: '#a5b4fc',
    ticketingcine: '#78716c',
    scare: '#78716c',
    webedia: '#78716c',
    cotecine: '#78716c',
    cinedigital: '#78716c',
    notrebilletterie: '#78716c',
    cinemasites: '#78716c',
    arinasoft: '#78716c',
  })
  assert.deepEqual(Object.keys(THEATER_PROVIDER_LABELS), providers)
  assert.equal(THEATER_PROVIDER_LABELS.cinewest, 'Cinewest')
})

test('markers and legend share the provider palette, one entry per chain', async () => {
  const component = await readFile(
    new URL('../app/components/CinemaTheaterMap.client.vue', import.meta.url),
    'utf8',
  )
  // Independent cinema providers share one public chain, color and label.
  const independent = [
    'ticketingcine',
    'scare',
    'webedia',
    'cotecine',
    'cinedigital',
    'notrebilletterie',
    'cinemasites',
    'arinasoft',
  ] as const
  const grouped = new Set<string>(independent.slice(1))
  const colors = Object.entries(THEATER_PROVIDER_COLORS)
    .filter(([provider]) => !grouped.has(provider))
    .map(([, color]): string => color)
    .concat(Object.values(CINEMA_BRAND_COLORS))
  assert.equal(new Set(colors).size, colors.length)
  for (const provider of independent)
    assert.equal(
      THEATER_PROVIDER_COLORS[provider],
      THEATER_PROVIDER_COLORS.ticketingcine,
    )
  for (const provider of Object.keys(THEATER_PROVIDER_COLORS)) {
    assert.match(
      component,
      new RegExp(`'${provider}',\\s*THEATER_PROVIDER_COLORS\\.${provider}`),
    )
  }
  for (const brand of Object.keys(CINEMA_BRAND_COLORS))
    assert.match(
      component,
      new RegExp(`'${brand}',\\s*CINEMA_BRAND_COLORS\\.${brand}`),
    )
  assert.match(component, /v-for="entry in THEATER_MAP_LEGEND"/)
  assert.match(component, /backgroundColor: entry\.color/)
  assert.equal(THEATER_MAP_LEGEND.length, colors.length)
  assert.deepEqual(
    THEATER_MAP_LEGEND.filter(
      (entry) => entry.label === 'Cinémas indépendants',
    ),
    [
      {
        provider: 'ticketingcine',
        label: 'Cinémas indépendants',
        color: '#78716c',
      },
    ],
  )
})

test('Cinewest partners keep their provider and namespaced map identity', () => {
  const id = 'cinewest-ticketingcine-EMS1378'
  const collection = buildTheaterFeatureCollection(
    [theater({ id, provider: 'cinewest', name: 'Capitole Studios' })],
    new Set([id]),
  )
  assert.deepEqual(collection.features[0]?.properties, {
    id,
    provider: 'cinewest',
    chain: 'cinewest',
    favorite: true,
  })
})

test('excludes invalid coordinate pairs and keeps longitude-latitude order', () => {
  const collection = buildTheaterFeatureCollection(
    [
      theater({ id: 'valid', latitude: 48.8566, longitude: 2.3522 }),
      theater({ id: 'partial', longitude: null }),
      theater({ id: 'nan', latitude: Number.NaN }),
      theater({ id: 'latitude-range', latitude: 91 }),
      theater({ id: 'longitude-range', longitude: -181 }),
    ],
    new Set(),
  )

  assert.equal(collection.features.length, 1)
  assert.deepEqual(
    collection.features[0]?.geometry.coordinates,
    [2.3522, 48.8566],
  )
  assert.deepEqual(collection.features[0]?.properties, {
    id: 'valid',
    provider: 'ugc',
    chain: 'ugc',
    favorite: false,
  })
})

test('updates only favorite feature properties without mutating input', () => {
  const theaters = [
    theater({ id: 'ugc' }),
    theater({
      id: 'cgr',
      provider: 'cgr',
      latitude: 45.764,
      longitude: 4.8357,
    }),
  ]
  const before = structuredClone(theaters)
  const collection = buildTheaterFeatureCollection(theaters, new Set(['cgr']))

  assert.deepEqual(theaters, before)
  assert.deepEqual(
    collection.features.map((feature) => [
      feature.properties.id,
      feature.properties.favorite,
    ]),
    [
      ['ugc', false],
      ['cgr', true],
    ],
  )
  assert.deepEqual(Object.keys(collection.features[0]!.properties).sort(), [
    'chain',
    'favorite',
    'id',
    'provider',
  ])
})

test('spreads coincident theaters deterministically on a 35 meter ring', () => {
  const origin = { latitude: 50.6292, longitude: 3.0573 }
  const theaters = [
    theater({ id: 'c' }),
    theater({ id: 'a' }),
    theater({ id: 'b' }),
  ]
  const before = structuredClone(theaters)
  const collection = buildTheaterFeatureCollection(theaters, new Set())
  const reversed = buildTheaterFeatureCollection(
    [...theaters].reverse(),
    new Set(),
  )

  assert.deepEqual(theaters, before)
  assert.deepEqual(collection, reversed)
  assert.deepEqual(
    collection.features.map((feature) => feature.properties.id),
    ['a', 'b', 'c'],
  )
  for (const feature of collection.features) {
    const [longitude, latitude] = feature.geometry.coordinates
    const distance = haversineDistanceKm(origin, { latitude, longitude })
    assert.ok(distance !== null && Math.abs(distance - 0.035) < 0.000001)
  }
})

test('keeps singleton coordinates exact and calculates empty, singleton, and multiple bounds', () => {
  const empty = buildTheaterFeatureCollection(
    [theater({ id: 'missing', latitude: null })],
    new Set(),
  )
  assert.equal(theaterFeatureBounds(empty), null)

  const singleton = buildTheaterFeatureCollection(
    [theater({ id: 'one', latitude: 43.3, longitude: 5.4 })],
    new Set(),
  )
  assert.deepEqual(singleton.features[0]?.geometry.coordinates, [5.4, 43.3])
  assert.deepEqual(theaterFeatureBounds(singleton), {
    west: 5.4,
    south: 43.3,
    east: 5.4,
    north: 43.3,
    count: 1,
  })

  const multiple = buildTheaterFeatureCollection(
    [
      theater({ id: 'north-west', latitude: 51, longitude: -5 }),
      theater({ id: 'south-east', latitude: 42, longitude: 9 }),
    ],
    new Set(),
  )
  assert.deepEqual(theaterFeatureBounds(multiple), {
    west: -5,
    south: 42,
    east: 9,
    north: 51,
    count: 2,
  })
})
