// Package cinedigital synchronizes independent cinemas sold through Ciné
// Digital (Cine Office): each one has a "<cinema>.cine.boutique" ticketing
// site whose public token opens the catalogs of its "<host>.cineoffice.fr" API.
// Cinemas of one operator can share an API host, which their site names; each
// token still opens a single cinema. Cinemas are configured as sync sources:
// the host name of their site and the cinema name and address, which are not
// read from the API.
package cinedigital

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

const workers = 4

// ErrNoSources reports a synchronization without any configured cinema.
var ErrNoSources = errors.New("no Ciné Digital source is configured")

var postalCode = regexp.MustCompile(`^(?:[0-9]{5}|2[AB][0-9]{3})$`)

// Source is one configured cinema.
type Source struct {
	// Cinema is the host name of the ticketing site and the cinema of its
	// sessions.
	Cinema                          string
	Name, Address, PostalCode, City string
}

type Getter interface {
	Site(ctx context.Context, cinema string) ([]byte, error)
	Catalog(ctx context.Context, api, kind, token string) ([]byte, error)
	RequestCount() int
}

type SyncOptions struct {
	From    string
	Now     time.Time
	Sources []Source
}

type SyncSummary struct {
	Cinemas, Movies, Jobs, Requests, Showtimes int
	// Skipped counts public sessions without a known film, screen, start or
	// version.
	Skipped     int
	GeneratedAt time.Time
}

type programme struct {
	showtimes []schedule.ShowtimeRecord
	skipped   int
}

func validSource(s Source) bool {
	return schedule.ValidCinedigitalIdentity("theater", s.Cinema) && clean(s.Name) != "" && clean(s.Address) != "" && clean(s.City) != "" && postalCode.MatchString(s.PostalCode)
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
		p, err := fetchProgramme(ctx, getter, s.Cinema, location)
		if err != nil {
			return programme{}, &schedule.SourceError{Key: s.Cinema, Err: fmt.Errorf("cinema %s: %w", s.Cinema, err)}
		}
		return p, nil
	})
	if err != nil {
		return result, summary, err
	}

	builder := schedule.NewDatasetBuilder(schedule.ProviderCinedigital, options.From, options.Now, schedule.BuilderOptions{})
	for i, p := range programmes {
		s := options.Sources[i]
		id := theaterID(s.Cinema)
		builder.AddTheater(schedule.TheaterRecord{Provider: schedule.ProviderCinedigital, ID: id, ProviderID: s.Cinema, Slug: id, Name: clean(s.Name), Address: clean(s.Address), City: clean(s.City), PostalCode: s.PostalCode, AcceptedPasses: []string{}})
		summary.Cinemas++
		summary.Skipped += p.skipped
		for _, showing := range p.showtimes {
			if showing.ServiceDate < options.From {
				continue
			}
			builder.MergeMovie(showing.Movie)
			builder.ExtendWindow(showing.ServiceDate)
			if err := builder.AddShowtime(showing); err != nil {
				return result, summary, err
			}
		}
	}
	summary.Movies = builder.MovieCount()
	dataset, err := builder.Build("Ciné Digital")
	if err != nil {
		return result, summary, err
	}
	summary.Showtimes = len(dataset.Showtimes)
	return dataset, summary, nil
}

func theaterID(cinema string) string { return string(schedule.ProviderCinedigital) + "-" + cinema }

// fetchProgramme reads the sessions of one cinema. The sessions come first: a
// film added meanwhile is then still found in the later film catalog.
func fetchProgramme(ctx context.Context, getter Getter, cinema string, location *time.Location) (programme, error) {
	var p programme
	site, err := getter.Site(ctx, cinema)
	if err != nil {
		return p, err
	}
	api, token, err := siteAccess(site, cinema)
	if err != nil {
		return p, err
	}
	bodies := map[string][]byte{}
	for _, kind := range []string{"shows", "media", "screens", "mediaoptions"} {
		if bodies[kind], err = getter.Catalog(ctx, api, kind, token); err != nil {
			return p, err
		}
	}
	shows, _, err := decodeCatalog(bodies["shows"], "shows", func(s show) int64 { return s.ID })
	if err != nil {
		return p, err
	}
	_, films, err := decodeCatalog(bodies["media"], "media", func(f film) int64 { return f.ID })
	if err != nil {
		return p, err
	}
	_, screens, err := decodeCatalog(bodies["screens"], "screens", func(s screen) int64 { return s.ID })
	if err != nil {
		return p, err
	}
	_, mediaOptions, err := decodeCatalog(bodies["mediaoptions"], "mediaoptions", func(o option) int64 { return o.ID })
	if err != nil {
		return p, err
	}
	for _, s := range shows {
		if s.Cinema != cinema {
			return p, fmt.Errorf("%w: foreign session", ErrShape)
		}
		if !s.public() {
			continue
		}
		showing, ok := showtimeRecord(cinema, s, films, screens, mediaOptions, location)
		if !ok {
			p.skipped++
			continue
		}
		p.showtimes = append(p.showtimes, showing)
	}
	return p, nil
}

func showtimeRecord(cinema string, s show, films map[int64]film, screens map[int64]screen, options map[int64]option, location *time.Location) (schedule.ShowtimeRecord, bool) {
	movie, ok := movieRecord(cinema, films[s.Film.ID])
	start, okStart := parseTime(s.Start, location)
	language, version, format, known := attributes(s, options)
	room, okScreen := screens[s.Screen.ID]
	if !ok || !okStart || !known || !okScreen {
		return schedule.ShowtimeRecord{}, false
	}
	// The published end covers the first part and the film.
	firstPart := max(s.FirstPart, 0)
	end, okEnd := parseTime(s.End, location)
	if !okEnd || end.Before(start.Add(time.Duration(firstPart)*time.Minute)) {
		end = start.Add(time.Duration(firstPart+movie.RuntimeMinutes) * time.Minute)
	}
	service := start
	if start.Hour() < 3 {
		service = start.AddDate(0, 0, -1)
	}
	id := strconv.FormatInt(s.ID, 10)
	comment := clean(s.Comment)
	return schedule.ShowtimeRecord{
		Provider: schedule.ProviderCinedigital, ID: string(schedule.ProviderCinedigital) + "-showing-" + cinema + "-" + id, ProviderShowingID: cinema + "-" + id,
		TheaterID: theaterID(cinema), ServiceDate: service.Format(time.DateOnly), Movie: movie, StartTime: start, EndTime: end,
		FirstPartDurationMinutes: firstPart, Language: language, ProviderVersion: version, Format: format,
		Room: roomName(room, len(screens)), BookingURL: schedule.CinedigitalBookingURL(cinema, strconv.FormatInt(s.Film.ID, 10), id),
		Labels: schedule.NewSessionLabels(append(schedule.SessionLabelsFromText("", comment), schedule.SelectionsFromText(comment)...)...),
	}, true
}
