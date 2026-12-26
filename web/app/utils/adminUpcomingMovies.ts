import type { LocationQuery } from 'vue-router'
import type {
  AdminUpcomingMovie,
  AdminUpcomingMoviesQuery,
  AdminUpcomingMoviesSummary,
  FrenchReleaseRow,
  UpcomingReviewDecision,
  UpcomingReviewFilter,
  UpcomingReviewGroup,
  UpcomingReviewReason,
} from '../types/api.ts'
import {
  enumQueryValue,
  mergeOwnedQuery,
  positiveSafeInteger,
  singularQueryValue,
} from './routeQuery.ts'

export const UPCOMING_REVIEW_PAGE_SIZE = 50
export const UPCOMING_REVIEW_SEARCH_DELAY = 350
export const upcomingReviewFilters = [
  { value: 'needs_review', label: 'À examiner' },
  { value: 'pending_assessment', label: 'En attente' },
  { value: 'approved', label: 'Gardés' },
  { value: 'excluded', label: 'Exclus' },
  { value: 'all', label: 'Toutes' },
] as const satisfies ReadonlyArray<{
  value: UpcomingReviewFilter
  label: string
}>

export const upcomingReviewGroups = [
  { value: 'upcoming', label: 'À venir', section: 'À venir' },
  { value: 'screened', label: 'En salle', section: 'Déjà sortis, en salle' },
  {
    value: 'unscreened',
    label: 'Sans séance',
    section: 'Déjà sortis, sans séance',
  },
  { value: 'undated', label: 'Sans date', section: 'Sans date' },
] as const satisfies ReadonlyArray<{
  value: UpcomingReviewGroup
  label: string
  section: string
}>

export const upcomingReviewReasonLabels = {
  limited_only: 'Sortie limitée uniquement',
  non_theatrical_before_or_same_day: 'Hors cinéma avant la sortie',
  broadcaster_theatrical_note: 'Diffuseur cité',
  single_screening_note: 'Séance ponctuelle',
} satisfies Record<UpcomingReviewReason, string>
export const upcomingReviewReasons = [
  'limited_only',
  'non_theatrical_before_or_same_day',
  'broadcaster_theatrical_note',
  'single_screening_note',
] as const satisfies readonly UpcomingReviewReason[]

export const frenchReleaseTypeLabels = {
  1: 'Première',
  2: 'Limitée',
  3: 'Nationale',
  4: 'Numérique',
  5: 'Physique',
  6: 'TV',
} satisfies Record<FrenchReleaseRow['type'], string>

export interface UpcomingReviewRouteState {
  filter: UpcomingReviewFilter
  q: string
  group: UpcomingReviewGroup | null
  short: boolean
  reason: UpcomingReviewReason | null
  page: number
}

export function normalizeUpcomingReviewSearch(value: string): string {
  return Array.from(value.trim()).slice(0, 1024).join('')
}

export function parseUpcomingReviewRoute(
  query: LocationQuery,
): UpcomingReviewRouteState {
  const page = positiveSafeInteger(singularQueryValue(query.page)) ?? 1
  return {
    filter:
      enumQueryValue(
        singularQueryValue(query.filter),
        upcomingReviewFilters.map((option) => option.value),
      ) ?? 'needs_review',
    q: normalizeUpcomingReviewSearch(singularQueryValue(query.q) ?? ''),
    group:
      enumQueryValue(
        singularQueryValue(query.group),
        upcomingReviewGroups.map((option) => option.value),
      ) ?? null,
    short: singularQueryValue(query.short) === '1',
    reason:
      enumQueryValue(singularQueryValue(query.signal), upcomingReviewReasons) ??
      null,
    page:
      page <= Math.floor(2_147_483_647 / UPCOMING_REVIEW_PAGE_SIZE) + 1
        ? page
        : 1,
  }
}

export function upcomingReviewRouteQuery(
  state: UpcomingReviewRouteState,
  current: LocationQuery = {},
): LocationQuery {
  return mergeOwnedQuery(
    current,
    ['filter', 'q', 'group', 'short', 'signal', 'page'],
    {
      filter: state.filter === 'needs_review' ? undefined : state.filter,
      q: state.q || undefined,
      group: state.group ?? undefined,
      short: state.short ? '1' : undefined,
      signal: state.reason ?? undefined,
      page: state.page > 1 ? String(state.page) : undefined,
    },
  )
}

export function upcomingReviewApiQuery(
  state: UpcomingReviewRouteState,
): AdminUpcomingMoviesQuery {
  return {
    filter: state.filter,
    search: state.q || undefined,
    group: state.group ?? undefined,
    short: state.short || undefined,
    reason: state.reason ?? undefined,
    sort: 'group',
    summary: true,
    limit: UPCOMING_REVIEW_PAGE_SIZE,
    offset: (state.page - 1) * UPCOMING_REVIEW_PAGE_SIZE,
  }
}

/** Whether the film belongs to a tab, with another decision than its own. */
export function inUpcomingFilter(
  movie: Pick<AdminUpcomingMovie, 'assessment_status' | 'reason_codes'>,
  decision: UpcomingReviewDecision,
  filter: UpcomingReviewFilter,
): boolean {
  switch (filter) {
    case 'needs_review':
      return (
        decision === 'unreviewed' &&
        movie.assessment_status === 'assessed' &&
        movie.reason_codes.length > 0
      )
    case 'pending_assessment':
      return movie.assessment_status === 'pending'
    case 'approved':
    case 'excluded':
      return decision === filter
    case 'all':
      return true
  }
}

export interface UpcomingDecisionChange {
  movie: AdminUpcomingMovie
  /** Decision the server counted. */
  counted: UpcomingReviewDecision
  decision: UpcomingReviewDecision
}

/** Counts of the last read, with what was decided since on its films. */
export function adjustedUpcomingSummary(
  summary: AdminUpcomingMoviesSummary,
  changes: readonly UpcomingDecisionChange[],
  filter: UpcomingReviewFilter,
): AdminUpcomingMoviesSummary {
  const next: AdminUpcomingMoviesSummary = {
    ...summary,
    filters: { ...summary.filters },
    groups: { ...summary.groups },
    reasons: { ...summary.reasons },
  }
  for (const { movie, counted, decision } of changes) {
    if (counted === decision) continue
    const step = (tab: UpcomingReviewFilter) =>
      Number(inUpcomingFilter(movie, decision, tab)) -
      Number(inUpcomingFilter(movie, counted, tab))
    for (const { value } of upcomingReviewFilters)
      next.filters[value] += step(value)
    // The film was listed, so it meets every other criterion.
    const listed = step(filter)
    if (!listed) continue
    next.groups[movie.group] += listed
    if (isShortFilm(movie)) next.short += listed
    for (const reason of movie.reason_codes) next.reasons[reason] += listed
  }
  return next
}

/** Under one hour; an unknown runtime is not short. */
export function isShortFilm(
  movie: Pick<AdminUpcomingMovie, 'runtime_minutes'>,
): boolean {
  return movie.runtime_minutes > 0 && movie.runtime_minutes < 60
}

/** Choosing the active decision again gives the film back to the review. */
export function chosenDecision(
  current: UpcomingReviewDecision,
  choice: 'approved' | 'excluded',
): UpcomingReviewDecision {
  return current === choice ? 'unreviewed' : choice
}
