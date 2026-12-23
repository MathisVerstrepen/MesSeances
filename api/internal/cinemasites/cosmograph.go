package cinemasites

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"messeances/api/internal/markup"
	"messeances/api/internal/parallel"
	"messeances/api/internal/schedule"
)

// The American Cosmograph (Toulouse) publishes its programme week by week, from
// any day. A session gives its film, start, end and room but no id, and the site
// has no booking page. The version, directors and year are on the film pages,
// which complete the programme and never decide which sessions exist.

const (
	cosmographHost = "www.american-cosmograph.fr"
	// cosmographWeeks bounds the weeks read; three are announced at once.
	cosmographWeeks = 8
)

var (
	cosmographFilm  = regexp.MustCompile(`^/([A-Za-z0-9_-]+)\.html$`)
	cosmographClock = regexp.MustCompile(`^([0-9]{1,2})h([0-9]{2})$`)
	cosmographEnd   = regexp.MustCompile(`^Fin de séance : ([0-9]{1,2})h([0-9]{2})$`)
	cosmographRoom  = regexp.MustCompile(`^salle ([1-9])$`)
)

// cosmographSubtitled tags a French film shown with French subtitles for deaf
// and hard of hearing viewers.
const cosmographSubtitled = "ST-SME"

type cosmographDetails struct {
	directors []string
	year      int
	version   string
	failed    bool
}

func readCosmograph(ctx context.Context, getter Getter, from string, location *time.Location) (programme, error) {
	var p programme
	day, err := time.ParseInLocation(time.DateOnly, from, location)
	if err != nil {
		return p, err
	}
	for week := range cosmographWeeks {
		date := day.AddDate(0, 0, 7*week).Format(time.DateOnly)
		body, err := getter.Page(ctx, "https://"+cosmographHost+"/component/progseances/?view=seances&week="+date)
		if err != nil {
			return p, err
		}
		sessions, err := parseCosmographWeek(body, location)
		if err != nil {
			return p, fmt.Errorf("week %s: %w", date, err)
		}
		if len(sessions) == 0 {
			break
		}
		p.sessions = append(p.sessions, sessions...)
	}
	var slugs []string
	index := map[string]int{}
	for _, x := range p.sessions {
		if _, ok := index[x.film.slug]; !ok {
			index[x.film.slug] = len(slugs)
			slugs = append(slugs, x.film.slug)
		}
	}
	if len(slugs) == 0 {
		return p, nil
	}
	if len(slugs) > maxFilmPages {
		return p, fmt.Errorf("%w: %d films", ErrShape, len(slugs))
	}
	details, err := parallel.MapOrdered(ctx, slugs, parallel.Options{Workers: min(filmPageWorkers, len(slugs))}, func(ctx context.Context, slug string) (cosmographDetails, error) {
		body, err := getter.Page(ctx, "https://"+cosmographHost+"/"+slug+".html")
		if ctx.Err() != nil {
			return cosmographDetails{}, ctx.Err()
		}
		if err != nil {
			return cosmographDetails{failed: true}, nil
		}
		return parseCosmographFilm(body)
	})
	if err != nil {
		return p, err
	}
	for _, d := range details {
		if d.failed {
			p.filmPageFailures++
		}
	}
	for i := range p.sessions {
		x := &p.sessions[i]
		d := details[index[x.film.slug]]
		x.film.directors, x.film.year = d.directors, d.year
		// The site only names the version of films shown with subtitles.
		if language, ok := language(d.version); ok {
			x.language, x.version = language, d.version
		}
	}
	return p, nil
}

