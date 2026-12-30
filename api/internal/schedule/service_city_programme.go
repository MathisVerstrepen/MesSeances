package schedule

import (
	"slices"
	"sort"
	"strings"
	"time"
)

// CityProgrammeSelection narrows a city programme to one kind of film.
type CityProgrammeSelection string

// CityProgrammeSort orders the films of a city programme.
type CityProgrammeSort string

const (
	CityProgrammeAll      CityProgrammeSelection = "all"
	CityProgrammeNew      CityProgrammeSelection = "new"
	CityProgrammeClassics CityProgrammeSelection = "classics"

	CityProgrammeSortShowtimes CityProgrammeSort = "showtimes"
	CityProgrammeSortNext      CityProgrammeSort = "next"
	CityProgrammeSortTitle     CityProgrammeSort = "title"
	CityProgrammeSortCycles    CityProgrammeSort = "cycles"
	// CityProgrammeSortRating needs CityProgrammeQuery.Ratings.
	CityProgrammeSortRating CityProgrammeSort = "rating"
)

const (
	maxCityProgrammeDays      = 7
	defaultCityProgrammeLimit = 40
	maxCityProgrammeLimit     = 400
	// A city is dense from this many cinemas, or this many classics in the
	// coming week: its films are then listed on compact rows.
	denseCityTheaters = 5
	denseCityClassics = 10
	// New films came out in France at most this many days before the period.
	cityProgrammeNewDays = 14
	// Films by one director make a cycle from this many.
	cityProgrammeCycleMovies = 3
	// Beyond these limits a dense city only counts the sessions of a film: one
	// day of Paris would otherwise weigh over a megabyte.
	maxInlinePeriodShowtimes  = 21
	maxInlineTheaterShowtimes = 6
	maxInlineDayShowtimes     = 3
	maxCityOtherMovies        = 24
	// Shorter animated films are children's programmes, not classics to go and
	// see again, however old they are.
	minAnimatedClassicMinutes = 60
)

// CityProgrammeQuery selects the films of one city over a few service dates.
type CityProgrammeQuery struct {
	Slug string
	// Date opens the period. Empty means today, or the next date with a
	// session when nothing plays over the period.
	Date string
	// Days 0 means the week, or one day with a date or a film.
	Days        int
	Selection   CityProgrammeSelection
	TheaterIDs  []string
	Language    Language
	StartAfter  string
	StartBefore string
	// ExcludedTypes removes activity, talk, stage, film_lecture or surprise.
	ExcludedTypes []string
	Sort          CityProgrammeSort
	Limit         int
	// Movie keeps one film, with all its sessions.
	Movie   string
	Ratings *MovieRatings
}

type CityProgramme struct {
	GeneratedAt    time.Time `json:"generated_at"`
	City           City      `json:"city"`
	AvailableDates []string  `json:"available_dates"`
	From           string    `json:"from"`
	Through        string    `json:"through"`
	// Compact tells that the city is dense: films whose sessions are too many
	// to list are only counted.
	Compact bool `json:"compact"`
	// UpcomingMovieCount counts the films of the coming week, whatever the
	// filters.
	UpcomingMovieCount int `json:"upcoming_movie_count"`
	// UpcomingClassicCount counts the classics of the coming week, whatever
	// the filters.
	UpcomingClassicCount int                     `json:"upcoming_classic_count"`
	Theaters             []CityProgrammeTheater  `json:"theaters"`
	Selections           CityProgrammeSelections `json:"selections"`
	ShowtimeCount        int                     `json:"showtime_count"`
	TheaterCount         int                     `json:"theater_count"`
	Total                int                     `json:"total"`
	Cycles               []CityProgrammeCycle    `json:"cycles"`
	Items                []CityProgrammeMovie    `json:"items"`
	// OtherMovies play in the city on other dates. Dense cities have none.
	OtherMovies []CityProgrammeOtherMovie `json:"other_movies"`
}

