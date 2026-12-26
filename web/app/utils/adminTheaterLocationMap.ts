import type { FeatureCollection, Point } from 'geojson'
import type { Map as MapLibreMap } from 'maplibre-gl'
import type { AdminTheaterPosition } from '../types/api.ts'
import { currentPoint } from './adminTheaterLocations.ts'
import type { GeographicPoint } from './theaterDistance.ts'

export type LocationBounds = [[number, number], [number, number]]
export type LocationFeatures = FeatureCollection<
  Point,
  { id: string; name: string; manual: boolean }
>

export const FRANCE_BOUNDS: LocationBounds = [
  [-5.5, 41.2],
  [9.8, 51.3],
]

/** The style names icons its own sprite lacks: they stay empty. */
export function ignoreMissingIcons(map: MapLibreMap) {
  map.setMissingStyleImageResolver((id) => {
    if (!map.hasImage(id))
      map.addImage(id, { width: 1, height: 1, data: new Uint8Array(4) })
  })
}

/** Public positions, except the cinema being placed: it has its own marker. */
export function locationFeatures(
  items: readonly AdminTheaterPosition[],
  openId: string | null,
): LocationFeatures {
  return {
    type: 'FeatureCollection',
    features: items.flatMap((item) => {
      const point = currentPoint(item)
      if (!point || !item.published || item.theater_id === openId) return []
      return [
        {
          type: 'Feature' as const,
          geometry: {
            type: 'Point' as const,
            coordinates: [point.longitude, point.latitude],
          },
          properties: {
            id: item.theater_id,
            name: item.name,
            manual: item.status === 'manual',
          },
        },
      ]
    }),
  }
}

export function boundsOf(
  points: readonly GeographicPoint[],
): LocationBounds | null {
  if (!points.length) return null
  const latitudes = points.map((point) => point.latitude)
  const longitudes = points.map((point) => point.longitude)
  return [
    [Math.min(...longitudes), Math.min(...latitudes)],
    [Math.max(...longitudes), Math.max(...latitudes)],
  ]
}
