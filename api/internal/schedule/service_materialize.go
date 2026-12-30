package schedule

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"messeances/api/internal/trailer"
	"messeances/api/internal/wikidata"
)

func normalized(value string) string    { return strings.ToLower(strings.TrimSpace(value)) }
func compareNormalized(a, b string) int { return strings.Compare(normalized(a), normalized(b)) }
func localTime(date time.Time, hour, minute int) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), hour, minute, 0, 0, date.Location())
}

// recordProvider resolves a record's provider, falling back to its identity
// prefix for legacy records without an explicit provider (UGC by default).
func recordProvider(explicit Provider, identity string) Provider {
	if explicit != "" {
		return explicit
	}
	for _, provider := range sourceProviders {
		if strings.HasPrefix(identity, string(provider)+"-") {
			return provider
		}
	}
	return ProviderUGC
}
func invalid(message string) error { return &ValidationError{Message: message} }

func materializeRecord(view *SnapshotView, record ShowtimeRecord) Showtime {
	return materializeRecordWithAds(view, record, DefaultBufferAdsMinutes)
}

// materializeRecordWithAds is a served showtime, linked to the film page on
// its cinema's own source like the film page's cinema logos.
func materializeRecordWithAds(view *SnapshotView, record ShowtimeRecord, adsMinutes int) Showtime {
	showtime := materializeShowtime(view, record, adsMinutes)
	if position, ok := view.theaterByID[record.TheaterID]; ok {
		showtime.MovieURL = MoviePageURL(view.data.Theaters[position], record.Movie)
	}
	return showtime
}

// materializeShowtime leaves out the source film page, which public page
// projections do not render: they stay as cheap as before for every showtime.
func materializeShowtime(view *SnapshotView, record ShowtimeRecord, adsMinutes int) Showtime {
	booking := record.BookingURL
	provider := recordProvider(record.Provider, record.ID)
	movie := materializeCatalogMovie(view, record.Movie)
	showtime := Showtime{Provider: provider, ID: record.ID, Movie: Movie{Slug: movie.Slug, Title: movie.Title, OriginalTitle: movie.OriginalTitle, RuntimeMinutes: movie.RuntimeMinutes, TMDBID: movie.TMDBID, UpdatedAt: movie.UpdatedAt, OriginalLanguage: movie.OriginalLanguage, NonFilm: movie.NonFilm, SpecialScreening: movie.SpecialScreening}, StartTime: record.StartTime.UTC(), EndTime: effectiveRecordEnd(view, record).UTC(), Language: record.Language, Format: record.Format, Room: record.Room, BookingURL: &booking, AdvanceScreening: isAdvanceScreening(view, record)}
	// A game or a talk is named by its own page type.
	if movie.NonFilm == nil {
		showtime.Labels = record.Labels
		showtime.Classic = isClassic(movie, record)
	}
	if provider == ProviderOcine && booking == "" {
		showtime.BookingURL = nil
	}
	showtime.EstimatedEndTime, showtime.EstimatedEndAdsMinutes = estimateShowtimeEnd(showtime, adsMinutes)
	return showtime
}

// isAdvanceScreening compares the service date with the film's first French
// theatrical date on TMDB. Without that date, or when an administrator set the
// release aside, a session is never announced as an advance screening. A
// re-release keeps its first, past date.
func isAdvanceScreening(view *SnapshotView, record ShowtimeRecord) bool {
	position, ok := view.publicMovieByID[record.Movie.PublicMovieID]
	if !ok {
		return false
	}
	movie := &view.data.PublicMovies[position]
	return movie.FrenchReleaseDate != "" && !movie.UpcomingExcluded && record.ServiceDate < movie.FrenchReleaseDate
}

// classicAgeYears is the age from which any film counts as a classic.
const classicAgeYears = 10

