// Package cinemasites synchronizes cinemas that publish their programme on
// their own website only, outside any platform shared by several cinemas. Each
// site has its reader, selected by the key of the sync source, which also holds
// the cinema name and address.
package cinemasites

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

const (
	cinemaWorkers = 3
	// filmPageWorkers bounds the pages read at once on one site.
	filmPageWorkers = 3
	// maxFilmPages bounds the film pages of a site; about 20 are announced at once.
	maxFilmPages = 200
	maxOverview  = 10000
	// maxSession is the longest a session can last, from its announced end.
	maxSession = 8 * time.Hour
)

var (
	// ErrNoSources reports a synchronization without any configured cinema.
	ErrNoSources = errors.New("no cinema site is configured")
	// ErrShape reports a page that does not match the site's known structure.
	ErrShape = errors.New("invalid cinema site structure")
)

var postalCode = regexp.MustCompile(`^(?:[0-9]{5}|2[AB][0-9]{3})$`)

// Source is one configured cinema.
type Source struct {
	// Cinema is the key of the site's reader.
	Cinema                          string
	Name, Address, PostalCode, City string
}

type Getter interface {
	Page(ctx context.Context, url string) ([]byte, error)
	RequestCount() int
}

type SyncOptions struct {
	From    string
	Now     time.Time
	Sources []Source
}

type SyncSummary struct {
	Cinemas, Movies, Jobs, Requests, Showtimes int
	// FilmPageFailures counts film pages that could not be read.
	FilmPageFailures int
	GeneratedAt      time.Time
}

// session is what a reader knows of one session.
type session struct {
	// id is local to the site.
	id string
	// date is the day the site lists the session under.
	date  string
	start time.Time
	// end is zero when the site only gives the runtime.
	end      time.Time
	film     film
	language schedule.Language
	version  string
	format   schedule.Format
	room     string
	labels   []schedule.SessionLabel
}

type film struct {
	slug, title, overview string
	directors             []string
	runtime, year         int
}

type programme struct {
	sessions         []session
	filmPageFailures int
}

type reader func(ctx context.Context, getter Getter, from string, location *time.Location) (programme, error)

var readers = map[string]reader{
	schedule.CinemaSiteCosmograph: readCosmograph,
	schedule.CinemaSiteLePalace:   readLePalace,
}

func validSource(s Source) bool {
	return readers[s.Cinema] != nil && clean(s.Name) != "" && clean(s.Address) != "" && clean(s.City) != "" && postalCode.MatchString(s.PostalCode)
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
		if !validSource(s) || slices.ContainsFunc(options.Sources[:i], func(o Source) bool { return o.Cinema == s.Cinema }) {
			return result, summary, fmt.Errorf("%w: source", ErrShape)
		}
	}
	summary.Jobs = len(options.Sources)
	programmes, err := parallel.MapOrdered(ctx, options.Sources, parallel.Options{Workers: min(cinemaWorkers, len(options.Sources))}, func(ctx context.Context, s Source) (programme, error) {
		p, err := readers[s.Cinema](ctx, getter, options.From, location)
		if err != nil {
			return programme{}, fmt.Errorf("cinema %s: %w", s.Cinema, err)
		}
		return p, nil
	})
	if err != nil {
		return result, summary, err
	}

	builder := schedule.NewDatasetBuilder(schedule.ProviderCinemaSites, options.From, options.Now, schedule.BuilderOptions{})
	for i, p := range programmes {
		s := options.Sources[i]
		id := theaterID(s.Cinema)
		builder.AddTheater(schedule.TheaterRecord{Provider: schedule.ProviderCinemaSites, ID: id, ProviderID: s.Cinema, Slug: id, Name: clean(s.Name), Address: clean(s.Address), City: clean(s.City), PostalCode: s.PostalCode, AcceptedPasses: []string{}})
		summary.Cinemas++
		summary.FilmPageFailures += p.filmPageFailures
		for _, x := range p.sessions {
			if x.date < options.From {
				continue
			}
			showing := x.record(s.Cinema)
			builder.MergeMovie(showing.Movie)
			builder.ExtendWindow(showing.ServiceDate)
			if err := builder.AddShowtime(showing); err != nil {
				return result, summary, fmt.Errorf("cinema %s: %w", s.Cinema, err)
			}
		}
	}
	summary.Movies = builder.MovieCount()
	dataset, err := builder.Build("cinema sites")
	if err != nil {
		return result, summary, err
	}
	summary.Showtimes = len(dataset.Showtimes)
	return dataset, summary, nil
}

func theaterID(cinema string) string {
	return string(schedule.ProviderCinemaSites) + "-" + cinema
}

func (x session) record(cinema string) schedule.ShowtimeRecord {
	movie, showing := cinema+"-"+filmID(x.film.slug), cinema+"-"+x.id
	end := x.end
	if end.IsZero() {
		end = x.start.Add(time.Duration(x.film.runtime) * time.Minute)
	}
	return schedule.ShowtimeRecord{
		Provider: schedule.ProviderCinemaSites, ID: string(schedule.ProviderCinemaSites) + "-showing-" + showing, ProviderShowingID: showing,
		TheaterID: theaterID(cinema), ServiceDate: x.date, StartTime: x.start, EndTime: end,
		Movie: schedule.MovieRecord{
			Provider: schedule.ProviderCinemaSites, ProviderID: movie, Slug: string(schedule.ProviderCinemaSites) + "-film-" + movie,
			Title: x.film.title, RuntimeMinutes: x.film.runtime, Overview: x.film.overview, SourceDirectors: x.film.directors, SourceYear: x.film.year,
		},
		Language: x.language, ProviderVersion: x.version, Format: x.format, Room: x.room, Labels: x.labels,
		BookingURL: schedule.CinemaSiteBookingURL(cinema, x.id),
	}
}

// filmID is the slug of a film on its site, or a digest of a slug that cannot
// be an identity.
func filmID(slug string) string {
	if schedule.ValidCinemaSiteFilm(slug) {
		return slug
	}
	digest := sha256.Sum256([]byte(slug))
	return hex.EncodeToString(digest[:16])
}

// startTime is the start of a session listed under date. A start before 3:00
// belongs to the night that follows that day.
func startTime(date, hour, minute string, location *time.Location) (time.Time, bool) {
	day, err := time.ParseInLocation(time.DateOnly, date, location)
	h, errHour := strconv.Atoi(hour)
	m, errMinute := strconv.Atoi(minute)
	if err != nil || errHour != nil || errMinute != nil || h > 23 || m > 59 {
		return time.Time{}, false
	}
	if h < 3 {
		day = day.AddDate(0, 0, 1)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, location), true
}

// removed reports a page the site no longer has.
func removed(err error) bool {
	var failure *syncproxy.RequestError
	return errors.As(err, &failure) && failure.StatusCode == http.StatusNotFound
}

// language reads a version as the sites write it.
func language(version string) (schedule.Language, bool) {
	switch strings.ToUpper(version) {
	case "VF":
		return schedule.LanguageVF, true
	case "VOST", "VOSTF", "VOSTFR":
		return schedule.LanguageVOSTFR, true
	case "VFST", "VFSTF", "VFSTFR", "ST-SME":
		return schedule.LanguageVFSTF, true
	case "VO":
		return schedule.LanguageVO, true
	default:
		return "", false
	}
}
