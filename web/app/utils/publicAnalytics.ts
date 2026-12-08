import type { LocationOutcome } from './cinemaDirectoryLocation.ts'

// Explicit public catalog routes only. Never derive analytics from fullPath or titles.
const titles = {
  '/': 'Accueil',
  '/planning': 'Planning',
  '/recherche': 'Recherche',
  '/films': 'Films',
  '/films/prochainement': 'Prochainement',
  '/cinemas': 'Cinémas',
  '/statistiques': 'Statistiques',
  '/mentions-legales': 'Mentions légales',
  '/confidentialite': 'Confidentialité',
  '/credits': 'Crédits',
}

export function publicAnalyticsPage(path: string, matched = true) {
  if (!matched) return null
  const title = Object.entries(titles).find(([route]) => route === path)?.[1]
  if (title) return { path, title }
  if (/^\/film\/[a-z0-9]+(?:-[a-z0-9]+)*$/.test(path))
    return { path, title: 'Film' }
  if (/^\/cinema\/[a-z0-9]+(?:-[a-z0-9]+)*$/.test(path))
    return { path, title: 'Cinéma' }
  if (/^\/ville\/[a-z0-9]+(?:-[a-z0-9]+)*\/cinemas$/.test(path))
    return { path, title: 'Cinémas par ville' }
  return null
}

export function publicAnalyticsReferrer(raw: string, origin: string): string {
  try {
    const url = new URL(raw)
    return /^https?:$/.test(url.protocol) && url.origin !== origin
      ? url.origin
      : ''
  } catch {
    return ''
  }
}

export type PublicPageview = {
  website: string
  hostname: string
  language: string
  screen: string
  url: string
  title: string
  referrer: string
}

// The only custom event: the outcome of one cinema-directory location attempt.
// Every value is a fixed category; coordinates never leave the page.
const locationEventValues = {
  resultat: ['ok', 'refus', 'delai', 'indisponible', 'non_supporte', 'abandon'],
  etape: ['approx', 'precise'],
  duree: ['<2s', '2-6s', '6-15s', '15-30s', '>30s'],
  precision: ['<100m', '100m-1km', '1-10km', '>10km'],
  source: ['page', 'selecteur', 'film', 'planning', 'recherche'],
} as const
type LocationEventValues = typeof locationEventValues

export type LocationEventSource = LocationEventValues['source'][number]
export type LocationEventData = {
  resultat: LocationEventValues['resultat'][number]
  etape: LocationEventValues['etape'][number]
  duree: LocationEventValues['duree'][number]
  source: LocationEventSource
  precision?: LocationEventValues['precision'][number]
}
export type PublicEvent = PublicPageview & {
  name: 'localisation'
  data: LocationEventData
}

const locationEventPage = {
  path: '/cinemas',
  title: titles['/cinemas'],
} as const
const MAX_QUEUED_EVENTS = 5

const locationResults = {
  ok: 'ok',
  denied: 'refus',
  timeout: 'delai',
  unavailable: 'indisponible',
  unsupported: 'non_supporte',
  abandoned: 'abandon',
} as const satisfies Record<
  LocationOutcome['result'],
  LocationEventData['resultat']
>

export function locationEventData(
  outcome: LocationOutcome,
  source: LocationEventSource,
): LocationEventData {
  const ms = outcome.durationMs
  const data: LocationEventData = {
    resultat: locationResults[outcome.result],
    etape: outcome.stage === 'precise' ? 'precise' : 'approx',
    duree:
      ms < 2000
        ? '<2s'
        : ms < 6000
          ? '2-6s'
          : ms < 15000
            ? '6-15s'
            : ms < 30000
              ? '15-30s'
              : '>30s',
    source,
  }
  const meters = outcome.accuracyMeters
  if (outcome.result === 'ok' && meters !== null)
    data.precision =
      meters < 100
        ? '<100m'
        : meters < 1000
          ? '100m-1km'
          : meters < 10000
            ? '1-10km'
            : '>10km'
  return data
}

// Umami's copy of the event data. Every field is rechecked, never trusted.
type TrackerEventData = Readonly<
  Partial<Record<keyof LocationEventData, string>>
>

function allowedValue<const T extends readonly string[]>(
  allowed: T,
  value: string | undefined,
): T[number] | null {
  return allowed.find((item) => item === value) ?? null
}

