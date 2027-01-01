// Package arinasoft synchronizes the cinemas whose ticketing site is made by
// ArinaSoft. Every site has the same pages: a programme listing all the films
// with their first week of sessions, and the following weeks film by film. A
// film without any session left can cut the programme off: the films are then
// read one by one from the list of the home page.
// Cinemas are configured as sync sources: a short key, the site URL, and the
// cinema name and address, which the programme does not give.
package arinasoft

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"messeances/api/internal/markup"
	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

const (
	// workers bounds the sites read at once: one server hosts them all.
	workers = 3
	// maxWeeks bounds the weeks read on one site, about 20 being usual.
	maxWeeks = 300
)

// ErrNoSources reports a synchronization without any configured cinema.
var ErrNoSources = errors.New("no ArinaSoft source is configured")

var postalCode = regexp.MustCompile(`^(?:[0-9]{5}|2[AB][0-9]{3})$`)

// Source is one configured cinema.
type Source struct {
	// Cinema is the key of the source, and Website the root of its site.
	Cinema, Website                 string
	Name, Address, PostalCode, City string
}

type Getter interface {
	Programme(ctx context.Context, website string) ([]byte, error)
	Week(ctx context.Context, website, film, day string) ([]byte, error)
	Index(ctx context.Context, website string) ([]byte, error)
	Film(ctx context.Context, website, film string) ([]byte, error)
	RequestCount() int
}

type SyncOptions struct {
	From    string
	Now     time.Time
	Sources []Source
}

type SyncSummary struct {
	Cinemas, Movies, Jobs, Requests, Showtimes int
	// Skipped counts the sessions of live shows.
	Skipped     int
	GeneratedAt time.Time
}

func validSource(s Source) bool {
	return schedule.ValidArinasoftIdentity("theater", s.Cinema) && schedule.ValidArinasoftWebsite(s.Website) && markup.Clean(s.Name) != "" && markup.Clean(s.Address) != "" && markup.Clean(s.City) != "" && postalCode.MatchString(s.PostalCode)
}

// Sync publishes every configured cinema atomically: a transport failure or an
// unrecognized page fails the snapshot.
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
		if !validSource(s) || slices.ContainsFunc(options.Sources[:i], func(o Source) bool { return o.Cinema == s.Cinema || o.Website == s.Website }) {
			return result, summary, &schedule.SourceError{Key: s.Cinema, Err: fmt.Errorf("%w: source", ErrShape)}
		}
	}
	summary.Jobs = len(options.Sources)
	programmes, err := parallel.MapOrdered(ctx, options.Sources, parallel.Options{Workers: min(workers, len(options.Sources))}, func(ctx context.Context, s Source) ([]film, error) {
		films, err := fetchFilms(ctx, getter, s.Website, location)
		if err != nil {
			return nil, &schedule.SourceError{Key: s.Cinema, Err: fmt.Errorf("cinema %s: %w", s.Cinema, err)}
		}
		return films, nil
	})
	if err != nil {
		return result, summary, err
	}

	builder := schedule.NewDatasetBuilder(schedule.ProviderArinasoft, options.From, options.Now, schedule.BuilderOptions{})
	for i, films := range programmes {
		s := options.Sources[i]
		id := theaterID(s.Cinema)
		builder.AddTheater(schedule.TheaterRecord{Provider: schedule.ProviderArinasoft, ID: id, ProviderID: s.Cinema, Slug: id, Name: markup.Clean(s.Name), Address: markup.Clean(s.Address), City: markup.Clean(s.City), PostalCode: s.PostalCode, AcceptedPasses: []string{}})
		summary.Cinemas++
		for _, f := range films {
			for _, x := range f.sessions {
				if x.date < options.From {
					continue
				}
				if f.stage {
					summary.Skipped++
					continue
				}
				showing := record(s, f, x)
				builder.MergeMovie(showing.Movie)
				builder.ExtendWindow(showing.ServiceDate)
				if err := builder.AddShowtime(showing); err != nil {
					return result, summary, &schedule.SourceError{Key: s.Cinema, Err: fmt.Errorf("cinema %s: %w", s.Cinema, err)}
				}
			}
		}
	}
	summary.Movies = builder.MovieCount()
	dataset, err := builder.Build("ArinaSoft")
	if err != nil {
		return result, summary, err
	}
	summary.Showtimes = len(dataset.Showtimes)
	return dataset, summary, nil
}

