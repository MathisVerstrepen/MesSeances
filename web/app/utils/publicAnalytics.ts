import type {
  MovieSort,
  Provider,
  QueryFormat,
  QueryLanguage,
  ShowtimeFormat,
} from '../types/api'
import type { LocationOutcome } from './cinemaDirectoryLocation.ts'
import { addCalendarDays, isCalendarDate, parisCalendarDate } from './date.ts'
import type {
  MovieCatalogFilters,
  MovieDatePreset,
  MovieDurationFilter,
} from './movieCatalogFilters.ts'
import { type SpecialChoice, specialValues } from './specialSessions.ts'
import { SHARED_LINK_SOURCE } from './visitOrigin.ts'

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
  '/developpeurs': 'Développeurs',
  '/agents': 'Agents IA',
  '/contact': 'Contact',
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
  return null
}

// Browsers driven by automation (WebDriver, Puppeteer, Playwright, headless
// Chrome) report navigator.webdriver; real visitors never do. Production
// request logs showed such browsers sending ordinary-looking analytics, so
// they are never measured.
export function isAutomatedBrowser(nav: { webdriver?: boolean }): boolean {
  return nav.webdriver === true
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
// exact times. Only the campaign name of a link is open, within a strict format.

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
  cinedigital: 'cinedigital',
  notrebilletterie: 'notrebilletterie',
  cinemasites: 'cinemasites',
  arinasoft: 'arinasoft',
} as const satisfies { [P in Provider]: P }

// Type of the settled public page an event happened on.
const pageCategories = [
  'accueil',
  'film',
  'cinema',
  'ville',
  'recherche',
  'planning',
  'autre',
] as const
// Calendar days between today (Paris) and a chosen showtime date.
const dayOffsets = ['J', 'J+1', 'J+2', 'J+3-6', 'J+7-13', 'J+14+'] as const

// One opening of a showtime booking link (or cinema website fallback).
// Neither the showtime, the cinema, the film nor the exact time is sent.
const reservationEventValues = {
  enseigne: Object.values(reservationProviders),
  lien: ['reservation', 'site'],
  page: pageCategories,
  delai: ['<1h', '1-3h', 'aujourdhui', 'demain', '2-6j', '7j+'],
} as const
type ReservationEventValues = typeof reservationEventValues

// One opening of the showtime details panel, the step before the booking link
// it shows; `aucun` when it has none (no online sale, or a past showtime).
const detailsEventValues = {
  enseigne: reservationEventValues.enseigne,
  lien: [...reservationEventValues.lien, 'aucun'],
  page: pageCategories,
  delai: reservationEventValues.delai,
} as const
type DetailsEventValues = typeof detailsEventValues

// One date picked in a showtime date bar; never the date itself.
const dateEventValues = {
  ecart: dayOffsets,
  moyen: ['onglet', 'calendrier', 'clavier'],
  page: pageCategories,
} as const
type DateEventValues = typeof dateEventValues

const slotFormats = {
  '2D': '2D',
  '3D': '3D',
  IMAX: 'IMAX',
  DOLBY: 'DOLBY',
  SCREENX: 'SCREENX',
  LASER_ULTRA: 'LASER_ULTRA',
  '4DX': '4DX',
  ICE: 'ICE',
  INFINITY_VISION: 'INFINITY_VISION',
} as const satisfies { [F in ShowtimeFormat]: F }
const slotLanguages = {
  ORIGINAL: 'ORIGINAL',
  VOF: 'VOF',
  VOSTFR: 'VOSTFR',
  VF: 'VF',
} as const satisfies { [L in Exclude<QueryLanguage, 'ALL'>]: L }

// One time-slot search on /recherche: its options as categories and a
// result-count bucket; never the cinemas, the date or the exact times.
const searchEventValues = {
  resultats: ['0', '1-5', '6-20', '21-50', '>50', 'erreur'],
  cinemas: ['tous', '1', '2-5', '6-20', '>20'],
  autour: ['oui', 'non'],
  ecart: dayOffsets,
  debut: ['matin', 'apres-midi', 'soir', 'nuit'],
  amplitude: ['<2h', '2-4h', '4-8h', '>8h'],
  langue: ['toutes', ...Object.values(slotLanguages)],
  format: ['tous', ...Object.values(slotFormats)],
  pubs: ['incluses', 'exclues'],
  chevauchement: ['oui', 'non'],
  speciales: ['non', ...specialValues.filter((value) => value !== 'ALL')],
  declencheur: ['formulaire', 'lien'],
} as const
type SearchEventValues = typeof searchEventValues

