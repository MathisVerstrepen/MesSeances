import type {
  AdminPendingMatch,
  AdminPendingMatchesFilter,
  AdminTMDBMetadataRefreshJob,
  AdminTMDBMetadataRefreshSummary,
  AdminTMDBRerunJob,
  AdminTMDBRerunSummary,
} from '../types/api.ts'

export interface AdminTMDBMetadataRefreshPresentation {
  running: boolean
  summary: AdminTMDBMetadataRefreshSummary | null
  error: string
}

export const ADMIN_TMDB_MATCH_SEARCH_DEBOUNCE_MS = 350

export function adminTMDBSearchQuery(title: string): string {
  const characters: string[] = []
  const openings: number[] = []
  for (const character of title) {
    if (character === '(') openings.push(characters.length)
    if (character === ')' && openings.length) {
      // Replace balanced groups with a space without dropping unmatched title text.
      characters.length = openings.pop()!
      characters.push(' ')
    } else {
      characters.push(character)
    }
  }
  return characters.join('').replace(/\s+/g, ' ').trim()
}

export function adminTMDBSearchURL(title: string): string | undefined {
  const query = adminTMDBSearchQuery(title)
  if (!query) return undefined
  const url = new URL('https://www.themoviedb.org/search/movie')
  url.searchParams.set('query', query)
  return url.href
}

export function adminTMDBMatchedSearch(value: string | undefined): string {
  return value?.trim() ?? ''
}

export type AdminTMDBMatchesTab =
  | Exclude<AdminPendingMatchesFilter, 'non_film'>
  | 'groups'

export function adminTMDBMatchesTab(
  value: string | undefined,
): AdminTMDBMatchesTab {
  if (value === 'rejected' || value === 'matched' || value === 'groups')
    return value
  return 'unresolved'
}

export function adminReplacementTMDBId(
  value: string | number | undefined,
  currentTMDBId: number,
): number | null {
  const normalized = String(value ?? '').trim()
  if (!/^\d+$/.test(normalized)) return null
  const tmdbId = Number(normalized)
  return Number.isSafeInteger(tmdbId) && tmdbId > 0 && tmdbId !== currentTMDBId
    ? tmdbId
    : null
}

export function adminPendingMatchesForFilter<
  T extends Pick<AdminPendingMatch, 'status'>,
>(items: readonly T[], filter: AdminPendingMatchesFilter): T[] {
  return items.filter((match) => {
    if (filter === 'rejected') return match.status === 'rejected'
    if (filter === 'matched') return match.status === 'matched'
    return match.status !== 'rejected' && match.status !== 'matched'
  })
}

export function adminPendingMatchStatusLabel(
  match: Pick<AdminPendingMatch, 'status' | 'evaluated_at'>,
): string {
  // The matcher has not reached this film yet: there is nothing to review.
  if (match.evaluated_at === null) return 'Jamais évalué'
  if (match.status === 'review_required') return 'À vérifier'
  if (match.status === 'rejected') return 'Non-TMDB'
  if (match.status === 'matched') return 'Associé TMDB'
  return 'Sans correspondance'
}

export function adminTMDBMetadataRefreshPresentation(
  job: AdminTMDBMetadataRefreshJob | null,
): AdminTMDBMetadataRefreshPresentation {
  if (job?.state === 'running')
    return { running: true, summary: null, error: '' }
  if (job?.state === 'succeeded')
    return { running: false, summary: job.summary, error: '' }
  if (job?.state === 'failed') {
    return {
      running: false,
      summary: null,
      error:
        'L’actualisation des métadonnées TMDB a échoué. Réessayez plus tard.',
    }
  }
  return { running: false, summary: null, error: '' }
}

export function shouldRefreshAdminTMDBMatchLists(
  observedRunningStartedAt: string | null,
  job: AdminTMDBMetadataRefreshJob | null,
  refreshedStartedAts: ReadonlySet<string>,
): boolean {
  return (
    job?.state === 'succeeded' &&
    job.started_at === observedRunningStartedAt &&
    !refreshedStartedAts.has(job.started_at)
  )
}

export interface AdminTMDBRerunPresentation {
  running: boolean
  summary: AdminTMDBRerunSummary | null
  error: string
}

export function adminTMDBRerunPresentation(
  job: AdminTMDBRerunJob | null,
): AdminTMDBRerunPresentation {
  if (job?.state === 'running')
    return { running: true, summary: null, error: '' }
  if (job?.state === 'succeeded')
    return { running: false, summary: job.summary, error: '' }
  return {
    running: false,
    summary: null,
    error:
      job?.state === 'failed'
        ? 'La relance TMDB a échoué. Réessayez plus tard.'
        : '',
  }
}

export function shouldRefreshAdminTMDBRerunLists(
  observedRunningStartedAt: string | null,
  job: AdminTMDBRerunJob | null,
  refreshedStartedAts: ReadonlySet<string>,
): boolean {
  // A failed batch can still have saved matches before it stopped.
  return (
    job != null &&
    job.state !== 'running' &&
    job.started_at === observedRunningStartedAt &&
    !refreshedStartedAts.has(job.started_at)
  )
}
