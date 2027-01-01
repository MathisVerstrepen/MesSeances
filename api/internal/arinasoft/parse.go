package arinasoft

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"messeances/api/internal/markup"
	"messeances/api/internal/schedule"
)

// ErrShape reports a page that does not match the ticketing site.
var ErrShape = errors.New("invalid ArinaSoft page structure")

var (
	filmLink  = regexp.MustCompile(`^film_detail\.php\?id_film=([1-9][0-9]{0,18})$`)
	sessionID = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
	// « 20:30 », « 18:00 (VO) »
	sessionTime = regexp.MustCompile(`^([0-9]{1,2}):([0-9]{2})(?: ?\(([^()]+)\))?$`)
	// « Vendredi 1 Janvier 2027 », without a space after a day name on its own line
	longDate = regexp.MustCompile(`([0-9]{1,2}) (\p{L}+) ([0-9]{4})$`)
	months   = []string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}
)

type film struct {
	id, title, poster string
	directors         []string
	runtime           int
	// stage is set for a live show, the only entries with a genre (THEATRE,
	// CONCERT, HUMOUR).
	stage bool
	weeks []week
	// days are those the programme already shows.
	days     []string
	sessions []session
}

// week is a week of sessions a film page offers, from its first to its last day,
// which is empty when the page does not write it as a date.
type week struct{ from, to string }

type session struct {
	id, date string
	start    time.Time
	threeD   bool
	language schedule.Language
	version  string
}

// complete reports whether the site wrote a page to its end: it stops in the
// middle of one, still answering 200, when it fails on a film.
func complete(body []byte) bool { return bytes.Contains(body, []byte("</html>")) }

// parseProgramme reads the films of a site and their first week of sessions. The
// home page of some sites is the same list, without any session.
func parseProgramme(body []byte, location *time.Location) ([]film, error) {
	if !complete(body) {
		return nil, fmt.Errorf("%w: programme cut off", ErrShape)
	}
	root, err := markup.Parse(body)
	if err != nil {
		return nil, err
	}
	if markup.First(root, markup.Classed("page-heading")) == nil {
		return nil, fmt.Errorf("%w: programme", ErrShape)
	}
	var films []film
	count := 0
	for _, item := range markup.All(root, markup.Classed("movie")) {
		f, err := parseFilm(item, location)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(films, func(other film) bool { return other.id == f.id }) {
			return nil, fmt.Errorf("%w: film listed twice", ErrShape)
		}
		films = append(films, f)
		count += len(f.sessions)
	}
	if count != len(markup.All(root, isSession)) {
		return nil, fmt.Errorf("%w: sessions outside a film", ErrShape)
	}
	return films, nil
}

func parseFilm(item *html.Node, location *time.Location) (film, error) {
	title := markup.First(item, markup.Classed("movie__title"))
	if title == nil {
		return film{}, fmt.Errorf("%w: film", ErrShape)
	}
	id := filmLink.FindStringSubmatch(markup.Attr(title, "href"))
	f := film{title: markup.Text(title), runtime: markup.Minutes(markup.Text(markup.First(item, markup.Classed("movie__time"))))}
	if id == nil || f.title == "" {
		return film{}, fmt.Errorf("%w: film", ErrShape)
	}
	f.id = id[1]
	for _, option := range markup.All(item, markup.Classed("movie__option")) {
		label, value, _ := strings.Cut(markup.Text(option), ":")
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(label) {
		case "Réalisateur":
			if !strings.EqualFold(value, "undefined") {
				f.directors = schedule.SplitDirectors(value)
			}
		case "Genre":
			f.stage = value != ""
		}
	}
	if image := markup.First(markup.First(item, markup.Classed("movie__images")), markup.Tagged("img")); image != nil {
		if poster := markup.Attr(image, "src"); schedule.ValidArinasoftPosterURL(poster) {
			f.poster = poster
		}
	}
	err := f.readSessions(item, item, location)
	return f, err
}

// readSessions reads the weeks n offers, and the first one from its tables.
func (f *film) readSessions(n, tables *html.Node, location *time.Location) error {
	for _, option := range markup.All(n, markup.Tagged("option")) {
		w := week{from: markup.Attr(option, "value"), to: parseDate(markup.Text(option))}
		if _, err := time.Parse(time.DateOnly, w.from); err != nil {
			return fmt.Errorf("%w: week", ErrShape)
		}
		f.weeks = append(f.weeks, w)
	}
	var err error
	f.sessions, f.days, err = parseSessions(tables, location)
	return err
}

