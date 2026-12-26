import {
  adminMovieFields,
  type AdminMovieField,
  type AdminMovieItem,
  type AdminMovieMetadata,
  type AdminMovieNonFilmFilter,
  type AdminMovieOverrideStatus,
  type AdminMoviePatchRequest,
  type AdminMoviesQuery,
  type AdminMovieSort,
  type AdminMovieSortDirection,
} from '../types/api.ts'
import { formatRuntime } from './formats.ts'
import { isNonFilmToken, nonFilmTokenLabel } from './nonFilm.ts'

export const ADMIN_MOVIE_PAGE_SIZE = 50
export const ADMIN_MOVIE_ROUTE_KEYS = [
  // Names a film to open once: the editor reads it, then the address drops it.
  'film',
  'q',
  'runtime_min',
  'runtime_max',
  'release_date_from',
  'release_date_to',
  'genre',
  'override_status',
  'override_field',
  'non_film',
  'view',
  'sort',
  'direction',
  'page',
] as const

/** « Sans affiche » and « Incomplets » keep upcoming films only. */
export const adminMovieViews = [
  { value: 'upcoming', label: 'À venir', total: 'upcoming' },
  { value: 'no-poster', label: 'Sans affiche', total: 'missing_poster' },
  { value: 'incomplete', label: 'Incomplets', total: 'incomplete' },
  { value: 'all', label: 'Tous', total: 'all' },
] as const

export type AdminMovieView = (typeof adminMovieViews)[number]['value']

export const adminMovieFieldLabels = {
  title: 'Titre',
  runtime_minutes: 'Durée',
  release_date: 'Date de sortie',
  genres: 'Genres',
  overview: 'Synopsis',
  poster_url: 'Affiche',
  backdrop_url: 'Arrière-plan',
  trailer_vf_youtube_key: 'Bande-annonce VF',
  trailer_vo_youtube_key: 'Bande-annonce VO',
  non_film: 'Type de séance',
} satisfies Record<AdminMovieField, string>

export const adminMovieNonFilmFilterLabels = {
  film: 'Films',
  activity: 'Activités',
  talk: 'Conférences',
  stage: 'Spectacles sur place',
  screening: 'Ciné-conférences et films surprise',
  hidden: 'Hors programme',
} satisfies Record<AdminMovieNonFilmFilter, string>

const adminMovieNonFilmFilters = [
  'film',
  'activity',
  'talk',
  'stage',
  'screening',
  'hidden',
] as const

/** Display value of a metadata field; « Film » for a page without class. */
export function formatAdminMovieNonFilm(value: AdminMovieDraftValue): string {
  return isStringValue(value) || value === null ? nonFilmTokenLabel(value) : ''
}

export type AdminMovieDraftValue = string | number | string[] | null
export type AdminMovieDraftOperation =
  | { kind: 'override'; value: AdminMovieDraftValue }
  | { kind: 'restore' }

export interface AdminMovieDraft {
  operations: Partial<Record<AdminMovieField, AdminMovieDraftOperation>>
  expected_updated_at?: string
}

export interface AdminMovieValidationErrors {
  title?: string
  runtime_minutes?: string
  release_date?: string
  genres?: string
  overview?: string
  poster_url?: string
  backdrop_url?: string
  trailer_vf_youtube_key?: string
  trailer_vo_youtube_key?: string
  non_film?: string
}

type RouteInputValue = string | string[] | null | undefined

export interface AdminMovieRouteQueryInput {
  q?: RouteInputValue
  runtime_min?: RouteInputValue
  runtime_max?: RouteInputValue
  release_date_from?: RouteInputValue
  release_date_to?: RouteInputValue
  genre?: RouteInputValue
  override_status?: RouteInputValue
  override_field?: RouteInputValue
  non_film?: RouteInputValue
  view?: RouteInputValue
  sort?: RouteInputValue
  direction?: RouteInputValue
  page?: RouteInputValue
}

