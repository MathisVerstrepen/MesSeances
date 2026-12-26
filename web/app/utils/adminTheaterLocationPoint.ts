import type { GeographicPoint } from './theaterDistance.ts'

/** What was typed in « Adresse, coordonnées ou lien ». */
export type AdminLocationInput =
  | { kind: 'empty' }
  | { kind: 'point'; point: GeographicPoint }
  | { kind: 'address'; text: string }
  | { kind: 'error'; message: string }

/** IGN refuses shorter searches. */
const MIN_ADDRESS_LENGTH = 3
const NUMBER = String.raw`[+-]?\d{1,3}(?:[.,]\d+)?`
const PAIR = new RegExp(
  String.raw`^\(?\s*(${NUMBER})°?(?:\s*[,;]\s*|\s+)(${NUMBER})°?\s*\)?$`,
)
const SHORT_LINK_HOSTS = new Set(['maps.app.goo.gl', 'goo.gl', 'osm.org'])
const LINK_PARAMETERS = [
  'q',
  'query',
  'll',
  'center',
  'destination',
  'daddr',
  'coordinate',
]

const readNumber = (value: string) => Number(value.replace(',', '.'))

/** Two decimal numbers, with a dot or a comma; whole numbers are not a point. */
function readPair(text: string): GeographicPoint | null {
  const [, latitude = '', longitude = ''] = PAIR.exec(text.trim()) ?? []
  if (!/[.,]/.test(latitude) && !/[.,]/.test(longitude)) return null
  return {
    latitude: readNumber(latitude),
    longitude: readNumber(longitude),
  }
}

function checkPoint(point: GeographicPoint): AdminLocationInput {
  if (Math.abs(point.latitude) > 90)
    return {
      kind: 'error',
      message: 'La latitude doit être comprise entre -90 et 90.',
    }
  if (Math.abs(point.longitude) > 180)
    return {
      kind: 'error',
      message: 'La longitude doit être comprise entre -180 et 180.',
    }
  return { kind: 'point', point }
}

function readUrl(text: string): URL | null {
  if (!/^(?:https?:\/\/|www\.|maps\.)\S+$/i.test(text)) return null
  try {
    return new URL(/^https?:/i.test(text) ? text : `https://${text}`)
  } catch {
    return null
  }
}

/** Google Maps, OpenStreetMap and Apple Maps links. */
function readLink(url: URL): GeographicPoint | null {
  const { searchParams } = url
  // The pin of a Google place comes before the centre of the view.
  const pins = [
    ...url.href.matchAll(/!3d(-?\d+(?:\.\d+)?)!4d(-?\d+(?:\.\d+)?)/g),
  ]
  const [, pinLatitude, pinLongitude] = pins.at(-1) ?? []
  if (pinLatitude && pinLongitude)
    return { latitude: Number(pinLatitude), longitude: Number(pinLongitude) }
  const markerLatitude = searchParams.get('mlat')
  const markerLongitude = searchParams.get('mlon')
  if (markerLatitude && markerLongitude)
    return readPair(`${markerLatitude} ${markerLongitude}`)
  for (const name of LINK_PARAMETERS) {
    const point = readPair(searchParams.get(name) ?? '')
    if (point) return point
  }
  for (const part of url.pathname.split('/')) {
    const point = readPair(part.replace(/%2C/gi, ',').replace(/%20|\+/g, ' '))
    if (point) return point
  }
  const view =
    /@(-?\d+\.\d+),(-?\d+\.\d+)/.exec(url.pathname) ??
    /map=\d+(?:\.\d+)?\/(-?\d+\.\d+)\/(-?\d+\.\d+)/.exec(url.hash)
  return view ? { latitude: Number(view[1]), longitude: Number(view[2]) } : null
}

export function readLocationInput(raw: string): AdminLocationInput {
  const text = raw.trim().replace(/\s+/g, ' ')
  if (!text) return { kind: 'empty' }
  const url = readUrl(text)
  if (url) {
    if (SHORT_LINK_HOSTS.has(url.hostname.replace(/^www\./, '')))
      return {
        kind: 'error',
        message: 'Lien court : ouvrez-le, puis collez l’adresse complète.',
      }
    const point = readLink(url)
    return point
      ? checkPoint(point)
      : { kind: 'error', message: 'Aucune coordonnée dans ce lien.' }
  }
  const point = readPair(text)
  if (point) return checkPoint(point)
  if (text.length < MIN_ADDRESS_LENGTH || !/^[\p{L}\p{N}]/u.test(text))
    return {
      kind: 'error',
      message: 'Indiquez une adresse, des coordonnées ou un lien.',
    }
  return { kind: 'address', text: text.slice(0, 200) }
}
