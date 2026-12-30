package schedule

import (
	"math"
	"messeances/api/internal/trailer"
	"time"
)

const (
	Timezone                = "Europe/Paris"
	DefaultBufferAdsMinutes = 15
)

type MovieCatalogSort string

type MovieCatalogDuration string

const (
	MovieCatalogSortTitleAsc        MovieCatalogSort = "title_asc"
	MovieCatalogSortTitleDesc       MovieCatalogSort = "title_desc"
	MovieCatalogSortReleaseDateDesc MovieCatalogSort = "release_date_desc"
	MovieCatalogSortRuntimeAsc      MovieCatalogSort = "runtime_asc"
	MovieCatalogSortRuntimeDesc     MovieCatalogSort = "runtime_desc"
	MovieCatalogSortShowtimesDesc   MovieCatalogSort = "showtimes_desc"
	// MovieCatalogSortRating needs MovieCatalogQuery.Ratings.
	MovieCatalogSortRating MovieCatalogSort = "rating"
)

const (
	MovieCatalogDurationShort  MovieCatalogDuration = "short"
	MovieCatalogDurationMedium MovieCatalogDuration = "medium"
	MovieCatalogDurationLong   MovieCatalogDuration = "long"
)

func RuntimeDuration(minutes int) (time.Duration, bool) {
	if minutes <= 0 || uint64(minutes) > uint64(math.MaxInt64)/uint64(time.Minute) {
		return 0, false
	}
	duration := time.Duration(int64(minutes) * int64(time.Minute))
	return duration, true
}

// ValidationError describes a query value that does not satisfy the schedule contract.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

// NotFoundError describes a snapshot resource that does not exist.
type NotFoundError struct {
	Message string
}

func (e *NotFoundError) Error() string {
	return e.Message
}

type Movie struct {
	OriginalTitle    *string   `json:"original_title"`
	OriginalLanguage *string   `json:"original_language"`
	Slug             string    `json:"slug"`
	Title            string    `json:"title"`
	RuntimeMinutes   int       `json:"runtime_minutes"`
	TMDBID           *int64    `json:"tmdb_id"`
	UpdatedAt        time.Time `json:"updated_at"`
	// NonFilm is set when the session is not a screening.
	NonFilm *NonFilm `json:"non_film,omitempty"`
	// SpecialScreening is set for a travel film lecture or a surprise film.
	SpecialScreening *SpecialScreening `json:"special_screening,omitempty"`
}

type Showtime struct {
	Provider               Provider   `json:"provider"`
	ID                     string     `json:"id"`
	Movie                  Movie      `json:"movie"`
	StartTime              time.Time  `json:"start_time"`
	EndTime                time.Time  `json:"end_time"`
	EstimatedEndTime       *time.Time `json:"estimated_end_time"`
	EstimatedEndAdsMinutes *int       `json:"estimated_end_ads_minutes"`
	Language               Language   `json:"language"`
	Format                 Format     `json:"format"`
	Room                   string     `json:"room"`
	BookingURL             *string    `json:"booking_url"`
	// MovieURL is the film page on the screening cinema's own source.
	MovieURL *string `json:"movie_url"`
	// AdvanceScreening tells that the film is not released in France yet on the
	// session's service date.
	AdvanceScreening bool `json:"advance_screening,omitempty"`
	// Classic tells that the film came out more than ten years before the
	// session, or that its cinema programmes it as a classic.
	Classic bool `json:"classic,omitempty"`
	// Labels are what the cinema adds to this session of a film: a visit of the
	// film team, a debate, a ciné-club, a relaxed screening or live music. They
	// also name its house selection and tell a premium room.
	Labels []SessionLabel `json:"labels,omitempty"`
}

type TimelineShowtime struct {
	Showtime
	StartOffsetMinutes int     `json:"start_offset_minutes"`
	DurationMinutes    int     `json:"duration_minutes"`
	PosterURL          *string `json:"poster_url"`
	BackdropURL        *string `json:"backdrop_url"`
}

type TimelineTheater struct {
	Provider       Provider           `json:"provider"`
	ID             string             `json:"id"`
	Slug           string             `json:"slug"`
	Name           string             `json:"name"`
	City           string             `json:"city"`
	CitySlug       string             `json:"city_slug"`
	AcceptedPasses []string           `json:"accepted_passes"`
	Showtimes      []TimelineShowtime `json:"showtimes"`
	// DistanceKM is set by a search around a point.
	DistanceKM *float64 `json:"distance_km,omitempty"`
}

