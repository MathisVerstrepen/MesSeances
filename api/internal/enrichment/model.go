package enrichment

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"messeances/api/internal/schedule"
	"messeances/api/internal/tmdb"
	"messeances/api/internal/wikidata"
)

const (
	SourceUGC        = "ugc"
	SourceKinepolis  = "kinepolis"
	SourcePathe      = "pathe"
	SourceCGR        = "cgr"
	SourceMegarama   = "megarama"
	SourceCineville  = "cineville"
	SourceMK2        = "mk2"
	SourceCinewest   = "cinewest"
	SourceGrandEcran = "grandecran"
	SourceNoeCinemas = "noecinemas"
	SourceVeo        = "veo"
	SourceMajestic   = "majestic"
	SourceCineode    = "cineode"
	SourceCinemovida = "cinemovida"
	SourceOcine      = "ocine"
	SourceScare      = "scare"
	SourceWebedia    = "webedia"
	ProviderTMDB     = "tmdb"
	LocaleFrench     = "fr-FR"

	StatusMatched        = "matched"
	StatusReviewRequired = "review_required"
	StatusUnmatched      = "unmatched"
	StatusRejected       = "rejected"

	// DecisionOriginAutomatic decisions come from the matcher; DecisionOriginAdmin
	// ones from an administrator's approve, correct or reject.
	DecisionOriginAutomatic = "automatic"
	DecisionOriginAdmin     = "admin"
)

type Candidate struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title,omitempty"`
	Runtime       int     `json:"runtime_minutes,omitempty"`
	Score         float64 `json:"score,omitempty"`
	PosterURL     string  `json:"poster_url,omitempty"`
	DetailURL     string  `json:"detail_url,omitempty"`
}

type Match struct {
	SourceProvider        string
	SourceMovieID         string
	MetadataProvider      string
	Status                string
	MetadataMovieID       int64
	Score                 float64
	NormalizedSourceTitle string
	SourceRuntimeMinutes  int
	Candidates            []Candidate
	EvaluatedAt           time.Time
	RetryAfter            time.Time
	// DecisionOrigin is empty or DecisionOriginAutomatic for matcher decisions.
	DecisionOrigin string
}

type Metadata struct {
	Provider            string
	ProviderMovieID     int64
	IMDBID              string
	MetacriticID        string
	MetacriticChecked   bool
	OriginalLanguage    string
	SpokenLanguages     []string
	Locale              string
	ProviderTitle       string
	LocalizedTitle      string
	Overview            string
	ReleaseDate         string
	PosterURL           string
	BackdropURL         string
	TrailerVFYouTubeKey string
	TrailerVOYouTubeKey string
	RuntimeMinutes      int
	Genres              []string
	Directors           []tmdb.Person
	FetchedAt           time.Time
	RefreshAfter        time.Time
}

type Movie struct {
	SourceProvider string
	ProviderID     string
	Title          string
	RuntimeMinutes int
	// Genres are the provider genres; stage genres mark a live show.
	Genres         []string
	FirstShowingAt time.Time
	// LastShowingAt orders a matcher run: a movie whose showings end first may
	// be gone from the next sync, which then never offers it to the matcher.
	LastShowingAt time.Time
	// SourceTMDBID is the TMDB movie the provider links to the film, 0 when it
	// names none (source_claim.go).
	SourceTMDBID int64
	// SourceAllocineID is the AlloCiné ID the provider gives the film, empty
	// when it gives none (source_claim.go).
	SourceAllocineID string
	// SourceDirectors are the directors the provider names, empty when it names
	// none (source_director.go).
	SourceDirectors []string
	// SourceYear is the production year the provider gives the film, 0 when it
	// gives none (source_director.go).
	SourceYear int
}

// UpcomingTitle is a TMDB movie announced for a French theatrical release. Its
// TMDB entry may have gained its French title after source movies with that
// title were matched to an older homonym.
type UpcomingTitle struct {
	TMDBID            int64
	Title             string
	OriginalTitle     string
	FrenchReleaseDate string
}

type ReusableMetadataMatch struct {
	SourceProvider        string
	NormalizedSourceTitle string
	SourceRuntimeMinutes  int
	MetadataMovieID       int64
	Score                 float64
}