// isClassic goes by the first release of the film, not by its re-release. A
// broadcast show or a film lecture is no classic, however old its page says it
// is, unless its cinema files it as one.
func isClassic(movie MovieCatalogItem, record ShowtimeRecord) bool {
	if slices.ContainsFunc(record.Labels, func(label SessionLabel) bool { return slices.Contains(classicSelections, label) }) {
		return true
	}
	if movie.ReleaseDate == nil || movie.LiveShow != nil || movie.SpecialScreening != nil || len(record.ServiceDate) != len(time.DateOnly) {
		return false
	}
	year, err := strconv.Atoi(record.ServiceDate[:4])
	return err == nil && *movie.ReleaseDate < strconv.Itoa(year-classicAgeYears)+record.ServiceDate[4:]
}

func materializeCatalogMovie(view *SnapshotView, record MovieRecord) MovieCatalogItem {
	if position, ok := view.publicMovieByID[record.PublicMovieID]; ok {
		return materializePublicMovie(view.data.PublicMovies[position])
	}
	poster, _ := materializeMovieMedia(view, record)
	item := MovieCatalogItem{Slug: legacyPublicMovieSlug(record), Title: record.Title, RuntimeMinutes: record.RuntimeMinutes, PosterURL: poster, Genres: publicGenres(record.Genres)}
	if language := movieOriginalLanguage(view, record); language != "" {
		item.OriginalLanguage = &language
	}
	if record.Overview != "" {
		value := record.Overview
		item.Overview = &value
	}
	if record.ReleaseDate != "" {
		value := record.ReleaseDate
		item.ReleaseDate = &value
	}
	if record.Enrichment != nil && record.Enrichment.TMDBID > 0 {
		id := record.Enrichment.TMDBID
		item.TMDBID = &id
		if wikidata.ValidMetacriticID(record.Enrichment.MetacriticID) {
			value := record.Enrichment.MetacriticID
			item.MetacriticID = &value
		}
		if validIMDBID(record.Enrichment.IMDBID) {
			value := record.Enrichment.IMDBID
			item.IMDBID = &value
		}
		if validYouTubeKey(record.Enrichment.TrailerVFYouTubeKey) {
			value := record.Enrichment.TrailerVFYouTubeKey
			item.TrailerVFYouTubeKey = &value
		}
		if validYouTubeKey(record.Enrichment.TrailerVOYouTubeKey) {
			value := record.Enrichment.TrailerVOYouTubeKey
			item.TrailerVOYouTubeKey = &value
		}
		if record.Enrichment.Overview != "" {
			value := record.Enrichment.Overview
			item.Overview = &value
		}
		if record.Enrichment.ReleaseDate != "" {
			value := record.Enrichment.ReleaseDate
			item.ReleaseDate = &value
		}
		if len(record.Enrichment.Genres) > 0 {
			item.Genres = publicGenres(record.Enrichment.Genres)
		}
	}
	if item.TrailerVFYouTubeKey != nil {
		item.Trailer = trailer.YouTube(*item.TrailerVFYouTubeKey, "tmdb")
	} else if item.TrailerVOYouTubeKey != nil {
		item.Trailer = trailer.YouTube(*item.TrailerVOYouTubeKey, "tmdb")
	}
	return item
}