type Timeline struct {
	Date            string            `json:"date"`
	Timezone        string            `json:"timezone"`
	WindowStartTime time.Time         `json:"window_start_time"`
	WindowEndTime   time.Time         `json:"window_end_time"`
	Theaters        []TimelineTheater `json:"theaters"`
	// UnknownTheaters lists requested cinemas missing from the catalog.
	UnknownTheaters []string `json:"unknown_theaters,omitempty"`
}

type TheaterSummary struct {
	Provider Provider `json:"provider"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	City     string   `json:"city"`
}

type Theater struct {
	Provider       Provider `json:"provider"`
	ID             string   `json:"id"`
	Slug           string   `json:"slug"`
	Name           string   `json:"name"`
	Address        string   `json:"address"`
	City           string   `json:"city"`
	CitySlug       string   `json:"city_slug"`
	PostalCode     string   `json:"postal_code"`
	AvailableDates []string `json:"available_dates"`
	AcceptedPasses []string `json:"accepted_passes"`
}

type TheaterCatalogItem struct {
	Technologies     []Format `json:"technologies"`
	Provider         Provider `json:"provider"`
	ID               string   `json:"id"`
	Slug             string   `json:"slug"`
	Name             string   `json:"name"`
	Address          string   `json:"address"`
	City             string   `json:"city"`
	CitySlug         string   `json:"city_slug"`
	PostalCode       string   `json:"postal_code"`
	AvailableDates   []string `json:"available_dates"`
	AvailableFormats []Format `json:"available_formats"`
	AcceptedPasses   []string `json:"accepted_passes"`
	Latitude         *float64 `json:"latitude"`
	Longitude        *float64 `json:"longitude"`
	// Premium is left out of a cinema without premium rooms.
	Premium *PremiumRooms `json:"premium,omitempty"`
	// DistanceKM is set by a search around a point.
	DistanceKM *float64 `json:"distance_km,omitempty"`
}

type City struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type CityTheater struct {
	Provider Provider `json:"provider"`
	ID       string   `json:"id"`
	Slug     string   `json:"slug"`
	Name     string   `json:"name"`
}

type CityInventoryItem struct {
	Name     string        `json:"name"`
	Slug     string        `json:"slug"`
	Theaters []CityTheater `json:"theaters"`
}

type CityInventory struct {
	GeneratedAt time.Time           `json:"generated_at"`
	Items       []CityInventoryItem `json:"items"`
}

type CityDetail struct {
	Discovery   CityDiscovery      `json:"discovery"`
	GeneratedAt time.Time          `json:"generated_at"`
	City        City               `json:"city"`
	Theaters    []Theater          `json:"theaters"`
	Movies      []MovieCatalogItem `json:"movies"`
}

type TheaterShowtimes struct {
	Technologies     []Format           `json:"technologies"`
	Discovery        TheaterDiscovery   `json:"discovery"`
	GeneratedAt      time.Time          `json:"generated_at"`
	Timezone         string             `json:"timezone"`
	Theater          Theater            `json:"theater"`
	Date             *string            `json:"date"`
	Showtimes        []TimelineShowtime `json:"showtimes"`
	AvailableFormats []Format           `json:"available_formats"`
	// Premium is left out of a cinema without premium rooms.
	Premium *PremiumRooms `json:"premium,omitempty"`
}

type MovieCatalogItem struct {
	OriginalTitle          *string           `json:"original_title"`
	OriginalLanguage       *string           `json:"original_language"`
	FrenchReleaseDate      *string           `json:"french_release_date"`
	Slug                   string            `json:"slug"`
	Title                  string            `json:"title"`
	RuntimeMinutes         int               `json:"runtime_minutes"`
	UpdatedAt              time.Time         `json:"updated_at"`
	ShowtimeCount          int               `json:"showtime_count,omitempty"`
	RemainingShowtimeCount *int              `json:"remaining_showtime_count,omitempty"`
	Next7DaysShowtimeCount *int              `json:"next_7_days_showtime_count,omitempty"`
	WeekShowtimeCount      *int              `json:"week_showtime_count,omitempty"`
	PosterURL              *string           `json:"poster_url"`
	TMDBID                 *int64            `json:"tmdb_id"`
	IMDBID                 *string           `json:"imdb_id"`
	MetacriticID           *string           `json:"metacritic_id"`
	SensCritiqueID         *int64            `json:"senscritique_id"`
	Trailer                *trailer.Media    `json:"trailer"`
	TrailerVFYouTubeKey    *string           `json:"trailer_vf_youtube_key"`
	TrailerVOYouTubeKey    *string           `json:"trailer_vo_youtube_key"`
	Overview               *string           `json:"overview"`
	ReleaseDate            *string           `json:"release_date"`
	Genres                 []string          `json:"genres"`
	Directors              []Director        `json:"directors,omitempty"`
	LiveShow               *LiveShow         `json:"live_show"`
	NonFilm                *NonFilm          `json:"non_film"`
	SpecialScreening       *SpecialScreening `json:"special_screening"`
}

// Director is a TMDB person credited as director of a confirmed TMDB movie.
type Director struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// MovieCatalogDirector is a director offered as a catalog filter.
type MovieCatalogDirector struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	MovieCount int    `json:"movie_count"`
}

type MovieCatalog struct {
	GeneratedAt     time.Time          `json:"generated_at"`
	CatalogRevision string             `json:"catalog_revision"`
	Items           []MovieCatalogItem `json:"items"`
	AvailableGenres []string           `json:"available_genres"`
	// AvailableDirectors lists directors of the films matching every filter
	// except the director filter, plus every selected director.
	AvailableDirectors []MovieCatalogDirector `json:"available_directors"`
	Page               int                    `json:"page"`
	PageSize           int                    `json:"page_size"`
	Total              int                    `json:"total"`
	ScreeningWindow    *MovieScreeningWindow  `json:"screening_window,omitempty"`
	// UnknownTheaters lists requested cinemas missing from the catalog.
	UnknownTheaters []string `json:"unknown_theaters,omitempty"`
}

type MovieScreeningWindow struct {
	AsOf     time.Time `json:"as_of"`
	Timezone string    `json:"timezone"`
	From     string    `json:"from"`
	Through  string    `json:"through"`
	DayCount int       `json:"day_count"`
	// WeekFrom opens the cinema week (Wednesday) that ends on Through.
	WeekFrom string `json:"week_from"`
}

type MovieTheaterShowtimes struct {
	MovieURL  *string    `json:"movie_url"`
	Provider  Provider   `json:"provider"`
	ID        string     `json:"id"`
	Slug      string     `json:"slug"`
	Name      string     `json:"name"`
	City      string     `json:"city"`
	CitySlug  string     `json:"city_slug"`
	Showtimes []Showtime `json:"showtimes"`
	// DistanceKM is set by a search around a point.
	DistanceKM *float64 `json:"distance_km,omitempty"`
}

type MovieSchedule struct {
	Discovery          MovieDiscovery            `json:"discovery"`
	ReleaseStatus      string                    `json:"release_status"`
	Movie              MovieCatalogItem          `json:"movie"`
	BackdropURL        *string                   `json:"backdrop_url"`
	CurrentlyScreened  bool                      `json:"currently_screened"`
	Date               string                    `json:"date"`
	AvailableDates     []string                  `json:"available_dates"`
	CatalogRevision    string                    `json:"catalog_revision"`
	AvailableLanguages []Language                `json:"available_languages"`
	AvailableFormats   []Format                  `json:"available_formats"`
	Pagination         *MovieShowtimesPagination `json:"pagination"`
	Theaters           []MovieTheaterShowtimes   `json:"theaters"`
	// UnknownTheaters lists requested cinemas missing from the catalog.
	UnknownTheaters []string `json:"unknown_theaters,omitempty"`
}

// MovieDetail is a film without its screenings.
type MovieDetail struct {
	ReleaseStatus     string           `json:"release_status"`
	Movie             MovieCatalogItem `json:"movie"`
	BackdropURL       *string          `json:"backdrop_url"`
	CurrentlyScreened bool             `json:"currently_screened"`
	AvailableDates    []string         `json:"available_dates"`
	CatalogRevision   string           `json:"catalog_revision"`
}

type MovieShowtimesPagination struct {
	Page     int  `json:"page"`
	PageSize int  `json:"page_size"`
	Total    int  `json:"total"`
	HasMore  bool `json:"has_more"`
}

// MovieShowtimesFallback says which date to answer for when the film has no
// screening on the requested one in the selected cinemas.
type MovieShowtimesFallback string

const (
	// MovieShowtimesFallbackNone keeps the requested date, without showtimes.
	MovieShowtimesFallbackNone MovieShowtimesFallback = ""
	// MovieShowtimesFallbackNext answers for today, else the next screening
	// day, so that a page needs one read. A past date counts as unavailable.
	MovieShowtimesFallbackNext MovieShowtimesFallback = "next"
)

type MovieShowtimesSort string

const (
	MovieShowtimesSortCatalog MovieShowtimesSort = "catalog"
	MovieShowtimesSortNext    MovieShowtimesSort = "next"
	// MovieShowtimesSortDistance needs a point, and is the default with one.
	MovieShowtimesSortDistance MovieShowtimesSort = "distance"
)

// SlotTheater carries the slugs the search page links to.
type SlotTheater struct {
	Provider Provider `json:"provider"`
	ID       string   `json:"id"`
	Slug     string   `json:"slug"`
	Name     string   `json:"name"`
	City     string   `json:"city"`
	CitySlug string   `json:"city_slug"`
	// DistanceKM is set by a search around a point.
	DistanceKM *float64 `json:"distance_km,omitempty"`
}

type SlotResult struct {
	Showtime           Showtime    `json:"showtime"`
	Theater            SlotTheater `json:"theater"`
	EffectiveStartTime time.Time   `json:"effective_start_time"`
	EffectiveEndTime   time.Time   `json:"effective_end_time"`
	BufferAdsMinutes   int         `json:"buffer_ads_minutes"`
	SlackBeforeMinutes int         `json:"slack_before_minutes"`
	SlackAfterMinutes  int         `json:"slack_after_minutes"`
	PosterURL          *string     `json:"poster_url"`
	BackdropURL        *string     `json:"backdrop_url"`
}

type TimelineQuery struct {
	Date       string
	TheaterIDs []string
	// Near replaces TheaterIDs with the cinemas around a point.
	Near     *NearQuery
	Language Language
}

type TheaterCatalogQuery struct {
	City  string
	Chain Provider
}

type MovieCatalogQuery struct {
	CurrentlyScreened *bool
	ScreeningSummary  bool
	IncludeEnded      bool
	Search            string
	Sort              MovieCatalogSort
	TheaterIDs        []string
	// City keeps the cinemas of one city, without its alias; an unknown one is
	// refused.
	City string
	// Near replaces City and TheaterIDs with the cinemas around a point.
	Near *NearQuery
	// TMDBIDs keeps the films with one of these TMDB identities.
	TMDBIDs   []string
	Genres    []string
	Directors []string
	Duration  *MovieCatalogDuration
	// ExcludedScreenings removes special screenings: film_lecture, surprise.
	ExcludedScreenings []string
	// Special keeps the films with a session it matches, counts included. They
	// are current films, whatever IncludeEnded says.
	Special  SpecialFilter
	Date     *string
	DateTo   *string
	Page     int
	PageSize int
	// Facets the caller does not display, returned empty. Directors are by far
	// the largest part of a catalog page.
	OmitGenreFacet    bool
	OmitDirectorFacet bool
	Ratings           *MovieRatings
}

type MovieShowtimesQuery struct {
	Slug string
	Date string
	// DateProvided refuses an empty date. Without it, an empty Date means today,
	// or the next day with a screening.
	DateProvided bool
	City         string
	TheaterIDs   []string
	// Near replaces City and TheaterIDs with the cinemas around a point.
	Near     *NearQuery
	Page     int
	Language Language
	Format   Format
	Sort     MovieShowtimesSort
	Fallback MovieShowtimesFallback
}

type TheaterShowtimesQuery struct {
	Slug         string
	Date         string
	DateProvided bool
}

type SlotQuery struct {
	City       string
	TheaterIDs []string
	// Near replaces City and TheaterIDs with the cinemas around a point.
	Near         *NearQuery
	Date         string
	StartAfter   string
	FinishBefore string
	BufferAds    int
	IncludeAds   bool
	Language     Language
	Format       Format
	// Special keeps only the sessions set apart from an ordinary screening.
	Special SpecialFilter
}
