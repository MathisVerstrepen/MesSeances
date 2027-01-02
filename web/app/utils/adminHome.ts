import type {
  AdminMovieField,
  AdminSummaryCinema,
  AdminSummaryResponse,
  AdminSyncSchedulesResponse,
  AdminSyncSourceOverview,
} from '../types/api.ts'
import { isSmallCinemaPhoto } from './adminCinemaFilters.ts'
import { normalizeLocalMovieTitle } from './adminLocalMovieGroups.ts'
import { adminMovieFieldLabels } from './adminMovies.ts'
import {
  describeFailures,
  failureLabel,
  isFailedSource,
  matchesOverviewFilter,
  problemsFirst,
  sourceName,
} from './adminSyncOverview.ts'
import { describeAttention } from './adminSyncOverviewRows.ts'
import {
  buildAdminSyncScheduleRows,
  matchesScheduleFilter,
  nextRowRuns,
  unscheduledTargets,
  type AdminSyncScheduleEntry,
  type AdminSyncScheduleRow,
} from './adminSyncSchedulePlan.ts'
import {
  adminRatingState,
  adminRatingSiteNames,
  sortAdminRatingSites,
} from './adminRatings.ts'
import { adminSyncScheduleDraftFromItem } from './adminSyncSchedules.ts'
import { ADMIN_SYNC_SCHEDULE_TARGET_LABELS } from './adminSyncScheduleTargets.ts'
import {
  ADMIN_SYNC_WEEKDAYS,
  formatClock,
  formatNextRun,
  formatPastRun,
  formatScheduleMargin,
} from './adminSyncScheduleTime.ts'
import {
  buildAdminSyncSourceRows,
  matchesAdminSyncSourceTab,
  parisDate,
  shortSourceDate,
  sortAdminSyncSourceRows,
} from './adminSyncSources.ts'
import { countLabel } from './adminTmdbReview.ts'
import { shortDate } from './adminUpcomingView.ts'
import {
  ADMIN_TOOLS,
  type AdminLink,
  type AdminTool,
  type AdminToolKey,
} from './adminTools.ts'

/** Something broken, something unusual, or work without a deadline. */
export type AdminHomeTone = 'failed' | 'attention' | 'stock'

export interface AdminHomeCount {
  label: string
  value: number
  tone: AdminHomeTone
  /** The list that holds exactly this many entries. */
  to: AdminLink
}

export interface AdminHomeItem {
  key: string
  title: string
  detail: string
  /** Screening within a week, written before the detail. */
  soon?: string
  to: AdminLink
  /** Null for a film without a poster, absent for what never has one. */
  poster?: string | null
  failed?: boolean
}

export interface AdminHomeRow {
  tool: AdminTool
  subtitle: string
  /** Null when the API could not read this part. */
  counts: AdminHomeCount[] | null
  items: AdminHomeItem[]
}

export interface AdminMenuBadge {
  value: number
  tone: AdminHomeTone
  label: string
}

type Part = Omit<AdminHomeRow, 'tool'>

/** Items the home page shows at most in one row. */
const MAX_ITEMS = 5
const SOON_MS = 7 * 86_400_000

/** The city, unless the name already ends with it. */
export function cityBeside(
  cinema: Pick<AdminSummaryCinema, 'name' | 'city'>,
): string {
  const name = ` ${normalizeLocalMovieTitle(cinema.name)} `
  const city = normalizeLocalMovieTitle(cinema.city)
  return city && !name.includes(` ${city} `) ? cinema.city : ''
}

const joined = (parts: readonly string[]) => parts.filter(Boolean).join(' · ')

// ------------------------------------------------------------------ showtimes

function syncItem(source: AdminSyncSourceOverview, now: number): AdminHomeItem {
  const run = source.last_run
  const failed = isFailedSource(source)
  const detail =
    failed && run
      ? joined([
          describeFailures(source.failures),
          formatPastRun(Date.parse(run.started_at), now),
          run.error_detail || failureLabel(run.error_code),
        ])
      : joined(describeAttention(source, () => '').map((line) => line.title))
  return {
    key: source.target,
    title: sourceName(source.target),
    detail,
    failed,
    to: { path: '/admin/sync', query: { source: source.target } },
  }
}

