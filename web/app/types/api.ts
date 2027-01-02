import type { RatingWeightParams } from './ratings'

export type QueryLanguage = 'ALL' | 'ORIGINAL' | 'VOF' | 'VOSTFR' | 'VF'
export type ShowtimeLanguage = '' | 'VOSTFR' | 'VF' | 'VO' | 'VF_SME' | 'VFSTF'
export type ShowtimeFormat =
  | '2D'
  | '3D'
  | 'IMAX'
  | 'DOLBY'
  | 'SCREENX'
  | 'LASER_ULTRA'
  | '4DX'
  | 'ICE'
  | 'INFINITY_VISION'
export type QueryFormat = 'ALL' | ShowtimeFormat
export type Provider =
  | 'ugc'
  | 'kinepolis'
  | 'pathe'
  | 'cgr'
  | 'megarama'
  | 'cineville'
  | 'mk2'
  | 'cinewest'
  | 'grandecran'
  | 'noecinemas'
  | 'veo'
  | 'majestic'
  | 'cineode'
  | 'cinemovida'
  | 'ocine'
  | 'ticketingcine'
  | 'scare'
  | 'webedia'
  | 'cotecine'
  | 'cinedigital'
  | 'notrebilletterie'
  | 'cinemasites'
  | 'arinasoft'
/** Providers of independent cinemas, shown as one public chain. */
export type IndependentProvider =
  | 'ticketingcine'
  | 'scare'
  | 'webedia'
  | 'cotecine'
  | 'cinedigital'
  | 'notrebilletterie'
  | 'cinemasites'
  | 'arinasoft'
/** Brands of cinemas read through one of those platforms. */
export type CinemaBrand =
  | 'utopia'
  | 'confluences'
  | 'cineplanet'
  | 'cineparadis'
  | 'dulac'
  | 'grandclub'
/** Public chain: a provider, a brand, or the group of independent cinemas. */
export type CinemaChain =
  | Exclude<Provider, IndependentProvider>
  | CinemaBrand
  | 'independants'
export type MovieSort =
  | 'title_asc'
  | 'title_desc'
  | 'release_date_desc'
  | 'runtime_asc'
  | 'runtime_desc'
  | 'showtimes_desc'
  | 'rating'
export type MovieDurationFilter = 'short' | 'medium' | 'long'

export type Language = QueryLanguage

export interface StatisticsQuery {
  film?: string
  date?: string
  date_to?: string
  city?: string[]
  theater?: string[]
  chain?: Provider | CinemaChain
  language?: Exclude<ShowtimeLanguage, ''> | 'VOF' | 'unknown'
  format?: ShowtimeFormat | 'unknown'
  genre?: string
  pass?: string
}

export type HistoryStatisticsPeriod = 'next7' | 'next30' | 'week' | 'all'
export type HistoryStatisticsQuery = Omit<
  StatisticsQuery,
  'date' | 'date_to'
> & {
  period: HistoryStatisticsPeriod
}

export interface StatisticsDateRange {
  from: string
  through: string
}
export interface StatisticsBucket {
  value: string
  label: string
  count: number
}
export interface StatisticsMovieRank {
  slug: string
  title: string
  showtime_count: number
  theater_count: number
}
export interface StatisticsCityRank {
  slug: string
  name: string
  showtime_count: number
  movie_count: number
  theater_count: number
}
export interface StatisticsTheaterRank {
  id: string
  slug: string
  name: string
  city: string
  city_slug: string
  chain: Provider
  showtime_count: number
  movie_count: number
}
export interface StatisticsHeatmapCell {
  weekday: number
  hour: number
  showtime_count: number
}
export interface StatisticsOptions {
  cities: { slug: string; name: string }[]
  theaters: {
    id: string
    slug: string
    name: string
    city: string
    city_slug: string
    chain: Provider
    passes: string[]
  }[]
  chains: CinemaChain[]
  languages: string[]
  formats: string[]
  genres: { value: string; label: string }[]
  passes: string[]
}
export interface StatisticsResponse {
  generated_at: string
  timezone: 'Europe/Paris'
  range: StatisticsDateRange
  coverage: {
    snapshot_window: StatisticsDateRange
    intersection: StatisticsDateRange | null
    completeness: 'unknown'
    stale: boolean
  }
  options: StatisticsOptions
  totals: {
    showtimes: number
    movies: number
    theaters: number
    cities: number
  }
  top_movies: {
    by_showtimes: StatisticsMovieRank[]
    by_theaters: StatisticsMovieRank[]
  }
  heatmap: StatisticsHeatmapCell[]
  versions: StatisticsBucket[]
  formats: StatisticsBucket[]
  genres: StatisticsBucket[]
  runtimes: StatisticsBucket[]
  local: { cities: StatisticsCityRank[]; theaters: StatisticsTheaterRank[] }
  concentration: {
    top_movie_count: number
    top_showtime_count: number
    other_showtime_count: number
  }
}

export type HistoryOptionKind = 'city' | 'theater' | 'genre' | 'pass'
export interface HistoryOptionsQuery {
  kind: HistoryOptionKind
  q?: string
  selected?: string[]
}
export interface HistoryOptionsResponse {
  items: { value: string; label: string }[]
  selected: { value: string; label: string }[]
  has_more: boolean
}
export interface HistoryProviderCoverage {
  provider: Provider
  collection_started_at: string
  last_publication_at: string
  source_generated_at: string
}
export interface StatisticsDailyShowtimes {
  date: string
  showtime_count: number
}
export interface HistoryChainRank {
  chain: CinemaChain
  showtime_count: number
  movie_count: number
  theater_count: number
}
export interface HistoryStatisticsResponse
  extends Omit<StatisticsResponse, 'range' | 'coverage'> {
  statistics_revision?: number
  statistics_updated_at?: string | null
  mode: 'history'
  daily_showtimes: StatisticsDailyShowtimes[]
  chains: HistoryChainRank[]
  range: StatisticsDateRange | null
  coverage: {
    collection_started_at: string | null
    last_publication_at: string | null
    recorded_window: StatisticsDateRange | null
    completeness: 'unknown'
    bootstrap: 'none'
    providers: HistoryProviderCoverage[]
  }
  limits: {
    options: {
      cities: boolean
      theaters: boolean
      genres: boolean
      passes: boolean
    }
    genres: boolean
    local: { cities: boolean; theaters: boolean }
  }
}