func materializePublicMovie(record PublicMovieRecord) MovieCatalogItem {
	item := MovieCatalogItem{Slug: publicMovieIDSlug(record.ID), Title: record.Title, RuntimeMinutes: record.RuntimeMinutes, UpdatedAt: record.UpdatedAt, Genres: publicGenres(record.Genres), LiveShow: materializeLiveShow(record), NonFilm: materializeNonFilm(record), SpecialScreening: materializeSpecialScreening(record)}
	if item.NonFilm != nil {
		// Talks keep their theme (Philosophie, Société), which no filter lists.
		item.Genres = append([]string{}, record.Genres...)
	}
	if title := strings.TrimSpace(record.OriginalTitle); record.TMDBID > 0 && title != "" {
		item.OriginalTitle = &title
	}
	if record.TMDBID > 0 && len(record.Directors) > 0 {
		item.Directors = append([]Director{}, record.Directors...)
	}
	if language := confirmedOriginalLanguage(record.TMDBID, record.OriginalLanguage); language != "" {
		item.OriginalLanguage = &language
	}
	if record.FrenchReleaseDate != "" {
		value := record.FrenchReleaseDate
		item.FrenchReleaseDate = &value
	}
	if record.PosterURL != "" {
		value := record.PosterURL
		item.PosterURL = &value
	}
	if record.Overview != "" {
		value := record.Overview
		item.Overview = &value
	}
	if record.ReleaseDate != "" {
		value := record.ReleaseDate
		item.ReleaseDate = &value
	}
	if record.TMDBID > 0 {
		value := record.TMDBID
		item.TMDBID = &value
		if wikidata.ValidMetacriticID(record.MetacriticID) {
			value := record.MetacriticID
			item.MetacriticID = &value
		}
		if record.SensCritiqueID > 0 {
			value := record.SensCritiqueID
			item.SensCritiqueID = &value
		}
		if validIMDBID(record.IMDBID) {
			value := record.IMDBID
			item.IMDBID = &value
		}
	}
	source := record.TrailerSource
	if source == "" {
		source = "tmdb"
	}
	if record.TrailerVFYouTubeKey == "" && record.TrailerVOYouTubeKey == "" {
		item.Trailer = cloneTrailer(record.Trailer)
	}
	if record.TrailerVFYouTubeKey != "" {
		item.Trailer = trailer.YouTube(record.TrailerVFYouTubeKey, source)
		value := record.TrailerVFYouTubeKey
		item.TrailerVFYouTubeKey = &value
	}
	if record.TrailerVOYouTubeKey != "" {
		if item.Trailer == nil {
			item.Trailer = trailer.YouTube(record.TrailerVOYouTubeKey, source)
		}
		value := record.TrailerVOYouTubeKey
		item.TrailerVOYouTubeKey = &value
	}
	return item
}

// A canonical catalog entry wins even when its language is unknown.
func movieOriginalLanguage(view *SnapshotView, record MovieRecord) string {
	if position, ok := view.publicMovieByID[record.PublicMovieID]; ok {
		movie := view.data.PublicMovies[position]
		return confirmedOriginalLanguage(movie.TMDBID, movie.OriginalLanguage)
	}
	if record.Enrichment != nil {
		return confirmedOriginalLanguage(record.Enrichment.TMDBID, record.Enrichment.OriginalLanguage)
	}
	return ""
}

func confirmedOriginalLanguage(tmdbID int64, language string) string {
	if tmdbID <= 0 || invalidOriginalLanguage(tmdbID, language) {
		return ""
	}
	return language
}

func materializeMovieMedia(view *SnapshotView, record MovieRecord) (*string, *string) {
	if position, ok := view.publicMovieByID[record.PublicMovieID]; ok {
		movie := view.data.PublicMovies[position]
		var poster, backdrop *string
		if movie.PosterURL != "" {
			value := movie.PosterURL
			poster = &value
		}
		if movie.BackdropURL != "" {
			value := movie.BackdropURL
			backdrop = &value
		}
		return poster, backdrop
	}
	var poster *string
	if record.PosterURL != "" {
		value := record.PosterURL
		poster = &value
	}
	var backdrop *string
	if record.Enrichment != nil {
		if record.Enrichment.TMDBID > 0 && record.Enrichment.PosterURL != "" {
			value := record.Enrichment.PosterURL
			poster = &value
		}
		if validTMDBBackdropURL(record.Enrichment.BackdropURL) {
			value := record.Enrichment.BackdropURL
			backdrop = &value
		}
	}
	return poster, backdrop
}

func legacyPublicMovieSlug(record MovieRecord) string {
	if record.LocalMovieID > 0 {
		return "local-film-" + strconv.FormatInt(record.LocalMovieID, 10)
	}
	if record.Enrichment != nil && record.Enrichment.TMDBID > 0 {
		return "tmdb-film-" + strconv.FormatInt(record.Enrichment.TMDBID, 10)
	}
	return record.Slug
}