const catalogSorts = {
  title_asc: 'title_asc',
  title_desc: 'title_desc',
  release_date_desc: 'release_date_desc',
  runtime_asc: 'runtime_asc',
  runtime_desc: 'runtime_desc',
  showtimes_desc: 'showtimes_desc',
  rating: 'rating',
} as const satisfies { [S in MovieSort]: S }

// One user change of the /films search, filters or sort: whether each filter
// is used and a result-count bucket; never the text, genres or directors.
const catalogEventValues = {
  texte: ['oui', 'non'],
  genres: ['0', '1', '2+'],
  realisateurs: ['0', '1+'],
  duree: ['toutes', 'courte', 'moyenne', 'longue'],
  periode: ['aucune', 'aujourdhui', 'demain', 'weekend', 'date', 'plage'],
  cinemas: ['mes_cinemas', 'tous'],
  speciales: searchEventValues.speciales,
  note: ['toutes', '7.5'],
  tri: Object.values(catalogSorts),
  resultats: ['0', '1-5', '6-20', '>20', 'erreur'],
} as const
type CatalogEventValues = typeof catalogEventValues

// One saved change of the cinema selection on /cinemas or a cinema page: how
// it was made and the selection size bucket; never the cinemas themselves.
const selectionEventValues = {
  action: ['ajout', 'retrait'],
  moyen: ['liste', 'carte', 'fenetre', 'page_cinema'],
  contexte: [
    'tous',
    'recherche',
    'filtres',
    'lieu',
    'autour',
    'ville',
    'gestion',
    'proximite',
    'cinema',
  ],
  nombre: ['1', '2-5', '>5'],
  total: ['0', '1', '2-3', '4-6', '7-10', '>10'],
} as const
type SelectionEventValues = typeof selectionEventValues

// The "Choisissez vos cinémas" prompt: shown (once per load of the site),
// followed or dismissed.
const promptEventValues = {
  action: ['affiche', 'choisir', 'ferme'],
  page: pageCategories,
} as const
type PromptEventValues = typeof promptEventValues

// A public API read that failed or took at least LOAD_SLOW_MS, by resource
// category; never its URL, parameters or response.
const loadResources = [
  'films',
  'prochainement',
  'seances_film',
  'cinemas',
  'seances_cinema',
  'activite_cinema',
  'villes',
  'planning',
  'recherche',
  'statistiques',
] as const
const loadEventValues = {
  ressource: loadResources,
  resultat: [
    'lent',
    'introuvable',
    'limite',
    'erreur_client',
    'erreur_serveur',
    'reseau',
    'hors_ligne',
  ],
  duree: ['<1s', '1-3s', '3-5s', '5-10s', '>10s'],
  page: pageCategories,
} as const
type LoadEventValues = typeof loadEventValues

// An anonymous visitor sent to sign in by a feature that needs an account.
const accountPromptEventValues = {
  action: ['watchlist', 'vu', 'planning', 'entete'],
  page: pageCategories,
} as const
type AccountPromptEventValues = typeof accountPromptEventValues

// The share button (opened, link copied or not, link not prepared); never the
// link itself. Visits opened from a shared link are `arrivee` events.
const shareEventValues = {
  action: ['ouverture', 'copie', 'echec_copie', 'echec_lien'],
  page: pageCategories,
} as const
type ShareEventValues = typeof shareEventValues

// A campaign name we write in our own links, so a new one needs no release.
// Short lowercase words: no address, long identifier or encoded value fits.
const CAMPAIGN_NAME = /^(?=.{1,40}$)(?!.*\d{5})[a-z0-9]+(?:-[a-z0-9]+)*$/