export interface Movie {
  slug: string
  title: string
  original_title?: string | null
  original_language: string | null
  runtime_minutes: number
  tmdb_id?: number | null
  updated_at: string
  /** Activity, talk or on-site show rather than a screening; null or omitted for a film. */
  non_film?: NonFilm | null
  /** Screening without an ordinary film's identity; null or omitted for a film. */
  special_screening?: SpecialScreening | null
}

/** Travel film commented on stage, or film revealed at the screening. */
export type SpecialScreening = 'film_lecture' | 'surprise'

/** What sets a public page apart from an ordinary film. */
export type SessionType = Pick<Movie, 'non_film' | 'special_screening'>

export type NonFilmCategory = 'activity' | 'talk' | 'stage'

/** Session types an account can remove from cinema programmes. */
export type HideableSessionType = NonFilmCategory | SpecialScreening

export type NonFilmKind =
  | 'game'
  | 'workshop'
  | 'animation'
  | 'exhibition'
  | 'visit'
  | 'meeting'
  | 'lecture'
  | 'encounter'
  | 'show'
  | 'comedy'
  | 'hypnosis'

/** Public activity, talk or on-site show of a cinema, not a screening. */
export interface NonFilm {
  category: NonFilmCategory
  kind: NonFilmKind
}

export interface ResolvedTrailer {
  type: 'youtube' | 'mp4'
  url: string
  source: 'tmdb' | 'admin' | 'cgr' | 'cineville' | 'ugc'
  language: string | null
}

export interface CatalogMovie extends Movie {
  trailer?: ResolvedTrailer | null
  remaining_showtime_count?: number
  next_7_days_showtime_count?: number
  week_showtime_count?: number
  poster_url: string | null
  tmdb_id: number | null
  imdb_id: string | null
  metacritic_id: string | null
  /** ID of the SensCritique film page, or null when unknown. */
  senscritique_id: number | null
  trailer_vf_youtube_key?: string | null
  trailer_vo_youtube_key?: string | null
  overview: string | null
  release_date: string | null
  french_release_date: string | null
  genres: string[]
  /** TMDB directors; omitted when unknown or without a confirmed TMDB film. */
  directors?: MovieDirector[]
  live_show?: LiveShow | null
  showtime_count?: number
}

export interface MovieDirector {
  id: number
  name: string
}

export type LiveShowKind = 'opera' | 'ballet' | 'theatre' | 'concert' | 'show'

export type LiveShowInstitution =
  | 'comedie-francaise'
  | 'opera-de-paris'
  | 'royal-ballet-opera'
  | 'metropolitan-opera'
  | 'bolshoi'
  | 'glyndebourne'
  | 'national-theatre'

/** Broadcast of a stage performance; null for a film. */
export interface LiveShow {
  kind: LiveShowKind
  institution: LiveShowInstitution | null
}

export interface CatalogDirector extends MovieDirector {
  movie_count: number
}

/** What a cinema adds to one session of a film. */
export type SpecialLabel =
  | 'film_team'
  | 'debate'
  | 'cine_club'
  | 'relaxed'
  | 'cine_concert'

/** The programme a chain files a film or a session under. */
export type HouseSelection =
  | 'ugc_culte'
  | 'ugc_family'
  | 'ugc_decouvre'
  | 'ugc_frissonne'
  | 'ugc_docs'
  | 'kinepolis_kultissime'
  | 'kinepolis_classiques'
  | 'kinepolis_tout_petits'
  | 'kinepolis_matinee_magique'
  | 'kinepolis_cine_dailleurs'
  | 'pathe_autre_regard'
  | 'mk2_jeunesse'
  | 'mk2_revelation'
  | 'cineville_cultissime'
  | 'cineville_cultanim'
  | 'cineville_japanimation'
  | 'cineville_je_decouvre_le_cinema'
  | 'cineville_bambino'
  | 'cineville_vendredi_frissons'
  | 'telerama'
  | 'pathe_mini_seance'
  | 'pathe_cine_hits'
  | 'hanabi'
  | 'cine_culte'
  | 'young_audience'

/** `premium_room` describes the room of the session, not the session. */
export type SessionLabel = SpecialLabel | HouseSelection | 'premium_room'

/** Values of `special` on the slot search. */
export type SpecialFilter =
  | 'any'
  | 'advance_screening'
  | SpecialLabel
  | SpecialScreening
  | 'classics'
  | 'young_audience'

export interface Showtime {
  provider: Provider
  id: string
  movie: Movie
  start_time: string
  end_time: string
  estimated_end_time: string | null
  estimated_end_ads_minutes: number | null
  language: ShowtimeLanguage
  format: ShowtimeFormat
  room: string
  booking_url: string | null
  /** Film page on the screening cinema's own website, when known. */
  movie_url: string | null
  /** The film is not released in France yet that day; absent otherwise. */
  advance_screening?: boolean
  /** The film came out over ten years before, or its cinema files it as a
   * classic; left out otherwise. */
  classic?: boolean
  /** What the cinema adds to this session, then its house selection; left out
   * of an ordinary one. */
  labels?: SessionLabel[]
}

export interface TimelineShowtime extends Showtime {
  start_offset_minutes: number
  duration_minutes: number
  poster_url: string | null
  backdrop_url: string | null
}

export interface TimelineTheater {
  provider: Provider
  id: string
  slug: string
  name: string
  city: string
  city_slug: string
  accepted_passes: string[]
  showtimes: TimelineShowtime[]
}

export interface TimelineResponse {
  date: string
  timezone: 'Europe/Paris'
  window_start_time: string
  window_end_time: string
  theaters: TimelineTheater[]
}

export interface SlotTheater {
  provider: Provider
  id: string
  slug: string
  name: string
  city: string
  city_slug: string
}

export interface SlotResult {
  showtime: Showtime
  theater: SlotTheater
  poster_url: string | null
  backdrop_url: string | null
  effective_start_time: string
  effective_end_time: string
  buffer_ads_minutes: number
  slack_before_minutes: number
  slack_after_minutes: number
}

export interface ApiErrorResponse {
  error: {
    code: string
    message: string
  }
}

export interface ContactMessageRequest {
  email: string
  message: string
  /** Hidden from people; a value marks the sender as a bot. */
  website: string
}

export interface ShortLinkResponse {
  code: string
  target: string
}

export interface AdminSessionResponse {
  authenticated: boolean
}

export type AdminAccountState =
  | 'complete'
  | 'pending_email'
  | 'pending_username'
  | 'expired'