// CityProgrammeTheater is a cinema of the city. Its session count ignores the
// theater filter, so that a choice of cinemas can show every count.
type CityProgrammeTheater struct {
	Provider      Provider `json:"provider"`
	ID            string   `json:"id"`
	Slug          string   `json:"slug"`
	Name          string   `json:"name"`
	Address       string   `json:"address"`
	PostalCode    string   `json:"postal_code"`
	City          string   `json:"city"`
	ShowtimeCount int      `json:"showtime_count"`
}

type CityProgrammeSelections struct {
	All      int `json:"all"`
	New      int `json:"new"`
	Classics int `json:"classics"`
}

// CityProgrammeCycle groups the films of one director.
type CityProgrammeCycle struct {
	Director   Director `json:"director"`
	MovieCount int      `json:"movie_count"`
	TheaterIDs []string `json:"theater_ids"`
}

type CityProgrammeMovie struct {
	Movie       Movie   `json:"movie"`
	PosterURL   *string `json:"poster_url"`
	BackdropURL *string `json:"backdrop_url"`
	// ReleaseDate is the first release anywhere, FrenchReleaseDate the one in
	// French cinemas.
	ReleaseDate       *string    `json:"release_date"`
	FrenchReleaseDate *string    `json:"french_release_date"`
	Directors         []Director `json:"directors"`
	// AdvanceScreening tells that every session of the period is held before
	// the French release.
	AdvanceScreening bool `json:"advance_screening,omitempty"`
	// CycleDirectorID is the director of the cycle that lists the film.
	CycleDirectorID *int64             `json:"cycle_director_id"`
	ShowtimeCount   int                `json:"showtime_count"`
	FirstStartTime  time.Time          `json:"first_start_time"`
	LastStartTime   time.Time          `json:"last_start_time"`
	Days            []CityProgrammeDay `json:"days"`
	// Detailed tells that the theaters list every session of the period.
	Detailed bool                        `json:"detailed"`
	Theaters []CityProgrammeMovieTheater `json:"theaters"`
}

type CityProgrammeDay struct {
	Date          string `json:"date"`
	ShowtimeCount int    `json:"showtime_count"`
}

type CityProgrammeMovieTheater struct {
	ID            string `json:"id"`
	ShowtimeCount int    `json:"showtime_count"`
	// MovieURL is the film page on the cinema's own source.
	MovieURL  *string                 `json:"movie_url"`
	Showtimes []CityProgrammeShowtime `json:"showtimes"`
}

// CityProgrammeShowtime is a session without what its film already says.
type CityProgrammeShowtime struct {
	Date                   string         `json:"date"`
	Provider               Provider       `json:"provider"`
	ID                     string         `json:"id"`
	StartTime              time.Time      `json:"start_time"`
	EndTime                time.Time      `json:"end_time"`
	EstimatedEndTime       *time.Time     `json:"estimated_end_time"`
	EstimatedEndAdsMinutes *int           `json:"estimated_end_ads_minutes"`
	Language               Language       `json:"language"`
	Format                 Format         `json:"format"`
	Room                   string         `json:"room"`
	BookingURL             *string        `json:"booking_url"`
	AdvanceScreening       bool           `json:"advance_screening,omitempty"`
	Labels                 []SessionLabel `json:"labels,omitempty"`
}

type CityProgrammeOtherMovie struct {
	Slug      string  `json:"slug"`
	Title     string  `json:"title"`
	PosterURL *string `json:"poster_url"`
	NextDate  string  `json:"next_date"`
}

// cityProgrammeMovie gathers the matching sessions of one film.
type cityProgrammeMovie struct {
	item     MovieCatalogItem
	sessions []int
	classic  bool
	isNew    bool
	next     time.Time
	rank     float64
}