export interface AdminMovieOwnedRouteQuery {
  q?: string
  runtime_min?: string
  runtime_max?: string
  release_date_from?: string
  release_date_to?: string
  genre?: string
  override_status?: string
  override_field?: string
  non_film?: string
  view?: string
  sort?: string
  direction?: string
  page?: string
}

export interface AdminMovieRouteState {
  q: string
  runtime_min?: number
  runtime_max?: number
  release_date_from?: string
  release_date_to?: string
  genre: string
  override_status: AdminMovieOverrideStatus
  override_field?: AdminMovieField
  non_film?: AdminMovieNonFilmFilter
  view: AdminMovieView
  sort: AdminMovieSort
  direction: AdminMovieSortDirection
  page: number
}

export interface AdminMovieGridSort {
  colId: string
  sort: 'asc' | 'desc'
}

export interface AdminMovieGridFilter {
  type?: string
  filter?: string | number | null
  filterTo?: string | number | null
  dateFrom?: string | null
  dateTo?: string | null
}

export interface AdminMovieGridRequest {
  startRow?: number
  endRow?: number
  sortModel?: AdminMovieGridSort[]
  filterModel?: AdminMovieGridFilterModel
}

export interface AdminMovieGridFilterModel {
  runtime_minutes?: AdminMovieGridFilter
  release_date?: AdminMovieGridFilter
  genres?: AdminMovieGridFilter
}

const adminMovieSorts = [
  'title',
  'runtime_minutes',
  'release_date',
  'showtime_count',
  'updated_at',
  'id',
] as const
export const adminMovieSortLabels = {
  showtime_count: 'Séances à venir',
  title: 'Titre',
  runtime_minutes: 'Durée',
  release_date: 'Date de sortie',
  updated_at: 'Actualisé',
  id: 'ID',
} satisfies Record<AdminMovieSort, string>
const adminMovieDirections = ['asc', 'desc'] as const
const adminMovieOverrideStatuses = ['all', 'overridden', 'automatic'] as const
const maxRuntime = 2_147_483_647

export function emptyAdminMovieDraft(): AdminMovieDraft {
  return { operations: {} }
}

export function adminMovieDraftFingerprint(
  draft: AdminMovieDraft | undefined,
): string {
  if (!draft) return '[]'
  return JSON.stringify(
    adminMovieFields.flatMap((field) => {
      const operation = draft.operations[field]
      return operation
        ? [
            [
              field,
              operation.kind,
              operation.kind === 'override' ? operation.value : null,
            ],
          ]
        : []
    }),
  )
}

export function isAdminMovieDraftDirty(
  draft: AdminMovieDraft | undefined,
): boolean {
  return adminMovieDraftFingerprint(draft) !== '[]'
}

export function adminMovieFieldValue(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
  field: AdminMovieField,
): AdminMovieDraftValue {
  const operation = draft?.operations[field]
  if (operation?.kind === 'override') return cloneValue(operation.value)
  if (operation?.kind === 'restore') return cloneValue(item.automatic[field])
  return cloneValue(item.values[field])
}

export function isAdminMovieFieldOverridden(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
  field: AdminMovieField,
): boolean {
  const operation = draft?.operations[field]
  if (operation) return operation.kind === 'override'
  return item.overridden_fields.includes(field)
}

export type AdminMovieMark = 'modified' | 'manual' | 'auto'

export function adminMovieFieldMark(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
  field: AdminMovieField,
): AdminMovieMark {
  if (draft?.operations[field]) return 'modified'
  return item.overridden_fields.includes(field) ? 'manual' : 'auto'
}

export function adminMovieMark(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
): AdminMovieMark {
  if (isAdminMovieDraftDirty(draft)) return 'modified'
  return item.overridden_fields.length ? 'manual' : 'auto'
}