export interface AdminAccountItem {
  email: string
  username: string | null
  state: AdminAccountState
  created_at: string
  email_verified_at: string | null
  has_password: boolean
  google_linked: boolean
}

export interface AdminAccountsQuery {
  limit: number
  offset: number
}

export interface AdminAccountsResponse {
  items: AdminAccountItem[]
  total: number
  limit: number
  offset: number
}

export const adminMovieFields = [
  'title',
  'runtime_minutes',
  'release_date',
  'genres',
  'overview',
  'poster_url',
  'backdrop_url',
  'trailer_vf_youtube_key',
  'trailer_vo_youtube_key',
  'non_film',
] as const

export type AdminMovieField = (typeof adminMovieFields)[number]
export type AdminMovieOverrideStatus = 'all' | 'overridden' | 'automatic'
export type AdminMovieSort =
  | 'title'
  | 'runtime_minutes'
  | 'release_date'
  | 'showtime_count'
  | 'updated_at'
  | 'id'
export type AdminMovieSortDirection = 'asc' | 'desc'

export interface AdminMovieMetadata {
  title: string
  runtime_minutes: number
  release_date: string | null
  genres: string[]
  overview: string | null
  poster_url: string | null
  backdrop_url: string | null
  trailer_vf_youtube_key: string | null
  trailer_vo_youtube_key: string | null
  /** Session class token (activity:game, hidden:rental…); null for a film. */
  non_film: string | null
}

export interface AdminMovieItem {
  id: string
  updated_at: string
  showtime_count: number
  /** Confirmed identity, and the local group standing for one. */
  tmdb_id?: number | null
  local_movie_id?: string | null
  automatic: AdminMovieMetadata
  values: AdminMovieMetadata
  overridden_fields: AdminMovieField[]
}

export interface AdminMoviesResponse {
  items: AdminMovieItem[]
  total: number
  limit: number
  offset: number
  /** Only when the query asks for totals. */
  totals?: AdminMovieTotals
}

/** Whole catalog, whatever the filters; the last two count upcoming films. */
export interface AdminMovieTotals {
  all: number
  upcoming: number
  missing_poster: number
  incomplete: number
}

export interface AdminMoviePoster {
  url: string
  width: number
  height: number
  language: string | null
}

export interface AdminMoviePostersResponse {
  posters: AdminMoviePoster[]
}

export interface AdminMoviesQuery {
  limit: number
  offset: number
  search?: string
  runtime_min?: number
  runtime_max?: number
  release_date_from?: string
  release_date_to?: string
  genre?: string
  override_status: AdminMovieOverrideStatus
  override_field?: AdminMovieField
  non_film?: AdminMovieNonFilmFilter
  showtimes?: 'upcoming'
  missing?: 'any' | 'poster_url'
  totals?: true
  sort: AdminMovieSort
  direction: AdminMovieSortDirection
}

/** Effective session class filter of the admin movie list. */
export type AdminMovieNonFilmFilter =
  | 'film'
  | 'hidden'
  | 'screening'
  | NonFilmCategory

export type AdminMovieOverrideValues = Partial<AdminMovieMetadata>

export interface AdminMoviePatchRequest {
  expected_updated_at: string
  overrides?: AdminMovieOverrideValues
  restore?: AdminMovieField[]
}

/** Framing point of a photo, in percent of its width and height. */
export interface ImageFocus {
  x: number
  y: number
}

export interface AdminTheaterImage {
  url: string
  width: number
  height: number
  size_bytes: number
  focus?: ImageFocus
}

export interface AdminTheaterImageResult {
  image_revision: number
  image: AdminTheaterImage | null
}

export interface AdminTheater extends AdminTheaterImageResult {
  provider: Provider
  provider_theater_id: string
  theater_id: string
  slug: string
  name: string
  address: string
  postal_code: string
  city: string
  upcoming_showtimes: number
}

export interface AdminTheatersResponse {
  items: AdminTheater[]
  limit: number
  offset: number
  total: number
  imports_enabled: boolean
}

export interface AdminRemoveTheaterImageRequest {
  expected_revision: number
}

export interface AdminImportTheaterImageRequest
  extends AdminRemoveTheaterImageRequest {
  url: string
}

export interface AdminTheaterImageFocusRequest
  extends AdminRemoveTheaterImageRequest {
  focus: ImageFocus | null
}

export type AdminTheaterLocationStatus =
  | 'none'
  | 'matched'
  | 'ambiguous'
  | 'not_found'
  | 'manual'

export interface AdminTheaterLocationSuggestion {
  label: string
  score: number
  latitude: number | null
  longitude: number | null
  postal_code: string | null
  city: string | null
  type: string | null
  same_city?: boolean
}

export type AdminTheaterPositionOrigin = 'ign' | 'point'

/** Why a cinema has no public position. */
export type AdminTheaterPositionIssue =
  | 'new'
  | 'address_changed'
  | 'ambiguous'
  | 'not_found'

/** Why a public position deserves a second look. */
export type AdminTheaterPositionCheckReason =
  | 'address_changed'
  | 'near_theater'
  | 'other_street'
  | 'low_score'

export interface AdminTheaterPositionCheck {
  reason: AdminTheaterPositionCheckReason
  distance_meters?: number
  near_theater_id?: string
  near_name?: string
}

export interface AdminTheaterPosition {
  provider: Provider
  provider_theater_id: string
  theater_id: string
  slug: string
  name: string
  address: string
  postal_code: string
  city: string
  status: AdminTheaterLocationStatus
  /** Null when nothing is stored yet. */
  updated_at: string | null
  suggestion: AdminTheaterLocationSuggestion | null
  can_accept_suggestion: boolean
  upcoming_showtimes: number
  published: boolean
  latitude?: number
  longitude?: number
  label?: string
  score?: number
  origin?: AdminTheaterPositionOrigin
  verified_at?: string
  issue?: AdminTheaterPositionIssue
  check?: AdminTheaterPositionCheck
}

export interface AdminTheaterPositionsResponse {
  items: AdminTheaterPosition[]
  limit: number
  offset: number
}

export interface AdminTheaterLocationCandidate {
  label: string
  score: number
  latitude: number
  longitude: number
  postal_code: string
  city: string
  type: string
  same_city: boolean
}

export interface AdminTheaterLocationCandidatesResponse {
  candidates: AdminTheaterLocationCandidate[]
}

export interface AdminAcceptTheaterLocationSuggestionRequest {
  expected_updated_at: string
}

export interface AdminSetManualTheaterLocationRequest {
  expected_updated_at: string | null
  latitude: number
  longitude: number
  origin?: AdminTheaterPositionOrigin
}

