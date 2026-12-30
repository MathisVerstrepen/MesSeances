package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"messeances/api/internal/cinemaimage"
	"messeances/api/internal/geocoding"
	"messeances/api/internal/schedule"
)

func (api *API) requireSchedule(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if api.schedule == nil || !api.schedule.HasSnapshot() {
			w.Header().Set("Cache-Control", "no-store")
			writeError(w, http.StatusServiceUnavailable, "schedule_unavailable", "Les horaires ne sont pas encore disponibles.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (api *API) timeline(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	language := schedule.LanguageAll
	if query.Has("language") {
		language = schedule.Language(query.Get("language"))
	}

	near, ok := parseNear(w, query)
	if !ok {
		return
	}

	result, err := api.schedule.Timeline(schedule.TimelineQuery{
		Date:       query.Get("date"),
		TheaterIDs: parseCSVQuery(query, "theaters"),
		Near:       near,
		Language:   language,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (api *API) theaters(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	near, ok := parseNear(w, query)
	if !ok {
		return
	}
	catalogQuery := schedule.TheaterCatalogQuery{City: query.Get("city"), Chain: schedule.Provider(query.Get("chain"))}
	if near != nil {
		api.nearbyTheaters(w, r, *near, catalogQuery)
		return
	}
	if strings.TrimSpace(catalogQuery.City) == "" && strings.TrimSpace(string(catalogQuery.Chain)) == "" {
		api.fullTheaterCatalog(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	api.writeTheaters(w, r, api.schedule.Theaters(catalogQuery))
}

func (api *API) nearbyTheaters(w http.ResponseWriter, r *http.Request, near schedule.NearQuery, query schedule.TheaterCatalogQuery) {
	w.Header().Set("Cache-Control", "no-store")
	if strings.TrimSpace(query.City) != "" {
		writeError(w, http.StatusBadRequest, "invalid_query", "Les paramètres city et near sont mutuellement exclusifs.")
		return
	}
	theaters, err := api.schedule.TheatersNear(near, query.Chain)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	api.writeTheaters(w, r, theaters)
}

func (api *API) writeTheaters(w http.ResponseWriter, r *http.Request, theaters []schedule.TheaterCatalogItem) {
	var images map[string]cinemaimage.PublicImage
	if len(theaters) > 0 {
		images = api.currentTheaterImages(r)
	}
	writeJSON(w, http.StatusOK, withTheaterImages(theaters, images))
}

// fullTheaterCatalog serves the unfiltered catalog every visitor loads from a
// per-snapshot encoded cache, with ETag revalidation and zstd/gzip encodings.
func (api *API) fullTheaterCatalog(w http.ResponseWriter, r *http.Request) {
	view := api.schedule.CatalogView()
	images := api.currentTheaterImages(r)
	entry, err := api.theaterCatalog.entry(view, images, func() []publicTheaterCatalogItem {
		return withTheaterImages(api.schedule.TheatersIn(view, schedule.TheaterCatalogQuery{}), images)
	})
	if err != nil {
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, http.StatusInternalServerError, "internal_error", "Une erreur interne est survenue.")
		return
	}
	entry.write(w, r)
}

// currentTheaterImages returns current photo metadata, or nil when photos are
// disabled or the lookup fails or exceeds its deadline.
func (api *API) currentTheaterImages(r *http.Request) map[string]cinemaimage.PublicImage {
	current, err := readTheaterImages(r.Context(), api.publicTheaterImages)
	if err != nil {
		return nil
	}
	return current
}

func readTheaterImages(ctx context.Context, controller PublicTheaterImageController) (map[string]cinemaimage.PublicImage, error) {
	if controller == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	current, err := controller.PublicImages(ctx)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil || len(current) == 0 {
		return nil, err
	}
	return current, nil
}

func withTheaterImages(theaters []schedule.TheaterCatalogItem, images map[string]cinemaimage.PublicImage) []publicTheaterCatalogItem {
	out := make([]publicTheaterCatalogItem, 0, len(theaters))
	for _, theater := range theaters {
		item := publicTheaterCatalogItem{TheaterCatalogItem: theater}
		if image, ok := images[theater.ID]; ok {
			item.Image = &image
		}
		out = append(out, item)
	}
	return out
}

type publicTheaterCatalogItem struct {
	schedule.TheaterCatalogItem
	Image *cinemaimage.PublicImage `json:"image,omitempty"`
}

type publicTheaterShowtimes struct {
	schedule.TheaterShowtimes
	Theater publicTheater `json:"theater"`
}

type publicTheater struct {
	schedule.Theater
	Image *cinemaimage.PublicImage `json:"image"`
}

func (api *API) theaterShowtimes(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	result, err := api.schedule.TheaterShowtimes(schedule.TheaterShowtimesQuery{Slug: chi.URLParam(r, "slug"), Date: query.Get("date"), DateProvided: query.Has("date")})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := publicTheaterShowtimes{TheaterShowtimes: result, Theater: publicTheater{Theater: result.Theater}}
	provider := string(result.Theater.Provider)
	id, ok := strings.CutPrefix(result.Theater.ID, provider+"-")
	if api.publicTheaterImages != nil && ok && geocoding.ValidProviderTheaterID(provider, id) {
		ctx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		defer cancel()
		image, err := api.publicTheaterImages.PublicImage(ctx, cinemaimage.Identity{Provider: provider, ProviderTheaterID: id})
		if err == nil && ctx.Err() == nil {
			out.Theater.Image = image
		} else {
			// The photo may exist: do not keep an answer without it.
			w.Header().Set("Cache-Control", "no-store")
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (api *API) cities(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, api.schedule.Cities())
}

func (api *API) city(w http.ResponseWriter, r *http.Request) {
	result, err := api.schedule.City(chi.URLParam(r, "slug"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// cityProgramme lists the films of a city by film, over one or several days.
func (api *API) cityProgramme(w http.ResponseWriter, r *http.Request) {
	api.writeCityProgramme(w, r, nil)
}

func (api *API) writeCityProgramme(w http.ResponseWriter, r *http.Request, movieRatings *schedule.MovieRatings) {
	query := r.URL.Query()
	programme := schedule.CityProgrammeQuery{
		Slug:          chi.URLParam(r, "slug"),
		Date:          query.Get("date"),
		Selection:     schedule.CityProgrammeSelection(query.Get("selection")),
		TheaterIDs:    parseCSVQuery(query, "theaters"),
		Language:      schedule.Language(query.Get("language")),
		StartAfter:    query.Get("start_after"),
		StartBefore:   query.Get("start_before"),
		ExcludedTypes: parseCSVQuery(query, "exclude_types"),
		Sort:          schedule.CityProgrammeSort(query.Get("sort")),
		Movie:         query.Get("movie"),
		Ratings:       movieRatings,
	}
	for name, target := range map[string]*int{"days": &programme.Days, "limit": &programme.Limit} {
		if !query.Has(name) {
			continue
		}
		value, err := strconv.Atoi(query.Get(name))
		if err != nil || value < 1 {
			writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre "+name+" doit être un entier positif.")
			return
		}
		*target = value
	}
	result, err := api.schedule.CityProgramme(programme)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (api *API) movies(w http.ResponseWriter, r *http.Request) {
	api.writeMovies(w, r, nil)
}

func (api *API) writeMovies(w http.ResponseWriter, r *http.Request, movieRatings *schedule.MovieRatings) {
	query := r.URL.Query()
	screeningSummary := false
	if query.Has("screening_summary") {
		rawValue := query.Get("screening_summary")
		if !strings.EqualFold(rawValue, "true") && !strings.EqualFold(rawValue, "false") {
			writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre screening_summary doit être true ou false.")
			return
		}
		screeningSummary = strings.EqualFold(rawValue, "true")
	}
	includeEnded := false
	if query.Has("include_ended") {
		rawValue := query.Get("include_ended")
		if !strings.EqualFold(rawValue, "true") && !strings.EqualFold(rawValue, "false") {
			writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre include_ended doit être true ou false.")
			return
		}
		includeEnded = strings.EqualFold(rawValue, "true")
	}
	var currentlyScreened *bool
	if query.Has("currently_screened") {
		rawValue := query.Get("currently_screened")
		if !strings.EqualFold(rawValue, "true") && !strings.EqualFold(rawValue, "false") {
			writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre currently_screened doit être true ou false.")
			return
		}
		value := strings.EqualFold(rawValue, "true")
		currentlyScreened = &value
	}

	page, ok := parsePositiveInteger(w, query, "page", "Le paramètre page doit être un entier supérieur ou égal à 1.")
	if !ok {
		return
	}
	pageSize, ok := parsePositiveInteger(w, query, "page_size", "Le paramètre page_size doit être un entier compris entre 1 et 100.")
	if !ok {
		return
	}
	var duration *schedule.MovieCatalogDuration
	if query.Has("duration") {
		value := schedule.MovieCatalogDuration(query.Get("duration"))
		duration = &value
	}
	var date *string
	if query.Has("date") {
		value := query.Get("date")
		date = &value
	}
	var dateTo *string
	if query.Has("date_to") {
		value := query.Get("date_to")
		dateTo = &value
	}
	near, ok := parseNear(w, query)
	if !ok {
		return
	}
	omitGenres, omitDirectors, ok := parseMovieCatalogFacets(query)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre facets doit valoir none ou une liste parmi genres et directors.")
		return
	}

	result, err := api.schedule.Movies(schedule.MovieCatalogQuery{
		CurrentlyScreened:  currentlyScreened,
		ScreeningSummary:   screeningSummary,
		IncludeEnded:       includeEnded,
		Search:             query.Get("search"),
		Sort:               schedule.MovieCatalogSort(query.Get("sort")),
		TheaterIDs:         parseCSVQuery(query, "theaters"),
		City:               query.Get("city"),
		Near:               near,
		TMDBIDs:            parseCSVQuery(query, "tmdb_id"),
		Genres:             parseCSVQuery(query, "genres"),
		Directors:          parseCSVQuery(query, "directors"),
		ExcludedScreenings: parseCSVQuery(query, excludedScreeningsKey),
		Special:            schedule.SpecialFilter(query.Get("special")),
		Duration:           duration,
		Date:               date,
		DateTo:             dateTo,
		Page:               page,
		PageSize:           pageSize,
		OmitGenreFacet:     omitGenres,
		OmitDirectorFacet:  omitDirectors,
		Ratings:            movieRatings,
	})
	if errors.Is(err, schedule.ErrNoCompleteSnapshot) {
		w.Header().Set("Cache-Control", "no-store")
		writeError(w, http.StatusServiceUnavailable, "schedule_unavailable", "Les horaires ne sont pas encore disponibles.")
		return
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (api *API) movie(w http.ResponseWriter, r *http.Request) {
	result, err := api.schedule.Movie(chi.URLParam(r, "slug"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (api *API) movieShowtimes(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, ok := parsePositiveInteger(w, query, "page", "Le paramètre page doit être un entier supérieur ou égal à 1.")
	if !ok {
		return
	}
	near, ok := parseNear(w, query)
	if !ok {
		return
	}
	result, err := api.schedule.MovieShowtimes(schedule.MovieShowtimesQuery{
		Slug:         chi.URLParam(r, "slug"),
		Date:         query.Get("date"),
		DateProvided: query.Has("date"),
		City:         query.Get("city"),
		TheaterIDs:   parseCSVQuery(query, "theaters"),
		Near:         near,
		Page:         page,
		Language:     schedule.Language(query.Get("language")),
		Format:       schedule.Format(query.Get("format")),
		Sort:         schedule.MovieShowtimesSort(query.Get("sort")),
		Fallback:     schedule.MovieShowtimesFallback(query.Get("fallback")),
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (api *API) searchSlot(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	language := schedule.LanguageAll
	if query.Has("language") {
		language = schedule.Language(query.Get("language"))
	}
	format := schedule.FormatAll
	if query.Has("format") {
		format = schedule.Format(query.Get("format"))
		if format == "" {
			writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre format doit être ALL, 2D, 3D, IMAX, DOLBY, SCREENX, LASER_ULTRA, 4DX, ICE ou INFINITY_VISION.")
			return
		}
	}

	buffer := schedule.DefaultBufferAdsMinutes
	if query.Has("buffer_ads") {
		rawBuffer := query.Get("buffer_ads")
		parsed, err := strconv.Atoi(rawBuffer)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre buffer_ads doit être un entier compris entre 0 et 120.")
			return
		}
		buffer = parsed
	}
	includeAds := true
	if query.Has("include_ads") {
		rawValue := query.Get("include_ads")
		if !strings.EqualFold(rawValue, "true") && !strings.EqualFold(rawValue, "false") {
			writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre include_ads doit être true ou false.")
			return
		}
		includeAds = strings.EqualFold(rawValue, "true")
	}

	near, ok := parseNear(w, query)
	if !ok {
		return
	}
	theaterIDs := parseCSVQuery(query, "theaters")
	result, err := api.schedule.SearchSlot(schedule.SlotQuery{
		City:         query.Get("city"),
		TheaterIDs:   theaterIDs,
		Near:         near,
		Date:         query.Get("date"),
		StartAfter:   query.Get("start_after"),
		FinishBefore: query.Get("finish_before"),
		BufferAds:    buffer,
		IncludeAds:   includeAds,
		Language:     language,
		Format:       format,
		Special:      schedule.SpecialFilter(query.Get("special")),
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	// The body is a bare array: a header is the only place left for this list.
	if value := unknownTheatersHeaderValue(api.schedule.UnknownTheaters(theaterIDs)); value != "" {
		w.Header().Set(unknownTheatersHeader, value)
	}
	writeJSON(w, http.StatusOK, result)
}

const (
	unknownTheatersHeader = "X-Unknown-Theaters"
	// Stays well below the 4 KiB the reverse proxy accepts for all headers.
	unknownTheatersHeaderBytes = 1024
)

// unknownTheatersHeaderValue joins the identifiers with commas, escaped because
// the client chose them, and drops those that would exceed the byte limit.
func unknownTheatersHeaderValue(ids []string) string {
	value := ""
	for _, id := range ids {
		next := url.PathEscape(id)
		if value != "" {
			next = value + "," + next
		}
		if len(next) > unknownTheatersHeaderBytes {
			break
		}
		value = next
	}
	return value
}

// parseMovieCatalogFacets reads which catalog facets to compute: absent means
// all of them, "none" none, otherwise a comma-separated list of facet names.
func parseMovieCatalogFacets(query mapQuery) (omitGenres, omitDirectors, ok bool) {
	values := parseCSVQuery(query, "facets")
	if values == nil {
		return false, false, true
	}
	if len(values) == 1 && values[0] == "none" {
		return true, true, true
	}
	omitGenres, omitDirectors = true, true
	for _, value := range values {
		switch value {
		case "genres":
			omitGenres = false
		case "directors":
			omitDirectors = false
		default:
			return false, false, false
		}
	}
	return omitGenres, omitDirectors, true
}

func parseCSVQuery(query mapQuery, key string) []string {
	if !query.Has(key) {
		return nil
	}
	parts := strings.Split(query.Get(key), ",")
	values := make([]string, len(parts))
	for i, part := range parts {
		values[i] = strings.TrimSpace(part)
	}
	return values
}

// parseNear reads near=latitude,longitude and its optional radius_km. It returns
// nil without near; the service checks the ranges.
func parseNear(w http.ResponseWriter, query mapQuery) (*schedule.NearQuery, bool) {
	if !query.Has("near") {
		if query.Has("radius_km") {
			writeError(w, http.StatusBadRequest, "invalid_query", "Le paramètre radius_km nécessite le paramètre near.")
			return nil, false
		}
		return nil, true
	}
	// An unreadable number stays NaN, which the service refuses with its range.
	number := func(value string) float64 {
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return math.NaN()
		}
		return parsed
	}
	near := schedule.NearQuery{Latitude: math.NaN(), Longitude: math.NaN(), RadiusKM: schedule.DefaultNearRadiusKM}
	if parts := strings.Split(query.Get("near"), ","); len(parts) == 2 {
		near.Latitude, near.Longitude = number(parts[0]), number(parts[1])
	}
	if query.Has("radius_km") {
		near.RadiusKM = number(query.Get("radius_km"))
	}
	return &near, true
}

type mapQuery interface {
	Get(string) string
	Has(string) bool
}

func parsePositiveInteger(w http.ResponseWriter, query mapQuery, key, message string) (int, bool) {
	if !query.Has(key) {
		return 0, true
	}
	value, err := strconv.Atoi(query.Get(key))
	if err != nil || value < 1 {
		writeError(w, http.StatusBadRequest, "invalid_query", message)
		return 0, false
	}
	return value, true
}
