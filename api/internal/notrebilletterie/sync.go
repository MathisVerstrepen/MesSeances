// Package notrebilletterie synchronizes the cinemas of theatres and cultural
// centres sold through Notre-Billetterie (Forum Sirius): each venue has a
// "<cinema>.notre-billetterie.fr" ticketing site whose catalog lists the shows
// of a calendar in one response. Venues are configured as sync sources: that
// host name, the code of the calendar that holds the films, and the cinema name
// and address, which the catalog does not reliably give.
package notrebilletterie

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

const workers = 3

var (
	// ErrNoSources reports a synchronization without any configured cinema.
	ErrNoSources = errors.New("no Notre-Billetterie source is configured")
	// ErrAllClosed reports a synchronization where no calendar is on sale: the
	// ticketing platform changed or is down, rather than every venue at once.
	ErrAllClosed = errors.New("every Notre-Billetterie calendar is closed")
)

var postalCode = regexp.MustCompile(`^(?:[0-9]{5}|2[AB][0-9]{3})$`)

// Source is one configured cinema.
type Source struct {
	// Cinema is the host name of the ticketing site.
	Cinema                          string
	Name, Address, PostalCode, City string
	// Calendar is the code of the calendar holding the films, where {season}
	// stands for the current season (2627).
	Calendar string
	// Hall, when set, is the code of the only hall whose sessions are films;
	// the others are conferences.
	Hall string
	// FilmPages, when set, names the site that completes the films
	// (FilmPagesLaRose).
	FilmPages string
}

type Getter interface {
	Catalog(ctx context.Context, cinema, calendar string) ([]byte, error)
	FilmPage(ctx context.Context, path string) ([]byte, error)
	RequestCount() int
}

type SyncOptions struct {
	From    string
	Now     time.Time
	Sources []Source
}

type SyncSummary struct {
	Cinemas, Movies, Jobs, Requests, Showtimes int
	// Skipped counts upcoming sessions that are not open to the public.
	Skipped int
	// Closed counts cinemas without any calendar on sale, published without
	// sessions.
	Closed int
	// FilmPageFailures counts film pages that could not be read; their films
	// keep the title of the ticketing site.
	FilmPageFailures int
	GeneratedAt      time.Time
}

type programme struct {
	showtimes        []schedule.ShowtimeRecord
	skipped          int
	closed           bool
	filmPageFailures int
}

func validSource(s Source) bool {
	return schedule.ValidNotreBilletterieIdentity("theater", s.Cinema) && clean(s.Name) != "" && clean(s.Address) != "" && clean(s.City) != "" &&
		postalCode.MatchString(s.PostalCode) && validCalendar(s.Calendar) && (s.FilmPages == "" || s.FilmPages == FilmPagesLaRose)
}

// Sync publishes every configured cinema atomically: a transport failure or an
// unrecognized catalog fails the snapshot.
func Sync(ctx context.Context, getter Getter, options SyncOptions) (result schedule.Dataset, summary SyncSummary, resultErr error) {
	defer func() { summary.Requests = getter.RequestCount() }()
	summary.GeneratedAt = options.Now.UTC()
	location, err := schedule.SyncLocation(options.From)
	if err != nil {
		return result, summary, err
	}
	if len(options.Sources) == 0 {
		return result, summary, ErrNoSources
	}
	for i, s := range options.Sources {
		if !validSource(s) || slices.ContainsFunc(options.Sources[:i], func(o Source) bool { return o.Cinema == s.Cinema }) {
			return result, summary, &schedule.SourceError{Key: s.Cinema, Err: fmt.Errorf("%w: source", ErrShape)}
		}
	}
	summary.Jobs = len(options.Sources)
	programmes, err := parallel.MapOrdered(ctx, options.Sources, parallel.Options{Workers: min(workers, len(options.Sources))}, func(ctx context.Context, s Source) (programme, error) {
		p, err := fetchProgramme(ctx, getter, s, options, location)
		if err != nil {
			return programme{}, &schedule.SourceError{Key: s.Cinema, Err: fmt.Errorf("cinema %s: %w", s.Cinema, err)}
		}
		return p, nil
	})
	if err != nil {
		return result, summary, err
	}

	builder := schedule.NewDatasetBuilder(schedule.ProviderNotreBilletterie, options.From, options.Now, schedule.BuilderOptions{})
	for i, p := range programmes {
		s := options.Sources[i]
		id := theaterID(s.Cinema)
		builder.AddTheater(schedule.TheaterRecord{Provider: schedule.ProviderNotreBilletterie, ID: id, ProviderID: s.Cinema, Slug: id, Name: clean(s.Name), Address: clean(s.Address), City: clean(s.City), PostalCode: s.PostalCode, AcceptedPasses: []string{}})
		summary.Cinemas++
		summary.Skipped += p.skipped
		summary.FilmPageFailures += p.filmPageFailures
		if p.closed {
			summary.Closed++
		}
		for _, showing := range p.showtimes {
			builder.MergeMovie(showing.Movie)
			builder.ExtendWindow(showing.ServiceDate)
			if err := builder.AddShowtime(showing); err != nil {
				return result, summary, err
			}
		}
	}
	if summary.Closed == len(options.Sources) {
		return result, summary, ErrAllClosed
	}
	summary.Movies = builder.MovieCount()
	dataset, err := builder.Build("Notre-Billetterie")
	if err != nil {
		return result, summary, err
	}
	summary.Showtimes = len(dataset.Showtimes)
	return dataset, summary, nil
}

