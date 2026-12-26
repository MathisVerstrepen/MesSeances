import type {
  AdminTheaterGeocodingJob,
  AdminTheaterLocationCandidate,
  AdminTheaterPosition,
  AdminTheaterPositionCheckReason,
  AdminTheaterPositionIssue,
  AdminTheaterPositionOrigin,
  Provider,
} from '../types/api.ts'
import { compileMovieTitleSearch } from './movieTitleSearch.ts'
import { haversineDistanceKm, type GeographicPoint } from './theaterDistance.ts'

export type AdminLocationView = 'todo' | 'check' | 'all'
export type AdminLocationReason =
  | ''
  | AdminTheaterPositionIssue
  | AdminTheaterPositionCheckReason
  | 'ign'
  | 'manual'
  | 'none'

export interface AdminLocationFilters {
  view: AdminLocationView
  search: string
  provider: Provider | ''
  reason: AdminLocationReason
}

/** The point proposed for a cinema: where it is now, an address, or a click. */
export type AdminLocationChoice =
  | { kind: 'none' }
  | { kind: 'current' }
  | { kind: 'candidate'; index: number }
  | {
      kind: 'point'
      point: GeographicPoint
      origin: AdminTheaterPositionOrigin
      label: string
    }

/** Moving a public position further asks for a confirmation. */
export const LONG_MOVE_KM = 1
const SAME_PLACE_KM = 0.03
const TRUSTED_SCORE = 0.75
export const LOCATION_CANDIDATE_COUNT = 3

const CHECK_ORDER = [
  'address_changed',
  'near_theater',
  'other_street',
  'low_score',
] as const satisfies readonly AdminTheaterPositionCheckReason[]

export const locationReasonOptions = {
  todo: [
    { value: '', label: 'Motif : tous' },
    { value: 'new', label: 'Nouveau' },
    { value: 'address_changed', label: 'Adresse changée' },
    { value: 'ambiguous', label: 'Ambigu' },
    { value: 'not_found', label: 'Introuvable' },
  ],
  check: [
    { value: '', label: 'Motif : tous' },
    { value: 'address_changed', label: 'Adresse changée' },
    { value: 'near_theater', label: 'Cinéma trop proche' },
    { value: 'other_street', label: 'Autre rue' },
    { value: 'low_score', label: 'Score faible' },
  ],
  all: [
    { value: '', label: 'Position : toutes' },
    { value: 'ign', label: 'IGN' },
    { value: 'manual', label: 'Manuelle' },
    { value: 'none', label: 'Sans position' },
  ],
} as const satisfies Record<
  AdminLocationView,
  readonly { value: AdminLocationReason; label: string }[]
>

export function formatLocationScore(score: number): string {
  return `${Math.round(score * 100)} %`
}

export function theaterTown(item: AdminTheaterPosition): string {
  return `${item.postal_code} ${item.city}`.trim()
}

export function theaterAddress(item: AdminTheaterPosition): string {
  return [item.address.trim(), theaterTown(item)].filter(Boolean).join(', ')
}

/** The stored point, public or not. */
export function currentPoint(
  item: AdminTheaterPosition,
): GeographicPoint | null {
  const { latitude, longitude } = item
  return latitude === undefined || longitude === undefined
    ? null
    : { latitude, longitude }
}

export function matchesLocationView(
  item: AdminTheaterPosition,
  view: AdminLocationView,
): boolean {
  if (view === 'todo') return item.issue !== undefined
  return view === 'all' || item.check !== undefined
}

function matchesReason(
  item: AdminTheaterPosition,
  { view, reason }: AdminLocationFilters,
): boolean {
  if (!reason) return true
  if (view === 'todo') return item.issue === reason
  if (view === 'check') return item.check?.reason === reason
  if (reason === 'none') return !item.published
  return item.published && (item.status === 'manual') === (reason === 'manual')
}

const compareSessions = (
  left: AdminTheaterPosition,
  right: AdminTheaterPosition,
) =>
  right.upcoming_showtimes - left.upcoming_showtimes ||
  left.name.localeCompare(right.name, 'fr') ||
  left.theater_id.localeCompare(right.theater_id)

const checkRank = (item: AdminTheaterPosition) =>
  item.check ? CHECK_ORDER.indexOf(item.check.reason) : CHECK_ORDER.length