export interface AdminTheaterLocationResolutionResponse {
  status: 'manual'
  updated_at: string
}

export interface AdminVerifyTheaterLocationRequest {
  expected_updated_at: string
}

export interface AdminVerifyTheaterLocationResponse {
  verified_at: string
  updated_at: string
}

export type AdminTheaterGeocodingState = 'running' | 'succeeded' | 'failed'
export type AdminTheaterGeocodingFailureCode =
  | 'run_failed'
  | 'canceled'
  | 'internal_failure'

export interface AdminTheaterGeocodingSummary {
  selected: number
  skipped: number
  matched: number
  ambiguous: number
  not_found: number
  failed: number
  written: number
}

export interface AdminTheaterGeocodingJob {
  id: string
  state: AdminTheaterGeocodingState
  started_at: string
  finished_at: string | null
  summary: AdminTheaterGeocodingSummary | null
  error_code: AdminTheaterGeocodingFailureCode | null
}

export interface AdminTheaterGeocodingResponse {
  job: AdminTheaterGeocodingJob | null
}

export interface AdminTMDBCandidate {
  id: number
  title: string
  original_title?: string
  runtime_minutes?: number
  score?: number
  poster_url?: string
  detail_url: string
}

export type AdminPendingMatchStatus =
  | 'review_required'
  | 'unmatched'
  | 'rejected'
  | 'matched'
export type AdminPendingMatchesFilter =
  | 'unresolved'
  | 'rejected'
  | 'matched'
  | 'non_film'

export interface AdminPendingMatch {
  source_provider: Provider
  source_movie_id: string
  source_title: string
  source_runtime_minutes: number
  source_poster_url?: string
  source_detail_url: string
  status: AdminPendingMatchStatus
  candidates: AdminTMDBCandidate[]
  /** Null for a film no TMDB matching run ever evaluated. */
  evaluated_at: string | null
  updated_at?: string
  current_match?: AdminTMDBCandidate
  /** What the cinema publishes beyond the title. */
  source_overview?: string
  source_release_date?: string
  source_genres?: string[]
  /** Public page of the source movie, and the version its update expects. */
  movie_id?: string
  movie_updated_at?: string
  /** Upcoming screenings of this source only. */
  showtime_count: number
  next_showtime: AdminPendingShowtime | null
}

export interface AdminPendingShowtime {
  start_time: string
  language: string
  theater_name: string
  city: string
}

export interface AdminPendingMatchesResponse {
  items: AdminPendingMatch[]
  total: number
  limit: number
  offset: number
}

export interface AdminPendingMatchesQuery {
  status: AdminPendingMatchesFilter
  limit: number
  offset: number
  search?: string
}

export interface AdminTMDBSearchItem {
  id: number
  title: string
  original_title?: string
  release_date?: string
  poster_url?: string
  detail_url: string
}

export interface AdminTMDBSearchResponse {
  items: AdminTMDBSearchItem[]
}

export interface AdminTMDBMovie extends AdminTMDBSearchItem {
  original_language?: string
  runtime_minutes?: number
  overview?: string
  genres: string[]
  directors: string[]
}

export interface AdminMatchDecisionResponse {
  status: 'matched' | 'rejected'
}

export interface AdminCorrectMatchRequest {
  tmdb_id: number
  expected_updated_at: string
}

export interface AdminUnmatchMatchRequest {
  expected_updated_at: string
}

export interface AdminTMDBRerunSummary {
  processed: number
  reused: number
  matched: number
  review_required: number
  unmatched: number
  failed: number
}

export interface AdminTMDBMetadataRefreshSummary {
  processed: number
  updated: number
  unchanged: number
  failed: number
}

export interface AdminTMDBMetadataRefreshRunningJob {
  state: 'running'
  started_at: string
  finished_at: null
  summary: null
}

export interface AdminTMDBMetadataRefreshSucceededJob {
  state: 'succeeded'
  started_at: string
  finished_at: string
  summary: AdminTMDBMetadataRefreshSummary
}

export interface AdminTMDBMetadataRefreshFailedJob {
  state: 'failed'
  started_at: string
  finished_at: string
  summary: null
  error_code: 'refresh_failed'
}

export type AdminTMDBMetadataRefreshJob =
  | AdminTMDBMetadataRefreshRunningJob
  | AdminTMDBMetadataRefreshSucceededJob
  | AdminTMDBMetadataRefreshFailedJob

export interface AdminTMDBMetadataRefreshResponse {
  job: AdminTMDBMetadataRefreshJob | null
}

export interface AdminTMDBRerunRunningJob {
  state: 'running'
  started_at: string
  finished_at: null
  summary: null
}

export interface AdminTMDBRerunSucceededJob {
  state: 'succeeded'
  started_at: string
  finished_at: string
  summary: AdminTMDBRerunSummary
}

export interface AdminTMDBRerunFailedJob {
  state: 'failed'
  started_at: string
  finished_at: string
  summary: null
  error_code: 'rerun_failed'
}

export type AdminTMDBRerunJob =
  | AdminTMDBRerunRunningJob
  | AdminTMDBRerunSucceededJob
  | AdminTMDBRerunFailedJob

export interface AdminTMDBRerunResponse {
  job: AdminTMDBRerunJob | null
}

export type UpcomingReviewReason =
  | 'limited_only'
  | 'non_theatrical_before_or_same_day'
  | 'broadcaster_theatrical_note'
  | 'single_screening_note'
export type UpcomingReviewDecision = 'unreviewed' | 'approved' | 'excluded'
export type UpcomingReviewFilter =
  | 'needs_review'
  | 'pending_assessment'
  | 'approved'
  | 'excluded'
  | 'all'
export type UpcomingReviewGroup =
  | 'upcoming'
  | 'screened'
  | 'unscreened'
  | 'undated'

export interface FrenchReleaseRow {
  type: 1 | 2 | 3 | 4 | 5 | 6
  date: string
  note: string
}

export interface AdminUpcomingMovie {
  tmdb_id: number
  public_movie_id: string
  slug: string
  title: string
  poster_url: string | null
  french_release_date: string | null
  active: boolean
  in_window: boolean
  publicly_visible: boolean
  assessment_status: 'pending' | 'assessed'
  assessed_at: string | null
  french_releases: FrenchReleaseRow[]
  reason_codes: UpcomingReviewReason[]
  decision: UpcomingReviewDecision
  revision: number
  group: UpcomingReviewGroup
  /** Zero when unknown. */
  runtime_minutes: number
  genres: string[]
  directors: string[]
  original_language: string | null
  overview: string | null
  /** Every retained screening, past ones included. */
  screenings: {
    total: number
    theaters: number
    upcoming: number
    upcoming_advance: number
    first_date: string | null
    last_date: string | null
  }
}