type PendingMatch struct {
	SourceProvider       string      `json:"source_provider"`
	SourceMovieID        string      `json:"source_movie_id"`
	SourceTitle          string      `json:"source_title"`
	SourceRuntimeMinutes int         `json:"source_runtime_minutes"`
	SourcePosterURL      string      `json:"source_poster_url,omitempty"`
	SourceDetailURL      string      `json:"source_detail_url"`
	Status               string      `json:"status"`
	Candidates           []Candidate `json:"candidates"`
	// EvaluatedAt is nil for a movie no matcher run ever evaluated.
	EvaluatedAt     *time.Time `json:"evaluated_at"`
	UpdatedAt       *time.Time `json:"updated_at,omitempty"`
	CurrentMatch    *Candidate `json:"current_match,omitempty"`
	sourceShowingID string
	sourceTheaterID string

	// What the cinema publishes beyond the title, as evidence for the review.
	SourceOverview    string   `json:"source_overview,omitempty"`
	SourceReleaseDate string   `json:"source_release_date,omitempty"`
	SourceGenres      []string `json:"source_genres,omitempty"`
	// MovieID and MovieUpdatedAt identify the public page of the source movie, as
	// the admin movie update expects them.
	MovieID        string     `json:"movie_id,omitempty"`
	MovieUpdatedAt *time.Time `json:"movie_updated_at,omitempty"`
	// ShowtimeCount and NextShowtime only cover the upcoming screenings of this source.
	ShowtimeCount int              `json:"showtime_count"`
	NextShowtime  *PendingShowtime `json:"next_showtime"`
}

// PendingShowtime is the next screening of a source movie under review.
type PendingShowtime struct {
	StartTime   time.Time `json:"start_time"`
	Language    string    `json:"language"`
	TheaterName string    `json:"theater_name"`
	City        string    `json:"city"`
}

var (
	ErrReviewNotFound    = fmt.Errorf("review match not found")
	ErrReviewConflict    = fmt.Errorf("review match conflict")
	ErrReviewUnavailable = fmt.Errorf("review provider unavailable")
)

func validateMatch(match Match) error {
	if !validSourceIdentity(match.SourceProvider, match.SourceMovieID) || match.MetadataProvider != ProviderTMDB || strings.TrimSpace(match.NormalizedSourceTitle) == "" || len(match.NormalizedSourceTitle) > 1024 {
		return fmt.Errorf("invalid match identity")
	}
	if !validRuntimeMinutes(match.SourceRuntimeMinutes) || len(match.Candidates) > maxStoredCandidates || match.EvaluatedAt.IsZero() || match.RetryAfter.IsZero() || match.DecisionOrigin != "" && match.DecisionOrigin != DecisionOriginAutomatic && match.DecisionOrigin != DecisionOriginAdmin {
		return fmt.Errorf("invalid match data")
	}
	for _, candidate := range match.Candidates {
		if candidate.ID <= 0 || strings.TrimSpace(candidate.Title) == "" || len(candidate.Title) > 1024 || len(candidate.OriginalTitle) > 1024 || candidate.Runtime < 0 || candidate.Runtime != 0 && !validRuntimeMinutes(candidate.Runtime) || candidate.Score < 0 || candidate.Score > 1 || candidate.DetailURL != "" || candidate.PosterURL != "" && !validTMDBPosterURL(candidate.PosterURL) {
			return fmt.Errorf("invalid match candidate")
		}
	}
	switch match.Status {
	case StatusMatched:
		if match.MetadataMovieID <= 0 || match.Score < 0 || match.Score > 1 {
			return fmt.Errorf("invalid matched decision")
		}
	case StatusReviewRequired, StatusUnmatched, StatusRejected:
		if match.MetadataMovieID != 0 || match.Score != 0 {
			return fmt.Errorf("invalid unresolved decision")
		}
	default:
		return fmt.Errorf("invalid match status")
	}
	return nil
}

// validSourceIdentity checks a source movie ID. Providers with a legacy
// enrichment format are handled here; every other source provider uses the
// schedule identity rules.
func validSourceIdentity(provider, id string) bool {
	if provider == SourceCineville {
		movieID, err := strconv.ParseInt(id, 10, 64)
		return err == nil && movieID != 0 && strconv.FormatInt(movieID, 10) == id
	}
	if provider == SourceMegarama {
		return len(id) <= 114 && (megaramaGlobalID.MatchString(id) || megaramaLocalID.MatchString(id) && id[3:7] == id[12:16])
	}
	if provider == SourceUGC || provider == SourceCGR {
		movieID, err := strconv.ParseInt(id, 10, 64)
		return err == nil && movieID > 0 && strconv.FormatInt(movieID, 10) == id
	}
	if provider != SourceKinepolis && provider != SourcePathe {
		return schedule.IsSourceProvider(schedule.Provider(provider)) && schedule.ValidProviderIdentity(schedule.Provider(provider), "movie", id)
	}
	if id == "" || len(id) > 128 || provider == SourcePathe && len(id) > 128-len("pathe-film-") {
		return false
	}
	for index, r := range id {
		valid := r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || index > 0 && (r == '-' || r == '_')
		if !valid {
			return false
		}
	}
	return true
}

