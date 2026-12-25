package schedule

import (
	"messeances/api/internal/trailer"
	"time"
)

const (
	SchemaVersion = 1
)

type Window struct {
	From    string `json:"from"`
	Through string `json:"through"`
}

type Dataset struct {
	Coverage            []PublicationCoverage     `json:"-"`
	CatalogPublishedAt  time.Time                 `json:"-"`
	UpcomingCompletedAt time.Time                 `json:"-"`
	SchemaVersion       int                       `json:"schema_version"`
	Provider            Provider                  `json:"provider"`
	Scope               Scope                     `json:"scope"`
	GeneratedAt         time.Time                 `json:"generated_at"`
	Timezone            string                    `json:"timezone"`
	Window              Window                    `json:"window"`
	Theaters            []TheaterRecord           `json:"theaters"`
	Showtimes           []ShowtimeRecord          `json:"showtimes"`
	PublicMovies        []PublicMovieRecord       `json:"-"`
	MovieSources        []PublicMovieSourceRecord `json:"-"`
	MovieAliases        []MovieSlugAliasRecord    `json:"-"`
	// WeekHistory carries retained showtime counts of the current cinema week,
	// including elapsed days that provider publications no longer contain.
	// It covers WeekHistoryFrom (a Wednesday) through WeekHistoryThrough (the
	// Paris service date when it was read); both are empty when absent.
	WeekHistory        []WeekHistoryCount `json:"-"`
	WeekHistoryFrom    string             `json:"-"`
	WeekHistoryThrough string             `json:"-"`
}

// WeekHistoryCount is the number of retained showtimes of one public movie in
// one theater on one service date.
type WeekHistoryCount struct {
	PublicMovieID int64
	TheaterID     string
	ServiceDate   string
	Count         int
}

type PublicMovieRecord struct {
	TrailerSource string
	Trailer       *trailer.Media

	IdentityAnchorTMDBID   int64
	FrenchReleaseDate      string
	HasUpcomingRelease     bool
	UpcomingActive         bool
	UpcomingExcluded       bool
	ID                     int64
	RedirectToID           int64
	IdentityAnchorProvider Provider
	IdentityAnchorSourceID string
	Title                  string
	OriginalTitle          string
	RuntimeMinutes         int
	PosterURL              string
	BackdropURL            string
	TrailerVFYouTubeKey    string
	TrailerVOYouTubeKey    string
	Overview               string
	ReleaseDate            string
	Genres                 []string
	Directors              []Director
	TMDBID                 int64
	TMDBRuntimeMinutes     int
	IMDBID                 string
	MetacriticID           string
	SensCritiqueID         int64
	OriginalLanguage       string
	// SpokenLanguages are the TMDB spoken languages, empty when unknown.
	SpokenLanguages []string
	UpdatedAt       time.Time
	// LiveShowKind and LiveShowInstitution are derived from the sources when
	// the snapshot view is built.
	LiveShowKind        string
	LiveShowInstitution string
	// NonFilmCategory and NonFilmKind classify a page that is not an ordinary
	// film (package nonfilm). Public movie reconciliation persists them; both
	// are empty for a film.
	NonFilmCategory string
	NonFilmKind     string
}

type PublicMovieSourceRecord struct {
	Provider       Provider
	SourceMovieID  string
	PublicMovieID  int64
	SourceSlug     string
	Title          string
	RuntimeMinutes int
	PosterURL      string
	Overview       string
	ReleaseDate    string
	Genres         []string
}

type MovieSlugAliasRecord struct {
	Slug          string
	PublicMovieID int64
	Kind          string
	Provider      Provider
	SourceMovieID string
}

type TheaterRecord struct {
	Technologies   []Format `json:"-"`
	Provider       Provider `json:"provider,omitempty"`
	ID             string   `json:"id"`
	ProviderID     string   `json:"provider_id"`
	Slug           string   `json:"slug"`
	Name           string   `json:"name"`
	Address        string   `json:"address"`
	City           string   `json:"city"`
	PostalCode     string   `json:"postal_code"`
	AvailableDates []string `json:"available_dates"`
	AcceptedPasses []string `json:"accepted_passes"`
	Latitude       *float64 `json:"-"`
	Longitude      *float64 `json:"-"`
}

// KnownRuntime is what earlier synchronizations and TMDB tell of a source
// movie's length, in minutes; 0 when unknown.
type KnownRuntime struct {
	// Source is the runtime the movie was last matched or published with.
	Source int
	// Reference is the runtime of its confirmed TMDB match.
	Reference int
	// Settled reports a match or a rejection, which a new source runtime would
	// put in question.
	Settled bool
}