export interface AdminUpcomingMoviesQuery {
  filter?: UpcomingReviewFilter
  search?: string
  group?: UpcomingReviewGroup
  short?: boolean
  reason?: UpcomingReviewReason
  sort?: 'signal' | 'group'
  summary?: boolean
  limit?: number
  offset?: number
}

/** Films of each choice; every count honours the other criteria. */
export interface AdminUpcomingMoviesSummary {
  last_sync_at: string | null
  filters: Record<UpcomingReviewFilter, number>
  groups: Record<UpcomingReviewGroup, number>
  short: number
  reasons: Record<UpcomingReviewReason, number>
}

export interface AdminUpcomingMoviesResponse {
  items: AdminUpcomingMovie[]
  total: number
  limit: number
  offset: number
  summary?: AdminUpcomingMoviesSummary
}

export interface AdminSetUpcomingDecisionRequest {
  decision: UpcomingReviewDecision
  expected_revision: number
}

export interface AdminUpcomingSyncResponse {
  job: {
    state: 'running' | 'succeeded' | 'failed'
    started_at: string
    finished_at: string | null
    error_code?: 'sync_failed'
  } | null
}

export interface AdminLocalMovieSource {
  source_provider: Provider
  source_movie_id: string
}

export interface AdminLocalMovieMember extends AdminLocalMovieSource {
  available: boolean
  source_title: string | null
  source_runtime_minutes: number | null
  source_poster_url: string | null
}

export interface AdminLocalMovieGroup {
  local_movie_id: string
  primary: AdminLocalMovieSource
  metadata_source: AdminLocalMovieSource | null
  members: AdminLocalMovieMember[]
}

export interface AdminLocalMovieGroupsResponse {
  items: AdminLocalMovieGroup[]
  limit: number
  offset: number
}

export interface AdminCreateLocalMovieGroupRequest {
  members: AdminLocalMovieSource[]
  primary: AdminLocalMovieSource
}

export interface AdminAddLocalMovieMembersRequest {
  members: AdminLocalMovieSource[]
}

export interface AdminAddLocalMovieMembersResponse {
  status: 'members_added'
  local_movie_id: string
}

export interface AdminMergeLocalMovieGroupsRequest {
  local_movie_ids: string[]
}

export interface AdminMergeLocalMovieGroupsResponse {
  status: 'groups_merged'
  local_movie_id: string
}

export interface AdminUnmergeLocalMovieResponse {
  status: 'unmerged'
  local_movie_id: string
}

export type AdminSyncTarget = 'all' | Provider
export type AdminSyncState = 'running' | 'succeeded' | 'failed'
export type AdminSyncTrigger = 'manual' | 'scheduled'
export type AdminSyncProviderState =
  | 'not_requested'
  | 'pending'
  | 'running'
  | 'succeeded'
  | 'failed'
  | 'skipped'
export type AdminSyncFailureCode =
  | 'none'
  | 'client_creation_failed'
  | 'provider_sync_failed'
  | 'dataset_rejected'
  | 'replacement_failed'
  | 'canceled'
  | 'internal_failure'
export type AdminSyncEnrichmentState = 'skipped' | 'complete' | 'degraded'
export type AdminSyncScheduleKind = 'daily' | 'weekly' | 'cron'
export type AdminSyncWeekday =
  | 'mon'
  | 'tue'
  | 'wed'
  | 'thu'
  | 'fri'
  | 'sat'
  | 'sun'
export type AdminSyncScheduleTarget =
  | Provider
  | 'tmdb_metadata_refresh'
  | 'tmdb_upcoming_movies'

export interface AdminSyncOccurrence {
  schedule_id: string
  schedule_revision: number
  scheduled_for: string
  attempt: number
}

export interface AdminDailySyncSchedule {
  kind: 'daily'
  time: string
}

export interface AdminWeeklySyncSchedule {
  kind: 'weekly'
  time: string
  weekdays: AdminSyncWeekday[]
}

export interface AdminCronSyncSchedule {
  kind: 'cron'
  expression: string
}

export type AdminSyncSchedule =
  | AdminDailySyncSchedule
  | AdminWeeklySyncSchedule
  | AdminCronSyncSchedule

export interface AdminSyncScheduleItem {
  id: string
  target: AdminSyncScheduleTarget
  revision: number
  enabled: boolean
  schedule: AdminSyncSchedule
  next_runs: string[]
  updated_at: string
  /** Listed for providers only: absent for the TMDB tasks and after a save. */
  history?: AdminSyncScheduleHistory
}

export interface AdminSyncScheduleHistory {
  median_duration_seconds: number | null
  max_duration_seconds: number | null
  /** Newest first, at most 14. */
  recent_runs: AdminSyncScheduleRun[]
}

export interface AdminSyncScheduleRun {
  scheduled_for: string
  wait_seconds: number | null
  attempts: AdminSyncScheduleAttempt[]
}

export interface AdminSyncScheduleAttempt {
  attempt: number
  state: AdminSyncProviderState
  started_at: string
  finished_at: string | null
  error_code?: AdminSyncFailureCode
  error_detail?: string
}

export interface AdminSyncSchedulesResponse {
  timezone: 'Europe/Paris'
  available_targets: AdminSyncScheduleTarget[]
  schedules: AdminSyncScheduleItem[]
}

export interface AdminSaveSyncScheduleRequest {
  enabled: boolean
  schedule: AdminSyncSchedule
}

export interface AdminSyncMetrics {
  version: number
  cinemas: number
  movies: number
  new_movies: number
  dates?: number
  requests?: number
  showtimes: number
  new_showtimes: number
  skipped?: number
  generated_at: string
}

export interface AdminSyncEnrichmentCounts {
  reused: number
  matched: number
  review_required: number
  unmatched: number
  failed: number
}

export interface AdminSyncEnrichmentOutcome {
  status: AdminSyncEnrichmentState
  counts?: AdminSyncEnrichmentCounts
}

export interface AdminSyncProviderOutcome {
  sync: AdminSyncMetrics
  enrichment: AdminSyncEnrichmentOutcome
}

