package schedule

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"messeances/api/internal/moviesearch"
	"messeances/api/internal/nonfilm"
)

const movieCatalogWarningWindow = 20 * time.Minute

type catalogGroupedMovie struct {
	item                   MovieCatalogItem
	titleKey               string // normalized once: sorts compare it many times
	showtimeCount          int
	remainingShowtimeCount int
	next7DaysShowtimeCount int
	weekShowtimeCount      int
	ratingRank             float64
}

type catalogShowtimeCounts struct {
	current   int
	remaining int
	next7Days int
}

func (c catalogShowtimeCounts) plus(other catalogShowtimeCounts) catalogShowtimeCounts {
	return catalogShowtimeCounts{current: c.current + other.current, remaining: c.remaining + other.remaining, next7Days: c.next7Days + other.next7Days}
}

type catalogDateWindow struct {
	from    string
	through string
}

func (s *Service) Movies(query MovieCatalogQuery) (MovieCatalog, error) {
	page := query.Page
	if page == 0 {
		page = 1
	}
	if page < 1 {
		return MovieCatalog{}, invalid("Le paramètre page doit être un entier supérieur ou égal à 1.")
	}
	pageSize := query.PageSize
	if pageSize == 0 {
		pageSize = defaultMovieCatalogPageSize
	}
	if pageSize < 1 || pageSize > maxMovieCatalogPageSize {
		return MovieCatalog{}, invalid("Le paramètre page_size doit être un entier compris entre 1 et 100.")
	}
	view := s.source.Snapshot()
	if view == nil || query.ScreeningSummary && view.catalogOnly {
		return MovieCatalog{}, ErrNoCompleteSnapshot
	}
	result := MovieCatalog{GeneratedAt: view.data.GeneratedAt, CatalogRevision: view.catalogRevision, Items: []MovieCatalogItem{}, AvailableGenres: []string{}, AvailableDirectors: []MovieCatalogDirector{}, Page: page, PageSize: pageSize}
	if err := validateMovieCatalogSearch(query.Search); err != nil {
		return MovieCatalog{}, err
	}
	selectedGenres, err := validateMovieCatalogGenres(query.Genres)
	if err != nil {
		return MovieCatalog{}, err
	}
	selectedDirectors, err := validateMovieCatalogDirectors(query.Directors)
	if err != nil {
		return MovieCatalog{}, err
	}
	tmdbIDs, err := validateMovieCatalogTMDBIDs(query.TMDBIDs)
	if err != nil {
		return MovieCatalog{}, err
	}
	if err := validateMovieCatalogDuration(query.Duration); err != nil {
		return MovieCatalog{}, err
	}
	if err := validateExcludedScreenings(query.ExcludedScreenings); err != nil {
		return MovieCatalog{}, err
	}
	if err := validateSpecial(query.Special); err != nil {
		return MovieCatalog{}, err
	}
	now := s.now()
	result.CatalogRevision = catalogRevisionAt(view, now, s.location)
	if query.ScreeningSummary && (query.Date != nil || query.DateTo != nil) {
		return MovieCatalog{}, invalid("Le paramètre screening_summary est incompatible avec date ou date_to.")
	}
	if query.ScreeningSummary && query.Special != "" {
		return MovieCatalog{}, invalid("Le paramètre screening_summary est incompatible avec special.")
	}
	var screeningEnd *time.Time
	var week *catalogWeek
	if query.ScreeningSummary {
		window, end := s.movieScreeningWindow(now)
		result.ScreeningWindow = &window
		screeningEnd = &end
		today, _ := time.ParseInLocation(dateLayout, window.From, s.location)
		value := newCatalogWeek(view, today, window.Through)
		week = &value
	}
	dateWindow, err := s.resolveMovieCatalogDateWindow(query.Date, query.DateTo, now)
	if err != nil {
		return MovieCatalog{}, err
	}
	if query.IncludeEnded && query.CurrentlyScreened != nil && *query.CurrentlyScreened {
		return MovieCatalog{}, invalid("Le paramètre include_ended est incompatible avec currently_screened=true.")
	}
	var selectedTheaters []int
	city := strings.TrimSpace(query.City)
	if exclusiveScopes(city, query.TheaterIDs, query.Near) {
		return MovieCatalog{}, invalid(exclusiveScopesMessage)
	}
	if city != "" {
		if _, found := view.cityBucket(city); !found {
			return MovieCatalog{}, invalid("Le paramètre city ne correspond à aucune ville connue. Les slugs sont donnés par /api/v1/cities.")
		}
		selectedTheaters = view.positionsForCities([]string{city})
	}
	if query.Near != nil {
		selectedTheaters, _, err = view.nearbyTheaters(*query.Near)
		if err != nil {
			return MovieCatalog{}, err
		}
	}
	if query.TheaterIDs != nil {
		selectedTheaters, err = s.selectTheaters(view, query.TheaterIDs, "", false)
		if err != nil {
			return MovieCatalog{}, err
		}
		result.UnknownTheaters = view.unknownTheaters(query.TheaterIDs)
	}
	if query.CurrentlyScreened != nil && !*query.CurrentlyScreened && !query.IncludeEnded {
		if !query.OmitDirectorFacet {
			result.AvailableDirectors = availableMovieCatalogDirectors(view, nil, selectedDirectors)
		}
		return result, nil
	}
	search := moviesearch.Compile(query.Search)
	grouped := groupCatalogMovies(view, selectedTheaters, city != "" || query.TheaterIDs != nil || query.Near != nil, search, now, query.IncludeEnded && query.Special == "", dateWindow, query.Special, screeningEnd, week)
	grouped = excludeSpecialScreenings(grouped, query.ExcludedScreenings)
	grouped = filterCatalogMoviesByTMDBID(grouped, tmdbIDs)
	if !query.OmitGenreFacet {
		result.AvailableGenres = availableMovieCatalogGenres(grouped)
	}
	grouped = filterCatalogMovies(grouped, selectedGenres, query.Duration)
	grouped = slices.DeleteFunc(grouped, func(movie catalogGroupedMovie) bool { return !query.Ratings.keeps(movie.item) })
	if !query.OmitDirectorFacet {
		result.AvailableDirectors = availableMovieCatalogDirectors(view, grouped, selectedDirectors)
	}
	grouped = filterCatalogMoviesByDirector(grouped, selectedDirectors)
	sortMode := normalizeMovieCatalogSort(query.Sort)
	if query.Ratings != nil && query.Sort == MovieCatalogSortRating {
		sortMode = MovieCatalogSortRating
		for i := range grouped {
			grouped[i].ratingRank = query.Ratings.rank(grouped[i].item)
		}
	}
	sort.Slice(grouped, func(i, j int) bool {
		left, right := &grouped[i], &grouped[j]
		// Title searches and director filters list films with showtimes first.
		if query.IncludeEnded && (!search.Blank() || len(selectedDirectors) > 0) && (left.showtimeCount > 0) != (right.showtimeCount > 0) {
			return left.showtimeCount > 0
		}
		switch sortMode {
		case MovieCatalogSortTitleAsc:
			return titleBefore(left.titleKey, left.item.Slug, right.titleKey, right.item.Slug, false)
		case MovieCatalogSortTitleDesc:
			return titleBefore(left.titleKey, left.item.Slug, right.titleKey, right.item.Slug, true)
		case MovieCatalogSortReleaseDateDesc:
			if (left.item.ReleaseDate != nil) != (right.item.ReleaseDate != nil) {
				return left.item.ReleaseDate != nil
			}
			if left.item.ReleaseDate != nil && *left.item.ReleaseDate != *right.item.ReleaseDate {
				return *left.item.ReleaseDate > *right.item.ReleaseDate
			}
		case MovieCatalogSortRuntimeAsc:
			if left.item.RuntimeMinutes != right.item.RuntimeMinutes {
				return left.item.RuntimeMinutes < right.item.RuntimeMinutes
			}
		case MovieCatalogSortRuntimeDesc:
			if left.item.RuntimeMinutes != right.item.RuntimeMinutes {
				return left.item.RuntimeMinutes > right.item.RuntimeMinutes
			}
		case MovieCatalogSortShowtimesDesc:
			if left.showtimeCount != right.showtimeCount {
				return left.showtimeCount > right.showtimeCount
			}
		case MovieCatalogSortRating:
			if left.ratingRank != right.ratingRank {
				return left.ratingRank > right.ratingRank
			}
		}
		return titleBefore(left.titleKey, left.item.Slug, right.titleKey, right.item.Slug, false)
	})
	result.Total = len(grouped)
	if result.Total == 0 || page > (result.Total-1)/pageSize+1 {
		return result, nil
	}
	start := (page - 1) * pageSize
	end := min(start+pageSize, result.Total)
	for _, movie := range grouped[start:end] {
		item := movie.item
		if movie.showtimeCount > 0 {
			item.ShowtimeCount = movie.showtimeCount
		}
		if query.ScreeningSummary {
			item.RemainingShowtimeCount = &movie.remainingShowtimeCount
			item.Next7DaysShowtimeCount = &movie.next7DaysShowtimeCount
			item.WeekShowtimeCount = &movie.weekShowtimeCount
		}
		result.Items = append(result.Items, item)
	}
	return result, nil
}