// CityProgramme lists the films of a city by film rather than by cinema.
func (s *Service) CityProgramme(query CityProgrammeQuery) (CityProgramme, error) {
	if err := validateCityProgrammeQuery(&query); err != nil {
		return CityProgramme{}, err
	}
	view := s.source.Snapshot()
	bucketPosition, found := view.canonicalCityBucket(query.Slug)
	if !found {
		return CityProgramme{}, &NotFoundError{Message: "Ville introuvable."}
	}
	bucket := view.cityBuckets[bucketPosition]
	now := s.now()
	local := now.In(s.location)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.location)
	dates := cityAvailableDates(view, bucket, today.Format(dateLayout))
	from, err := s.cityProgrammeStart(query, today, dates)
	if err != nil {
		return CityProgramme{}, err
	}
	starts, err := s.cityProgrammeHours(query, from)
	if err != nil {
		return CityProgramme{}, err
	}
	through := from.AddDate(0, 0, query.Days-1)
	result := CityProgramme{
		GeneratedAt: view.data.GeneratedAt, City: City{Name: bucket.city, Slug: bucket.slug}, AvailableDates: dates,
		From: from.Format(dateLayout), Through: through.Format(dateLayout),
		Theaters: make([]CityProgrammeTheater, 0, len(bucket.catalogPositions)), Cycles: []CityProgrammeCycle{}, Items: []CityProgrammeMovie{}, OtherMovies: []CityProgrammeOtherMovie{},
	}
	catalog := cityCatalog{view: view, items: make(map[string]MovieCatalogItem), excluded: query.ExcludedTypes}
	result.UpcomingMovieCount, result.UpcomingClassicCount = catalog.upcoming(bucket, today)
	result.Compact = len(bucket.catalogPositions) >= denseCityTheaters || result.UpcomingClassicCount >= denseCityClassics

	movies, playing := make(map[string]*cityProgrammeMovie), make(map[string]bool)
	newFrom := from.AddDate(0, 0, -cityProgrammeNewDays).Format(dateLayout)
	for _, position := range bucket.catalogPositions {
		theater := view.data.Theaters[position]
		entry := CityProgrammeTheater{Provider: recordProvider(theater.Provider, theater.ID), ID: theater.ID, Slug: theater.Slug, Name: theater.Name, Address: theater.Address, PostalCode: theater.PostalCode, City: theater.City}
		selected := len(query.TheaterIDs) == 0 || slices.Contains(query.TheaterIDs, theater.ID)
		for day := range query.Days {
			for _, showingPosition := range view.theaterDate[theaterDateKey{theaterID: theater.ID, date: from.AddDate(0, 0, day).Format(dateLayout)}] {
				record := view.data.Showtimes[showingPosition]
				slug := view.publicMovieSlug(record.Movie)
				if query.Movie != "" && slug != query.Movie {
					continue
				}
				item, listed := catalog.item(slug, record.Movie)
				if !listed {
					continue
				}
				playing[slug] = true
				if !matchesLanguage(record.Language, query.Language, movieOriginalLanguage(view, record.Movie)) || !starts[day].contains(record.StartTime) || !query.Ratings.keeps(item) {
					continue
				}
				entry.ShowtimeCount++
				if !selected {
					continue
				}
				movie := movies[slug]
				if movie == nil {
					movie = &cityProgrammeMovie{item: item, isNew: isNewInCity(item, newFrom, result.Through), rank: query.Ratings.rank(item)}
					movies[slug] = movie
				}
				movie.sessions = append(movie.sessions, showingPosition)
				movie.classic = movie.classic || isCityClassic(item, record)
				if !record.StartTime.Before(now) && (movie.next.IsZero() || record.StartTime.Before(movie.next)) {
					movie.next = record.StartTime
				}
			}
		}
		result.Theaters = append(result.Theaters, entry)
	}
	sort.SliceStable(result.Theaters, func(i, j int) bool {
		left, right := result.Theaters[i], result.Theaters[j]
		if left.ShowtimeCount != right.ShowtimeCount {
			return left.ShowtimeCount > right.ShowtimeCount
		}
		return compareFolded(left.Name, right.Name) < 0
	})

	selected := make([]*cityProgrammeMovie, 0, len(movies))
	theaters := make(map[string]bool)
	for _, movie := range movies {
		result.Selections.All++
		if movie.isNew {
			result.Selections.New++
		}
		if movie.classic {
			result.Selections.Classics++
		}
		if query.Selection == CityProgrammeNew && !movie.isNew || query.Selection == CityProgrammeClassics && !movie.classic {
			continue
		}
		sort.SliceStable(movie.sessions, func(i, j int) bool {
			return view.data.Showtimes[movie.sessions[i]].StartTime.Before(view.data.Showtimes[movie.sessions[j]].StartTime)
		})
		result.ShowtimeCount += len(movie.sessions)
		for _, position := range movie.sessions {
			theaters[view.data.Showtimes[position].TheaterID] = true
		}
		selected = append(selected, movie)
	}
	result.TheaterCount, result.Total = len(theaters), len(selected)
	cycles := map[string]int64{}
	if query.Sort == CityProgrammeSortCycles {
		result.Cycles, cycles = cityProgrammeCycles(view, selected)
	}
	sortCityProgramme(view, selected, query.Sort, result.Cycles, cycles)
	for _, movie := range selected[:min(query.Limit, len(selected))] {
		detailed := !result.Compact && query.Days == 1 || query.Movie != "" || cityMovieFitsInline(view, movie.sessions, query.Days)
		item := materializeCityMovie(view, movie, detailed)
		if director, ok := cycles[movie.item.Slug]; ok {
			item.CycleDirectorID = &director
		}
		result.Items = append(result.Items, item)
	}
	if !result.Compact && query.Movie == "" {
		result.OtherMovies = catalog.otherMovies(bucket, today.Format(dateLayout), playing)
	}
	return result, nil
}

