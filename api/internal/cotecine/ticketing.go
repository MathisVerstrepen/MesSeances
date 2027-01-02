package cotecine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

// ModeTicketing reads a cinema that has no Cinegroup "seances/" page from its
// Cotecine ticketing funnel: a page listing the films on sale, then one request
// per film for its days and one per film and day for its sessions.
const ModeTicketing = "ticketing"

// ticketingWorkers bounds the requests in flight on one funnel.
const ticketingWorkers = 2

var (
	// ticketingSession is a session key: start instant, version, auditorium.
	ticketingSession = regexp.MustCompile(`^([1-9][0-9]{0,11})/([A-Z]{2,5})/([1-9][0-9]{0,9})$`)
	// ticketingLabel is a session label: clock, version, then optional
	// projection and room details ("20h00 - VOST - 4K 7.1 Grand Large").
	ticketingLabel = regexp.MustCompile(`^([0-9]{1,2}h[0-9]{2}) - (.+)$`)
	// ticketCategory matches the title of an entry selling a ticket category (VIP
	// seats, wheelchair spaces) or a festival pass ("1-PASS Hanabi 2027") for a
	// session also listed under its film.
	ticketCategory = regexp.MustCompile(`(?i)^[0-9]+-PASS\s|\s(?:VIP|\(PMR\))$`)
)

// ticketingVersions maps the funnel's version codes. "VO" sessions are shown
// as VOST on the booking pages and on the "seances/" pages.
var ticketingVersions = map[string]struct {
	language schedule.Language
	version  string
}{
	"VF":   {schedule.LanguageVF, "VF"},
	"VO":   {schedule.LanguageVOSTFR, "VOSTF"},
	"VOST": {schedule.LanguageVOSTFR, "VOSTF"},
	"VFST": {schedule.LanguageVFSTF, "VFSTF"},
}

// errNoSession is a funnel answer without any session on sale, after a second
// identical request; errTicketing is the same with the funnel's error word.
var (
	errNoSession = errors.New("no Cotecine session on sale")
	errTicketing = fmt.Errorf("%w: ticketing error", errNoSession)
)

type ticketingFilm struct{ id, title string }

// screening identifies a session among those of one cinema.
type screening struct {
	start int64
	hall  string
}

func (x session) screening() screening { return screening{x.start.Unix(), x.hall} }

// fetchTicketing reads the whole programme of one ticketing funnel.
func fetchTicketing(ctx context.Context, getter Getter, s Source, from string, now time.Time, location *time.Location) (programme, error) {
	p := programme{through: from}
	body, err := getter.Ticketing(ctx, s.Website)
	if err != nil {
		return p, err
	}
	var films []ticketingFilm
	if p.name, films, err = parseTicketing(body, s); err != nil {
		return p, err
	}
	type listing struct {
		slots   []session
		skipped int
		failed  bool
	}
	listings, err := parallel.MapOrdered(ctx, films, parallel.Options{Workers: ticketingWorkers}, func(ctx context.Context, film ticketingFilm) (listing, error) {
		var l listing
		days, err := ticketingObject(func() ([]byte, error) { return getter.TicketingDays(ctx, s.Website, film.id) })
		if errors.Is(err, errNoSession) {
			l.failed = errors.Is(err, errTicketing)
			return l, nil
		}
		if err != nil {
			return l, fmt.Errorf("film %s: %w", film.id, err)
		}
		for _, day := range slices.Sorted(maps.Keys(days)) {
			if parsed, err := time.Parse(time.DateOnly, day); err != nil || parsed.Format(time.DateOnly) != day {
				return l, fmt.Errorf("film %s: %w: day", film.id, ErrShape)
			}
			if day < from {
				continue
			}
			sessions, err := ticketingObject(func() ([]byte, error) { return getter.TicketingSessions(ctx, s.Website, film.id, day) })
			if errors.Is(err, errNoSession) {
				l.failed = l.failed || errors.Is(err, errTicketing)
				continue
			}
			if err != nil {
				return l, fmt.Errorf("film %s: %w", film.id, err)
			}
			slots, skipped, err := readSlots(sessions, s.Website, film.id, day, location)
			if err != nil {
				return l, fmt.Errorf("film %s: %w", film.id, err)
			}
			l.slots, l.skipped = append(l.slots, slots...), l.skipped+skipped
		}
		return l, nil
	})
	if err != nil {
		return p, err
	}

	// Screenings listed under their film; ticket categories only add to them.
	listed := map[screening]bool{}
	for i, l := range listings {
		if !ticketCategory.MatchString(films[i].title) {
			for _, x := range l.slots {
				listed[x.screening()] = true
			}
		}
	}
	found, failed := 0, 0
	for i, l := range listings {
		p.skipped += l.skipped
		found += len(l.slots) + l.skipped
		if l.failed {
			failed++
		}
		category, kept := ticketCategory.MatchString(films[i].title), 0
		for _, x := range l.slots {
			if x.date < from || category && listed[x.screening()] {
				continue
			}
			kept++
			p.sessions = append(p.sessions, x)
			p.through = max(p.through, x.date)
		}
		if kept > 0 {
			id := films[i].id
			p.movies = append(p.movies, schedule.MovieRecord{Provider: schedule.ProviderCotecine, ProviderID: id, Slug: string(schedule.ProviderCotecine) + "-film-" + id, Title: films[i].title})
		}
	}
	if found == 0 && failed > 1 {
		// One film may keep failing, but a funnel failing for several films
		// without selling any session is broken, not empty.
		return p, fmt.Errorf("%w: ticketing errors only", ErrShape)
	}
	if s.ProgrammePage {
		if err := addProgrammeDetails(ctx, getter, s, from, now, location, p.sessions); err != nil {
			if ctx.Err() != nil {
				return p, ctx.Err()
			}
			p.detailFailure = true
		}
	}
	return p, nil
}