export interface AdminSyncProviderStatus {
  state: AdminSyncProviderState
  error_code?: AdminSyncFailureCode
  log?: string[]
  outcome?: AdminSyncProviderOutcome
  /** Absent from the runs stored before they existed. */
  started_at?: string
  finished_at?: string
}

export interface AdminSyncJob {
  id: string
  target: AdminSyncTarget
  state: AdminSyncState
  trigger: AdminSyncTrigger
  occurrence?: AdminSyncOccurrence
  started_at: string
  finished_at: string | null
  from: string
  through: string
  providers: Record<Provider, AdminSyncProviderStatus>
}

/** A launch waiting for the running sync to end, in execution order. */
export interface AdminSyncQueueEntry {
  target: AdminSyncTarget | AdminSyncScheduleTarget
  trigger: AdminSyncTrigger
  scheduled_for?: string
  enqueued_at: string
}

export interface AdminSyncResponse {
  job: AdminSyncJob | null
  runs: AdminSyncJob[]
  queue: AdminSyncQueueEntry[]
}

export interface AdminSyncRetry {
  target: AdminSyncScheduleTarget
  attempt: number
  at: string
}

export interface AdminSyncCurrentResponse {
  job: AdminSyncJob | null
  queue: AdminSyncQueueEntry[]
  retries: AdminSyncRetry[]
  latest_run_id: string | null
}

/** The part of one run that concerns one source. */
export interface AdminSyncSourceRun {
  id: string
  /** The source, or `all` for its part of a run of every source. */
  target: AdminSyncTarget
  trigger: AdminSyncTrigger
  occurrence?: AdminSyncOccurrence
  state: 'succeeded' | 'failed' | 'skipped'
  started_at: string
  finished_at: string | null
  error_code?: AdminSyncFailureCode
  error_detail?: string
  outcome?: AdminSyncProviderOutcome
  log?: string[]
  reference_id?: string
}

export type AdminSyncAttention = 'cinemas' | 'showtimes' | 'enrichment'

export interface AdminSyncPoint {
  at: string
  /** Null for a failed run. */
  showtimes: number | null
}

export interface AdminSyncMissingCinema {
  name: string
  city: string
  last_seen_at: string
}

export interface AdminSyncSourceOverview {
  target: Provider
  last_run: AdminSyncSourceRun | null
  failures: number
  last_success: AdminSyncSourceRun | null
  reference: AdminSyncSourceRun | null
  attention: AdminSyncAttention[]
  missing_cinemas: AdminSyncMissingCinema[]
  median_duration_seconds: number | null
  points: AdminSyncPoint[]
}

export interface AdminSyncOverviewResponse {
  sources: AdminSyncSourceOverview[]
}

export interface AdminSyncSourceRunsResponse {
  runs: AdminSyncSourceRun[]
}

export interface TimelineQuery {
  date: string
  theaters?: string
  language?: QueryLanguage
}

export interface SlotQuery {
  city?: string
  theaters?: string
  date: string
  start_after: string
  finish_before: string
  buffer_ads?: number
  include_ads?: boolean
  language?: QueryLanguage
  format?: QueryFormat
  special?: SpecialFilter
}

/** The premium rooms on the programme of a cinema that has some. */
export interface PremiumRooms {
  rooms: number
  /** Most of its rooms are premium. */
  whole_cinema: boolean
}

export interface Theater {
  provider: Provider
  id: string
  slug: string
  name: string
  address: string
  city: string
  city_slug: string
  postal_code: string
  available_dates: string[]
  available_formats?: ShowtimeFormat[]
  technologies?: ShowtimeFormat[]
  premium?: PremiumRooms
  accepted_passes: string[]
  latitude?: number | null
  longitude?: number | null
  image?: PublicTheaterImage | null
}

export interface City {
  name: string
  slug: string
}

export interface CityTheater {
  provider: Provider
  id: string
  slug: string
  name: string
}

export interface CityInventoryItem extends City {
  theaters: CityTheater[]
}

export interface CitiesResponse {
  generated_at: string
  items: CityInventoryItem[]
}

export type CityProgrammeSelection = 'all' | 'new' | 'classics'
export type CityProgrammeSort =
  | 'showtimes'
  | 'next'
  | 'title'
  | 'cycles'
  | 'rating'

export interface CityProgrammeQuery extends RatedListQuery {
  date?: string
  days?: number
  selection?: CityProgrammeSelection
  theaters?: string
  language?: QueryLanguage
  start_after?: string
  start_before?: string
  /** Hidden session types, comma separated. */
  exclude_types?: string
  sort?: CityProgrammeSort
  limit?: number
  /** One film, with all its sessions. */
  movie?: string
}

/** A session without what its film and its cinema already say. */
export type CityProgrammeShowtime = Pick<
  Showtime,
  | 'provider'
  | 'id'
  | 'start_time'
  | 'end_time'
  | 'estimated_end_time'
  | 'estimated_end_ads_minutes'
  | 'language'
  | 'format'
  | 'room'
  | 'booking_url'
  | 'advance_screening'
  | 'labels'
> & { date: string }

export interface CityProgrammeTheater {
  provider: Provider
  id: string
  slug: string
  name: string
  address: string
  postal_code: string
  city: string
  /** Sessions of the period, whatever the chosen cinemas. */
  showtime_count: number
}

export interface CityProgrammeMovieTheater {
  id: string
  showtime_count: number
  movie_url: string | null
  showtimes: CityProgrammeShowtime[]
}

export interface CityProgrammeMovie {
  movie: Movie
  poster_url: string | null
  backdrop_url: string | null
  release_date: string | null
  french_release_date?: string | null
  directors: MovieDirector[]
  /** Every session is held before the French release; absent otherwise. */
  advance_screening?: boolean
  cycle_director_id: number | null
  showtime_count: number
  first_start_time: string
  last_start_time: string
  days: { date: string; showtime_count: number }[]
  /** Whether the cinemas carry their sessions; only counted otherwise. */
  detailed: boolean
  theaters: CityProgrammeMovieTheater[]
}

export interface CityProgrammeResponse {
  generated_at: string
  city: City
  available_dates: string[]
  from: string
  through: string
  /** Dense city: the sessions of its busiest films are only counted. */
  compact: boolean
  upcoming_movie_count: number
  upcoming_classic_count: number
  theaters: CityProgrammeTheater[]
  selections: Record<CityProgrammeSelection, number>
  showtime_count: number
  theater_count: number
  total: number
  cycles: {
    director: MovieDirector
    movie_count: number
    theater_ids: string[]
  }[]
  items: CityProgrammeMovie[]
  other_movies: {
    slug: string
    title: string
    poster_url: string | null
    next_date: string
  }[]
}

