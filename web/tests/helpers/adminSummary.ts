import type {
  AdminSummaryResponse,
  AdminSyncScheduleItem,
  AdminSyncScheduleTarget,
  AdminSyncWeekday,
} from '../../app/types/api.ts'
import {
  ADMIN_SYNC_SCHEDULE_TARGETS,
  isAdminSyncScheduleProvider,
} from '../../app/utils/adminSyncScheduleTargets.ts'
import { dataQuality } from './adminDataQuality.ts'
import { ratingRun, ratingsOverview } from './adminRatings.ts'
import { sourceOverview, sourceRun } from './syncOverview.ts'

/** Thursday 24 December 2026, 14:32 in Paris. */
export const SUMMARY_NOW = Date.parse('2026-12-24T13:32:00Z')

/** One daily schedule per target, every half hour from 01:00. */
function schedule(
  target: AdminSyncScheduleTarget,
  index: number,
  weekly?: { time: string; day: AdminSyncWeekday; longest: number },
): AdminSyncScheduleItem {
  const minutes = 60 + index * 30
  const pad = (value: number) => String(value).padStart(2, '0')
  const time = `${pad(Math.floor(minutes / 60))}:${pad(minutes % 60)}`
  return {
    id: String(index + (weekly ? 101 : 1)),
    target,
    revision: 1,
    enabled: true,
    schedule: weekly
      ? { kind: 'weekly', time: weekly.time, weekdays: [weekly.day] }
      : { kind: 'daily', time },
    next_runs: [],
    updated_at: '2026-12-01T08:00:00Z',
    history: isAdminSyncScheduleProvider(target)
      ? {
          median_duration_seconds: 60,
          max_duration_seconds: weekly?.longest ?? 90,
          recent_runs: [],
        }
      : undefined,
  }
}

const planned = ADMIN_SYNC_SCHEDULE_TARGETS.filter(
  (target) => target !== 'arinasoft' && target !== 'cinemasites',
)

/** What the API answers on a normal day: every part is there. */
export function adminSummary(
  changes: Partial<AdminSummaryResponse> = {},
): AdminSummaryResponse {
  return {
    generated_at: new Date(SUMMARY_NOW).toISOString(),
    sync: {
      last_run: { target: 'mk2', started_at: '2026-12-24T11:15:00Z' },
      sources: [
        sourceOverview('pathe', {
          attention: ['cinemas'],
          missing_cinemas: [
            {
              name: 'Le Cézanne',
              city: 'Aix-en-Provence',
              last_seen_at: '2026-12-23T11:05:00Z',
            },
          ],
        }),
      ],
    },
    sync_sources: {
      today: '2026-12-24',
      chains: [],
      connectors: [
        {
          provider: 'ticketingcine',
          last_run_at: '2026-12-24T02:00:00Z',
          last_success_at: '2026-12-24T02:00:00Z',
          median_duration_seconds: 60,
          failures: [],
        },
      ],
      sources: [
        {
          provider: 'ticketingcine',
          key: 'EMS0001',
          name: 'Le Star Saint-Exupéry (Strasbourg)',
          enabled: true,
          created_at: '2026-11-25T08:00:00Z',
          updated_at: '2026-12-01T08:00:00Z',
          city: 'Strasbourg',
          city_slug: 'strasbourg',
        },
        {
          provider: 'ticketingcine',
          key: 'EMS0002',
          name: 'Le Foyer (Noirétable)',
          enabled: true,
          created_at: '2026-11-25T08:00:00Z',
          updated_at: '2026-12-01T08:00:00Z',
          city: 'Noirétable',
          city_slug: 'noiretable',
          theater: {
            id: 'ticketingcine-EMS0002',
            name: 'Le Foyer',
            upcoming_showtimes: 0,
            first_upcoming_date: null,
            last_upcoming_date: null,
            last_past_date: '2026-12-21',
          },
        },
      ],
    },
    sync_schedules: {
      timezone: 'Europe/Paris',
      available_targets: [...ADMIN_SYNC_SCHEDULE_TARGETS],
      schedules: [
        ...planned.map((target, index) => schedule(target, index)),
        // Two minutes before the next one, and longer than that.
        schedule('ugc', 0, { time: '18:00', day: 'mon', longest: 384 }),
        schedule('pathe', 1, { time: '18:02', day: 'mon', longest: 60 }),
      ],
    },
    tmdb_matches: {
      unresolved: 65,
      non_film: 36,
      items: [
        {
          source_provider: 'pathe',
          source_movie_id: 'dada-57398',
          source_title: 'Dada (Version Télougou)',
          start_time: '2026-12-26T20:45:00Z',
          city: 'Paris',
        },
        {
          source_provider: 'cotecine',
          source_movie_id: 'spheres',
          source_title: 'Spheres',
          start_time: '2027-01-29T14:00:00Z',
          city: 'Villerupt',
        },
        {
          source_provider: 'cotecine',
          source_movie_id: 'sans-date',
          source_title: 'Sans date',
          start_time: null,
        },
      ],
    },
    upcoming_movies: {
      needs_review: 31,
      last_sync_at: '2026-12-23T23:32:00Z',
      items: [
        {
          tmdb_id: 1,
          title: 'King',
          poster_url: null,
          french_release_date: '2026-12-25',
          showtimes: 78,
        },
      ],
    },
    movies: {
      missing_poster: 110,
      incomplete: 412,
      items: [
        {
          id: '1232',
          title: 'Le Noël d’Ernest et Célestine',
          poster_url: null,
          showtime_count: 146,
          missing: ['release_date', 'overview'],
        },
      ],
    },
    ratings: ratingsOverview({
      letterboxd: { runs: [ratingRun({ outcome: 'blocked' })] },
      ugc: { next_run_at: '2026-12-24T11:00:00Z' },
    }),
    data_quality: {
      evaluated_at: '2026-12-24T12:02:00Z',
      open: 102,
      important: 12,
      items: dataQuality().alerts.slice(0, 5),
    },
    theater_images: {
      missing: 1107,
      widths: [
        { width: 550, count: 200 },
        { width: 1799, count: 37 },
        { width: 1800, count: 40 },
        { width: 2720, count: 90 },
      ],
      items: [
        {
          theater_id: 'ticketingcine-EMS0573',
          name: 'Ciné Chaplin',
          city: 'Rive-de-Gier',
          upcoming_showtimes: 437,
        },
        {
          theater_id: 'ticketingcine-EMS0574',
          name: 'Utopia Pont-Sainte-Marie',
          city: 'Pont-Sainte-Marie',
          upcoming_showtimes: 1,
        },
      ],
    },
    theater_locations: {
      missing: 24,
      to_check: 0,
      last_geocoding_at: '2026-12-23T18:26:27Z',
      items: [
        {
          theater_id: 'webedia-P0889',
          name: 'Cinéma la Brèche',
          city: 'Sainte-Foy-la-Grande',
          upcoming_showtimes: 220,
        },
      ],
    },
    ...changes,
  }
}

/** The same day with a source that failed three times in a row. */
export function failingAdminSummary(): AdminSummaryResponse {
  const summary = adminSummary()
  return {
    ...summary,
    sync: {
      last_run: { target: 'cinemovida', started_at: '2026-12-24T02:52:00Z' },
      sources: [
        ...(summary.sync?.sources ?? []),
        sourceOverview('cinemovida', {
          last_run: sourceRun('cinemovida', {
            startedAt: '2026-12-24T02:52:00Z',
            failed: true,
          }),
          failures: 3,
        }),
      ],
    },
  }
}