// Where a visit comes from, when the opened link or the Android application
// that opened it tells: a known name or `autre`, never the received value.
const arrivalEventValues = {
  source: [
    SHARED_LINK_SOURCE,
    'x',
    'facebook',
    'instagram',
    'threads',
    'google',
    'chatgpt',
    'perplexity',
    'qwant',
    'autre',
  ],
  moyen: ['lien', 'application'],
  campagne: CAMPAIGN_NAME,
  page: pageCategories,
} as const
type ArrivalEventValues = typeof arrivalEventValues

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
export type DetailsEventData = {
  enseigne: DetailsEventValues['enseigne'][number]
  lien: DetailsEventValues['lien'][number]
  page: DetailsEventValues['page'][number]
  delai?: DetailsEventValues['delai'][number]
}
export type DateEventData = {
  [Key in keyof DateEventValues]: DateEventValues[Key][number]
}
export type SearchEventData = {
  [Key in keyof SearchEventValues]: SearchEventValues[Key][number]
}
export type CatalogEventData = {
  [Key in keyof CatalogEventValues]: CatalogEventValues[Key][number]
}
export type SelectionEventData = {
  [Key in keyof SelectionEventValues]: SelectionEventValues[Key][number]
}
export type PromptEventData = {
  [Key in keyof PromptEventValues]: PromptEventValues[Key][number]
}
export type LoadEventData = {
  [Key in keyof LoadEventValues]: LoadEventValues[Key][number]
}
export type AccountPromptEventData = {
  [Key in keyof AccountPromptEventValues]: AccountPromptEventValues[Key][number]
}
export type ShareEventData = {
  [Key in keyof ShareEventValues]: ShareEventValues[Key][number]
}
export type ArrivalEventData = {
  source: ArrivalEventValues['source'][number]
  moyen: ArrivalEventValues['moyen'][number]
  page: ArrivalEventValues['page'][number]
  campagne?: string
}
type PublicEventDataMap = {
  localisation: LocationEventData
  reservation: ReservationEventData
  detail_seance: DetailsEventData
  date_seances: DateEventData
  recherche: SearchEventData
  filtres_films: CatalogEventData
  selection_cinemas: SelectionEventData
  bandeau_cinemas: PromptEventData
  chargement: LoadEventData
  incitation_compte: AccountPromptEventData
  partage: ShareEventData
  arrivee: ArrivalEventData
}
export type PublicEventName = keyof PublicEventDataMap
export type PublicEvent = {
  [Name in PublicEventName]: PublicPageview & {
    name: Name
    data: PublicEventDataMap[Name]
  }
}[PublicEventName]

// Events bound to the settled public page where they happen; the analytics
// owner adds the `page` category itself.
type PageEventInputMap = {
  reservation: Omit<ReservationEventData, 'page'>
  detail_seance: Omit<DetailsEventData, 'page'>
  date_seances: Omit<DateEventData, 'page'>
  recherche: SearchEventData
  filtres_films: CatalogEventData
  selection_cinemas: SelectionEventData
  bandeau_cinemas: Omit<PromptEventData, 'page'>
  incitation_compte: Omit<AccountPromptEventData, 'page'>
  partage: Omit<ShareEventData, 'page'>
  arrivee: Omit<ArrivalEventData, 'page'>
}
export type PageEvent = {
  [Name in keyof PageEventInputMap]: {
    name: Name
    data: PageEventInputMap[Name]
  }
}[keyof PageEventInputMap]