// The poster and runtime have their own columns, which show when they are empty.
const adminMovieMissingLabels = [
  { field: 'overview', short: 'Syn.' },
  { field: 'release_date', short: 'Date' },
  { field: 'genres', short: 'Gen.' },
  { field: 'trailer_vf_youtube_key', short: 'VF' },
  { field: 'trailer_vo_youtube_key', short: 'VO' },
] satisfies ReadonlyArray<{ field: AdminMovieField; short: string }>

/** Fields of the « Manque » column left empty once the changes are applied. */
export function adminMovieMissingFields(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
): Array<{ field: AdminMovieField; short: string }> {
  return adminMovieMissingLabels.filter(({ field }) =>
    isEmptyAdminMovieValue(field, adminMovieFieldValue(item, draft, field)),
  )
}

export function isEmptyAdminMovieValue(
  field: AdminMovieField,
  value: AdminMovieDraftValue,
): boolean {
  if (field === 'non_film') return false
  if (Array.isArray(value)) return value.length === 0
  return value === null || value === '' || value === 0
}

/** Effect of the class, only where it changes what visitors see. */
export function adminMovieNonFilmHint(value: AdminMovieDraftValue): string {
  if (!isStringValue(value)) return ''
  if (value.startsWith('hidden:'))
    return 'La page disparaît du site et n’est plus cherchée sur TMDB.'
  if (value.startsWith('activity:'))
    return 'La page reste sur les programmes des cinémas, sort des listes de films et n’est plus cherchée sur TMDB.'
  return ''
}

export function formatAdminMovieValue(
  field: AdminMovieField,
  value: AdminMovieDraftValue,
): string {
  if (field === 'non_film') return formatAdminMovieNonFilm(value)
  if (isEmptyAdminMovieValue(field, value)) return ''
  if (Array.isArray(value)) return value.join(', ')
  if (field === 'runtime_minutes' && isNumberValue(value))
    return formatRuntime(value)
  if (field === 'release_date' && isStringValue(value) && isCalendarDate(value))
    return value.split('-').reverse().join('/')
  return String(value)
}

/**
 * Stands for a date or a number the browser cannot read yet, such as a date
 * typed halfway. It reads as empty: without this, saving would erase the value.
 */
export const UNREADABLE_ADMIN_MOVIE_INPUT = ' '

/** Text of a value in its form field. */
export function adminMovieInputText(
  field: AdminMovieField,
  value: AdminMovieDraftValue,
): string {
  if (Array.isArray(value)) return value.join(', ')
  if (value === null || (field === 'runtime_minutes' && value === 0)) return ''
  return String(value)
}

/** Value typed in a form field; invalid text is kept for the validation. */
export function parseAdminMovieInput(
  field: AdminMovieField,
  text: string,
): AdminMovieDraftValue {
  if (field === 'genres')
    return text
      .split(/[,\n]/)
      .map((genre) => genre.trim())
      .filter(Boolean)
  if (field === 'runtime_minutes') {
    const minutes = text.trim()
    if (minutes === '') return 0
    return /^\d+$/.test(minutes) ? Number(minutes) : text
  }
  if (field === 'title') return text.trim()
  return text === '' ? null : text
}

/** Whether a form text already stands for this value, so it can stay as typed. */
export function adminMovieInputMatches(
  field: AdminMovieField,
  text: string,
  value: AdminMovieDraftValue,
): boolean {
  return valuesEqual(parseAdminMovieInput(field, text), value)
}

/** Fields whose saved value differs between two versions of a movie. */
export function changedAdminMovieFields(
  before: AdminMovieItem,
  after: AdminMovieItem,
): AdminMovieField[] {
  return adminMovieFields.filter(
    (field) => !valuesEqual(before.values[field], after.values[field]),
  )
}