function scheduleEntries(
  schedules: AdminSyncSchedulesResponse,
): AdminSyncScheduleEntry[] {
  return schedules.schedules.map((item) => ({
    key: `schedule-${item.id}`,
    target: item.target,
    persisted: item,
    draft: adminSyncScheduleDraftFromItem(item),
    dirty: false,
    removed: false,
    error: '',
  }))
}

function scheduleRows(
  schedules: AdminSyncSchedulesResponse,
): AdminSyncScheduleRow[] {
  return buildAdminSyncScheduleRows(
    scheduleEntries(schedules),
    schedules.available_targets,
  )
}

/** `ven. 01:00`, and only `12:00` for a run of today. */
function describeNextRun(
  schedules: AdminSyncSchedulesResponse,
  now: number,
): string {
  const next = scheduleRows(schedules)
    .flatMap((row) => (row.active ? nextRowRuns(row, now, 1) : []))
    .sort((left, right) => left - right)[0]
  if (next === undefined) return ''
  const day = (instant: number) => parisDate(new Date(instant).toISOString())
  return day(next) === day(now)
    ? formatPastRun(next, now)
    : formatNextRun(next, now)
}

function syncPart(summary: AdminSummaryResponse, now: number): Part | null {
  const { sync, sync_schedules: schedules } = summary
  if (!sync) return null
  const last =
    sync.last_run &&
    `${formatPastRun(Date.parse(sync.last_run.started_at), now)} ${sourceName(sync.last_run.target)}`
  const next = schedules ? describeNextRun(schedules, now) : ''
  const path = '/admin/sync'
  return {
    subtitle: joined([last ?? '', next && `puis ${next}`]),
    counts: [
      {
        label: 'Échec',
        value: sync.sources.filter(isFailedSource).length,
        tone: 'failed',
        to: { path, query: { filter: 'failed' } },
      },
      {
        label: 'À regarder',
        value: sync.sources.filter((source) =>
          matchesOverviewFilter(source, 'attention'),
        ).length,
        tone: 'attention',
        to: { path, query: { filter: 'attention' } },
      },
    ],
    items: problemsFirst(sync.sources).map((source) => syncItem(source, now)),
  }
}

function sourcesPart({ sync_sources: sources }: AdminSummaryResponse) {
  if (!sources) return null
  const silent = sortAdminSyncSourceRows(
    buildAdminSyncSourceRows(sources).filter((row) =>
      matchesAdminSyncSourceTab(row, 'silent'),
    ),
  )
  const path = '/admin/sync-sources'
  return {
    subtitle: '',
    counts: [
      {
        label: 'Sans séance',
        value: silent.length,
        tone: 'attention',
        to: { path, query: { etat: 'sans-seance' } },
      },
    ],
    items: silent.map((row) => ({
      key: row.id,
      title: row.name,
      detail: joined([
        cityBeside(row),
        row.lastPastDate ? shortSourceDate(row.lastPastDate) : 'jamais',
      ]),
      to: { path, query: { etat: 'sans-seance', cinema: row.id } },
    })),
  } satisfies Part
}