export interface CityDetailResponse {
  generated_at: string
  city: City
  theaters: Theater[]
  movies: CatalogMovie[]
  discovery: {
    window: DiscoveryWindow | null
    theaters: { id: string; movie_count: number; showtime_count: number }[]
  }
}

export interface DiscoveryWindow {
  from: string
  through: string
  timezone: 'Europe/Paris'
}

export interface SitemapDataResponse {
  as_of: string
  revision: string
  movies: CatalogMovie[]
  movie_total: number
  cities: CitiesResponse | null
  upcoming_available: boolean
  lastmod_by_path: Record<string, string | null>
}

export interface PublicTheaterImage {
  url: string
  width: number
  height: number
  /** Absent while the default framing applies. */
  focus?: ImageFocus
}

export interface TheaterShowtimesResponse {
  generated_at: string
  timezone: 'Europe/Paris'
  theater: Theater & { image: PublicTheaterImage | null }
  available_formats?: ShowtimeFormat[]
  technologies?: ShowtimeFormat[]
  premium?: PremiumRooms
  date: string | null
  showtimes: TimelineShowtime[]
  discovery: {
    window: DiscoveryWindow | null
    movies: CatalogMovie[]
    other_theaters: {
      provider: Provider
      id: string
      slug: string
      name: string
      city: string
      city_slug: string
      movie_count: number
      showtime_count: number
    }[]
  }
}

export interface TheaterActivityQuery {
  limit?: number
  cursor?: string
  exclude_special_screenings?: string
}

export interface TheaterActivityItem {
  event_id: string
  type: 'added_to_program' | 'return_to_program'
  detected_at: string
  first_screening_date: string
  previous_program_end_date: string | null
  movie: {
    slug: string
    title: string
    poster_url: string | null
    updated_at: string
  }
  has_upcoming_showtimes: boolean
  next_showtime_date: string | null
}

export interface TheaterActivityResponse {
  generated_at: string
  timezone: 'Europe/Paris'
  theater: Theater
  coverage: {
    history_started_at: string | null
    last_publication_at: string | null
    source_generated_at: string | null
    completeness: 'unknown' | 'partial'
    bootstrap: 'baseline'
    return_minimum_break_days: 28
  }
  items: TheaterActivityItem[]
  limit: number
  next_cursor: string | null
}

export type PreviewTheater = Pick<
  Theater,
  'id' | 'slug' | 'name' | 'city' | 'provider'
>

export type TheaterActivityPreviewItem = TheaterActivityItem & {
  theater: PreviewTheater
  /** Film page on the cinema's own website, when known. */
  movie_url: string | null
}

export interface TheaterQuery {
  city?: string
  chain?: string
}

// Catalog facets to compute; omitted facets come back empty. Directors are by
// far the largest part of a catalog page.
export type MovieCatalogFacets =
  | 'none'
  | 'genres'
  | 'directors'
  | 'genres,directors'

/** Left out of the public API: the website reads these lists elsewhere. */
export interface RatedListQuery extends RatingWeightParams {
  minimum_rating?: number
}

export interface MoviesQuery extends RatedListQuery {
  currently_screened?: boolean
  screening_summary?: boolean
  include_ended?: boolean
  theaters?: string
  /** `latitude,longitude`: only films shown around it. */
  near?: string
  search?: string
  genres?: string
  directors?: string
  duration?: MovieDurationFilter
  /** Comma-separated special screenings left out of the catalog. */
  exclude_special_screenings?: string
  special?: SpecialFilter
  date?: string
  date_to?: string
  sort?: MovieSort
  page?: number
  page_size?: number
  facets?: MovieCatalogFacets
}

export interface MoviesResponse {
  items: CatalogMovie[]
  available_genres: string[]
  available_directors: CatalogDirector[]
  page: number
  page_size: number
  total: number
  generated_at: string
  catalog_revision: string
  screening_window?: ScreeningWindow
}

export interface ScreeningWindow {
  as_of: string
  timezone: 'Europe/Paris'
  from: string
  through: string
  day_count: number
  week_from: string
}

export interface MovieShowtimesQuery {
  date: string
  city?: string
  theaters?: string
  page?: number
  language?: 'ALL' | 'ORIGINAL' | 'VOF' | Exclude<ShowtimeLanguage, ''>
  format?: QueryFormat
  sort?: 'catalog' | 'next'
}

export interface MovieShowtimesTheater {
  movie_url?: string | null
  provider: Provider
  id: string
  slug: string
  name: string
  city: string
  city_slug: string
  showtimes: Showtime[]
}

export interface UpcomingMoviesQuery {
  view?: 'upcoming' | 'history'
  year?: number
  month?: number
  page?: number
}

export type UpcomingCatalogMovie = CatalogMovie & {
  french_release_date: string
}

interface UpcomingMoviesResponseBase {
  generated_at: string
  catalog_revision: string
  timezone: 'Europe/Paris'
  available_years: number[]
  available_months: number[]
  items: UpcomingCatalogMovie[]
  page: number
  total: number
  total_weeks: number
  total_pages: number
}

export type UpcomingMoviesResponse = UpcomingMoviesResponseBase &
  (
    | {
        view: 'upcoming'
        window: { from: string; through: string }
        year: null
        month: null
      }
    | {
        view: 'history'
        window: null
        year: number | null
        month: number | null
      }
  )

export interface MovieShowtimesResponse {
  discovery: {
    window: DiscoveryWindow | null
    cities: {
      name: string
      slug: string
      theater_count: number
      showtime_count: number
    }[]
  }
  release_status: 'upcoming' | 'showing' | 'ended' | 'unavailable'
  movie: CatalogMovie
  backdrop_url: string | null
  date: string
  currently_screened: boolean
  available_dates: string[]
  theaters: MovieShowtimesTheater[]
  catalog_revision: string
  available_languages: Array<Exclude<Showtime['language'], ''>>
  available_formats: ShowtimeFormat[]
  pagination: {
    page: number
    page_size: 10
    total: number
    has_more: boolean
  } | null
}

export interface MovieShowtimesBundleResponse {
  scoped: MovieShowtimesResponse
  nationwide: MovieShowtimesResponse
}