type EventSchema = {
  fields: Readonly<Record<string, readonly string[] | RegExp>>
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
  detail_seance: { fields: detailsEventValues, optional: ['delai'] },
  date_seances: { fields: dateEventValues, optional: [] },
  recherche: { fields: searchEventValues, optional: [] },
  filtres_films: { fields: catalogEventValues, optional: [] },
  selection_cinemas: { fields: selectionEventValues, optional: [] },
  bandeau_cinemas: { fields: promptEventValues, optional: [] },
  chargement: { fields: loadEventValues, optional: [] },
  incitation_compte: { fields: accountPromptEventValues, optional: [] },
  partage: { fields: shareEventValues, optional: [] },
  arrivee: {
    fields: arrivalEventValues,
    optional: ['campagne'],
    // Only a link names a campaign.
    valid: (data) => !Object.hasOwn(data, 'campagne') || data.moyen === 'lien',
  },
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

/** What the details panel knows when it opens; the page is added by analytics. */
export type DetailsOpening = {
  provider: Provider
  /** The kind of link the panel shows, or null without any. */
  kind: ReservationOpening['kind'] | null
  startTime: string
}

export function detailsEventData(
  opening: DetailsOpening,
  now = new Date(),
): Omit<DetailsEventData, 'page'> {
  const { provider, kind, startTime } = opening
  if (kind) return reservationEventData({ provider, kind, startTime }, now)
  const delai = reservationDelay(startTime, now)
  const data = { enseigne: provider, lien: 'aucun' } as const
  return delai ? { ...data, delai } : data
}

// `utm_source` values, including those the networks and assistants add
// themselves, then Android applications, seen as `android-app://` referrers.
const linkSources = new Map<string, ArrivalEventData['source']>([
  [SHARED_LINK_SOURCE, SHARED_LINK_SOURCE],
  ['x', 'x'],
  ['facebook', 'facebook'],
  ['instagram', 'instagram'],
  ['ig', 'instagram'],
  ['threads', 'threads'],
  ['chatgpt.com', 'chatgpt'],
  ['openai', 'chatgpt'],
  ['perplexity', 'perplexity'],
  ['qwant', 'qwant'],
])
const applicationSources = new Map<string, ArrivalEventData['source']>([
  ['com.google.android.googlequicksearchbox', 'google'],
  ['com.twitter.android', 'x'],
  ['com.facebook.katana', 'facebook'],
  ['com.instagram.android', 'instagram'],
  ['com.instagram.barcelona', 'threads'],
])

/** Null when neither the link nor an Android application tells the origin. */
export function arrivalEventData(
  search: string,
  referrer: string,
): Omit<ArrivalEventData, 'page'> | null {
  const query = new URLSearchParams(search)
  const source = query.get('utm_source')?.toLowerCase()
  if (source) {
    const data = {
      source: linkSources.get(source) ?? 'autre',
      moyen: 'lien',
    } as const
    const campaign = query.get('utm_campaign')?.toLowerCase()
    if (!campaign) return data
    // Other sites and tools name campaigns too: only social links are ours.
    const named =
      query.get('utm_medium')?.toLowerCase() === 'social' &&
      CAMPAIGN_NAME.test(campaign)
    return { ...data, campagne: named ? campaign : 'autre' }
  }
  const application = /^android-app:\/\/([^/?#]+)/.exec(referrer)?.[1]
  if (!application) return null
  return {
    source: applicationSources.get(application) ?? 'autre',
    moyen: 'application',
  }
}

function dayOffset(
  date: string,
  today: string,
): (typeof dayOffsets)[number] | null {
  if (!isCalendarDate(date) || !isCalendarDate(today) || date < today)
    return null
  if (date === today) return 'J'
  if (date === addCalendarDays(today, 1)) return 'J+1'
  if (date === addCalendarDays(today, 2)) return 'J+2'
  if (date < addCalendarDays(today, 7)) return 'J+3-6'
  return date < addCalendarDays(today, 14) ? 'J+7-13' : 'J+14+'
}

/** A date picked in a showtime date bar, different from the current one. */
export type DateSelection = {
  date: string
  today: string
  moyen: DateEventData['moyen']
}
/** Provided to date bars by the analytics plugin, only when configured. */
export type DateSelectionTracker = (selection: DateSelection) => void
export const DATE_TRACKER_KEY = 'publicDateAnalytics'

/** Null for a date before today or an invalid one. */
export function dateEventData(
  selection: DateSelection,
): Omit<DateEventData, 'page'> | null {
  const ecart = dayOffset(selection.date, selection.today)
  return ecart ? { ecart, moyen: selection.moyen } : null
}

// Service times run from 08:00 to 02:00 the next day.
function serviceMinutes(time: string): number | null {
  const match = /^(\d{2}):(\d{2})$/.exec(time)
  if (!match) return null
  const minutes = Number(match[1]) * 60 + Number(match[2])
  return minutes < 8 * 60 ? minutes + 24 * 60 : minutes
}

/** A settled /recherche search, as the page knows it. */
export type SlotSearch = {
  /** Number of showtimes found, or null when the search failed. */
  results: number | null
  /** Every cinema rather than a selection. */
  broad: boolean
  theaterCount: number
  nearby: boolean
  date: string
  today: string
  startAfter: string
  finishBefore: string
  language: QueryLanguage
  format: QueryFormat
  includeAds: boolean
  allowOverlap: boolean
  special: SpecialChoice
  /** Launched from the form, rather than opened from a link or history. */
  submitted: boolean
}

/** Null when a value cannot be categorized (past date, invalid time). */
export function searchEventData(search: SlotSearch): SearchEventData | null {
  const ecart = dayOffset(search.date, search.today)
  const start = serviceMinutes(search.startAfter)
  const finish = serviceMinutes(search.finishBefore)
  if (!ecart || start === null || finish === null) return null
  if (!search.broad && search.theaterCount < 1) return null
  const count = search.theaterCount
  const results = search.results
  const span = finish - start
  return {
    resultats:
      results === null
        ? 'erreur'
        : results === 0
          ? '0'
          : results <= 5
            ? '1-5'
            : results <= 20
              ? '6-20'
              : results <= 50
                ? '21-50'
                : '>50',
    cinemas: search.broad
      ? 'tous'
      : count === 1
        ? '1'
        : count <= 5
          ? '2-5'
          : count <= 20
            ? '6-20'
            : '>20',
    autour: search.nearby ? 'oui' : 'non',
    ecart,
    debut:
      start < 12 * 60
        ? 'matin'
        : start < 18 * 60
          ? 'apres-midi'
          : start < 22 * 60
            ? 'soir'
            : 'nuit',
    amplitude:
      span < 120 ? '<2h' : span < 240 ? '2-4h' : span < 480 ? '4-8h' : '>8h',
    langue: search.language === 'ALL' ? 'toutes' : search.language,
    format: search.format === 'ALL' ? 'tous' : search.format,
    pubs: search.includeAds ? 'incluses' : 'exclues',
    chevauchement: search.allowOverlap ? 'oui' : 'non',
    speciales: search.special === 'ALL' ? 'non' : search.special,
    declencheur: search.submitted ? 'formulaire' : 'lien',
  }
}

/** A /films catalog loaded after the user changed its search or filters. */
export type CatalogChange = {
  /** Number of films found, or null when loading failed. */
  total: number | null
  search: string
  filters: MovieCatalogFilters
  sort: MovieSort
}

const catalogDurations = {
  short: 'courte',
  medium: 'moyenne',
  long: 'longue',
} as const satisfies Record<MovieDurationFilter, CatalogEventData['duree']>
const catalogDatePresets = {
  today: 'aujourdhui',
  tomorrow: 'demain',
  weekend: 'weekend',
} as const satisfies Record<MovieDatePreset, CatalogEventData['periode']>

export function catalogEventData(change: CatalogChange): CatalogEventData {
  const { filters, total } = change
  const genres = filters.genres.length
  const date = filters.date
  return {
    texte: change.search.trim() ? 'oui' : 'non',
    genres: genres === 0 ? '0' : genres === 1 ? '1' : '2+',
    realisateurs: filters.directors?.length ? '1+' : '0',
    duree: filters.duration ? catalogDurations[filters.duration] : 'toutes',
    periode: !date
      ? 'aucune'
      : filters.dateTo
        ? 'plage'
        : (Object.entries(catalogDatePresets).find(
            ([preset]) => preset === date,
          )?.[1] ?? 'date'),
    cinemas: filters.allTheaters ? 'tous' : 'mes_cinemas',
    speciales: filters.special ?? 'non',
    note: filters.wellRated ? '7.5' : 'toutes',
    tri: change.sort,
    resultats:
      total === null
        ? 'erreur'
        : total === 0
          ? '0'
          : total <= 5
            ? '1-5'
            : total <= 20
              ? '6-20'
              : '>20',
  }
}

/** A saved change of the cinema selection, as /cinemas or a cinema page knows it. */
export type SelectionChange = {
  action: SelectionEventData['action']
  moyen: SelectionEventData['moyen']
  contexte: SelectionEventData['contexte']
  /** Cinemas added or removed by this change. */
  changed: number
  /** Cinemas selected after the change. */
  total: number
}

/** Null for a change of no cinema. */
export function selectionEventData(
  change: SelectionChange,
): SelectionEventData | null {
  const { changed, total } = change
  if (changed < 1 || total < 0) return null
  return {
    action: change.action,
    moyen: change.moyen,
    contexte: change.contexte,
    nombre: changed === 1 ? '1' : changed <= 5 ? '2-5' : '>5',
    total:
      total === 0
        ? '0'
        : total === 1
          ? '1'
          : total <= 3
            ? '2-3'
            : total <= 6
              ? '4-6'
              : total <= 10
                ? '7-10'
                : '>10',
  }
}

// Public read endpoints only; any other request (account, admin, internal,
// writes) has no category and is never measured.
const loadRoutes: readonly [RegExp, LoadEventData['ressource']][] = [
  [/^movies$/, 'films'],
  [/^movies\/upcoming$/, 'prochainement'],
  [/^movies\/[^/]+\/showtimes$/, 'seances_film'],
  [/^theaters$/, 'cinemas'],
  [/^theaters\/activity-preview$/, 'activite_cinema'],
  [/^theaters\/[^/]+\/showtimes$/, 'seances_cinema'],
  [/^theaters\/[^/]+\/activity$/, 'activite_cinema'],
  [/^cities(?:\/[^/]+(?:\/programme)?)?$/, 'villes'],
  [/^timeline$/, 'planning'],
  [/^search\/slot$/, 'recherche'],
  [/^statistics(?:\/history(?:\/options)?)?$/, 'statistiques'],
]

/** Category of a public API read URL (absolute or root-relative), or null. */
export function apiLoadResource(
  url: string,
  method = 'GET',
): LoadEventData['ressource'] | null {
  if (method.toUpperCase() !== 'GET') return null
  let path: string
  try {
    path = new URL(url, 'http://local.invalid').pathname
  } catch {
    return null
  }
  // The lists by rating load like the public ones.
  const route = /^\/api\/v1\/(?:ratings\/(?=movies$|cities\/))?(.+?)\/?$/.exec(
    path,
  )?.[1]
  if (!route) return null
  return loadRoutes.find(([pattern]) => pattern.test(route))?.[1] ?? null
}

/** Reads at least this long are reported as slow. */
export const LOAD_SLOW_MS = 3000

/** How one public read settled; aborted requests are never reported. */
export type ApiLoadOutcome = {
  ressource: LoadEventData['ressource']
  durationMs: number
  /** HTTP status of a failed response, absent without a response. */
  status?: number
  failed: boolean
  offline: boolean
}

/** Null for a read that succeeded faster than LOAD_SLOW_MS. */
export function loadEventData(
  outcome: ApiLoadOutcome,
): Omit<LoadEventData, 'page'> | null {
  const ms = outcome.durationMs
  if (!Number.isFinite(ms) || ms < 0) return null
  if (!outcome.failed && ms < LOAD_SLOW_MS) return null
  const status = outcome.status
  const resultat: LoadEventData['resultat'] = !outcome.failed
    ? 'lent'
    : status === undefined
      ? outcome.offline
        ? 'hors_ligne'
        : 'reseau'
      : status === 404
        ? 'introuvable'
        : status === 429
          ? 'limite'
          : status >= 500
            ? 'erreur_serveur'
            : 'erreur_client'
  return {
    ressource: outcome.ressource,
    resultat,
    duree:
      ms < 1000
        ? '<1s'
        : ms < 3000
          ? '1-3s'
          : ms < 5000
            ? '3-5s'
            : ms < 10000
              ? '5-10s'
              : '>10s',
  }
}

// Keyed by this module's fixed page titles, never by document titles.
const pageCategoryByTitle = {
  Accueil: 'accueil',
  Film: 'film',
  Cinéma: 'cinema',
  'Séances par ville': 'ville',
  Recherche: 'recherche',
  Planning: 'planning',
} as const satisfies Record<string, (typeof pageCategories)[number]>

function pageCategory(title: string): (typeof pageCategories)[number] {
  return (
    Object.entries(pageCategoryByTitle).find(
      ([candidate]) => candidate === title,
    )?.[1] ?? 'autre'
  )
}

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
    const received = input[key]
    const value =
      allowed instanceof RegExp
        ? received !== undefined && allowed.test(received)
          ? received
          : undefined
        : allowed.find((item) => item === received)
    if (value === undefined) return null
    copy[key] = value
  }
  if (Object.keys(input).length !== Object.keys(copy).length) return null
  if (valid && !valid(copy)) return null
  // SAFETY: every schema field was copied from its allowlist or format, required fields are present and no other key remains; each schema mirrors its event data type.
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
    // Bound to the settled public page where it happened, with that page's
    // category when the event has one; an event during a pending navigation
    // or on any other page is dropped.
    queuePageEvent(event: PageEvent) {
      const current = eligible ? page : null
      if (!current) return
      const category = pageCategory(current.title)
      const data: TrackerEventData = Object.hasOwn(
        eventSchemas[event.name].fields,
        'page',
      )
        ? { ...event.data, page: category }
        : event.data
      const copy = sanitizeEventData(event.name, data)
      if (!copy) return
      // SAFETY: sanitizeEventData(event.name) returns that event's own data, so name and data stay paired.
      const queued = {
        name: event.name,
        data: copy,
        url: current.path,
        title: current.title,
      } as QueuedEvent
      enqueue(queued)
    },
    // Bound to the public page where the request started, given by its path;
    // a request started on any other page is dropped. It may settle during a
    // navigation and waits, like any event, for an eligible page to be sent.
    queueLoadEvent(data: Omit<LoadEventData, 'page'>, startPath: string) {
      const start = publicAnalyticsPage(startPath)
      if (!start) return
      const copy = sanitizeEventData('chargement', {
        ...data,
        page: pageCategory(start.title),
      })
      if (copy)
        enqueue({
          name: 'chargement',
          data: copy,
          url: start.path,
          title: start.title,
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