const cityProgrammeSortMessage = "Le paramètre sort doit être showtimes, next, title ou cycles."

func validateCityProgrammeQuery(query *CityProgrammeQuery) error {
	if query.Days == 0 {
		query.Days = maxCityProgrammeDays
		if query.Date != "" || query.Movie != "" {
			query.Days = 1
		}
	}
	if query.Days < 1 || query.Days > maxCityProgrammeDays {
		return invalid("Le paramètre days doit être compris entre 1 et 7.")
	}
	if query.Limit == 0 {
		query.Limit = defaultCityProgrammeLimit
	}
	if query.Limit < 1 || query.Limit > maxCityProgrammeLimit {
		return invalid("Le paramètre limit doit être compris entre 1 et 400.")
	}
	switch query.Selection {
	case "":
		query.Selection = CityProgrammeAll
	case CityProgrammeAll, CityProgrammeNew, CityProgrammeClassics:
	default:
		return invalid("Le paramètre selection doit être all, new ou classics.")
	}
	switch query.Sort {
	case "":
		query.Sort = CityProgrammeSortShowtimes
	case CityProgrammeSortShowtimes, CityProgrammeSortNext, CityProgrammeSortTitle, CityProgrammeSortCycles:
	case CityProgrammeSortRating:
		if query.Ratings == nil {
			return invalid(cityProgrammeSortMessage)
		}
	default:
		return invalid(cityProgrammeSortMessage)
	}
	for _, value := range query.ExcludedTypes {
		if !slices.Contains([]string{"activity", "talk", "stage", "film_lecture", "surprise"}, value) {
			return invalid("Le paramètre exclude_types doit être une liste parmi activity, talk, stage, film_lecture et surprise.")
		}
	}
	if query.Language == "" {
		query.Language = LanguageAll
	}
	if err := validateLanguage(query.Language); err != nil {
		return err
	}
	return boundedTheaterIDs(query.TheaterIDs)
}

// cityProgrammeStart opens the period on the requested date, else on today. A
// period without any session moves on to the next date with one.
func (s *Service) cityProgrammeStart(query CityProgrammeQuery, today time.Time, dates []string) (time.Time, error) {
	if query.Date != "" {
		return s.parseDate(query.Date)
	}
	if len(dates) > 0 && dates[0] > today.AddDate(0, 0, query.Days-1).Format(dateLayout) {
		return s.parseDate(dates[0])
	}
	return today, nil
}