// readPage reads the weeks and the first sessions of a film from its own page.
func (f *film) readPage(body []byte, location *time.Location) error {
	root, err := markup.Parse(body)
	if err != nil {
		return err
	}
	// The page also has the table of the basket.
	tables := markup.First(root, func(n *html.Node) bool { return markup.Attr(n, "id") == "yourdiv" })
	if tables == nil {
		return fmt.Errorf("%w: film page", ErrShape)
	}
	if !complete(body) {
		// The site fails on a film without any session left: it offers no week,
		// and dates the first day from a missing session.
		first := markup.First(tables, isCell)
		if len(markup.All(root, markup.Tagged("option"))) > 0 || len(markup.All(root, isSession)) > 0 || first == nil || parseDate(markup.Text(first)) != "1970-01-01" {
			return fmt.Errorf("%w: film page cut off", ErrShape)
		}
		return nil
	}
	if err := f.readSessions(root, tables, location); err != nil {
		return err
	}
	if len(f.days) == 0 || len(f.sessions) != len(markup.All(root, isSession)) {
		return fmt.Errorf("%w: film page sessions", ErrShape)
	}
	return nil
}

func parseWeek(body []byte, location *time.Location) ([]session, error) {
	root, err := markup.Parse(body)
	if err != nil {
		return nil, err
	}
	sessions, days, err := parseSessions(root, location)
	if err == nil && len(days) == 0 {
		return nil, fmt.Errorf("%w: week without days", ErrShape)
	}
	return sessions, err
}

func isCell(n *html.Node) bool { return n.Data == "td" || n.Data == "th" }

// parseDays reads the consecutive days heading a table. The site writes
// « Aujourd'hui » for the current one, which the others place.
func parseDays(cells []*html.Node) ([]string, error) {
	var first time.Time
	for i, cell := range cells {
		if day, err := time.Parse(time.DateOnly, parseDate(markup.Text(cell))); err == nil {
			first = day.AddDate(0, 0, -i)
			break
		}
	}
	days := make([]string, len(cells))
	for i, cell := range cells {
		days[i] = first.AddDate(0, 0, i).Format(time.DateOnly)
		if label := markup.Text(cell); first.IsZero() || label != "Aujourd'hui" && parseDate(label) != days[i] {
			return nil, fmt.Errorf("%w: days", ErrShape)
		}
	}
	return days, nil
}

func isSession(n *html.Node) bool { return n.Data == "a" && markup.Attr(n, "data-seance") != "" }

// parseSessions reads tables whose first row holds the days, and whose cells
// hold the sessions of each day.
func parseSessions(n *html.Node, location *time.Location) ([]session, []string, error) {
	var sessions []session
	var days []string
	for _, table := range markup.All(n, markup.Tagged("table")) {
		rows := markup.All(table, markup.Tagged("tr"))
		if len(rows) == 0 {
			continue
		}
		columns, err := parseDays(markup.All(rows[0], isCell))
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows[1:] {
			for column, cell := range markup.All(row, isCell) {
				for _, link := range markup.All(cell, isSession) {
					if column >= len(columns) {
						return nil, nil, fmt.Errorf("%w: session without a day", ErrShape)
					}
					s, err := parseSession(link, columns[column], location)
					if err != nil {
						return nil, nil, err
					}
					sessions = append(sessions, s)
				}
			}
		}
		days = append(days, columns...)
	}
	if len(sessions) != len(markup.All(n, isSession)) {
		return nil, nil, fmt.Errorf("%w: sessions outside a day", ErrShape)
	}
	return sessions, days, nil
}

func parseSession(link *html.Node, date string, location *time.Location) (session, error) {
	id, m := markup.Attr(link, "data-seance"), sessionTime.FindStringSubmatch(markup.Text(link))
	if !sessionID.MatchString(id) || m == nil {
		return session{}, fmt.Errorf("%w: session", ErrShape)
	}
	start, ok := schedule.SessionStart(date, m[1], m[2], location)
	if !ok {
		return session{}, fmt.Errorf("%w: session", ErrShape)
	}
	// The HTML parser lowercases data-Type3D.
	s := session{id: id, date: date, start: start, threeD: markup.Attr(link, "data-type3d") == "1"}
	// The sites mark the sessions in original version, always subtitled. The
	// others are in French; an unknown mark leaves the version unknown.
	switch strings.ToUpper(m[3]) {
	case "":
		s.language, s.version = schedule.LanguageVF, "VF"
	case "VO", "VOST", "VOSTF", "VOSTFR":
		s.language, s.version = schedule.LanguageVOSTFR, m[3]
	case "VF":
		s.language, s.version = schedule.LanguageVF, m[3]
	case "VFST", "VFSTF", "VFSTFR":
		s.language, s.version = schedule.LanguageVFSTF, m[3]
	}
	return s, nil
}

// parseDate reads the date a text ends with, empty without any.
func parseDate(value string) string {
	m := longDate.FindStringSubmatch(value)
	if m == nil {
		return ""
	}
	day, _ := strconv.Atoi(m[1])
	month := slices.Index(months, strings.ToLower(m[2])) + 1
	year, _ := strconv.Atoi(m[3])
	date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if month == 0 || date.Day() != day {
		return ""
	}
	return date.Format(time.DateOnly)
}