// addProgrammeDetails completes the sessions of a funnel with the rooms and
// formats of the cinema's "seances/" page, which funnel labels rarely give. The
// page lists fewer films and days than the funnel: it names every session's
// room through the auditorium id, but only knows the format of its own sessions.
func addProgrammeDetails(ctx context.Context, getter Getter, s Source, from string, now time.Time, location *time.Location, sessions []session) error {
	body, err := getter.Programme(ctx, s.Website)
	if err != nil {
		return err
	}
	page, err := parseProgramme(body, s, from, now, location)
	if err != nil {
		return err
	}
	formats := map[screening]schedule.Format{}
	for _, x := range page.sessions {
		if x.hall != "" && x.format != schedule.Format2D {
			formats[x.screening()] = x.format
		}
	}
	for i, x := range sessions {
		if format, ok := formats[x.screening()]; ok {
			sessions[i].format = format
		}
	}
	nameRooms(sessions, roomNames(page.sessions))
	return nil
}

// parseTicketing reads the films on sale, without the excluded entries, and the
// cinema name. Funnels name the cinema with its city ("Studio 28 Paris").
func parseTicketing(body []byte, src Source) (string, []ticketingFilm, error) {
	doc, name, err := readPage(body, src)
	if err != nil {
		return "", nil, err
	}
	if short, ok := strings.CutSuffix(name, " "+clean(src.City)); ok && short != "" {
		name = short
	}
	selects := nodes(doc, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "select" && attr(n, "name") == "modresa_film"
	})
	if len(selects) != 1 {
		return name, nil, fmt.Errorf("%w: film list", ErrShape)
	}
	var films []ticketingFilm
	seen := map[string]bool{}
	for _, option := range nodes(selects[0], func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "option" }) {
		film := ticketingFilm{id: attr(option, "value"), title: clean(nodeText(option))}
		if film.id == "" {
			continue
		}
		if !filmID.MatchString(film.id) || film.title == "" || seen[film.id] {
			return name, nil, fmt.Errorf("%w: film option", ErrShape)
		}
		seen[film.id] = true
		if !slices.Contains(src.ExcludedFilms, film.id) {
			films = append(films, film)
		}
	}
	if len(seen) == 0 {
		return name, nil, errEmptyProgramme
	}
	return name, films, nil
}

// ticketingObject fetches a JSON object of the funnel. An answer without any
// session is asked a second time, because it removes sessions from the
// programme.
func ticketingObject(fetch func() ([]byte, error)) (map[string]string, error) {
	var none error
	for range 2 {
		body, err := fetch()
		if err != nil {
			return nil, err
		}
		switch string(bytes.TrimSpace(body)) {
		case "oups":
			none = errTicketing
			continue
		case "false", "[]":
			none = errNoSession
			continue
		}
		var object map[string]string
		if err := json.Unmarshal(body, &object); err != nil || object == nil {
			return nil, fmt.Errorf("%w: ticketing answer", ErrShape)
		}
		return object, nil
	}
	return nil, none
}

// readSlots reads the sessions of a film on a day. A session with an unknown
// version, or whose instant contradicts its label or its day, is skipped.
func readSlots(sessions map[string]string, website, film, day string, location *time.Location) ([]session, int, error) {
	var slots []session
	skipped := 0
	for _, key := range slices.Sorted(maps.Keys(sessions)) {
		m := ticketingSession.FindStringSubmatch(key)
		label := ticketingLabel.FindStringSubmatch(clean(sessions[key]))
		if m == nil || label == nil {
			return nil, 0, fmt.Errorf("%w: ticketing session", ErrShape)
		}
		seconds, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: ticketing session", ErrShape)
		}
		start := time.Unix(seconds, 0).In(location)
		// Starts before 03:00 belong to the previous service day.
		date := start.Format(time.DateOnly)
		if start.Hour() < 3 {
			date = start.AddDate(0, 0, -1).Format(time.DateOnly)
		}
		clock := label[1]
		if len(clock) == len("0h15") {
			clock = "0" + clock
		}
		version, known := ticketingVersions[m[2]]
		if !known || day != date && day != start.Format(time.DateOnly) || clock != start.Format("15h04") {
			skipped++
			continue
		}
		format := schedule.Format2D
		if slices.Contains(strings.Fields(label[2]), "3D") {
			format = schedule.Format3D
		}
		slots = append(slots, session{
			movie: film, date: date, start: start, language: version.language, version: version.version, format: format,
			booking: website + ticketingRoute + "F" + film + "/D" + key + "/",
			hall:    m[3],
		})
	}
	return slots, skipped, nil
}

func validMode(s Source) bool {
	for _, film := range s.ExcludedFilms {
		if !filmID.MatchString(film) {
			return false
		}
	}
	return s.Mode == ModeTicketing || s.Mode == "" && len(s.ExcludedFilms) == 0 && !s.ProgrammePage
}