/** The cinemas shown, the busiest first; keptId stays whatever the filters. */
export function filterLocations(
  items: readonly AdminTheaterPosition[],
  filters: AdminLocationFilters,
  keptId: string | null = null,
): AdminTheaterPosition[] {
  const search = compileMovieTitleSearch(filters.search)
  return items
    .filter(
      (item) =>
        item.theater_id === keptId ||
        (matchesLocationView(item, filters.view) &&
          (!filters.provider || item.provider === filters.provider) &&
          matchesReason(item, filters) &&
          (search.blank() ||
            search.matches(`${item.name} ${theaterAddress(item)}`))),
    )
    .sort(
      (left, right) =>
        (filters.view === 'check' ? checkRank(left) - checkRank(right) : 0) ||
        compareSessions(left, right),
    )
}

export interface AdminLocationTag {
  text: string
  tone: 'plain' | 'alert' | 'manual'
}

function issueTag(item: AdminTheaterPosition): AdminLocationTag {
  if (item.issue === 'address_changed')
    return { text: 'Adresse changée', tone: 'alert' }
  if (item.issue === 'not_found') return { text: 'Introuvable', tone: 'alert' }
  if (item.issue !== 'ambiguous') return { text: 'Nouveau', tone: 'plain' }
  if (item.suggestion?.same_city === false)
    return { text: 'Autre commune', tone: 'alert' }
  return {
    text: item.suggestion
      ? `Ambigu ${formatLocationScore(item.suggestion.score)}`
      : 'Ambigu',
    tone: 'plain',
  }
}

function positionTag(item: AdminTheaterPosition): AdminLocationTag {
  if (item.status === 'manual') return { text: 'Manuelle', tone: 'manual' }
  return {
    text:
      item.score === undefined
        ? 'IGN'
        : `IGN ${formatLocationScore(item.score)}`,
    tone: 'plain',
  }
}

/** « Limoges - Le Lido » is « Le Lido » in a list that already says Limoges. */
function neighborName({ city, check }: AdminTheaterPosition): string {
  const name = check?.near_name ?? 'autre cinéma'
  const prefix = `${city} - `
  return name.toLowerCase().startsWith(prefix.toLowerCase())
    ? name.slice(prefix.length)
    : name
}

/** Last column: why the cinema is listed, or where its position comes from. */
export function locationTag(
  item: AdminTheaterPosition,
  view: AdminLocationView,
): AdminLocationTag {
  if (item.issue) return issueTag(item)
  const { check } = item
  if (view !== 'check' || !check || check.reason === 'low_score')
    return positionTag(item)
  if (check.reason === 'address_changed')
    return { text: 'Adresse changée', tone: 'alert' }
  if (check.reason === 'other_street')
    return { text: 'Autre rue', tone: 'alert' }
  return {
    text: `${check.distance_meters ?? 0} m : ${neighborName(item)}`,
    tone: 'alert',
  }
}

/** Cinemas that one click can settle: a stored suggestion, or a check. */
export function batchAction(
  item: AdminTheaterPosition,
): 'accept' | 'verify' | null {
  if (item.can_accept_suggestion) return 'accept'
  return item.check && currentPoint(item) && item.updated_at ? 'verify' : null
}

export function batchPoint(item: AdminTheaterPosition): GeographicPoint | null {
  if (batchAction(item) !== 'accept') return currentPoint(item)
  const latitude = item.suggestion?.latitude ?? null
  const longitude = item.suggestion?.longitude ?? null
  return latitude === null || longitude === null
    ? null
    : { latitude, longitude }
}

/**
 * What « Tout sélectionner » checks: never a suggestion in another town, nor a
 * position with a precise reason to be wrong. Those are checked one by one.
 */
export function isTrustedInBatch(item: AdminTheaterPosition): boolean {
  return batchAction(item) === 'accept'
    ? item.suggestion?.same_city !== false
    : item.check?.reason === 'low_score'
}

/** Cinemas that a run asked by a person searches. */
export function geocodingScope(items: readonly AdminTheaterPosition[]) {
  const ambiguous = items.filter((item) => item.issue === 'ambiguous').length
  const unsearched = items.filter(
    (item) => item.issue === 'new' || item.issue === 'address_changed',
  ).length
  return { ambiguous, unsearched, total: ambiguous + unsearched }
}

const CANDIDATE_TYPES = new Map([
  ['housenumber', 'Numéro'],
  ['street', 'Rue'],
  ['locality', 'Lieu-dit'],
  ['municipality', 'Commune'],
])

export function candidateTitle(
  candidate: AdminTheaterLocationCandidate,
): string {
  const town = ` ${candidate.postal_code} ${candidate.city}`
  const street = candidate.label.endsWith(town)
    ? candidate.label.slice(0, -town.length)
    : candidate.label
  return candidate.same_city || street === candidate.label
    ? street
    : `${street}, ${candidate.city}`
}

export function candidateDetail(
  candidate: AdminTheaterLocationCandidate,
): string {
  return `${CANDIDATE_TYPES.get(candidate.type) ?? 'Adresse'} · ${formatLocationScore(candidate.score)}`
}

