import type { Provider } from '../types/api'
import type { LocationOutcome } from './cinemaDirectoryLocation.ts'
import { addCalendarDays, parisCalendarDate } from './date.ts'

// Explicit public catalog routes only. Never derive analytics from fullPath or titles.
const titles = {
  '/': 'Accueil',
  '/planning': 'Planning',
  '/recherche': 'Recherche',
  '/films': 'Films',
  '/films/prochainement': 'Prochainement',
  '/cinemas': 'Cinémas',
  '/statistiques': 'Statistiques',
  '/articles': 'Articles',
  '/articles/imax': 'Article IMAX',
  '/agents': 'Agents IA',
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
  if (/^\/ville\/[a-z0-9]+(?:-[a-z0-9]+)*$/.test(path))
    return { path, title: 'Séances par ville' }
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

// Custom events. Each one has a fixed name and an exact set of fields whose
// values are fixed categories: never free text, identifiers, coordinates or
// exact times.

// The outcome of one location attempt; coordinates never leave the page.
const locationEventValues = {
  resultat: ['ok', 'refus', 'delai', 'indisponible', 'non_supporte', 'abandon'],
  etape: ['approx', 'precise'],
  duree: ['<2s', '2-6s', '6-15s', '15-30s', '>30s'],
  precision: ['<100m', '100m-1km', '1-10km', '>10km'],
  source: ['page', 'selecteur', 'film', 'planning', 'recherche'],
} as const
type LocationEventValues = typeof locationEventValues

const reservationProviders = {
  ugc: 'ugc',
  kinepolis: 'kinepolis',
  pathe: 'pathe',
  cgr: 'cgr',
  megarama: 'megarama',
  cineville: 'cineville',
  mk2: 'mk2',
  cinewest: 'cinewest',
  grandecran: 'grandecran',
  noecinemas: 'noecinemas',
  veo: 'veo',
  majestic: 'majestic',
  cineode: 'cineode',
  cinemovida: 'cinemovida',
  ocine: 'ocine',
  ticketingcine: 'ticketingcine',
  scare: 'scare',
  webedia: 'webedia',
  cotecine: 'cotecine',
} as const satisfies { [P in Provider]: P }

// One opening of a showtime booking link (or cinema website fallback).
// Neither the showtime, the cinema, the film nor the exact time is sent.
const reservationEventValues = {
  enseigne: Object.values(reservationProviders),
  lien: ['reservation', 'site'],
  page: [
    'accueil',
    'film',
    'cinema',
    'ville',
    'recherche',
    'planning',
    'autre',
  ],
  delai: ['<1h', '1-3h', 'aujourdhui', 'demain', '2-6j', '7j+'],
} as const
type ReservationEventValues = typeof reservationEventValues

export type LocationEventSource = LocationEventValues['source'][number]
export type LocationEventData = {
  resultat: LocationEventValues['resultat'][number]
  etape: LocationEventValues['etape'][number]
  duree: LocationEventValues['duree'][number]
  source: LocationEventSource
  precision?: LocationEventValues['precision'][number]
}
export type ReservationEventData = {
  enseigne: ReservationEventValues['enseigne'][number]
  lien: ReservationEventValues['lien'][number]
  page: ReservationEventValues['page'][number]
  delai?: ReservationEventValues['delai'][number]
}
type PublicEventDataMap = {
  localisation: LocationEventData
  reservation: ReservationEventData
}
export type PublicEventName = keyof PublicEventDataMap
export type PublicEvent = {
  [Name in PublicEventName]: PublicPageview & {
    name: Name
    data: PublicEventDataMap[Name]
  }
}[PublicEventName]

type EventSchema = {
  fields: Readonly<Record<string, readonly string[]>>
  optional: readonly string[]
  valid?: (data: Readonly<Record<string, string>>) => boolean
}
const eventSchemas = {
  localisation: {
    fields: locationEventValues,
    optional: ['precision'],
    // A precision only describes an obtained position.
    valid: (data) =>
      !Object.hasOwn(data, 'precision') || data.resultat === 'ok',
  },
  reservation: { fields: reservationEventValues, optional: ['delai'] },
} satisfies Record<PublicEventName, EventSchema>

const locationEventPage = {
  url: '/cinemas',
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

/** What a booking link knows when it opens; the page is added by analytics. */
export type ReservationOpening = {
  provider: Provider
  kind: 'booking' | 'website'
  startTime: string | null
}
/** Provided to booking links by the analytics plugin, only when configured. */
export type ReservationTracker = (opening: ReservationOpening) => void
export const RESERVATION_TRACKER_KEY = 'publicReservationAnalytics'

function reservationDelay(
  startTime: string,
  now: Date,
): ReservationEventData['delai'] | null {
  const start = Date.parse(startTime)
  if (Number.isNaN(start)) return null
  const minutes = (start - now.getTime()) / 60_000
  if (minutes < 60) return '<1h'
  if (minutes < 180) return '1-3h'
  const day = parisCalendarDate(startTime)
  const today = parisCalendarDate(now.toISOString())
  if (day <= today) return 'aujourdhui'
  if (day === addCalendarDays(today, 1)) return 'demain'
  return day < addCalendarDays(today, 7) ? '2-6j' : '7j+'
}

export function reservationEventData(
  opening: ReservationOpening,
  now = new Date(),
): Omit<ReservationEventData, 'page'> {
  const data: Omit<ReservationEventData, 'page'> = {
    enseigne: opening.provider,
    lien: opening.kind === 'website' ? 'site' : 'reservation',
  }
  const delai = opening.startTime
    ? reservationDelay(opening.startTime, now)
    : null
  if (delai) data.delai = delai
  return data
}

// Keyed by this module's fixed page titles, never by document titles.
const reservationPages = {
  Accueil: 'accueil',
  Film: 'film',
  Cinéma: 'cinema',
  'Séances par ville': 'ville',
  Recherche: 'recherche',
  Planning: 'planning',
} as const satisfies Record<string, ReservationEventData['page']>

// Umami's copy of the event data. Every field is rechecked, never trusted.
type TrackerEventData = Readonly<Partial<Record<string, string>>>

// Exact-key, allowlisted-value copy; anything else is rejected, never repaired.
export function sanitizeEventData<Name extends PublicEventName>(
  name: Name,
  input: TrackerEventData | null | undefined,
): PublicEventDataMap[Name] | null {
  if (!input) return null
  const { fields, optional, valid }: EventSchema = eventSchemas[name]
  const copy: Record<string, string> = {}
  for (const [key, allowed] of Object.entries(fields)) {
    if (!Object.hasOwn(input, key)) {
      if (optional.includes(key)) continue
      return null
    }
    const value = allowed.find((item) => item === input[key])
    if (value === undefined) return null
    copy[key] = value
  }
  if (Object.keys(input).length !== Object.keys(copy).length) return null
  if (valid && !valid(copy)) return null
  // SAFETY: every schema field was copied from its allowlist, required fields are present and no other key remains; each schema mirrors its event data type.
  return copy as PublicEventDataMap[Name]
}

export function sanitizeLocationEventData(
  input: TrackerEventData | null | undefined,
) {
  return sanitizeEventData('localisation', input)
}

function sameEventData(
  expected: PublicEvent,
  actual: TrackerEventData | undefined,
) {
  const copy = sanitizeEventData(expected.name, actual)
  if (!copy) return false
  const data: Readonly<Record<string, string | undefined>> = expected.data
  const entries = Object.entries(copy)
  return (
    entries.length === Object.keys(data).length &&
    entries.every(([key, value]) => data[key] === value)
  )
}

// Upstream page/event properties are optional. Additional runtime fields are
// rejected by the exact-key gate, never copied into the sanitized pageview.
export type TrackerPayload = Partial<PublicPageview> & {
  id?: string
  name?: string
  data?: TrackerEventData
}

type QueuedEvent = {
  [Name in PublicEventName]: {
    name: Name
    data: PublicEventDataMap[Name]
    url: string
    title: string
  }
}[PublicEventName]

// A synchronous, one-use capability around track(object). Umami clones this object
// before invoking before-send; no default payload, identity or arbitrary event is
// admitted. Custom events wait in a small queue until the current page is an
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
  let queue: QueuedEvent[] = []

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

  function enqueue(event: QueuedEvent) {
    if (queue.length < MAX_QUEUED_EVENTS) queue.push(event)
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
    // Sent with the fixed /cinemas path, whichever page asked for a position.
    queueLocationEvent(data: LocationEventData) {
      const copy = sanitizeEventData('localisation', data)
      if (copy)
        enqueue({ name: 'localisation', data: copy, ...locationEventPage })
    },
    // Bound to the settled public page where the link was opened; an opening
    // during a pending navigation or on any other page is dropped.
    queueReservationEvent(data: Omit<ReservationEventData, 'page'>) {
      const current = eligible ? page : null
      if (!current) return
      const category =
        Object.entries(reservationPages).find(
          ([title]) => title === current.title,
        )?.[1] ?? 'autre'
      const copy = sanitizeEventData('reservation', { ...data, page: category })
      if (copy)
        enqueue({
          name: 'reservation',
          data: copy,
          url: current.path,
          title: current.title,
        })
    },
    flushEvents(track: (payload: PublicEvent) => void | Promise<void>) {
      while (eligible && queue.length) {
        const event = queue.shift()!
        void approve<PublicEvent>({ ...base, referrer: '', ...event }, track)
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
              sameEventData(expected, payload.data)
            : Object.getOwnPropertyDescriptor(payload, key)?.value === value,
        )
      )
        return null
      // A detached copy: the tracker cannot alter the approved payload.
      return structuredClone(expected)
    },
  }
}