/** `Lun. 18:00`, `Lun. jeu. 18:00`, and only the time for every day. */
function describeDeparture(row: AdminSyncScheduleRow): string {
  const days = (row.weekdays ?? []).flatMap(
    (day) => ADMIN_SYNC_WEEKDAYS[day]?.short.toLowerCase() ?? [],
  )
  const every = !days.length || days.length === ADMIN_SYNC_WEEKDAYS.length
  const label = every
    ? ''
    : days.length > 2
      ? `${days.length} j/7`
      : days.map((day) => `${day}.`).join(' ')
  const [first] = row.departures
  const text = [label, first === undefined ? '' : formatClock(first)]
    .filter(Boolean)
    .join(' ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function schedulesPart({ sync_schedules: schedules }: AdminSummaryResponse) {
  if (!schedules) return null
  const unscheduled = unscheduledTargets(scheduleEntries(schedules))
  const overlapping = scheduleRows(schedules)
    .filter((row) => matchesScheduleFilter(row, 'overlap'))
    .sort((left, right) => (left.margin ?? 0) - (right.margin ?? 0))
  const path = '/admin/sync-schedules'
  return {
    subtitle: '',
    counts: [
      {
        label: 'Sans planification',
        value: unscheduled.length,
        tone: 'attention',
        to: { path, query: { filter: 'unscheduled' } },
      },
      {
        label: 'Marge négative',
        value: overlapping.length,
        tone: 'attention',
        to: { path, query: { filter: 'overlap' } },
      },
    ],
    items: [
      ...unscheduled.map((target) => ({
        key: `source-${target}`,
        title: ADMIN_SYNC_SCHEDULE_TARGET_LABELS[target],
        detail: 'Non planifiée',
        to: { path, query: { schedule: `source-${target}` } },
      })),
      ...overlapping.map((row) => ({
        key: row.key,
        title: row.name,
        detail: joined([
          describeDeparture(row),
          formatScheduleMargin(row.margin ?? 0),
        ]),
        to: { path, query: { schedule: row.key } },
      })),
    ],
  } satisfies Part
}

function qualityPart(
  { data_quality: quality }: AdminSummaryResponse,
  now: number,
) {
  if (!quality) return null
  const path = '/admin/data-quality'
  return {
    subtitle: quality.evaluated_at
      ? `Évaluée ${formatPastRun(Date.parse(quality.evaluated_at), now)}`
      : '',
    counts: [
      {
        label: 'Alertes',
        value: quality.open,
        tone: 'stock',
        to: { path },
      },
      {
        label: 'Importantes',
        value: quality.important,
        tone: 'attention',
        to: { path, query: { etat: 'importantes' } },
      },
    ],
    items: quality.items.map((alert) => ({
      key: alert.id,
      title: alert.name,
      detail: alert.message,
      to: { path, query: { alerte: alert.id } },
    })),
  } satisfies Part
}

// --------------------------------------------------------------------- films

function identitiesPart(
  { tmdb_matches: matches }: AdminSummaryResponse,
  now: number,
) {
  if (!matches) return null
  const path = '/admin/tmdb-matches'
  const today = parisDate(new Date(now).toISOString())
  return {
    subtitle: '',
    counts: [
      {
        label: 'Non résolus',
        value: matches.unresolved,
        tone: 'stock',
        to: { path },
      },
      {
        label: 'Hors films',
        value: matches.non_film,
        tone: 'stock',
        to: { path, query: { non_film: '1' } },
      },
    ],
    items: matches.items.map((item) => {
      const key = `${item.source_provider}:${item.source_movie_id}`
      const day = item.start_time
        ? shortDate(parisDate(item.start_time), today)
        : ''
      const soon =
        item.start_time !== null && Date.parse(item.start_time) - now < SOON_MS
      return {
        key,
        title: item.source_title,
        poster: item.source_poster_url ?? null,
        soon: soon ? day || undefined : undefined,
        detail: joined([soon ? '' : day, item.city ?? '']),
        to: { path, query: { film: key } },
      }
    }),
  } satisfies Part
}

function releasesPart(
  { upcoming_movies: upcoming }: AdminSummaryResponse,
  now: number,
) {
  if (!upcoming) return null
  const path = '/admin/upcoming-movies'
  const today = parisDate(new Date(now).toISOString())
  return {
    subtitle: upcoming.last_sync_at
      ? `TMDB ${formatPastRun(Date.parse(upcoming.last_sync_at), now)}`
      : '',
    counts: [
      {
        label: 'À examiner',
        value: upcoming.needs_review,
        tone: 'stock',
        to: { path },
      },
    ],
    items: upcoming.items.map((item) => ({
      key: String(item.tmdb_id),
      title: item.title,
      poster: item.poster_url,
      detail: joined([
        item.french_release_date
          ? shortDate(item.french_release_date, today)
          : '',
        item.showtimes ? countLabel(item.showtimes, 'séance') : '',
      ]),
      // Its identifier, since a title can be part of many others.
      to: { path, query: { q: String(item.tmdb_id) } },
    })),
  } satisfies Part
}

function missingFields(fields: readonly AdminMovieField[]): string {
  return fields
    .map((field, index) => {
      const label =
        field === 'release_date' ? 'Date' : adminMovieFieldLabels[field]
      return index ? label.toLowerCase() : label
    })
    .join(', ')
}

/** One film of the editor; its title narrows the list around it. */
export function adminMovieLink(id: string, title: string): AdminLink {
  return { path: '/admin/movies', query: { q: title.trim(), film: id } }
}

function moviesPart({ movies }: AdminSummaryResponse) {
  if (!movies) return null
  const path = '/admin/movies'
  return {
    subtitle: '',
    counts: [
      {
        label: 'Sans affiche',
        value: movies.missing_poster,
        tone: 'stock',
        to: { path, query: { view: 'no-poster' } },
      },
      {
        label: 'Incomplets',
        value: movies.incomplete,
        tone: 'stock',
        to: { path, query: { view: 'incomplete' } },
      },
    ],
    items: movies.items.map((item) => ({
      key: item.id,
      title: item.title,
      poster: item.poster_url,
      detail: missingFields(item.missing),
      to: adminMovieLink(item.id, item.title),
    })),
  } satisfies Part
}

/** The reading of the ratings of other sites. */
function ratingsPart({ ratings }: AdminSummaryResponse, now: number) {
  if (!ratings) return null
  const path = '/admin/ratings'
  const sites = sortAdminRatingSites(ratings.sources).map((site) => ({
    site,
    state: adminRatingState(site, now),
  }))
  const failed = sites.filter(({ state }) => state.tone === 'failed')
  const attention = sites.filter(({ state }) => state.tone === 'attention')
  const waiting = [...failed, ...attention]
  const link = (site?: { source: string }): AdminLink =>
    site ? { path, query: { site: site.source } } : { path }
  const last = sites
    .filter(({ site }) => site.enabled && site.runs[0]?.finished_at)
    .sort((left, right) =>
      (right.site.runs[0]?.finished_at ?? '').localeCompare(
        left.site.runs[0]?.finished_at ?? '',
      ),
    )[0]
  const at = last?.site.runs[0]?.finished_at
  return {
    subtitle: !sites.some(({ site }) => site.enabled)
      ? 'Lecture désactivée'
      : last && at
        ? `${formatPastRun(Date.parse(at), now)} ${adminRatingSiteNames[last.site.source]}`
        : '',
    counts: [
      {
        label: 'Échec',
        value: failed.length,
        tone: 'failed',
        to: link(failed[0]?.site),
      },
      {
        label: 'À regarder',
        value: attention.length,
        tone: 'attention',
        to: link(attention[0]?.site),
      },
    ],
    items: waiting.map(({ site, state }) => ({
      key: site.source,
      title: adminRatingSiteNames[site.source],
      detail: state.cause || state.label,
      failed: state.tone === 'failed',
      to: link(site),
    })),
  } satisfies Part
}

// ------------------------------------------------------------------- cinemas

function imagesPart({ theater_images: images }: AdminSummaryResponse) {
  if (!images) return null
  const path = '/admin/cinemas'
  return {
    subtitle: '',
    counts: [
      {
        label: 'Sans photo',
        value: images.missing,
        tone: 'stock',
        to: { path, query: { view: 'missing' } },
      },
      {
        label: 'Trop petites',
        value: images.widths
          .filter(({ width }) => isSmallCinemaPhoto(width))
          .reduce((total, { count }) => total + count, 0),
        tone: 'stock',
        to: { path, query: { view: 'small' } },
      },
    ],
    items: images.items.map((cinema) => ({
      key: cinema.theater_id,
      title: cinema.name,
      detail: joined([
        cityBeside(cinema),
        countLabel(cinema.upcoming_showtimes, 'séance'),
      ]),
      to: { path, query: { cinema: cinema.theater_id } },
    })),
  } satisfies Part
}

function locationsPart(
  { theater_locations: locations }: AdminSummaryResponse,
  now: number,
) {
  if (!locations) return null
  const path = '/admin/theater-locations'
  const last = locations.last_geocoding_at
  const today = parisDate(new Date(now).toISOString())
  return {
    subtitle: last
      ? `Géocodage ${
          parisDate(last) === today
            ? formatPastRun(Date.parse(last), now)
            : shortSourceDate(parisDate(last))
        }`
      : '',
    counts: [
      {
        label: 'Sans position',
        value: locations.missing,
        tone: 'attention',
        to: { path, query: { view: 'todo' } },
      },
      {
        label: 'À vérifier',
        value: locations.to_check,
        tone: 'stock',
        to: { path, query: { view: 'check' } },
      },
    ],
    items: locations.items.map((cinema) => ({
      key: cinema.theater_id,
      title: cinema.name,
      detail: cinema.city,
      to: { path, query: { cinema: cinema.theater_id } },
    })),
  } satisfies Part
}

const NOTHING: Part = { subtitle: '', counts: [], items: [] }

const PARTS = {
  sync: syncPart,
  sources: sourcesPart,
  schedules: schedulesPart,
  quality: qualityPart,
  identities: identitiesPart,
  releases: releasesPart,
  movies: moviesPart,
  ratings: ratingsPart,
  images: imagesPart,
  locations: locationsPart,
  // The accounts are only read: nothing waits there.
  accounts: () => NOTHING,
} satisfies Record<
  AdminToolKey,
  (summary: AdminSummaryResponse, now: number) => Part | null
>

/** One row per tool, in the order of the page. */
export function buildAdminHomeRows(
  summary: AdminSummaryResponse,
  now: number,
): AdminHomeRow[] {
  return ADMIN_TOOLS.map((tool) => {
    const part = PARTS[tool.key](summary, now)
    return part
      ? { tool, ...part, items: part.items.slice(0, MAX_ITEMS) }
      : { tool, subtitle: '', counts: null, items: [] }
  })
}

/** The items a row of `columns` holds, a failure taking two of them. */
export function fitAdminHomeItems(
  items: readonly AdminHomeItem[],
  columns: number,
): AdminHomeItem[] {
  let left = columns
  const fitting: AdminHomeItem[] = []
  for (const item of items) {
    left -= item.failed ? 2 : 1
    if (left < 0) break
    fitting.push(item)
  }
  return fitting
}

/** The most useful number of a tool in the menu; null when nothing waits. */
export function adminMenuBadge(row: AdminHomeRow): AdminMenuBadge | null {
  const [first, second] = row.counts ?? []
  if (!first) return null
  const badge = (count: AdminHomeCount): AdminMenuBadge => ({
    value: count.value,
    tone: count.tone,
    label: count.label.toLowerCase(),
  })
  const { key } = row.tool
  let shown = badge(first)
  if (second && (key === 'sync' || key === 'ratings') && !first.value)
    shown = badge(second)
  // Both numbers of these pages are their first tab, or the same work.
  else if (second && (key === 'schedules' || key === 'identities'))
    shown = {
      value: first.value + second.value,
      tone: first.tone,
      label: key === 'schedules' ? 'à revoir' : 'à identifier',
    }
  // Every open alert, marked when some are important.
  else if (second?.value && key === 'quality')
    shown = { ...shown, tone: second.tone }
  // Films without a poster are incomplete too.
  else if (second && key === 'movies') shown = badge(second)
  return shown.value ? shown : null
}