type MovieRecord struct {
	SourceTrailer   *trailer.Media `json:"-"`
	TrailerObserved bool           `json:"-"`

	SourcePageURL  string   `json:"source_page_url,omitempty"`
	Provider       Provider `json:"provider,omitempty"`
	ProviderID     string   `json:"provider_id"`
	Slug           string   `json:"slug"`
	Title          string   `json:"title"`
	RuntimeMinutes int      `json:"runtime_minutes"`
	PosterURL      string   `json:"poster_url,omitempty"`
	Overview       string   `json:"overview,omitempty"`
	ReleaseDate    string   `json:"release_date,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	// SourceTMDBID is the TMDB movie the provider itself links to the film, 0
	// when it names none. Evidence for TMDB matching during the sync that read
	// it: it is neither trusted as is nor stored.
	SourceTMDBID int64 `json:"-"`
	// SourceAllocineID is the AlloCiné ID the provider gives the film, empty
	// when it gives none. It is used and dropped like SourceTMDBID.
	SourceAllocineID string `json:"-"`
	// SourceDirectors are the directors the provider names, used and dropped
	// like SourceTMDBID.
	SourceDirectors []string `json:"-"`
	// SourceYear is the production year the provider gives the film, 0 when it
	// gives none. It is used and dropped like SourceTMDBID.
	SourceYear            int              `json:"-"`
	Enrichment            *MovieEnrichment `json:"-"`
	LocalMovieID          int64            `json:"-"`
	LocalMetadataProvider Provider         `json:"-"`
	PublicMovieID         int64            `json:"-"`
}

type MovieEnrichment struct {
	TMDBID              int64
	OriginalLanguage    string
	IMDBID              string
	MetacriticID        string
	Overview            string
	ReleaseDate         string
	Genres              []string
	PosterURL           string
	BackdropURL         string
	TrailerVFYouTubeKey string
	TrailerVOYouTubeKey string
}

type ShowtimeRecord struct {
	Provider                 Provider    `json:"provider,omitempty"`
	ID                       string      `json:"id"`
	ProviderShowingID        string      `json:"provider_showing_id"`
	ServiceDate              string      `json:"service_date"`
	TheaterID                string      `json:"theater_id"`
	Movie                    MovieRecord `json:"movie"`
	StartTime                time.Time   `json:"start_time"`
	EndTime                  time.Time   `json:"end_time"`
	FirstPartDurationMinutes int         `json:"first_part_duration_minutes"`
	Language                 Language    `json:"language"`
	ProviderVersion          string      `json:"provider_version"`
	Format                   Format      `json:"format"`
	Room                     string      `json:"room"`
	BookingURL               string      `json:"booking_url"`
	// Labels are what the cinema adds to this session, in canonical order.
	Labels []SessionLabel `json:"labels,omitempty"`
}

func cloneDataset(in Dataset) Dataset {
	out := in
	out.Coverage = append([]PublicationCoverage(nil), in.Coverage...)
	out.Theaters = append([]TheaterRecord(nil), in.Theaters...)
	for i := range out.Theaters {
		out.Theaters[i].AvailableDates = append([]string(nil), in.Theaters[i].AvailableDates...)
		out.Theaters[i].Technologies = append([]Format(nil), in.Theaters[i].Technologies...)
		out.Theaters[i].AcceptedPasses = append([]string(nil), in.Theaters[i].AcceptedPasses...)
		out.Theaters[i].Latitude = cloneFloat(in.Theaters[i].Latitude)
		out.Theaters[i].Longitude = cloneFloat(in.Theaters[i].Longitude)
	}
	out.Showtimes = append([]ShowtimeRecord(nil), in.Showtimes...)
	for i := range out.Showtimes {
		out.Showtimes[i].Movie.SourceTrailer = cloneTrailer(in.Showtimes[i].Movie.SourceTrailer)
		out.Showtimes[i].Movie.Genres = append([]string(nil), in.Showtimes[i].Movie.Genres...)
		if in.Showtimes[i].Movie.Enrichment != nil {
			value := *in.Showtimes[i].Movie.Enrichment
			value.Genres = append([]string(nil), value.Genres...)
			out.Showtimes[i].Movie.Enrichment = &value
		}
	}
	out.PublicMovies = append([]PublicMovieRecord(nil), in.PublicMovies...)
	for i := range out.PublicMovies {
		out.PublicMovies[i].Trailer = cloneTrailer(in.PublicMovies[i].Trailer)
		out.PublicMovies[i].Genres = append([]string(nil), in.PublicMovies[i].Genres...)
		out.PublicMovies[i].SpokenLanguages = append([]string(nil), in.PublicMovies[i].SpokenLanguages...)
	}
	out.MovieSources = append([]PublicMovieSourceRecord(nil), in.MovieSources...)
	for i := range out.MovieSources {
		out.MovieSources[i].Genres = append([]string(nil), in.MovieSources[i].Genres...)
	}
	out.MovieAliases = append([]MovieSlugAliasRecord(nil), in.MovieAliases...)
	out.WeekHistory = append([]WeekHistoryCount(nil), in.WeekHistory...)
	return out
}

func cloneFloat(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneTrailer(in *trailer.Media) *trailer.Media {
	if in == nil {
		return nil
	}
	out := *in
	if in.Language != nil {
		v := *in.Language
		out.Language = &v
	}
	return &out
}