// clockRange keeps the sessions starting from after, included, to before,
// excluded. Zero bounds are open.
type clockRange struct{ after, before time.Time }

func (r clockRange) contains(start time.Time) bool {
	return (r.after.IsZero() || !start.Before(r.after)) && (r.before.IsZero() || start.Before(r.before))
}

func (s *Service) cityProgrammeHours(query CityProgrammeQuery, from time.Time) ([]clockRange, error) {
	ranges := make([]clockRange, query.Days)
	for day := range ranges {
		date := from.AddDate(0, 0, day)
		var err error
		if query.StartAfter != "" {
			if ranges[day].after, err = s.parseServiceClock(date, query.StartAfter, "start_after"); err != nil {
				return nil, err
			}
		}
		if query.StartBefore != "" {
			if ranges[day].before, err = s.parseServiceClock(date, query.StartBefore, "start_before"); err != nil {
				return nil, err
			}
		}
	}
	return ranges, nil
}

// cityAvailableDates lists the dates from today on with a session in the city.
func cityAvailableDates(view *SnapshotView, bucket cityBucket, today string) []string {
	dates := []string{}
	for _, position := range bucket.catalogPositions {
		for _, date := range view.data.Theaters[position].AvailableDates {
			if date >= today {
				dates = append(dates, date)
			}
		}
	}
	slices.Sort(dates)
	return slices.Compact(dates)
}

// cityCatalog materializes each film once per request.
type cityCatalog struct {
	view     *SnapshotView
	items    map[string]MovieCatalogItem
	excluded []string
}

// item returns a film and whether its type is listed.
func (c cityCatalog) item(slug string, record MovieRecord) (MovieCatalogItem, bool) {
	item, ok := c.items[slug]
	if !ok {
		item = materializeCatalogMovie(c.view, record)
		c.items[slug] = item
	}
	if item.NonFilm != nil {
		return item, !slices.Contains(c.excluded, item.NonFilm.Category)
	}
	return item, item.SpecialScreening == nil || !slices.Contains(c.excluded, string(*item.SpecialScreening))
}

// upcoming counts the films of the coming week, and the classics among them.
func (c cityCatalog) upcoming(bucket cityBucket, today time.Time) (int, int) {
	movies, classics := make(map[string]bool), make(map[string]bool)
	for _, position := range bucket.catalogPositions {
		for day := range maxCityProgrammeDays {
			for _, showing := range c.view.theaterDate[theaterDateKey{theaterID: c.view.data.Theaters[position].ID, date: today.AddDate(0, 0, day).Format(dateLayout)}] {
				record := c.view.data.Showtimes[showing]
				slug := c.view.publicMovieSlug(record.Movie)
				if classics[slug] {
					continue
				}
				if item, listed := c.item(slug, record.Movie); listed {
					movies[slug] = true
					if isCityClassic(item, record) {
						classics[slug] = true
					}
				}
			}
		}
	}
	return len(movies), len(classics)
}

// otherMovies lists the most shown films of the city that are not playing over
// the period, whatever its filters.
func (c cityCatalog) otherMovies(bucket cityBucket, today string, playing map[string]bool) []CityProgrammeOtherMovie {
	type other struct {
		CityProgrammeOtherMovie
		count int
	}
	found := make(map[string]*other)
	for _, position := range bucket.catalogPositions {
		for _, showing := range c.view.theaterShowtimes[position] {
			record := c.view.data.Showtimes[showing]
			slug := c.view.publicMovieSlug(record.Movie)
			if record.ServiceDate < today || playing[slug] || c.view.isNonFilm(slug) {
				continue
			}
			item, listed := c.item(slug, record.Movie)
			if !listed {
				continue
			}
			movie := found[slug]
			if movie == nil {
				movie = &other{CityProgrammeOtherMovie: CityProgrammeOtherMovie{Slug: item.Slug, Title: item.Title, PosterURL: item.PosterURL, NextDate: record.ServiceDate}}
				found[slug] = movie
			}
			movie.count++
			movie.NextDate = min(movie.NextDate, record.ServiceDate)
		}
	}
	movies := make([]*other, 0, len(found))
	for _, movie := range found {
		movies = append(movies, movie)
	}
	sort.Slice(movies, func(i, j int) bool {
		if movies[i].count != movies[j].count {
			return movies[i].count > movies[j].count
		}
		return movies[i].Slug < movies[j].Slug
	})
	result := make([]CityProgrammeOtherMovie, 0, min(len(movies), maxCityOtherMovies))
	for _, movie := range movies[:min(len(movies), maxCityOtherMovies)] {
		result = append(result, movie.CityProgrammeOtherMovie)
	}
	return result
}