var megaramaGlobalID = regexp.MustCompile(`^[A-Z0-9]{5}$`)
var megaramaLocalID = regexp.MustCompile(`^EMS[0-9]{4}-emsx[0-9]{4}HC[0-9]+$`)

func validateMetadata(metadata Metadata) error {
	if metadata.Provider != ProviderTMDB || metadata.ProviderMovieID <= 0 || metadata.Locale != LocaleFrench || strings.TrimSpace(metadata.ProviderTitle) == "" || len(metadata.ProviderTitle) > 1024 || strings.TrimSpace(metadata.LocalizedTitle) == "" || len(metadata.LocalizedTitle) > 1024 {
		return fmt.Errorf("invalid metadata identity")
	}
	if !validRuntimeMinutes(metadata.RuntimeMinutes) || len(metadata.Overview) > 10000 || len(metadata.Genres) > 32 || metadata.FetchedAt.IsZero() || metadata.RefreshAfter.IsZero() {
		return fmt.Errorf("invalid metadata")
	}
	if metadata.IMDBID != "" && !validIMDBID(metadata.IMDBID) {
		return fmt.Errorf("invalid metadata IMDb ID")
	}
	if metadata.MetacriticID != "" && !wikidata.ValidMetacriticID(metadata.MetacriticID) {
		return fmt.Errorf("invalid metadata Metacritic ID")
	}
	if language := metadata.OriginalLanguage; language != "" && (len(language) != 2 || language[0] < 'a' || language[0] > 'z' || language[1] < 'a' || language[1] > 'z') {
		return fmt.Errorf("invalid metadata original language")
	}
	if len(metadata.SpokenLanguages) > 32 || slices.ContainsFunc(metadata.SpokenLanguages, func(language string) bool { return !tmdb.ValidLanguageCode(language) }) {
		return fmt.Errorf("invalid metadata spoken languages")
	}
	if metadata.ReleaseDate != "" {
		parsed, err := time.Parse("2006-01-02", metadata.ReleaseDate)
		if err != nil || parsed.Format("2006-01-02") != metadata.ReleaseDate {
			return fmt.Errorf("invalid metadata release date")
		}
	}
	if metadata.PosterURL != "" {
		parsed, err := url.Parse(metadata.PosterURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || len(metadata.PosterURL) > 4096 {
			return fmt.Errorf("invalid metadata poster URL")
		}
	}
	if metadata.BackdropURL != "" && !validTMDBBackdropURL(metadata.BackdropURL) {
		return fmt.Errorf("invalid metadata backdrop URL")
	}
	if metadata.TrailerVFYouTubeKey != "" && !validYouTubeKey(metadata.TrailerVFYouTubeKey) || metadata.TrailerVOYouTubeKey != "" && !validYouTubeKey(metadata.TrailerVOYouTubeKey) || metadata.TrailerVFYouTubeKey != "" && metadata.TrailerVFYouTubeKey == metadata.TrailerVOYouTubeKey {
		return fmt.Errorf("invalid metadata trailer YouTube keys")
	}
	for _, genre := range metadata.Genres {
		if strings.TrimSpace(genre) == "" || len(genre) > 256 {
			return fmt.Errorf("invalid metadata genre")
		}
	}
	if len(metadata.Directors) > 16 {
		return fmt.Errorf("invalid metadata directors")
	}
	for _, director := range metadata.Directors {
		if director.ID <= 0 || strings.TrimSpace(director.Name) == "" || len(director.Name) > 256 {
			return fmt.Errorf("invalid metadata director")
		}
	}
	return nil
}

func validIMDBID(value string) bool {
	if len(value) < 9 || len(value) > 32 || !strings.HasPrefix(value, "tt") {
		return false
	}
	for _, character := range value[2:] {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func validYouTubeKey(value string) bool {
	if len(value) != 11 {
		return false
	}
	for _, character := range value {
		if character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func validRuntimeMinutes(minutes int) bool {
	return minutes >= 0 && int64(minutes) <= int64(math.MaxInt64/time.Minute)
}