/** Keeps what was typed and points it at the version just read again. */
export function rebaseAdminMovieDraft(
  item: AdminMovieItem,
  draft: AdminMovieDraft,
): AdminMovieDraft {
  let next: AdminMovieDraft = {
    operations: {},
    expected_updated_at: item.updated_at,
  }
  for (const field of adminMovieFields) {
    const operation = draft.operations[field]
    if (operation?.kind === 'override')
      next = stageAdminMovieOverride(item, next, field, operation.value)
    else if (operation) next = stageAdminMovieRestore(item, next, field)
  }
  return next
}

export interface AdminMovieSelectionSummary {
  showtimes: number
  /** Class shared by every movie; undefined when they differ. */
  nonFilm: string | null | undefined
  nonFilmModified: boolean
  /** Fields with a manual value in at least one movie. */
  restorable: AdminMovieField[]
  /** What will change, else the class, by movie ID. */
  changes: Map<string, string>
}

export function adminMovieSelectionSummary(
  items: readonly AdminMovieItem[],
  draftOf: (id: string) => AdminMovieDraft | undefined,
): AdminMovieSelectionSummary {
  const classes = new Set<string>()
  const changes = new Map<string, string>()
  for (const item of items) {
    const draft = draftOf(item.id)
    const next = adminMovieFieldValue(item, draft, 'non_film')
    classes.add(isStringValue(next) ? next : '')
    const label = formatAdminMovieNonFilm(next)
    const previous = formatAdminMovieNonFilm(item.values.non_film)
    const others = adminMovieFields
      .filter((field) => field !== 'non_film' && draft?.operations[field])
      .map((field) => adminMovieFieldLabels[field])
    changes.set(
      item.id,
      [label === previous ? label : `${previous} → ${label}`, ...others].join(
        ' · ',
      ),
    )
  }
  const [only] = classes
  return {
    showtimes: items.reduce((sum, item) => sum + item.showtime_count, 0),
    nonFilm: classes.size === 1 ? only || null : undefined,
    nonFilmModified: items.some(
      ({ id }) => draftOf(id)?.operations.non_film !== undefined,
    ),
    restorable: adminMovieFields.filter((field) =>
      items.some((item) =>
        isAdminMovieFieldOverridden(item, draftOf(item.id), field),
      ),
    ),
    changes,
  }
}

/** RFC 3339 dates with a variable number of decimals, compared exactly. */
export function isOlderAdminMovie(
  left: AdminMovieItem,
  right: AdminMovieItem,
): boolean {
  return sortableTimestamp(left) < sortableTimestamp(right)
}

function sortableTimestamp(item: AdminMovieItem): string {
  const [seconds = '', decimals = ''] = item.updated_at
    .replace(/Z$/, '')
    .split('.')
  return `${seconds}.${decimals.padEnd(9, '0')}`
}

export function stageAdminMovieOverride(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
  field: AdminMovieField,
  value: AdminMovieDraftValue,
): AdminMovieDraft {
  const next = cloneDraft(draft)
  next.expected_updated_at ??= item.updated_at
  const normalized = normalizeAdminMovieDraftValue(field, value)
  if (
    item.overridden_fields.includes(field) &&
    valuesEqual(normalized, item.values[field])
  ) {
    delete next.operations[field]
  } else {
    next.operations[field] = { kind: 'override', value: normalized }
  }
  return next
}

export function stageAdminMovieRestore(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
  field: AdminMovieField,
): AdminMovieDraft {
  const next = cloneDraft(draft)
  next.expected_updated_at ??= item.updated_at
  if (item.overridden_fields.includes(field))
    next.operations[field] = { kind: 'restore' }
  else delete next.operations[field]
  return next
}