func theaterID(cinema string) string {
	return string(schedule.ProviderNotreBilletterie) + "-" + cinema
}

// fetchProgramme reads the upcoming sessions of one cinema.
func fetchProgramme(ctx context.Context, getter Getter, s Source, options SyncOptions, location *time.Location) (programme, error) {
	p := programme{closed: true}
	seen := map[string]bool{}
	for _, calendar := range calendars(s.Calendar, options.Now.In(location)) {
		body, err := getter.Catalog(ctx, s.Cinema, calendar)
		if err != nil {
			return p, err
		}
		shows, err := parseCatalog(body)
		if errors.Is(err, errClosed) {
			continue
		}
		if err != nil {
			return p, err
		}
		p.closed = false
		for _, show := range shows {
			movie := movieRecord(s.Cinema, show)
			for _, x := range show.Sessions {
				start := time.Unix(x.Start, 0).In(location)
				date := serviceDate(start)
				if date < options.From || s.Hall != "" && x.Hall.Code != s.Hall || seen[x.ID.String()] {
					continue
				}
				seen[x.ID.String()] = true
				if !x.public() {
					p.skipped++
					continue
				}
				id := s.Cinema + "-" + x.ID.String()
				showing := schedule.ShowtimeRecord{
					Provider: schedule.ProviderNotreBilletterie, ID: string(schedule.ProviderNotreBilletterie) + "-showing-" + id, ProviderShowingID: id,
					TheaterID: theaterID(s.Cinema), ServiceDate: date, Movie: movie, StartTime: start, EndTime: start, Format: schedule.Format2D,
				}
				if x.Availability != notSoldOnline {
					showing.BookingURL = schedule.NotreBilletterieBookingURL(s.Cinema, calendar, show.ID.String(), x.ID.String())
				}
				p.showtimes = append(p.showtimes, showing)
			}
		}
	}
	if s.FilmPages != FilmPagesLaRose || len(p.showtimes) == 0 {
		return p, nil
	}
	details, failures, err := laRoseDetails(ctx, getter, location)
	if err != nil {
		return p, err
	}
	p.filmPageFailures = failures
	for i, showing := range p.showtimes {
		if d, ok := details[showing.Movie.ProviderID[len(s.Cinema)+1:]]; ok {
			p.showtimes[i] = d.complete(showing)
		}
	}
	return p, nil
}

func movieRecord(cinema string, s show) schedule.MovieRecord {
	id := cinema + "-" + s.ID.String()
	return schedule.MovieRecord{Provider: schedule.ProviderNotreBilletterie, ProviderID: id, Slug: string(schedule.ProviderNotreBilletterie) + "-film-" + id, Title: clean(s.Title), Overview: overview(s.Infos)}
}

// complete adds the details of a film page to a session of the film.
func (d filmDetails) complete(s schedule.ShowtimeRecord) schedule.ShowtimeRecord {
	s.Movie.Title, s.Movie.SourceDirectors, s.Movie.RuntimeMinutes = d.title, d.directors, d.runtime
	if len(d.overview) <= maxOverview {
		s.Movie.Overview = d.overview
	}
	s.EndTime = s.StartTime.Add(time.Duration(d.runtime) * time.Minute)
	s.Language, s.ProviderVersion = d.language, d.version
	s.Labels = schedule.NewSessionLabels(d.labels(s.StartTime)...)
	return s
}

// serviceDate files a session after midnight under the previous day.
func serviceDate(start time.Time) string {
	if start.Hour() < 3 {
		start = start.AddDate(0, 0, -1)
	}
	return start.Format(time.DateOnly)
}
