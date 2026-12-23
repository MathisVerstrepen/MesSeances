import type { Feature, FeatureCollection, Point } from 'geojson'
import type { CinemaBrand, CinemaChain, Provider, Theater } from '../types/api'
import { CINEMA_BRAND_LABELS, CINEMA_BRANDS } from './cinemaBrands.ts'
import { publicChain } from './cinemaChains.ts'
import { isValidGeographicPoint } from './theaterDistance.ts'

export const THEATER_PROVIDER_COLORS = {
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
} satisfies Record<Provider, string>

// Brands override the color of the platform their cinemas are read through.
export const CINEMA_BRAND_COLORS = {
  utopia: '#e879f9',
  confluences: '#7f1d1d',
  cineplanet: '#000000',
  cineparadis: '#1e1b8b',
  dulac: '#fecdd3',
  grandclub: '#4d5d0a',
} satisfies Record<CinemaBrand, string>

export const THEATER_PROVIDER_LABELS = {
  ugc: 'UGC',
  kinepolis: 'Kinepolis',
  pathe: 'Pathé',
  cgr: 'CGR',
  megarama: 'Megarama',
  cineville: 'Cinéville',
  mk2: 'MK2',
  cinewest: 'Cinewest',
  grandecran: 'Grand Ecran',
  noecinemas: 'Noé Cinémas',
  veo: 'Véo Cinémas',
  majestic: 'Majestic Cinémas',
  cineode: 'Cinéode',
  cinemovida: 'Ciné-Movida',
  ocine: 'Ociné',
  ticketingcine: 'Cinémas indépendants',
  scare: 'Cinémas indépendants',
  webedia: 'Cinémas indépendants',
  cotecine: 'Cinémas indépendants',
  cinedigital: 'Cinémas indépendants',
  notrebilletterie: 'Cinémas indépendants',
  cinemasites: 'Cinémas indépendants',
  arinasoft: 'Cinémas indépendants',
} satisfies Record<Provider, string>

// One legend entry per distinct label: independent providers share theirs.
const providerLegend = Object.entries(THEATER_PROVIDER_LABELS)
  .filter(
    ([, label], index, entries) =>
      entries.findIndex(([, other]) => other === label) === index,
  )
  .map(([provider, label]) => ({
    provider,
    label,
    // SAFETY: entries come from the Provider-keyed label record.
    color: THEATER_PROVIDER_COLORS[provider as Provider],
  }))

export const THEATER_MAP_LEGEND: readonly {
  provider: string
  label: string
  color: string
}[] = [
  ...providerLegend,
  ...CINEMA_BRANDS.map((brand) => ({
    provider: brand,
    label: CINEMA_BRAND_LABELS[brand],
    color: CINEMA_BRAND_COLORS[brand],
  })),
]

export interface TheaterMapProperties {
  id: string
  provider: Provider
  chain: CinemaChain
  favorite: boolean
}

export type TheaterMapFeature = Feature<Point, TheaterMapProperties>
export type TheaterMapFeatureCollection = FeatureCollection<
  Point,
  TheaterMapProperties
>

export interface TheaterMapBounds {
  west: number
  south: number
  east: number
  north: number
  count: number
}

const EARTH_RADIUS_METERS = 6_371_000
const COINCIDENT_SPREAD_METERS = 35

function spreadCoordinate(
  longitude: number,
  latitude: number,
  bearing: number,
): [number, number] {
  const angularDistance = COINCIDENT_SPREAD_METERS / EARTH_RADIUS_METERS
  const latitudeRadians = (latitude * Math.PI) / 180
  const longitudeRadians = (longitude * Math.PI) / 180
  const bearingRadians = (bearing * Math.PI) / 180
  const destinationLatitude = Math.asin(
    Math.sin(latitudeRadians) * Math.cos(angularDistance) +
      Math.cos(latitudeRadians) *
        Math.sin(angularDistance) *
        Math.cos(bearingRadians),
  )
  const destinationLongitude =
    longitudeRadians +
    Math.atan2(
      Math.sin(bearingRadians) *
        Math.sin(angularDistance) *
        Math.cos(latitudeRadians),
      Math.cos(angularDistance) -
        Math.sin(latitudeRadians) * Math.sin(destinationLatitude),
    )

  return [
    (((destinationLongitude * 180) / Math.PI + 540) % 360) - 180,
    (destinationLatitude * 180) / Math.PI,
  ]
}

export function buildTheaterFeatureCollection(
  theaters: readonly Theater[],
  favoriteTheaterIds: ReadonlySet<string>,
): TheaterMapFeatureCollection {
  const locatedTheaters = theaters
    .filter((theater) =>
      isValidGeographicPoint({
        latitude: theater.latitude ?? Number.NaN,
        longitude: theater.longitude ?? Number.NaN,
      }),
    )
    .toSorted((left, right) => {
      const longitudeDifference = left.longitude! - right.longitude!
      if (longitudeDifference !== 0) return longitudeDifference
      const latitudeDifference = left.latitude! - right.latitude!
      if (latitudeDifference !== 0) return latitudeDifference
      return (
        left.id.localeCompare(right.id, 'fr-FR') ||
        (left.id < right.id ? -1 : left.id > right.id ? 1 : 0)
      )
    })

  const groups = new Map<string, Theater[]>()
  for (const theater of locatedTheaters) {
    const key = `${theater.longitude},${theater.latitude}`
    const group = groups.get(key) ?? []
    group.push(theater)
    groups.set(key, group)
  }

  const features: TheaterMapFeature[] = []
  for (const group of groups.values()) {
    for (const [index, theater] of group.entries()) {
      const longitude = theater.longitude!
      const latitude = theater.latitude!
      const coordinates: [number, number] =
        group.length === 1
          ? [longitude, latitude]
          : spreadCoordinate(longitude, latitude, (index * 360) / group.length)
      features.push({
        type: 'Feature',
        geometry: { type: 'Point', coordinates },
        properties: {
          id: theater.id,
          provider: theater.provider,
          chain: publicChain(theater.provider, theater.id),
          favorite: favoriteTheaterIds.has(theater.id),
        },
      })
    }
  }

  return { type: 'FeatureCollection', features }
}

export function theaterFeatureBounds(
  collection: TheaterMapFeatureCollection,
): TheaterMapBounds | null {
  const first = collection.features[0]?.geometry.coordinates
  if (!first) return null

  let west = first[0]!
  let south = first[1]!
  let east = first[0]!
  let north = first[1]!
  for (const feature of collection.features.slice(1)) {
    const longitude = feature.geometry.coordinates[0]!
    const latitude = feature.geometry.coordinates[1]!
    west = Math.min(west, longitude)
    south = Math.min(south, latitude)
    east = Math.max(east, longitude)
    north = Math.max(north, latitude)
  }
  return { west, south, east, north, count: collection.features.length }
}