export function validateAdminMovieDraft(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
): AdminMovieValidationErrors {
  const errors: AdminMovieValidationErrors = {}
  const value = (field: AdminMovieField) =>
    adminMovieFieldValue(item, draft, field)
  const title = value('title')
  if (!isStringValue(title) || title.trim() === '')
    errors.title = 'Indiquez un titre.'
  else if (runeLength(title.trim()) > 1024)
    errors.title = 'Le titre ne peut pas dépasser 1 024 caractères.'

  const runtime = value('runtime_minutes')
  if (
    !isNumberValue(runtime) ||
    !Number.isInteger(runtime) ||
    runtime < 0 ||
    runtime > maxRuntime
  )
    errors.runtime_minutes = 'Utilisez une durée entière positive ou nulle.'

  const releaseDate = value('release_date')
  if (
    releaseDate !== null &&
    (!isStringValue(releaseDate) || !isCalendarDate(releaseDate))
  )
    errors.release_date = 'Utilisez une date valide au format AAAA-MM-JJ.'

  const genres = value('genres')
  if (!Array.isArray(genres)) errors.genres = 'Les genres sont invalides.'
  else if (genres.length > 32) errors.genres = 'Limitez la liste à 32 genres.'
  else if (
    genres.some(
      (genre) => genre.trim() === '' || runeLength(genre.trim()) > 256,
    )
  )
    errors.genres = 'Chaque genre doit contenir de 1 à 256 caractères.'

  validateOptionalString(errors, 'overview', value('overview'), 10000)
  validateOptionalURL(errors, 'poster_url', value('poster_url'))
  validateOptionalURL(errors, 'backdrop_url', value('backdrop_url'))
  validateTrailerKey(
    errors,
    'trailer_vf_youtube_key',
    value('trailer_vf_youtube_key'),
  )
  validateTrailerKey(
    errors,
    'trailer_vo_youtube_key',
    value('trailer_vo_youtube_key'),
  )

  const nonFilm = value('non_film')
  if (nonFilm !== null && (!isStringValue(nonFilm) || !isNonFilmToken(nonFilm)))
    errors.non_film = 'Choisissez un type de séance.'

  const vf = value('trailer_vf_youtube_key')
  const vo = value('trailer_vo_youtube_key')
  if (isStringValue(vf) && vf !== '' && vf === vo) {
    errors.trailer_vo_youtube_key =
      'Les bandes-annonces VF et VO doivent être différentes.'
  }
  return errors
}

export function buildAdminMoviePatch(
  item: AdminMovieItem,
  draft: AdminMovieDraft | undefined,
): AdminMoviePatchRequest | null {
  if (
    !isAdminMovieDraftDirty(draft) ||
    Object.keys(validateAdminMovieDraft(item, draft)).length > 0
  )
    return null
  const overrides: Partial<AdminMovieMetadata> = {}
  const restore: AdminMovieField[] = []
  for (const field of adminMovieFields) {
    const operation = draft?.operations[field]
    if (!operation) continue
    if (operation.kind === 'restore') restore.push(field)
    else
      Object.assign(overrides, {
        [field]: normalizeAdminMovieDraftValue(field, operation.value),
      })
  }
  const request: AdminMoviePatchRequest = {
    expected_updated_at: draft?.expected_updated_at ?? item.updated_at,
  }
  if (Object.keys(overrides).length) request.overrides = overrides
  if (restore.length) request.restore = restore
  return request
}