// parseCosmographWeek reads the sessions of a week. A week without any still
// has the navigation between weeks.
func parseCosmographWeek(body []byte, location *time.Location) ([]session, error) {
	root, err := markup.Parse(body)
	if err != nil {
		return nil, err
	}
	if markup.First(root, markup.Classed("progseances-weeknav")) == nil {
		return nil, fmt.Errorf("%w: weeks", ErrShape)
	}
	var sessions []session
	items := markup.All(root, markup.Classed("progseances-thumb"))
	for _, pane := range markup.All(root, markup.Classed("progseances-daypane")) {
		date := strings.TrimPrefix(markup.Attr(pane, "id"), "day-")
		for _, item := range markup.All(pane, markup.Classed("progseances-thumb")) {
			x, err := parseCosmographSession(item, date, location)
			if err != nil {
				return nil, err
			}
			sessions = append(sessions, x)
		}
	}
	if len(sessions) != len(items) {
		return nil, fmt.Errorf("%w: sessions outside a day", ErrShape)
	}
	return sessions, nil
}

func parseCosmographSession(item *html.Node, date string, location *time.Location) (session, error) {
	link := markup.First(markup.First(item, markup.Classed("filmTitle")), markup.Tagged("a"))
	clock := cosmographClock.FindStringSubmatch(markup.Text(markup.First(markup.First(item, markup.Classed("horaire_debut")), markup.Tagged("strong"))))
	if link == nil || clock == nil {
		return session{}, fmt.Errorf("%w: session", ErrShape)
	}
	slug := cosmographFilm.FindStringSubmatch(markup.Attr(link, "href"))
	start, ok := schedule.SessionStart(date, clock[1], clock[2], location)
	if slug == nil || !ok || markup.Text(link) == "" {
		return session{}, fmt.Errorf("%w: session", ErrShape)
	}
	x := session{date: date, start: start, format: schedule.Format2D, film: film{slug: slug[1], title: markup.Text(link)}}
	room := "0"
	for _, line := range markup.All(item, markup.Tagged("div")) {
		value := markup.Text(line)
		if m := cosmographEnd.FindStringSubmatch(value); m != nil {
			x.end = endTime(start, m[1], m[2])
		}
		if runtime, ok := strings.CutPrefix(value, "Durée : "); ok {
			x.film.runtime = markup.Minutes(runtime)
		}
		if m := cosmographRoom.FindStringSubmatch(value); m != nil {
			room, x.room = m[1], "Salle "+m[1]
		}
	}
	var tags []string
	for _, tag := range markup.All(item, markup.Classed("filmTag")) {
		tags = append(tags, markup.Text(tag))
		if markup.Text(tag) == cosmographSubtitled {
			x.language, x.version = schedule.LanguageVFSTF, cosmographSubtitled
		}
	}
	x.labels = schedule.SessionLabelsFromText(strings.Join(tags, " "), "")
	// A room shows one film at a time.
	x.id = start.Format("200601021504") + room
	return x, nil
}

// endTime is the first such time after start, zero when it is not plausible.
func endTime(start time.Time, hour, minute string) time.Time {
	h, _ := strconv.Atoi(hour)
	m, _ := strconv.Atoi(minute)
	end := time.Date(start.Year(), start.Month(), start.Day(), h, m, 0, 0, start.Location())
	if end.Before(start) {
		end = end.AddDate(0, 0, 1)
	}
	if h > 23 || m > 59 || end.Sub(start) > maxSession {
		return time.Time{}
	}
	return end
}

func parseCosmographFilm(body []byte) (cosmographDetails, error) {
	root, err := markup.Parse(body)
	if err != nil {
		return cosmographDetails{}, err
	}
	value := func(field string) string {
		return markup.Text(markup.First(root, func(n *html.Node) bool { return markup.HasClass(n, "value") && markup.HasClass(n, field) }))
	}
	d := cosmographDetails{directors: schedule.SplitDirectors(value("field_realisateur")), version: value("field_languediffusion")}
	if year, err := strconv.Atoi(value("field_anneesortie")); err == nil && year >= 1888 && year <= 2100 {
		d.year = year
	}
	d.failed = markup.First(root, markup.Classed("fc_item_title")) == nil
	return d, nil
}
