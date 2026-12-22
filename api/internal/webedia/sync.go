// Package webedia synchronizes independent cinemas whose Webedia Movies Pro
// site exposes the Boxoffice API. Cinemas are configured as sync sources: a
// Boxoffice theater id and the site origin.
package webedia

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"messeances/api/internal/boxoffice"
	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
	"messeances/api/internal/syncproxy"
)

const (
	movieBatchSize = 50
	workers        = 4
	// maxWindowDays bounds the requested schedule window.
	maxWindowDays = 62
)

var (
	// ErrShape reports a response that does not match the expected model.
	ErrShape = errors.New("invalid Webedia response structure")
	// ErrNoSources reports a synchronization without any configured cinema.
	ErrNoSources = errors.New("no Webedia source is configured")
)

var languageTag = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,15}$`)

// Source is one configured cinema: its Boxoffice theater id and site origin
// (https://host/).
type Source struct {
	TheaterID string
	Origin    string
}

type Getter interface {
	Get(context.Context, syncproxy.Operation, string) ([]byte, error)
	RequestCount() int
}

type SyncOptions struct {
	From    string
	Now     time.Time
	Sources []Source
}

type SyncSummary struct {
	Cinemas, Movies, Jobs, Requests, Showtimes int
	// Skipped counts sessions without a known film, language or start.
	Skipped        int
	MovieConflicts int
	GeneratedAt    time.Time
}

type theater struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	TimeZone      string `json:"timeZone"`
	PracticalInfo struct {
		Closed      bool `json:"closed"`
		Coordinates *struct {
			Latitude  *float64 `json:"latitude"`
			Longitude *float64 `json:"longitude"`
		} `json:"coordinates"`
		Location struct{ Address, City, Zip string } `json:"location"`
	} `json:"practicalInfo"`
}

type movie struct {
	ID          boxoffice.SourceID `json:"id"`
	Title       string             `json:"title"`
	Runtime     *int               `json:"runtime"`
	Poster      string             `json:"poster"`
	Genres      json.RawMessage    `json:"genres"`
	Synopsis    string             `json:"synopsis"`
	ReleaseDate *string            `json:"releaseDate"`
}

// site is everything fetched for one source.
type site struct {
	source   Source
	theater  theater
	program  map[string][]string
	movies   map[string]movie
	sessions map[string]map[string][]boxoffice.Showtime
}

// Sync publishes every configured cinema atomically: a transport failure or
// malformed response fails the snapshot. Sessions that cannot be mapped are
// skipped and counted.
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
		if !schedule.ValidWebediaIdentity("theater", s.TheaterID) || !schedule.ValidWebediaOrigin(s.Origin) || slices.ContainsFunc(options.Sources[:i], func(o Source) bool { return o.TheaterID == s.TheaterID }) {
			return result, summary, fmt.Errorf("%w: source", ErrShape)
		}
	}
	summary.Jobs = len(options.Sources)
	through := time.Date(0, 1, 1, 0, 0, 0, 0, location)
	if from, err := time.ParseInLocation(time.DateOnly, options.From, location); err == nil {
		through = from.AddDate(0, 0, maxWindowDays)
	}
	sites, err := parallel.MapOrdered(ctx, options.Sources, parallel.Options{Workers: min(workers, len(options.Sources))}, func(ctx context.Context, s Source) (site, error) {
		result, err := fetchSite(ctx, getter, s, options.From, through.Format(time.DateOnly), location)
		if err != nil {
			return site{}, fmt.Errorf("site %s: %w", s.TheaterID, err)
		}
		return result, nil
	})
	if err != nil {
		return result, summary, err
	}

	builder := schedule.NewDatasetBuilder(schedule.ProviderWebedia, options.From, options.Now, schedule.BuilderOptions{})
	// Merge every site's films first: a later site may complete a national
	// film (runtime, poster) that an earlier site published incomplete.
	for _, st := range sites {
		for _, sourceMovie := range sortedKeys(st.sessions) {
			if m, ok := movieRecord(st, sourceMovie); ok && !builder.MergeMovie(m) {
				summary.MovieConflicts++
			}
		}
	}
	for _, st := range sites {
		theaterID := string(schedule.ProviderWebedia) + "-" + st.source.TheaterID
		l := st.theater.PracticalInfo.Location
		record := schedule.TheaterRecord{Provider: schedule.ProviderWebedia, ID: theaterID, ProviderID: st.source.TheaterID, Slug: theaterID, Name: clean(st.theater.Name), Address: clean(l.Address), City: clean(l.City), PostalCode: clean(l.Zip), AcceptedPasses: []string{}}
		if c := st.theater.PracticalInfo.Coordinates; c != nil && c.Latitude != nil && c.Longitude != nil && *c.Latitude >= -90 && *c.Latitude <= 90 && *c.Longitude >= -180 && *c.Longitude <= 180 && (*c.Latitude != 0 || *c.Longitude != 0) {
			lat, lon := *c.Latitude, *c.Longitude
			record.Latitude, record.Longitude = &lat, &lon
		}
		builder.AddTheater(record)
		summary.Cinemas++
		for _, sourceMovie := range sortedKeys(st.sessions) {
			m, ok := movieRecord(st, sourceMovie)
			if !ok {
				for _, sessions := range st.sessions[sourceMovie] {
					summary.Skipped += len(sessions)
				}
				continue
			}
			// Bound to the final merged record: publication requires one
			// record per film across sites.
			m = builder.Movie(m.ProviderID)
			dates := make([]string, 0, len(st.sessions[sourceMovie]))
			for date := range st.sessions[sourceMovie] {
				dates = append(dates, date)
			}
			sort.Strings(dates)
			for _, date := range dates {
				for _, s := range st.sessions[sourceMovie][date] {
					showing, ok := showtimeRecord(st.source.TheaterID, theaterID, m, date, s, location)
					if !ok {
						summary.Skipped++
						continue
					}
					if showing.ServiceDate < options.From {
						continue
					}
					if err := builder.AddShowtime(showing); err != nil {
						// Identical session text repeated under several tags.
						summary.Skipped++
						continue
					}
					builder.ExtendWindow(showing.StartTime.Format(time.DateOnly))
				}
			}
		}
	}
	summary.Movies = builder.MovieCount()
	dataset, err := builder.Build("Webedia")
	if err != nil {
		return result, summary, err
	}
	summary.Showtimes = len(dataset.Showtimes)
	return dataset, summary, nil
}

func fetchSite(ctx context.Context, g Getter, s Source, from, through string, location *time.Location) (site, error) {
	origin := strings.TrimSuffix(s.Origin, "/")
	result := site{source: s}
	t, err := fetchTheater(ctx, g, origin, s.TheaterID)
	if err != nil {
		return result, err
	}
	result.theater = t

	body, err := g.Get(ctx, OperationProgram, boxoffice.ProgramURL(origin, s.TheaterID))
	if err != nil {
		return result, err
	}
	if result.program, err = boxoffice.ParseProgram(body, from, location); err != nil {
		return result, err
	}
	ids := make([]string, 0, len(result.program))
	last := ""
	for id, dates := range result.program {
		if len(dates) > 0 {
			ids = append(ids, id)
			last = max(last, dates[len(dates)-1])
		}
	}
	sort.Strings(ids)
	result.movies = map[string]movie{}
	result.sessions = map[string]map[string][]boxoffice.Showtime{}
	if len(ids) == 0 {
		return result, nil
	}
	for start := 0; start < len(ids); start += movieBatchSize {
		batch := ids[start:min(start+movieBatchSize, len(ids))]
		body, err := g.Get(ctx, OperationMovies, boxoffice.MoviesURL(origin, batch))
		if err != nil {
			return result, err
		}
		var movies []movie
		if boxoffice.DecodeJSON(body, &movies) != nil || movies == nil {
			return result, fmt.Errorf("%w: movies", ErrShape)
		}
		for _, m := range movies {
			result.movies[string(m.ID)] = m
		}
	}
	end := min(last, through)
	body, err = g.Get(ctx, OperationSchedule, boxoffice.ScheduleURL(origin, s.TheaterID, from, end))
	if err != nil {
		return result, err
	}
	var sessions boxoffice.Schedule
	if boxoffice.DecodeJSON(body, &sessions) != nil {
		return result, fmt.Errorf("%w: schedule", ErrShape)
	}
	container, ok := sessions[s.TheaterID]
	if !ok || len(sessions) != 1 || container.Schedule == nil {
		return result, fmt.Errorf("%w: schedule", ErrShape)
	}
	result.sessions = container.Schedule
	return result, nil
}

// fetchTheater reads the theater from the site's Gatsby catalog. The catalog
// static query hash changes when a site is rebuilt on a new theme version, so
// the known hashes are tried first and the home page data then tells which
// static queries the site currently publishes.
func fetchTheater(ctx context.Context, g Getter, origin, theaterID string) (theater, error) {
	tried := map[string]bool{}
	try := func(path string) (theater, bool, error) {
		tried[path] = true
		body, err := g.Get(ctx, OperationCinemas, origin+path)
		if err != nil {
			if notFound(err) {
				return theater{}, false, nil
			}
			return theater{}, false, err
		}
		t, ok := catalogTheater(body, theaterID)
		return t, ok, nil
	}
	for _, path := range knownCatalogPaths {
		if t, ok, err := try(path); err != nil || ok {
			return t, err
		}
	}
	body, err := g.Get(ctx, OperationCinemas, origin+boxoffice.PageDataIndexPath)
	if err != nil {
		return theater{}, err
	}
	paths, err := boxoffice.ParseStaticQueryPaths(body)
	if err != nil {
		return theater{}, fmt.Errorf("%w: page data", ErrShape)
	}
	for _, path := range paths {
		if tried[path] {
			continue
		}
		if t, ok, err := try(path); err != nil || ok {
			return t, err
		}
	}
	return theater{}, fmt.Errorf("%w: theater missing from catalog", ErrShape)
}

// knownCatalogPaths are the catalog static queries seen on Webedia sites,
// most common first.
var knownCatalogPaths = []string{boxoffice.CatalogPath, boxoffice.StaticQueryPath("2379724323")}

// catalogTheater returns the complete theater record of a static query body
// that lists theaterID; any other static query yields false.
func catalogTheater(body []byte, theaterID string) (theater, bool) {
	var catalog struct {
		Data struct{ AllTheater struct{ Nodes []theater } }
	}
	if boxoffice.DecodeJSON(body, &catalog) != nil {
		return theater{}, false
	}
	for _, t := range catalog.Data.AllTheater.Nodes {
		l := t.PracticalInfo.Location
		if t.ID == theaterID && t.TimeZone == schedule.Timezone && clean(t.Name) != "" && clean(l.Address) != "" && clean(l.City) != "" && clean(l.Zip) != "" {
			return t, true
		}
	}
	return theater{}, false
}

func notFound(err error) bool {
	var requestErr *syncproxy.RequestError
	return errors.As(err, &requestErr) && requestErr.StatusCode == http.StatusNotFound
}

// movieRecord maps a Boxoffice film; site-local "c" films are scoped by
// theater.
func movieRecord(st site, sourceID string) (schedule.MovieRecord, bool) {
	m, ok := st.movies[sourceID]
	title := clean(m.Title)
	if !ok || title == "" {
		return schedule.MovieRecord{}, false
	}
	id := sourceID
	if strings.HasPrefix(id, "c") {
		id = st.source.TheaterID + "-" + id
	}
	if !schedule.ValidWebediaIdentity("movie", id) {
		return schedule.MovieRecord{}, false
	}
	runtime := 0
	if m.Runtime != nil && *m.Runtime > 0 {
		if minutes := *m.Runtime / 60; minutes > 0 {
			if _, valid := schedule.RuntimeDuration(minutes); valid {
				runtime = minutes
			}
		}
	}
	poster := ""
	if schedule.ValidWebediaPosterURL(m.Poster) {
		poster = m.Poster
	}
	release := ""
	if m.ReleaseDate != nil && len(*m.ReleaseDate) >= 10 {
		if d, err := time.Parse(time.DateOnly, (*m.ReleaseDate)[:10]); err == nil {
			release = d.Format(time.DateOnly)
		}
	}
	overview := clean(m.Synopsis)
	if len(overview) > 10000 {
		overview = ""
	}
	return schedule.MovieRecord{Provider: schedule.ProviderWebedia, ProviderID: id, Slug: string(schedule.ProviderWebedia) + "-film-" + id, Title: title, RuntimeMinutes: runtime, PosterURL: poster, Overview: overview, ReleaseDate: release, Genres: genres(m.Genres)}, true
}

func showtimeRecord(theaterSourceID, theaterID string, m schedule.MovieRecord, date string, s boxoffice.Showtime, location *time.Location) (schedule.ShowtimeRecord, bool) {
	if strings.TrimSpace(s.ID) == "" || len(s.ID) > 4096 || strings.ContainsRune(s.ID, 0) {
		return schedule.ShowtimeRecord{}, false
	}
	start, err := boxoffice.ParseStart(s.StartsAt, location)
	if err != nil || boxoffice.ServiceDate(start) != date {
		return schedule.ShowtimeRecord{}, false
	}
	language, version, ok := normalizeVersion(s.Tags)
	if !ok {
		return schedule.ShowtimeRecord{}, false
	}
	booking := ""
	for _, entry := range s.Data.Ticketing {
		if entry.Provider == "default" && entry.Type == "DESKTOP" && len(entry.URLs) == 1 && schedule.ValidPublicHTTPSURL(entry.URLs[0]) {
			booking = entry.URLs[0]
			break
		}
	}
	room := ""
	if s.Screen != nil {
		room = clean(s.Screen.Name)
	}
	end := start
	if m.RuntimeMinutes > 0 {
		end = start.Add(time.Duration(m.RuntimeMinutes) * time.Minute)
	}
	// Exact source session text is theater-scoped; mutable metadata is excluded.
	sum := sha256.Sum256([]byte(theaterSourceID + "\x00" + s.ID))
	id := theaterSourceID + "-" + hex.EncodeToString(sum[:16])
	return schedule.ShowtimeRecord{
		Provider: schedule.ProviderWebedia, ID: string(schedule.ProviderWebedia) + "-showing-" + id, ProviderShowingID: id,
		TheaterID: theaterID, ServiceDate: date, Movie: m, StartTime: start, EndTime: end,
		Language: language, ProviderVersion: version, Format: boxoffice.NormalizeFormat(s.Tags), Room: room, BookingURL: booking,
		Labels: sessionLabels(s.Tags),
	}, true
}

// normalizeVersion maps Boxoffice localization tags like the Noé Cinémas
// connector does, without failing on unknown tags.
func normalizeVersion(tags []string) (schedule.Language, string, bool) {
	available := map[string]bool{}
	for _, tag := range tags {
		available[strings.TrimSpace(tag)] = true
	}
	for _, tag := range tags {
		if value, ok := strings.CutPrefix(tag, "Localization.Language."); ok && strings.EqualFold(value, "VOF") {
			if available["Showtime.Accessibility.OpenCaption"] {
				return schedule.LanguageVOSTFR, tag, true
			}
			return schedule.LanguageVO, tag, true
		}
	}
	switch {
	case available["Localization.Version.Original"]:
		return schedule.LanguageVOSTFR, "VOSTFR", true
	case available["Localization.Language.French"] && available["Showtime.Accessibility.OpenCaption"]:
		return schedule.LanguageVFSTF, "VFSTF", true
	case available["Localization.Language.French"] || available["Showtime.Accessibility.Dubbed"]:
		return schedule.LanguageVF, "VF", true
	}
	for _, tag := range tags {
		if value, ok := strings.CutPrefix(tag, "Localization.Language."); ok {
			value = strings.ToUpper(value)
			if value != "ALL" && languageTag.MatchString(value) {
				return schedule.Language(value), value, true
			}
		}
	}
	return "", "", false
}

// exhibitorTag is a label a cinema defines itself, BoostPos.XpEtLabels.CineRencontre
// or BoostPos.Autres.Debat; its group varies from one site to the next.
var exhibitorTag = regexp.MustCompile(`^BoostPos\.[A-Za-z]+\.([A-Za-z0-9]+)$`)

var wordBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// sessionLabels reads the session labels among the tags of one session.
func sessionLabels(tags []string) []schedule.SessionLabel {
	var labels []schedule.SessionLabel
	for _, tag := range tags {
		if match := exhibitorTag.FindStringSubmatch(tag); match != nil {
			labels = append(labels, schedule.SessionLabelsFromText(wordBoundary.ReplaceAllString(match[1], "$1 $2"), "")...)
		}
	}
	return schedule.NewSessionLabels(labels...)
}

func genres(raw json.RawMessage) []string {
	var list []string
	var text string
	if json.Unmarshal(raw, &text) == nil {
		list = strings.Split(text, ",")
	} else if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var result []string
	for _, g := range list {
		if g = clean(g); g != "" && !slices.Contains(result, g) && len(result) < 8 {
			result = append(result, g)
		}
	}
	return result
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func clean(value string) string { return strings.Join(strings.Fields(value), " ") }