func (s *Service) movieScreeningWindow(now time.Time) (MovieScreeningWindow, time.Time) {
	local := now.In(s.location)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.location)
	daysUntilTuesday := (int(time.Tuesday) - int(today.Weekday()) + 7) % 7
	through := today.AddDate(0, 0, daysUntilTuesday)
	return MovieScreeningWindow{AsOf: now, Timezone: Timezone, From: today.Format(dateLayout), Through: through.Format(dateLayout), DayCount: daysUntilTuesday + 1, WeekFrom: CinemaWeekStart(today).Format(dateLayout)}, through.AddDate(0, 0, 1)
}

func groupCatalogMovies(view *SnapshotView, selectedTheaters []int, theaterFilterProvided bool, search moviesearch.Query, now time.Time, includeEnded bool, dateWindow *catalogDateWindow, special SpecialFilter, screeningEnd *time.Time, week *catalogWeek) []catalogGroupedMovie {
	// This reads every session: counters are indexed by movie slot.
	counts := make([]catalogShowtimeCounts, len(view.movieBySlug))
	// Week counts include already-started sessions, so they are kept apart from
	// the current-session counters.
	weekCounts := make([]int, len(view.movieBySlug))
	// Without public movies, a search counts the sessions of the title it matches.
	var variantCounts map[string]catalogShowtimeCounts
	if len(view.data.PublicMovies) == 0 && !search.Blank() {
		variantCounts = make(map[string]catalogShowtimeCounts)
	}
	matchesSpecial := special.recordMatcher(view)
	next7DaysEnd := now.Add(7 * 24 * time.Hour)
	add := func(position int) {
		record, slot := &view.data.Showtimes[position], view.showtimeMovie[position]
		if week != nil && week.snapshotIncludes(record.ServiceDate) {
			weekCounts[slot]++
		}
		if !isCurrentMovieShowtime(record.StartTime, now) || dateWindow != nil && (record.ServiceDate < dateWindow.from || record.ServiceDate > dateWindow.through) || !matchesSpecial(slot, record) {
			return
		}
		added := catalogShowtimeCounts{current: 1}
		if screeningEnd != nil && !record.StartTime.Before(now) {
			if record.StartTime.Before(*screeningEnd) {
				added.remaining = 1
			}
			if record.StartTime.Before(next7DaysEnd) {
				added.next7Days = 1
			}
		}
		counts[slot] = counts[slot].plus(added)
		if variantCounts != nil {
			key := view.publicMovieSlug(record.Movie) + "\x00" + normalized(record.Movie.Title)
			variantCounts[key] = variantCounts[key].plus(added)
		}
	}
	var selected []bool
	if theaterFilterProvided {
		selected = make([]bool, len(view.data.Theaters))
		for _, theaterPosition := range selectedTheaters {
			selected[theaterPosition] = true
			for _, position := range view.theaterShowtimes[theaterPosition] {
				add(position)
			}
		}
	} else {
		for position := range view.data.Showtimes {
			add(position)
		}
	}
	if week != nil {
		for _, row := range view.weekHistory {
			if week.historyIncludes(row.serviceDate) && (!theaterFilterProvided || row.theater >= 0 && selected[row.theater]) {
				weekCounts[row.movie] += row.count
			}
		}
	}
	order := view.movieOrder
	if includeEnded {
		order = view.allMovieOrder
	}
	grouped := make([]catalogGroupedMovie, 0, len(order))
	for _, slug := range order {
		index := view.movieBySlug[slug]
		count := counts[index.slot]
		if !includeEnded && count.current == 0 || view.isNonFilm(slug) {
			continue
		}
		var item MovieCatalogItem
		if len(view.data.PublicMovies) > 0 {
			item = materializePublicMovie(view.data.PublicMovies[index.publicMovie])
			original := ""
			if item.OriginalTitle != nil {
				original = *item.OriginalTitle
			}
			if !search.Matches(item.Title, original) {
				continue
			}
		} else {
			position := index.firstShowtime
			if !search.Blank() {
				matched := false
				for _, variant := range index.variants {
					candidate := materializeCatalogMovie(view, view.data.Showtimes[variant.firstShowtime].Movie)
					original := ""
					if candidate.OriginalTitle != nil {
						original = *candidate.OriginalTitle
					}
					if search.Matches(candidate.Title, original) {
						position = variant.firstShowtime
						count = variantCounts[slug+"\x00"+variant.title]
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
			item = materializeCatalogMovie(view, view.data.Showtimes[position].Movie)
		}
		grouped = append(grouped, catalogGroupedMovie{item: item, titleKey: normalized(item.Title), showtimeCount: count.current, remainingShowtimeCount: count.remaining, next7DaysShowtimeCount: count.next7Days, weekShowtimeCount: weekCounts[index.slot]})
	}
	return grouped
}

const (
	// The catalog has about 60 genres, and a filter may select all of them.
	maxMovieCatalogGenres = 100
	maxMovieCatalogSearch = 200
)

func validateMovieCatalogSearch(search string) error {
	if utf8.RuneCountInString(strings.TrimSpace(search)) > maxMovieCatalogSearch {
		return invalid("Le paramètre search accepte au plus 200 caractères.")
	}
	return nil
}

func validateMovieCatalogGenres(genres []string) ([]string, error) {
	if genres == nil {
		return nil, nil
	}
	if len(genres) > maxMovieCatalogGenres {
		return nil, invalid("Le paramètre genres accepte au plus 100 genres.")
	}
	result := make([]string, 0, len(genres))
	for _, genre := range genres {
		genre = strings.TrimSpace(genre)
		if genre == "" {
			return nil, invalid("Le paramètre genres contient une valeur vide.")
		}
		duplicate := false
		for _, selected := range result {
			if strings.EqualFold(selected, genre) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			result = append(result, genre)
		}
	}
	return result, nil
}

// ValidExcludedScreenings accepts the kinds of special screenings a reader can
// leave out of the catalog and of cinema activity.
func ValidExcludedScreenings(excluded []string) bool {
	for _, value := range excluded {
		if value != string(nonfilm.KindFilmLecture) && value != string(nonfilm.KindSurprise) {
			return false
		}
	}
	return true
}

func validateExcludedScreenings(excluded []string) error {
	if !ValidExcludedScreenings(excluded) {
		return invalid("Le paramètre exclude_special_screenings doit être une liste parmi film_lecture et surprise.")
	}
	return nil
}

func excludeSpecialScreenings(movies []catalogGroupedMovie, excluded []string) []catalogGroupedMovie {
	if len(excluded) == 0 {
		return movies
	}
	return slices.DeleteFunc(movies, func(movie catalogGroupedMovie) bool {
		return movie.item.SpecialScreening != nil && slices.Contains(excluded, string(*movie.item.SpecialScreening))
	})
}

func validateMovieCatalogDuration(duration *MovieCatalogDuration) error {
	if duration == nil {
		return nil
	}
	switch *duration {
	case MovieCatalogDurationShort, MovieCatalogDurationMedium, MovieCatalogDurationLong:
		return nil
	default:
		return invalid("Le paramètre duration doit être short, medium ou long.")
	}
}

func (s *Service) resolveMovieCatalogDateWindow(date, dateTo *string, now time.Time) (*catalogDateWindow, error) {
	if date == nil {
		if dateTo != nil {
			return nil, invalid("Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD.")
		}
		return nil, nil
	}
	if dateTo != nil {
		customStart, err := time.ParseInLocation(dateLayout, *date, s.location)
		if err != nil || customStart.Format(dateLayout) != *date {
			return nil, invalid("Le paramètre date_to nécessite une date personnalisée au format YYYY-MM-DD.")
		}
	}
	today := now.In(s.location)
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, s.location)
	var from, through time.Time
	switch *date {
	case "today":
		from, through = today, today
	case "tomorrow":
		from = today.AddDate(0, 0, 1)
		through = from
	case "weekend":
		switch today.Weekday() {
		case time.Saturday:
			from, through = today, today.AddDate(0, 0, 1)
		case time.Sunday:
			from, through = today, today
		default:
			daysUntilSaturday := (int(time.Saturday) - int(today.Weekday()) + 7) % 7
			from = today.AddDate(0, 0, daysUntilSaturday)
			through = from.AddDate(0, 0, 1)
		}
	default:
		parsed, err := time.ParseInLocation(dateLayout, *date, s.location)
		if err != nil || parsed.Format(dateLayout) != *date {
			return nil, invalid("Le paramètre date doit être today, tomorrow, weekend ou respecter le format YYYY-MM-DD.")
		}
		from, through = parsed, parsed
	}
	if dateTo != nil {
		parsed, err := time.ParseInLocation(dateLayout, *dateTo, s.location)
		if err != nil || parsed.Format(dateLayout) != *dateTo {
			return nil, invalid("Le paramètre date_to doit respecter le format YYYY-MM-DD.")
		}
		through = parsed
	}
	if from.Before(today) || through.Before(today) {
		return nil, invalid("Les dates de séance ne peuvent pas être antérieures à aujourd’hui.")
	}
	if through.Before(from) {
		return nil, invalid("Le paramètre date_to doit être supérieur ou égal au paramètre date.")
	}
	return &catalogDateWindow{from: from.Format(dateLayout), through: through.Format(dateLayout)}, nil
}

func availableMovieCatalogGenres(movies []catalogGroupedMovie) []string {
	genres := make([]string, 0)
	for _, movie := range movies {
		for _, genre := range movie.item.Genres {
			if !hasPublicGenre(genres, genre) {
				genres = append(genres, genre)
			}
		}
	}
	sort.Slice(genres, func(i, j int) bool {
		if comparison := compareNormalized(genres[i], genres[j]); comparison != 0 {
			return comparison < 0
		}
		return genres[i] < genres[j]
	})
	return genres
}

func filterCatalogMovies(movies []catalogGroupedMovie, genres []string, duration *MovieCatalogDuration) []catalogGroupedMovie {
	if len(genres) == 0 && duration == nil {
		return movies
	}
	filtered := make([]catalogGroupedMovie, 0, len(movies))
	for _, movie := range movies {
		if len(genres) > 0 && !movieMatchesCatalogGenres(movie.item, genres) {
			continue
		}
		if duration != nil && !movieMatchesCatalogDuration(movie.item.RuntimeMinutes, *duration) {
			continue
		}
		filtered = append(filtered, movie)
	}
	return filtered
}

// movieMatchesCatalogGenres accepts the source spellings of older links: a
// compound genre selects the movies carrying all its parents, and a placeholder
// selects none.
func movieMatchesCatalogGenres(movie MovieCatalogItem, selected []string) bool {
	return slices.ContainsFunc(selected, func(requested string) bool {
		parents := publicGenres([]string{requested})
		return len(parents) > 0 && !slices.ContainsFunc(parents, func(parent string) bool { return !hasPublicGenre(movie.Genres, parent) })
	})
}

func movieMatchesCatalogDuration(runtime int, duration MovieCatalogDuration) bool {
	switch duration {
	case MovieCatalogDurationShort:
		return runtime > 0 && runtime < 90
	case MovieCatalogDurationMedium:
		return runtime >= 90 && runtime <= 120
	case MovieCatalogDurationLong:
		return runtime > 120
	default:
		return false
	}
}

func isCurrentMovieShowtime(start, now time.Time) bool {
	return !now.After(start.Add(movieCatalogWarningWindow))
}

func movieCurrentlyScreened(view *SnapshotView, slug string, now time.Time) bool {
	for _, date := range view.movieDates[slug] {
		for _, position := range view.movieDate[movieDateKey{slug: slug, date: date}] {
			if isCurrentMovieShowtime(view.data.Showtimes[position].StartTime, now) {
				return true
			}
		}
	}
	return false
}

func normalizeMovieCatalogSort(value MovieCatalogSort) MovieCatalogSort {
	switch value {
	case MovieCatalogSortTitleAsc, MovieCatalogSortTitleDesc, MovieCatalogSortReleaseDateDesc, MovieCatalogSortRuntimeAsc, MovieCatalogSortRuntimeDesc, MovieCatalogSortShowtimesDesc:
		return value
	default:
		return MovieCatalogSortShowtimesDesc
	}
}

func compareMovieCatalogTitle(left, right MovieCatalogItem, descending bool) bool {
	return titleBefore(normalized(left.Title), left.Slug, normalized(right.Title), right.Slug, descending)
}

// titleBefore orders normalized titles, then slugs.
func titleBefore(leftTitle, leftSlug, rightTitle, rightSlug string, descending bool) bool {
	if comparison := strings.Compare(leftTitle, rightTitle); comparison != 0 {
		if descending {
			return comparison > 0
		}
		return comparison < 0
	}
	return leftSlug < rightSlug
}

const maxMovieCatalogDirectors = 10

// One value per film of a page.
const maxMovieCatalogTMDBIDs = maxMovieCatalogPageSize

func validateMovieCatalogTMDBIDs(values []string) ([]int64, error) {
	if len(values) > maxMovieCatalogTMDBIDs {
		return nil, invalid("Le paramètre tmdb_id accepte au plus 100 identifiants.")
	}
	var result []int64
	for _, value := range values {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != value {
			return nil, invalid("Le paramètre tmdb_id doit contenir des identifiants de films TMDB séparés par des virgules.")
		}
		result = append(result, id)
	}
	return result, nil
}

func filterCatalogMoviesByTMDBID(movies []catalogGroupedMovie, ids []int64) []catalogGroupedMovie {
	if len(ids) == 0 {
		return movies
	}
	return slices.DeleteFunc(movies, func(movie catalogGroupedMovie) bool {
		return movie.item.TMDBID == nil || !slices.Contains(ids, *movie.item.TMDBID)
	})
}

func validateMovieCatalogDirectors(values []string) ([]int64, error) {
	if values == nil {
		return nil, nil
	}
	if len(values) > maxMovieCatalogDirectors {
		return nil, invalid("Le paramètre directors accepte au plus 10 réalisateurs.")
	}
	result := make([]int64, 0, len(values))
	for _, value := range values {
		id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != strings.TrimSpace(value) {
			return nil, invalid("Le paramètre directors doit contenir des identifiants de réalisateurs séparés par des virgules.")
		}
		if !slices.Contains(result, id) {
			result = append(result, id)
		}
	}
	return result, nil
}

// availableMovieCatalogDirectors counts directors of the filtered films that
// have showtimes, so ended films listed by include_ended never inflate the
// filter. A selected director stays listed, with the name found anywhere in
// the public catalog, even when none of their films currently matches.
func availableMovieCatalogDirectors(view *SnapshotView, movies []catalogGroupedMovie, selected []int64) []MovieCatalogDirector {
	result := []MovieCatalogDirector{}
	positions := map[int64]int{}
	add := func(director Director, count int) {
		if position, ok := positions[director.ID]; ok {
			result[position].MovieCount += count
			return
		}
		positions[director.ID] = len(result)
		result = append(result, MovieCatalogDirector{ID: director.ID, Name: director.Name, MovieCount: count})
	}
	for _, movie := range movies {
		if movie.showtimeCount == 0 {
			continue
		}
		for _, director := range movie.item.Directors {
			add(director, 1)
		}
	}
	for _, id := range selected {
		if _, ok := positions[id]; ok {
			continue
		}
		if director, ok := findCatalogDirector(view, id); ok {
			add(director, 0)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if comparison := compareNormalized(result[i].Name, result[j].Name); comparison != 0 {
			return comparison < 0
		}
		return result[i].ID < result[j].ID
	})
	return result
}

func findCatalogDirector(view *SnapshotView, id int64) (Director, bool) {
	for _, movie := range view.data.PublicMovies {
		if movie.TMDBID <= 0 {
			continue
		}
		for _, director := range movie.Directors {
			if director.ID == id {
				return director, true
			}
		}
	}
	return Director{}, false
}

func filterCatalogMoviesByDirector(movies []catalogGroupedMovie, selected []int64) []catalogGroupedMovie {
	if len(selected) == 0 {
		return movies
	}
	filtered := make([]catalogGroupedMovie, 0, len(movies))
	for _, movie := range movies {
		if slices.ContainsFunc(movie.item.Directors, func(director Director) bool { return slices.Contains(selected, director.ID) }) {
			filtered = append(filtered, movie)
		}
	}
	return filtered
}