export function parseAdminMovieRouteQuery(
  query: Readonly<AdminMovieRouteQueryInput>,
): AdminMovieRouteState {
  let runtimeMin = nonnegativeInteger(queryValue(query.runtime_min))
  let runtimeMax = nonnegativeInteger(queryValue(query.runtime_max))
  if (
    runtimeMin !== undefined &&
    runtimeMax !== undefined &&
    runtimeMin > runtimeMax
  )
    runtimeMax = undefined
  let releaseDateFrom = calendarDate(queryValue(query.release_date_from))
  let releaseDateTo = calendarDate(queryValue(query.release_date_to))
  if (releaseDateFrom && releaseDateTo && releaseDateFrom > releaseDateTo)
    releaseDateTo = undefined
  const overrideStatus =
    enumValue(queryValue(query.override_status), adminMovieOverrideStatuses) ??
    'all'
  const overrideField =
    overrideStatus === 'automatic'
      ? undefined
      : enumValue(queryValue(query.override_field), adminMovieFields)
  const nonFilm = enumValue(
    queryValue(query.non_film),
    adminMovieNonFilmFilters,
  )
  // Without a sort, busiest films first; an explicit sort defaults to ascending.
  const explicitSort = enumValue(queryValue(query.sort), adminMovieSorts)
  const sort = explicitSort ?? 'showtime_count'
  const direction = explicitSort
    ? (enumValue(queryValue(query.direction), adminMovieDirections) ?? 'asc')
    : 'desc'
  const page = positiveSafeInteger(queryValue(query.page)) ?? 1
  const q = boundedTrimmed(queryValue(query.q), 1024)
  const state: AdminMovieRouteState = {
    q,
    view: adminMovieView(queryValue(query.view)) ?? defaultAdminMovieView(q),
    genre: boundedTrimmed(queryValue(query.genre), 256),
    override_status: overrideStatus,
    sort,
    direction,
    page,
  }
  if (runtimeMin !== undefined) state.runtime_min = runtimeMin
  if (runtimeMax !== undefined) state.runtime_max = runtimeMax
  if (releaseDateFrom) state.release_date_from = releaseDateFrom
  if (releaseDateTo) state.release_date_to = releaseDateTo
  if (overrideField) state.override_field = overrideField
  if (nonFilm) state.non_film = nonFilm
  return state
}

export function adminMovieRouteQuery(
  state: AdminMovieRouteState,
): AdminMovieOwnedRouteQuery {
  return {
    q: state.q || undefined,
    runtime_min:
      state.runtime_min === undefined ? undefined : String(state.runtime_min),
    runtime_max:
      state.runtime_max === undefined ? undefined : String(state.runtime_max),
    release_date_from: state.release_date_from,
    release_date_to: state.release_date_to,
    genre: state.genre || undefined,
    override_status:
      state.override_status === 'all' ? undefined : state.override_status,
    override_field: state.override_field,
    non_film: state.non_film,
    view:
      state.view === defaultAdminMovieView(state.q) ? undefined : state.view,
    sort:
      state.sort === 'showtime_count' && state.direction === 'desc'
        ? undefined
        : state.sort,
    direction:
      state.sort === 'showtime_count' || state.direction === 'asc'
        ? undefined
        : state.direction,
    page: state.page === 1 ? undefined : String(state.page),
  }
}

export function adminMovieRouteStateFromGrid(
  state: AdminMovieRouteState,
  sortModel: readonly AdminMovieGridSort[],
  filterModel: Readonly<AdminMovieGridFilterModel>,
): AdminMovieRouteState {
  const sortEntry = sortModel.find((entry) => isAdminMovieSort(entry.colId))
  const runtime = filterModel.runtime_minutes
  const releaseDate = filterModel.release_date
  const genre = filterModel.genres
  const runtimeMin =
    runtime?.type === 'inRange' ? numberFilterValue(runtime.filter) : undefined
  const runtimeMax =
    runtime?.type === 'inRange'
      ? numberFilterValue(runtime.filterTo)
      : undefined
  const releaseDateFrom =
    releaseDate?.type === 'inRange'
      ? calendarDate(dateFilterValue(releaseDate.dateFrom))
      : undefined
  const releaseDateTo =
    releaseDate?.type === 'inRange'
      ? calendarDate(dateFilterValue(releaseDate.dateTo))
      : undefined
  return {
    ...state,
    runtime_min: runtimeMin,
    runtime_max: runtimeMax,
    release_date_from: releaseDateFrom,
    release_date_to: releaseDateTo,
    genre:
      genre?.type === 'contains'
        ? boundedTrimmed(String(genre.filter ?? ''), 256)
        : '',
    sort:
      sortEntry && isAdminMovieSort(sortEntry.colId)
        ? sortEntry.colId
        : 'showtime_count',
    direction: sortEntry?.sort ?? 'desc',
    page: 1,
  }
}

