import type {
  AdminRatingRun,
  AdminRatingSite,
  AdminRatingSource,
  AdminRatingsResponse,
} from '../../app/types/api.ts'

/** Thursday 24 December 2026, 14:32 in Paris. */
const NOW = '2026-12-24T13:32:00Z'

export function ratingRun(
  changes: Partial<AdminRatingRun> = {},
): AdminRatingRun {
  return {
    started_at: '2026-12-24T05:00:00Z',
    finished_at: '2026-12-24T05:41:10Z',
    outcome: 'succeeded',
    total: 1500,
    rated: 1300,
    unrated: 180,
    not_found: 1,
    mismatch: 2,
    failed: 0,
    ...changes,
  }
}

/** A site read this morning, without anything to say. */
export function ratingSite(
  source: AdminRatingSource,
  changes: Partial<AdminRatingSite> = {},
): AdminRatingSite {
  return {
    source,
    enabled: true,
    running: false,
    next_run_at: '2026-12-25T05:41:10Z',
    last_success_at: '2026-12-24T05:41:10Z',
    runs: [ratingRun()],
    films: { rated: 1300, unrated: 180, not_found: 0, mismatch: 0, failed: 0 },
    ratings: 1300,
    splits: source === 'imdb' ? 0 : 1250,
    problems: [],
    ...changes,
  }
}

/** In the order of the API: by name. */
export function ratingsOverview(
  changes: Partial<Record<AdminRatingSource, Partial<AdminRatingSite>>> = {},
): AdminRatingsResponse {
  const sources = [
    'allocine',
    'imdb',
    'letterboxd',
    'senscritique',
    'ugc',
  ] as const
  return {
    generated_at: NOW,
    films: 2149,
    sources: sources.map((source) => ratingSite(source, changes[source])),
  }
}