/** A cinema configured for a generic platform connector (sync_sources). */
export interface AdminSyncSource {
  provider: Provider
  key: string
  name: string
  website?: string
  cnc_id?: string
  enabled: boolean
  created_at: string
  updated_at: string
  city: string
  city_slug: string
  address?: string
  /** Absent for a cinema that is not published. */
  theater?: AdminSyncSourceTheater
}

export interface AdminSyncSourceTheater {
  id: string
  name: string
  upcoming_showtimes: number
  first_upcoming_date: string | null
  last_upcoming_date: string | null
  last_past_date: string | null
}

/** A published cinema of a chain, which is always synchronized. */
export interface AdminSyncChainTheater {
  provider: Provider
  city: string
  city_slug: string
  address: string
  theater: AdminSyncSourceTheater
}

export interface AdminSyncConnector {
  provider: Provider
  last_run_at: string | null
  last_success_at: string | null
  median_duration_seconds: number | null
  /** Failures since the last success, newest first. */
  failures: AdminSyncConnectorFailure[]
}

export interface AdminSyncConnectorFailure {
  started_at: string
  error_code: AdminSyncFailureCode
  /** Key of the cinema that made the connector fail, when known. */
  source_key?: string
  operation?: string
  category?: string
  http_status?: number
  detail?: string
}

export interface AdminSyncSourcesResponse {
  sources: AdminSyncSource[]
  today: string
  chains: AdminSyncChainTheater[]
  connectors: AdminSyncConnector[]
}

/** Showtimes per day of every published cinema, from `from` to `through`. */
export interface AdminSyncSourceShowtimesResponse {
  from: string
  today: string
  through: string
  theaters: Record<string, number[]>
}

export interface AdminSyncSourceRef {
  provider: Provider
  key: string
}

export interface AdminSetSyncSourcesResponse {
  updated: number
}

/**
 * What waits behind each admin page. Every number equals the list it opens; a
 * null part could not be read. `GET /admin/summary`.
 */
export interface AdminSummaryResponse {
  generated_at: string
  sync: {
    last_run: { target: Provider; started_at: string } | null
    /** Only those that failed or need attention. */
    sources: AdminSyncSourceOverview[]
  } | null
  /** Enabled sources without an upcoming showtime, and every connector. */
  sync_sources: AdminSyncSourcesResponse | null
  sync_schedules: AdminSyncSchedulesResponse | null
  tmdb_matches: {
    unresolved: number
    non_film: number
    items: {
      source_provider: Provider
      source_movie_id: string
      source_title: string
      source_poster_url?: string
      start_time: string | null
      city?: string
    }[]
  } | null
  upcoming_movies: {
    needs_review: number
    /** Last successful synchronization with TMDB. */
    last_sync_at: string | null
    items: {
      tmdb_id: number
      title: string
      poster_url: string | null
      french_release_date: string | null
      showtimes: number
    }[]
  } | null
  movies: {
    missing_poster: number
    incomplete: number
    items: {
      id: string
      title: string
      poster_url: string | null
      showtime_count: number
      missing: AdminMovieField[]
    }[]
  } | null
  /** Only the last run of each site, and no problem. */
  ratings: AdminRatingsResponse | null
  /** What looks wrong in the published data; the first alerts of the page. */
  data_quality: {
    evaluated_at: string | null
    open: number
    important: number
    items: AdminDataQualityAlert[]
  } | null
  theater_images: {
    missing: number
    /** Photos of each width: the page decides which are small. */
    widths: { width: number; count: number }[]
    items: AdminSummaryCinema[]
  } | null
  theater_locations: {
    missing: number
    to_check: number
    last_geocoding_at: string | null
    items: AdminSummaryCinema[]
  } | null
}

export type AdminRatingSource =
  | 'allocine'
  | 'imdb'
  | 'letterboxd'
  | 'senscritique'
  | 'ugc'

/** Films by the status of their last check on a site. */
export interface AdminRatingFilmCounts {
  rated: number
  unrated: number
  not_found: number
  mismatch: number
  failed: number
}

export type AdminRatingOutcome =
  | 'succeeded'
  | 'blocked'
  | 'mass_loss'
  | 'repeated_failures'
  | 'timeout'
  | 'failed'

export interface AdminRatingRun extends AdminRatingFilmCounts {
  started_at: string
  /** Null while running, or after an interruption. */
  finished_at: string | null
  outcome: AdminRatingOutcome | null
  /** Films to read. */
  total: number
}

export interface AdminRatingProblem {
  tmdb_id: number
  title: string
  status: 'failed' | 'mismatch' | 'not_found'
  url: string
  checked_at: string
  next_check_at: string
}

export interface AdminRatingSite {
  source: AdminRatingSource
  enabled: boolean
  running: boolean
  /** The end of the lease while running. */
  next_run_at: string | null
  last_success_at: string | null
  /** Newest first. */
  runs: AdminRatingRun[]
  films: AdminRatingFilmCounts
  /** Audience ratings, and those with their votes split between the scores. */
  ratings: number
  splits: number
  /** The first ones only: `films` has the numbers. */
  problems: AdminRatingProblem[]
}

export type AdminDataQualitySeverity = 'important' | 'to_check' | 'info'

export interface AdminDataQualityCheck {
  key: string
  title: string
  severity: AdminDataQualitySeverity
}

/** One problem of one cinema; `message` is a French sentence. */
export interface AdminDataQualityAlert {
  id: string
  /** Key of an `AdminDataQualityCheck`. */
  check: string
  theater_id: string
  name: string
  city: string
  provider: Provider
  /** False once the cinema has no public page any more. */
  published: boolean
  message: string
  since: string
}

/** An alert declared normal. */
export interface AdminDataQualityDismissal extends AdminDataQualityAlert {
  /** The problem is gone for now; it would stay hidden if it came back. */
  closed: boolean
  reason: string
  /** Last day, as YYYY-MM-DD. */
  until: string | null
  dismissed_at: string
}

/** `GET /admin/data-quality`; checks and alerts are the most serious first. */
export interface AdminDataQualityResponse {
  evaluated_at: string | null
  /** Cinemas that cannot be judged before the programme of Wednesday. */
  undetermined: number
  checks: AdminDataQualityCheck[]
  alerts: AdminDataQualityAlert[]
  dismissed: AdminDataQualityDismissal[]
}

/** `GET /admin/ratings`. */
export interface AdminRatingsResponse {
  generated_at: string
  /** Screened films known on TMDB. */
  films: number
  sources: AdminRatingSite[]
}

export interface AdminSummaryCinema {
  theater_id: string
  name: string
  city: string
  upcoming_showtimes: number
}