// Exact-key, allowlisted-value copy; anything else is rejected, never repaired.
export function sanitizeLocationEventData(
  input: TrackerEventData | null | undefined,
): LocationEventData | null {
  if (!input) return null
  const resultat = allowedValue(locationEventValues.resultat, input.resultat)
  const etape = allowedValue(locationEventValues.etape, input.etape)
  const duree = allowedValue(locationEventValues.duree, input.duree)
  const source = allowedValue(locationEventValues.source, input.source)
  const required = ['resultat', 'etape', 'duree', 'source'] as const
  const hasPrecision = Object.hasOwn(input, 'precision')
  if (
    !resultat ||
    !etape ||
    !duree ||
    !source ||
    !required.every((key) => Object.hasOwn(input, key)) ||
    Object.keys(input).length !== required.length + (hasPrecision ? 1 : 0)
  )
    return null
  if (!hasPrecision) return { resultat, etape, duree, source }
  const precision =
    resultat === 'ok'
      ? allowedValue(locationEventValues.precision, input.precision)
      : null
  return precision ? { resultat, etape, duree, source, precision } : null
}

function sameLocationEventData(
  actual: TrackerEventData | undefined,
  expected: LocationEventData,
) {
  const copy = sanitizeLocationEventData(actual)
  return (
    !!copy &&
    copy.resultat === expected.resultat &&
    copy.etape === expected.etape &&
    copy.duree === expected.duree &&
    copy.source === expected.source &&
    copy.precision === expected.precision
  )
}

// Upstream page/event properties are optional. Additional runtime fields are
// rejected by the exact-key gate, never copied into the sanitized pageview.
export type TrackerPayload = Partial<PublicPageview> & {
  id?: string
  name?: string
  data?: TrackerEventData
}

// A synchronous, one-use capability around track(object). Umami clones this object
// before invoking before-send; no default payload, identity or arbitrary event is
// admitted. Location events wait in a small queue until the current page is an
// eligible public page with a loaded tracker; settling on any other page drops
// them, so private pages never transmit one.
export function createPublicAnalytics(
  base: Pick<PublicPageview, 'website' | 'hostname' | 'language' | 'screen'>,
  initialReferrer: string,
) {
  let page: ReturnType<typeof publicAnalyticsPage> = null
  let initialized = false
  let eligible = false
  let sent = false
  let referrer = initialReferrer
  let approved: PublicPageview | PublicEvent | null = null
  let queue: LocationEventData[] = []

  function approve<T extends PublicPageview | PublicEvent>(
    payload: T,
    track: (payload: T) => void | Promise<void>,
  ) {
    approved = payload
    try {
      return track(payload)
    } finally {
      approved = null
    }
  }

  return {
    pause() {
      eligible = false
      approved = null
    },
    settle(path: string, matched: boolean) {
      const next = publicAnalyticsPage(path, matched)
      if (!initialized || next?.path !== page?.path) {
        referrer = initialized
          ? page && next
            ? page.path
            : ''
          : initialReferrer
        sent = false
      }
      initialized = true
      page = next
      eligible = !!next
      if (!eligible) queue = []
      return eligible
    },
    send(track: (payload: PublicPageview) => void | Promise<void>) {
      if (!eligible || !page || sent) return
      sent = true
      return approve(
        { ...base, url: page.path, title: page.title, referrer },
        track,
      )
    },
    queueLocationEvent(data: LocationEventData) {
      const copy = sanitizeLocationEventData(data)
      if (copy && queue.length < MAX_QUEUED_EVENTS) queue.push(copy)
    },
    flushEvents(track: (payload: PublicEvent) => void | Promise<void>) {
      while (eligible && queue.length) {
        const data = queue.shift()!
        void approve<PublicEvent>(
          {
            ...base,
            url: locationEventPage.path,
            title: locationEventPage.title,
            referrer: '',
            name: 'localisation',
            data,
          },
          track,
        )
      }
    },
    beforeSend(
      type: string,
      payload: TrackerPayload | null,
    ): PublicPageview | PublicEvent | null {
      const expected = approved
      approved = null
      if (!eligible || !expected || type !== 'event' || !payload) return null
      const entries = Object.entries(expected)
      if (
        Object.keys(payload).length !== entries.length ||
        !entries.every(([key, value]) =>
          key === 'data' && 'name' in expected
            ? Object.hasOwn(payload, 'data') &&
              sameLocationEventData(payload.data, expected.data)
            : Object.getOwnPropertyDescriptor(payload, key)?.value === value,
        )
      )
        return null
      return 'name' in expected
        ? { ...expected, data: { ...expected.data } }
        : { ...expected }
    },
  }
}