// isCityClassic leaves out activities and children's programmes.
func isCityClassic(item MovieCatalogItem, record ShowtimeRecord) bool {
	if item.NonFilm != nil || !isClassic(item, record) {
		return false
	}
	short := item.RuntimeMinutes > 0 && item.RuntimeMinutes < minAnimatedClassicMinutes
	return !short || !slices.Contains(item.Genres, "Animation")
}

// isNewInCity goes by the French release, else by the first one.
func isNewInCity(item MovieCatalogItem, from, through string) bool {
	release := item.FrenchReleaseDate
	if release == nil {
		release = item.ReleaseDate
	}
	return item.NonFilm == nil && release != nil && *release >= from && *release <= through
}

func cityMovieFitsInline(view *SnapshotView, sessions []int, days int) bool {
	if days > 1 {
		return len(sessions) <= maxInlinePeriodShowtimes
	}
	if len(sessions) <= maxInlineDayShowtimes {
		return true
	}
	first := view.data.Showtimes[sessions[0]].TheaterID
	return len(sessions) <= maxInlineTheaterShowtimes && !slices.ContainsFunc(sessions, func(position int) bool {
		return view.data.Showtimes[position].TheaterID != first
	})
}

// cityProgrammeCycles finds the directors with several films, each film
// having that single director, and returns the director of each such film.
func cityProgrammeCycles(view *SnapshotView, movies []*cityProgrammeMovie) ([]CityProgrammeCycle, map[string]int64) {
	byDirector := make(map[int64][]*cityProgrammeMovie)
	for _, movie := range movies {
		if len(movie.item.Directors) == 1 {
			id := movie.item.Directors[0].ID
			byDirector[id] = append(byDirector[id], movie)
		}
	}
	cycles, members := []CityProgrammeCycle{}, make(map[string]int64)
	for id, films := range byDirector {
		if len(films) < cityProgrammeCycleMovies {
			continue
		}
		theaters := []string{}
		for _, movie := range films {
			members[movie.item.Slug] = id
			for _, position := range movie.sessions {
				theaters = append(theaters, view.data.Showtimes[position].TheaterID)
			}
		}
		slices.Sort(theaters)
		cycles = append(cycles, CityProgrammeCycle{Director: films[0].item.Directors[0], MovieCount: len(films), TheaterIDs: slices.Compact(theaters)})
	}
	sort.Slice(cycles, func(i, j int) bool {
		if cycles[i].MovieCount != cycles[j].MovieCount {
			return cycles[i].MovieCount > cycles[j].MovieCount
		}
		return strings.Compare(cycles[i].Director.Name, cycles[j].Director.Name) < 0
	})
	return cycles, members
}