// fetchProgramme reads the films of a site with their first week of sessions.
func fetchProgramme(ctx context.Context, getter Getter, website string, location *time.Location) ([]film, error) {
	body, err := getter.Programme(ctx, website)
	if err != nil {
		return nil, err
	}
	if complete(body) {
		return parseProgramme(body, location)
	}
	// Nothing tells which films a cut programme misses, so only a home page
	// listing them all replaces it; on other sites it is no programme.
	if body, err = getter.Index(ctx, website); err != nil {
		return nil, err
	}
	films, err := parseProgramme(body, location)
	if err != nil {
		return nil, fmt.Errorf("programme cut off, home page: %w", err)
	}
	if len(films) == 0 {
		return nil, fmt.Errorf("%w: programme cut off, home page without films", ErrShape)
	}
	for i := range films {
		f := &films[i]
		if body, err = getter.Film(ctx, website, f.id); err != nil {
			return nil, err
		}
		if err := f.readPage(body, location); err != nil {
			return nil, fmt.Errorf("film %s: %w", f.id, err)
		}
	}
	return films, nil
}

// fetchFilms reads the programme of a site, then the weeks it does not show.
func fetchFilms(ctx context.Context, getter Getter, website string, location *time.Location) ([]film, error) {
	films, err := fetchProgramme(ctx, getter, website, location)
	if err != nil {
		return nil, err
	}
	read := 0
	for i := range films {
		f := &films[i]
		if f.stage {
			continue
		}
		for _, w := range f.weeks {
			// A page shows seven days, more than the end of a year's last week.
			if slices.Contains(f.days, w.from) && slices.Contains(f.days, w.to) {
				continue
			}
			if read++; read > maxWeeks {
				return nil, fmt.Errorf("%w: too many weeks", ErrShape)
			}
			body, err := getter.Week(ctx, website, f.id, w.from)
			if err != nil {
				return nil, err
			}
			sessions, err := parseWeek(body, location)
			if err != nil {
				return nil, fmt.Errorf("film %s week %s: %w", f.id, w.from, err)
			}
			for _, x := range sessions {
				if !slices.ContainsFunc(f.sessions, func(known session) bool { return known.id == x.id }) {
					f.sessions = append(f.sessions, x)
				}
			}
		}
	}
	return films, nil
}

func theaterID(cinema string) string { return string(schedule.ProviderArinasoft) + "-" + cinema }

func record(s Source, f film, x session) schedule.ShowtimeRecord {
	movie, showing := s.Cinema+"-"+f.id, s.Cinema+"-"+x.id
	format := schedule.Format2D
	if x.threeD {
		format = schedule.Format3D
	}
	r := schedule.ShowtimeRecord{
		Provider: schedule.ProviderArinasoft, ID: string(schedule.ProviderArinasoft) + "-showing-" + showing, ProviderShowingID: showing,
		TheaterID: theaterID(s.Cinema), ServiceDate: x.date, StartTime: x.start, EndTime: x.start.Add(time.Duration(f.runtime) * time.Minute),
		Movie: schedule.MovieRecord{
			Provider: schedule.ProviderArinasoft, ProviderID: movie, Slug: string(schedule.ProviderArinasoft) + "-film-" + movie,
			Title: f.title, RuntimeMinutes: f.runtime, PosterURL: f.poster, SourceDirectors: f.directors,
		},
		Language: x.language, ProviderVersion: x.version, Format: format,
		BookingURL: schedule.ArinasoftBookingURL(s.Website, f.id),
	}
	// Surprise films have no director, and not every site marks their version.
	if len(f.directors) == 0 && x.language == schedule.LanguageVF {
		r.Language, r.ProviderVersion = "", ""
	}
	return r
}