/** The suggestion kept by the last run, when IGN does not answer. */
export function storedCandidates(
  item: AdminTheaterPosition,
): AdminTheaterLocationCandidate[] {
  const { suggestion } = item
  const point = suggestion && batchPoint(item)
  if (!suggestion || !point || !item.can_accept_suggestion) return []
  return [
    {
      ...point,
      label: suggestion.label,
      score: suggestion.score,
      postal_code: suggestion.postal_code ?? '',
      city: suggestion.city ?? '',
      type: suggestion.type ?? '',
      same_city: suggestion.same_city !== false,
    },
  ]
}

/**
 * The point proposed when a cinema opens. A public position stays, unless it is
 * doubtful and IGN gives a precise address elsewhere; a town other than the
 * cinema's is never proposed.
 */
export function proposedChoice(
  item: AdminTheaterPosition,
  candidates: readonly AdminTheaterLocationCandidate[],
): AdminLocationChoice {
  const current = currentPoint(item)
  if (item.published) {
    const index = candidates.findIndex(
      (candidate) =>
        candidate.same_city &&
        candidate.type === 'housenumber' &&
        candidate.score >= TRUSTED_SCORE,
    )
    const candidate = candidates[index]
    const doubtful = item.check && item.check.reason !== 'low_score'
    return doubtful &&
      candidate &&
      current &&
      (haversineDistanceKm(current, candidate) ?? 0) > SAME_PLACE_KM
      ? { kind: 'candidate', index }
      : { kind: 'current' }
  }
  const index = candidates
    .slice(0, LOCATION_CANDIDATE_COUNT)
    .findIndex((candidate) => candidate.same_city)
  if (index >= 0) return { kind: 'candidate', index }
  return { kind: current ? 'current' : 'none' }
}

export function chosenPoint(
  item: AdminTheaterPosition,
  candidates: readonly AdminTheaterLocationCandidate[],
  choice: AdminLocationChoice,
): GeographicPoint | null {
  if (choice.kind === 'none') return null
  if (choice.kind === 'current') return currentPoint(item)
  if (choice.kind === 'point') return choice.point
  const candidate = candidates[choice.index]
  return candidate
    ? { latitude: candidate.latitude, longitude: candidate.longitude }
    : null
}

/** How far the chosen point is from the stored one. */
export function moveDistanceKm(
  item: AdminTheaterPosition,
  point: GeographicPoint | null,
): number | null {
  const current = currentPoint(item)
  return current && point ? haversineDistanceKm(current, point) : null
}

export function isLongMove(
  item: AdminTheaterPosition,
  point: GeographicPoint | null,
): boolean {
  return item.published && (moveDistanceKm(item, point) ?? 0) > LONG_MOVE_KM
}

const kilometers = new Intl.NumberFormat('fr-FR', { maximumFractionDigits: 1 })

export function formatMove(distanceKm: number): string {
  const meters = Math.round(distanceKm * 1000)
  return meters < 1000 ? `${meters} m` : `${kilometers.format(distanceKm)} km`
}

export function formatPoint({ latitude, longitude }: GeographicPoint): string {
  const format = (value: number) => value.toFixed(6).replace('.', ',')
  return `${format(latitude)}, ${format(longitude)}`
}

/** The next cinema to work on once this one is settled. */
export function followingId(
  rows: readonly AdminTheaterPosition[],
  id: string,
): string | null {
  const index = rows.findIndex((row) => row.theater_id === id)
  return (rows[index + 1] ?? rows[index - 1])?.theater_id ?? null
}

const runDate = new Intl.DateTimeFormat('fr-FR', {
  day: 'numeric',
  month: 'short',
  timeZone: 'Europe/Paris',
})
const runTime = new Intl.DateTimeFormat('fr-FR', {
  hour: '2-digit',
  minute: '2-digit',
  timeZone: 'Europe/Paris',
})

export function formatLocationDate(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime())
    ? 'date inconnue'
    : `${runDate.format(date)} ${runTime.format(date)}`
}

const plural = (count: number, word: string) =>
  `${count} ${word}${count > 1 ? 's' : ''}`

/** Result of a run that has just ended. */
export function summarizeRun({ summary }: AdminTheaterGeocodingJob): string {
  if (!summary) return ''
  return [
    plural(summary.matched, 'trouvé'),
    summary.ambiguous ? `${summary.ambiguous} à trancher` : '',
    summary.not_found ? plural(summary.not_found, 'introuvable') : '',
    summary.failed ? plural(summary.failed, 'échec') : '',
  ]
    .filter(Boolean)
    .join(' · ')
}