func sortCityProgramme(view *SnapshotView, movies []*cityProgrammeMovie, order CityProgrammeSort, cycles []CityProgrammeCycle, members map[string]int64) {
	ranks := make(map[int64]int, len(cycles))
	for rank, cycle := range cycles {
		ranks[cycle.Director.ID] = rank
	}
	rank := func(movie *cityProgrammeMovie) int {
		if director, ok := members[movie.item.Slug]; ok {
			return ranks[director]
		}
		return len(cycles)
	}
	sort.Slice(movies, func(i, j int) bool {
		left, right := movies[i], movies[j]
		switch order {
		case CityProgrammeSortShowtimes:
			if len(left.sessions) != len(right.sessions) {
				return len(left.sessions) > len(right.sessions)
			}
		case CityProgrammeSortRating:
			if left.rank != right.rank {
				return left.rank > right.rank
			}
		case CityProgrammeSortCycles, CityProgrammeSortNext:
			if leftRank, rightRank := rank(left), rank(right); leftRank != rightRank {
				return leftRank < rightRank
			}
			// Films whose sessions have all started come last.
			if left.next.IsZero() != right.next.IsZero() {
				return right.next.IsZero()
			}
			if !left.next.Equal(right.next) {
				return left.next.Before(right.next)
			}
			leftStart, rightStart := view.data.Showtimes[left.sessions[0]].StartTime, view.data.Showtimes[right.sessions[0]].StartTime
			if !leftStart.Equal(rightStart) {
				return leftStart.Before(rightStart)
			}
		}
		return compareMovieCatalogTitle(left.item, right.item, false)
	})
}

func materializeCityMovie(view *SnapshotView, movie *cityProgrammeMovie, detailed bool) CityProgrammeMovie {
	first := view.data.Showtimes[movie.sessions[0]]
	poster, backdrop := materializeMovieMedia(view, first.Movie)
	release := movie.item.ReleaseDate
	if release == nil {
		release = movie.item.FrenchReleaseDate
	}
	result := CityProgrammeMovie{
		PosterURL: poster, BackdropURL: backdrop, ReleaseDate: release, FrenchReleaseDate: movie.item.FrenchReleaseDate, Directors: append([]Director{}, movie.item.Directors...),
		ShowtimeCount: len(movie.sessions), FirstStartTime: first.StartTime.UTC(), LastStartTime: view.data.Showtimes[movie.sessions[len(movie.sessions)-1]].StartTime.UTC(),
		Days: []CityProgrammeDay{}, AdvanceScreening: true, Detailed: detailed, Theaters: []CityProgrammeMovieTheater{},
	}
	result.Movie = materializeShowtime(view, first, DefaultBufferAdsMinutes).Movie
	days, theaters := make(map[string]int), make(map[string]int)
	for _, position := range movie.sessions {
		record := view.data.Showtimes[position]
		days[record.ServiceDate]++
		result.AdvanceScreening = result.AdvanceScreening && isAdvanceScreening(view, record)
		index, seen := theaters[record.TheaterID]
		if !seen {
			index = len(result.Theaters)
			theaters[record.TheaterID] = index
			result.Theaters = append(result.Theaters, CityProgrammeMovieTheater{ID: record.TheaterID, Showtimes: []CityProgrammeShowtime{}})
		}
		theater := &result.Theaters[index]
		theater.ShowtimeCount++
		if !detailed {
			continue
		}
		showtime := materializeRecord(view, record)
		if theater.MovieURL == nil {
			theater.MovieURL = showtime.MovieURL
		}
		theater.Showtimes = append(theater.Showtimes, CityProgrammeShowtime{
			Date: record.ServiceDate, Provider: showtime.Provider, ID: showtime.ID, StartTime: showtime.StartTime, EndTime: showtime.EndTime,
			EstimatedEndTime: showtime.EstimatedEndTime, EstimatedEndAdsMinutes: showtime.EstimatedEndAdsMinutes, Language: showtime.Language, Format: showtime.Format,
			Room: showtime.Room, BookingURL: showtime.BookingURL, AdvanceScreening: showtime.AdvanceScreening, Labels: showtime.Labels,
		})
	}
	for date, count := range days {
		result.Days = append(result.Days, CityProgrammeDay{Date: date, ShowtimeCount: count})
	}
	sort.Slice(result.Days, func(i, j int) bool { return result.Days[i].Date < result.Days[j].Date })
	// Cinemas showing the film most come first; the earliest session breaks ties.
	sort.SliceStable(result.Theaters, func(i, j int) bool { return result.Theaters[i].ShowtimeCount > result.Theaters[j].ShowtimeCount })
	return result
}