export function adminMovieGridFilterModel(
  state: AdminMovieRouteState,
): AdminMovieGridFilterModel {
  const model: AdminMovieGridFilterModel = {}
  if (state.runtime_min !== undefined || state.runtime_max !== undefined) {
    model.runtime_minutes = {
      type: 'inRange',
      filter: state.runtime_min ?? 0,
      filterTo: state.runtime_max ?? maxRuntime,
    }
  }
  if (state.release_date_from || state.release_date_to) {
    model.release_date = {
      type: 'inRange',
      dateFrom: state.release_date_from ?? '0001-01-01',
      dateTo: state.release_date_to ?? '9999-12-31',
    }
  }
  if (state.genre) model.genres = { type: 'contains', filter: state.genre }
  return model
}

export function adminMovieQueryFromGrid(
  state: AdminMovieRouteState,
  request: AdminMovieGridRequest,
): AdminMoviesQuery {
  const translated = adminMovieRouteStateFromGrid(
    state,
    request.sortModel ?? [],
    request.filterModel ?? {},
  )
  const start = Math.max(
    0,
    request.startRow ?? (state.page - 1) * ADMIN_MOVIE_PAGE_SIZE,
  )
  const end = Math.max(
    start + 1,
    request.endRow ?? start + ADMIN_MOVIE_PAGE_SIZE,
  )
  const query: AdminMoviesQuery = {
    limit: Math.min(100, end - start),
    offset: start,
    override_status: translated.override_status,
    sort: translated.sort,
    direction: translated.direction,
  }
  if (translated.q) query.search = translated.q
  if (translated.runtime_min !== undefined)
    query.runtime_min = translated.runtime_min
  if (translated.runtime_max !== undefined)
    query.runtime_max = translated.runtime_max
  if (translated.release_date_from)
    query.release_date_from = translated.release_date_from
  if (translated.release_date_to)
    query.release_date_to = translated.release_date_to
  if (translated.genre) query.genre = translated.genre
  if (translated.override_field)
    query.override_field = translated.override_field
  if (translated.view !== 'all') query.showtimes = 'upcoming'
  if (translated.view === 'no-poster') query.missing = 'poster_url'
  if (translated.view === 'incomplete') query.missing = 'any'
  // Talks, shows and activities have no TMDB metadata to complete.
  const nonFilm =
    translated.non_film ?? (query.missing === undefined ? undefined : 'film')
  if (nonFilm) query.non_film = nonFilm
  return query
}

/** A link with a search opens « Tous »: the film may have no screening left. */
function defaultAdminMovieView(q: string): AdminMovieView {
  return q ? 'all' : 'upcoming'
}

function adminMovieView(value: string | undefined): AdminMovieView | undefined {
  return adminMovieViews.find((view) => view.value === value)?.value
}

function cloneDraft(draft: AdminMovieDraft | undefined): AdminMovieDraft {
  const operations: AdminMovieDraft['operations'] = {}
  for (const field of adminMovieFields) {
    const operation = draft?.operations[field]
    if (operation?.kind === 'restore') operations[field] = { kind: 'restore' }
    else if (operation)
      operations[field] = {
        kind: 'override',
        value: cloneValue(operation.value),
      }
  }
  return { operations, expected_updated_at: draft?.expected_updated_at }
}

function cloneValue(value: AdminMovieDraftValue): AdminMovieDraftValue {
  return Array.isArray(value) ? [...value] : value
}

function normalizeAdminMovieDraftValue(
  field: AdminMovieField,
  value: AdminMovieDraftValue,
): AdminMovieDraftValue {
  if (field === 'title' && isStringValue(value)) return value.trim()
  if (field === 'genres' && Array.isArray(value))
    return value.map((genre) => genre.trim())
  return cloneValue(value)
}

function valuesEqual(
  left: AdminMovieDraftValue,
  right: AdminMovieDraftValue,
): boolean {
  return JSON.stringify(left) === JSON.stringify(right)
}

function validateOptionalString(
  errors: AdminMovieValidationErrors,
  field: AdminMovieField,
  value: AdminMovieDraftValue,
  maxLength: number,
) {
  if (
    value !== null &&
    (!isStringValue(value) || runeLength(value) > maxLength)
  )
    errors[field] =
      `Ce champ ne peut pas dépasser ${maxLength.toLocaleString('fr-FR')} caractères.`
}

function validateOptionalURL(
  errors: AdminMovieValidationErrors,
  field: 'poster_url' | 'backdrop_url',
  value: AdminMovieDraftValue,
) {
  if (value === null) return
  if (!isStringValue(value) || runeLength(value) > 4096 || /\s/u.test(value)) {
    errors[field] = 'Utilisez une URL HTTPS valide.'
    return
  }
  try {
    const parsed = new URL(value)
    if (
      parsed.protocol !== 'https:' ||
      !parsed.hostname ||
      parsed.username ||
      parsed.password
    )
      errors[field] = 'Utilisez une URL HTTPS valide.'
  } catch {
    errors[field] = 'Utilisez une URL HTTPS valide.'
  }
}

function validateTrailerKey(
  errors: AdminMovieValidationErrors,
  field: 'trailer_vf_youtube_key' | 'trailer_vo_youtube_key',
  value: AdminMovieDraftValue,
) {
  if (
    value !== null &&
    (!isStringValue(value) || !/^[A-Za-z0-9_-]{11}$/.test(value))
  )
    errors[field] = 'Utilisez une clé YouTube de 11 caractères.'
}

function queryValue(value: RouteInputValue): string | undefined {
  return isStringValue(value) ? value : undefined
}

function boundedTrimmed(value: string | undefined, maxLength: number): string {
  const trimmed = value?.trim() ?? ''
  return runeLength(trimmed) <= maxLength ? trimmed : ''
}

function nonnegativeInteger(value: string | undefined): number | undefined {
  if (!value || !/^\d+$/.test(value)) return undefined
  const parsed = Number(value)
  return Number.isInteger(parsed) && parsed >= 0 && parsed <= maxRuntime
    ? parsed
    : undefined
}

function positiveSafeInteger(value: string | undefined): number | undefined {
  if (!value || !/^\d+$/.test(value)) return undefined
  const parsed = Number(value)
  return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : undefined
}

function enumValue<const T extends string>(
  value: string | undefined,
  values: readonly T[],
): T | undefined {
  return values.find((candidate) => candidate === value)
}

function calendarDate(value: string | undefined): string | undefined {
  return value && isCalendarDate(value) ? value : undefined
}

function isCalendarDate(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false
  const [year = Number.NaN, month = Number.NaN, day = Number.NaN] = value
    .split('-')
    .map(Number)
  const parsed = new Date(Date.UTC(year, month - 1, day, 12))
  return (
    parsed.getUTCFullYear() === year &&
    parsed.getUTCMonth() === month - 1 &&
    parsed.getUTCDate() === day
  )
}

function numberFilterValue(
  value: string | number | null | undefined,
): number | undefined {
  const parsed = isNumberValue(value) ? value : Number(value)
  return Number.isInteger(parsed) && parsed >= 0 && parsed <= maxRuntime
    ? parsed
    : undefined
}

function dateFilterValue(value: string | null | undefined): string | undefined {
  return value?.slice(0, 10)
}

function runeLength(value: string): number {
  return [...value].length
}

function isStringValue(
  value: RouteInputValue | AdminMovieDraftValue,
): value is string {
  return Object.prototype.toString.call(value) === '[object String]'
}

function isNumberValue(
  value: string | number | string[] | null | undefined,
): value is number {
  return Object.prototype.toString.call(value) === '[object Number]'
}

function isAdminMovieSort(value: string): value is AdminMovieSort {
  return adminMovieSorts.some((candidate) => candidate === value)
}
